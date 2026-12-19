package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type precedence int

const (
	precNone        precedence = 0
	precAssignment  precedence = 1
	precConditional precedence = 2
	precOr          precedence = 3
	precAnd         precedence = 4
	precEquality    precedence = 5
	precComparison  precedence = 6
	precTerm        precedence = 7
	precFactor      precedence = 8
	precUnary       precedence = 9
	precPower       precedence = 10
	precCall        precedence = 11
)

type parser struct {
	*functionCompiler
	scanner        Scanner
	current        Token
	previous       Token
	vm             *VM
	lint           *globalLint
	effects        *mutationAnalysis
	report         func(sourceSpan, string)
	statementStart Token
	lookupScope    []string // Shared immutable prefixes of consecutive unresolved references.
	hadError       bool
	panicMode      bool
	classDepth     int
	// Only straight-line class bindings in this compilation are trusted.
	// Calls and global writes invalidate them; no stale REPL state is retained.
	knownClasses map[string]*ObjClass
	// folding is set while a constant's initializer compiles.
	folding bool
	// Global constants declared by this input, committed to vm.constants
	// only if the whole input compiles.
	pendingConstants map[string]Value
	// Global names this input defines with var, fun or class.
	definedGlobals  map[string]bool
	exceptions      map[string]bool
	pendingFamilies map[string][]int
	globalUses      map[string]bool
	// exprType is the type of the expression compiled last (ADR 0011).
	exprType staticType
	// expected is the type of the place the next expression is stored in.
	// Only a list literal right at the start uses it, so [] in
	// var xs: [num] = []; makes a list of num.
	expected staticType
	// Types visible at this point in the source, independent of runtime bindings.
	pendingGlobalTypes map[string]staticType
	// className is the class whose body is being compiled, for this's type.
	className string
	// Delegate fields of classes declared in this input, by class name.
	classDelegates  map[string][]delegateSpec
	contractQueries map[string]Token
	reboundQueries  map[string]bool
}

// Function-local state must not leak across nested declarations. Scanner and
// diagnostic state remain shared by the parser for the whole source file.
type functionCompiler struct {
	enclosing   *functionCompiler
	function    *ObjFunction
	chunk       *Chunk
	locals      []local
	scopeDepth  int
	loop        *loopContext
	rescue      *jumpTarget
	exits       []byte // Lexical order of OP_END_TRY and OP_EXIT_USE.
	initializer bool
	contracts   *functionContracts
	deferStart  int    // Source offset of the outer call, zero outside a defer statement.
	clause      string // require, ensure or old while parsing an observation
	globalReads int    // Detect expressions whose inferred type depends on a live global.
	// Constants have no stack slot, so they live apart from locals.
	constants []namedConstant
}

type namedConstant struct {
	name  string
	depth int
	value Value
}

type jumpTarget struct {
	offset       int
	localCount   int
	handlerDepth int
}

type loopContext struct {
	jumpTarget
	breaks []int
}

type local struct {
	name               string
	depth              int
	initialized        bool
	assigned, captured bool
	typ                staticType // Fixed type, or unknown for a flexible variable.
}

type parseRule struct {
	prefix     func(*parser)
	infix      func(*parser)
	precedence precedence
}

var expressionRules [TokenStarStar + 1]parseRule

// Initialize at startup because the parser methods also read the rule table.
func init() {
	expressionRules[TokenFalse] = parseRule{prefix: (*parser).literal}
	expressionRules[TokenTrue] = parseRule{prefix: (*parser).literal}
	expressionRules[TokenNil] = parseRule{prefix: (*parser).literal}
	expressionRules[TokenBang] = parseRule{prefix: (*parser).unary}
	expressionRules[TokenOr] = parseRule{infix: (*parser).logicalOr, precedence: precOr}
	expressionRules[TokenAnd] = parseRule{infix: (*parser).logicalAnd, precedence: precAnd}
	expressionRules[TokenEqualEqual] = parseRule{infix: (*parser).binary, precedence: precEquality}
	expressionRules[TokenBangEqual] = parseRule{infix: (*parser).binary, precedence: precEquality}
	expressionRules[TokenLess] = parseRule{infix: (*parser).binary, precedence: precComparison}
	expressionRules[TokenLessEqual] = parseRule{infix: (*parser).binary, precedence: precComparison}
	expressionRules[TokenGreater] = parseRule{infix: (*parser).binary, precedence: precComparison}
	expressionRules[TokenGreaterEqual] = parseRule{infix: (*parser).binary, precedence: precComparison}
	expressionRules[TokenQuestion] = parseRule{infix: (*parser).conditional, precedence: precConditional}
	expressionRules[TokenNumber] = parseRule{prefix: (*parser).number}
	expressionRules[TokenString] = parseRule{prefix: (*parser).stringLiteral}
	expressionRules[TokenStringStart] = parseRule{prefix: (*parser).interpolatedString}
	expressionRules[TokenLeftParen] = parseRule{prefix: (*parser).grouping, precedence: precCall}
	// Property setters need the surrounding expression's assignment permission.
	expressionRules[TokenDot] = parseRule{precedence: precCall}
	expressionRules[TokenLeftBracket] = parseRule{precedence: precCall}
	expressionRules[TokenMinus] = parseRule{prefix: (*parser).unary, infix: (*parser).binary, precedence: precTerm}
	expressionRules[TokenPlus] = parseRule{infix: (*parser).binary, precedence: precTerm}
	expressionRules[TokenSlash] = parseRule{infix: (*parser).binary, precedence: precFactor}
	expressionRules[TokenStar] = parseRule{infix: (*parser).binary, precedence: precFactor}
	expressionRules[TokenPercent] = parseRule{infix: (*parser).binary, precedence: precFactor}
	expressionRules[TokenStarStar] = parseRule{infix: (*parser).binary, precedence: precPower}
}

func ruleFor(kind TokenType) parseRule {
	if kind >= TokenType(len(expressionRules)) {
		return parseRule{}
	}
	return expressionRules[kind]
}

func compile(source string, chunk *Chunk, vm *VM, lint *globalLint) bool {
	return compileWithReporter(source, chunk, vm, lint, nil)
}

func compileWithReporter(source string, chunk *Chunk, vm *VM, lint *globalLint, report func(sourceSpan, string)) bool {
	return compileSource(source, chunk, vm, lint, report, nil)
}

func compileSource(source string, chunk *Chunk, vm *VM, lint *globalLint, report func(sourceSpan, string), effects *mutationAnalysis) bool {
	if uint64(len(source)) > math.MaxUint32 {
		const message = "Source exceeds the 32-bit source offset limit."
		if report != nil {
			report(sourceSpan{}, message)
		} else {
			fmt.Fprintln(os.Stderr, message)
		}
		return false
	}
	chunk.source = newSourceFile(vm.sourcePath, source)
	if !vm.excerpts && effects == nil {
		chunk.source.text = ""
	}
	// Keep the ordinary fast path when the file can't contain a declaration or grant.
	if effects == nil && (vm.Strict || strings.Contains(source, "mut")) {
		effects = newMutationAnalysis()
	}
	vm.compiling = chunk
	defer func() { vm.compiling = nil }()
	p := parser{functionCompiler: &functionCompiler{chunk: chunk}, scanner: NewScanner(source), vm: vm, lint: lint,
		report: report, effects: effects,
		knownClasses: make(map[string]*ObjClass), pendingConstants: make(map[string]Value), definedGlobals: make(map[string]bool),
		exceptions: make(map[string]bool), globalUses: make(map[string]bool),
		pendingGlobalTypes: make(map[string]staticType), classDelegates: make(map[string][]delegateSpec)}
	p.advance()
	if p.current.Type == TokenEOF {
		p.advance()
		return p.finish(OpHalt)
	}
	// Preserve the original single-expression mode when there is no semicolon.
	switch p.current.Type {
	case TokenPrint, TokenVar, TokenConst, TokenAssert, TokenFun, TokenReturn, TokenClass, TokenLeftBrace, TokenIf, TokenSwitch, TokenWhile, TokenFor, TokenNext, TokenBreak, TokenBegin, TokenRetry, TokenException, TokenRaise, TokenIgnore, TokenUse:
	default:
		if p.startsDefer() || p.startsTryBlock() {
			break
		}
		p.statementStart = p.current
		p.parsePrecedence(precAssignment)
		if !p.panicMode && p.current.Type == TokenEOF {
			p.advance()
			if vm.declarationsOnly {
				p.chunk.truncate(0)
				return p.finish(OpHalt)
			}
			return p.finish(OpReturn)
		}
		p.consume(TokenSemicolon, "Expect end of expression.")
		p.statementStart = Token{}
		p.chunk.Write(OpPop, p.previous.Line)
		if vm.declarationsOnly {
			p.chunk.truncate(0)
		}
		p.synchronize()
	}
	for p.current.Type != TokenEOF {
		p.declaration()
	}
	return p.finish(OpHalt)
}

func (p *parser) finish(opcode byte) bool {
	for name, token := range p.contractQueries {
		if _, constant := p.pendingConstants[name]; constant || p.definedGlobals[name] || p.reboundQueries[name] {
			p.ruleError(token, "Contract query '"+name+"' must be the built-in function.")
		}
	}
	if p.effects != nil && !p.hadError {
		p.checkMutationPermissions()
	}
	if p.hadError {
		return false
	}
	if p.vm.constants == nil {
		p.vm.constants = make(map[string]Value)
	}
	for name, value := range p.pendingConstants {
		p.vm.constants[name] = value
	}
	for name, filters := range p.pendingFamilies {
		if p.vm.families == nil {
			p.vm.families = make(map[string][]int)
		}
		p.vm.families[name] = filters
	}
	for name := range p.globalUses {
		p.vm.globals.bindings[p.vm.globals.ids[name]].referenced = true
	}
	// A read before a later declaration is not a spelling mistake.
	for offset, ref := range p.chunk.source.lookups {
		if p.definedGlobals[ref.name] {
			delete(p.chunk.source.lookups, offset)
		}
	}
	p.chunk.span = p.previous.sourceSpan
	p.chunk.Write(opcode, p.previous.Line)
	return true
}

func (p *parser) declaration() {
	// Under -test, top-level code other than fun, class, exception and const is still
	// compiled, so its errors are reported, and then its bytecode is dropped.
	if p.vm.declarationsOnly && p.function == nil && p.scopeDepth == 0 {
		switch p.current.Type {
		case TokenFun, TokenClass, TokenConst, TokenException:
		default:
			start := len(p.chunk.Code)
			defer p.chunk.truncate(start)
		}
	}
	if p.match(TokenFun) {
		p.funDeclaration()
	} else if p.match(TokenClass) || p.match(TokenException) {
		p.classDeclaration(p.previous.Type == TokenException)
	} else if p.match(TokenVar) {
		p.varDeclaration()
	} else if p.match(TokenConst) {
		p.constDeclaration()
	} else {
		p.statement()
	}
	p.synchronize()
}

func (p *parser) funDeclaration() {
	p.consume(TokenIdentifier, "Expect function name.")
	if p.panicMode {
		return
	}
	name := p.previous
	if p.scopeDepth > 0 {
		if !p.declareLocal(name) {
			return
		}
		p.locals[len(p.locals)-1].initialized = true
	}
	typ := staticType{kind: typeFun, signature: p.functionBody(name, false, false)}
	if !p.panicMode {
		p.defineTypedVariable(name, typ)
	}
}

// functionBody compiles a function and returns its signature.
func (p *parser) functionBody(name Token, method, mutableReceiver bool) *signature {
	function := &ObjFunction{chunk: Chunk{globals: &p.vm.globals, source: p.chunk.source}, initializer: method && name.Lexeme == "init"}
	sig := &signature{name: name.Lexeme}
	// Publish the function in its enclosing chunk before allocating its name
	// or body strings, so stress GC sees the entire compiler chain.
	p.chunk.span = name.sourceSpan
	if err := p.chunk.WriteConstant(Value{kind: functionKind, ref: function}, name.Line); err != nil {
		p.errorAt(name, err.Error())
		return sig
	}
	function.name = p.vm.intern(name.Lexeme, true).asString()
	enclosing := p.functionCompiler
	p.functionCompiler = &functionCompiler{
		enclosing: enclosing, function: function, chunk: &function.chunk,
		scopeDepth: 1, locals: []local{{initialized: true}}, // Slot zero holds the callee.
		initializer: method && name.Lexeme == "init",
	}
	if method {
		p.locals[0].name = "this" // Methods receive their instance in slot zero.
		p.locals[0].typ = staticType{kind: typeInstance, name: p.className}
	}
	if p.effects != nil {
		defer p.effects.enter(name, method, p.className, enclosing.scopeDepth)()
	}
	if mutableReceiver {
		if function.initializer {
			p.ruleError(name, "An initializer already receives a new instance. Remove 'mut'.")
		}
		function.mutable = append(function.mutable, 0)
	}
	defer func() {
		p.functionCompiler = enclosing
		if len(function.sources) != 0 {
			p.chunk.Write(OpClosure, name.Line)
		}
	}()
	arrow := name.Type == TokenArrow
	single := arrow && p.previous.Type == TokenIdentifier
	if !arrow {
		p.consume(TokenLeftParen, "Expect '(' after function name.")
	}
	if single {
		p.declareLocal(p.previous)
		p.defineVariable(p.previous)
		sig.params = append(sig.params, typedName{name: p.previous.Lexeme})
		function.arity++
	} else if p.current.Type != TokenRightParen {
		for !p.panicMode {
			if function.arity == 255 {
				// Keep reading the list, so the body is still parsed.
				p.ruleError(p.current, "Can't have more than 255 parameters.")
			}
			if p.matchMut() {
				function.mutable = append(function.mutable, function.arity+1)
			}
			p.consume(TokenIdentifier, "Expect parameter name.")
			if p.panicMode || !p.declareLocal(p.previous) {
				break
			}
			param := typedName{name: p.previous.Lexeme}
			if p.match(TokenColon) {
				param.typ = p.typeAnnotation()
				p.locals[len(p.locals)-1].typ = param.typ
			}
			sig.params = append(sig.params, param)
			function.arity++
			p.defineVariable(p.previous)
			if !p.match(TokenComma) {
				break
			}
		}
	}
	if !single {
		p.consume(TokenRightParen, "Expect ')' after parameters.")
	}
	if p.effects != nil {
		p.effects.current.mutable = function.mutable
		for i, param := range sig.params {
			p.effects.current.locals[i+1] = mutationRef{name: param.name, parameter: i + 1}
		}
	}
	if arrow {
		p.consume(TokenArrow, "Expect '=>' after parameters.")
		p.parsePrecedence(precAssignment)
		p.chunk.Write(OpReturn, name.Line)
		return sig
	}
	if !p.panicMode && p.match(TokenColon) {
		colon := p.previous
		sig.result = p.typeAnnotation()
		if function.initializer {
			p.ruleError(colon, "An initializer cannot declare a return type.")
			sig.result = staticType{}
		}
	}
	for _, param := range sig.params {
		if param.typ.known() {
			function.params = sig.params // Checked on every call.
			break
		}
	}
	function.result = sig.result
	p.consume(TokenLeftBrace, "Expect '{' before function body.")
	if !p.panicMode {
		p.contractSection()
		p.blockContents()
	}
	p.chunk.span = p.previous.sourceSpan
	p.emitReturn(p.previous.Line)
	if p.contracts != nil {
		p.finishContracts()
	}
	return sig
}

// typeAnnotation reads the type after ':'. Type names are not keywords, so
// they mean types only here.
func (p *parser) typeAnnotation() staticType {
	var typ staticType
	switch {
	case p.match(TokenFun):
		typ.kind = typeFun
	case p.match(TokenLeftBracket):
		item := p.typeAnnotation()
		p.consume(TokenRightBracket, "Expect ']' after list item type.")
		typ = staticType{kind: typeList, item: &item}
	case p.match(TokenIdentifier):
		if kind, ok := builtinTypes[p.previous.Lexeme]; ok {
			typ.kind = kind
		} else {
			if p.family(p.previous.Lexeme) != nil {
				p.ruleError(p.previous, "An exception family is not a type.")
			}
			typ = staticType{kind: typeInstance, name: p.previous.Lexeme}
		}
	default:
		p.errorAt(p.current, "Expect a type after ':'.")
		return typ
	}
	typ.nilable = p.match(TokenQuestion)
	return typ
}

// A function may run after a global it reads has been redeclared. Even a
// statically matching expression then needs a check at a fixed local store.
func (p *parser) checkStore(subject Token, want staticType, selfChecking bool, readsBefore int) {
	verdict := accepts(want, p.exprType)
	if verdict == verdictNo {
		p.ruleError(subject, holdMessage(subject.Lexeme, want, p.exprType.String()))
	} else if !selfChecking && (verdict == verdictMaybe || want.known() && p.globalReads != readsBefore) {
		p.chunk.span = subject.sourceSpan
		p.emitTypeCheck(typedName{name: subject.Lexeme, typ: want}, subject.Line)
	}
}

func (p *parser) emitTypeCheck(check typedName, line int) {
	index := len(p.chunk.typeChecks)
	if index > maxLongOperand {
		p.errorAt(p.previous, "Too many type checks.")
		return
	}
	p.chunk.typeChecks = append(p.chunk.typeChecks, check)
	p.chunk.writeLongInstruction(OpCheckType, index, line)
}

func (p *parser) defineTypedVariable(name Token, typ staticType) {
	if p.scopeDepth > 0 {
		p.locals[len(p.locals)-1].typ = typ
	} else {
		p.pendingGlobalTypes[name.Lexeme] = typ
		if p.chunk.globalTypes == nil {
			p.chunk.globalTypes = make(map[int]staticType)
		}
		p.chunk.globalTypes[len(p.chunk.Code)] = typ
	}
	p.defineVariable(name)
}

func (p *parser) globalType(name string) staticType {
	if typ, ok := p.pendingGlobalTypes[name]; ok {
		return typ
	}
	// Interning gives a built-in such as push its type on its first use.
	if id, ok := p.vm.globals.intern(name); ok {
		return p.vm.globals.bindings[id].static
	}
	return staticType{}
}

func (p *parser) emitReturn(line int) {
	if p.initializer {
		p.chunk.Write(OpGetLocal, line)
		p.chunk.Write(0, line)
	} else {
		p.chunk.Write(OpNil, line)
	}
	p.returnValue(line)
}

func (p *parser) returnStatement() {
	keyword := p.previous
	if p.function == nil {
		p.errorAt(keyword, "Can't return from top-level code.")
		return
	}
	if p.match(TokenSemicolon) {
		p.exprType = staticType{kind: typeNil}
		p.checkReturn(keyword)
		p.chunk.span = keyword.sourceSpan
		p.emitReturn(keyword.Line)
		return
	} else {
		if p.initializer {
			p.errorAt(keyword, "Can't return a value from an initializer.")
			return
		}
		p.expected = p.function.result
		p.parsePrecedence(precAssignment)
		p.checkReturn(keyword)
		p.consume(TokenSemicolon, "Expect ';' after return value.")
	}
	if !p.panicMode {
		p.chunk.span = keyword.sourceSpan
		p.returnValue(keyword.Line)
	}
}

// checkReturn compares the value just compiled with the function's return
// type. The VM checks every return of a typed function, so an unknown value
// needs no extra instruction.
func (p *parser) checkReturn(keyword Token) {
	if accepts(p.function.result, p.exprType) == verdictNo {
		p.ruleError(keyword, returnMessage(p.function.name.text, p.function.result, p.exprType.String()))
	}
}

// varDeclaration fixes the variable's type: the written one, or the type of
// its first value. An unknown or nil first value leaves it flexible.
func (p *parser) varDeclaration() {
	p.consume(TokenIdentifier, "Expect variable name.")
	if p.panicMode {
		return
	}
	p.varDeclarationNamed(p.previous)
}

func (p *parser) varDeclarationNamed(name Token) {
	var declared staticType
	annotated := p.match(TokenColon)
	if annotated {
		declared = p.typeAnnotation()
	}
	if p.scopeDepth > 0 && !p.declareLocal(name) {
		return
	}
	readsBefore := p.globalReads
	if p.match(TokenEqual) {
		p.expected = declared
		start := p.current.start
		p.parsePrecedence(precAssignment)
		if p.effects != nil && p.scopeDepth > 0 {
			p.effects.bind(len(p.locals)-1, name.Lexeme, start)
		}
	} else {
		p.chunk.Write(OpNil, name.Line)
		p.exprType = staticType{kind: typeNil}
		if annotated && declared.known() && !declared.nilable {
			p.ruleError(name, fmt.Sprintf("%s needs a starting value, because %s does not allow nil.", name.Lexeme, declared))
			p.exprType = declared
		}
	}
	typ := p.exprType.fixed()
	if annotated {
		typ = declared
	}
	p.checkStore(name, typ, false, readsBefore)
	p.consume(TokenSemicolon, "Expect ';' after variable declaration.")
	if !p.panicMode {
		p.defineTypedVariable(name, typ)
	} else if p.scopeDepth > 0 {
		// The declaration failed, but the name exists. Later reads should
		// not report it as still being in its own initializer.
		p.locals[len(p.locals)-1].initialized = true
	}
}

// constDeclaration computes the value while compiling. Every later use of
// the name compiles to that value, so the VM never sees the constant.
func (p *parser) constDeclaration() {
	p.consume(TokenIdentifier, "Expect constant name.")
	if p.panicMode {
		return
	}
	name := p.previous
	if p.scopeDepth > 0 {
		if p.declaredInScope(name) {
			return
		}
	} else if message := p.globalConstantConflict(name.Lexeme); message != "" {
		p.errorAt(name, message)
		return
	}
	p.consume(TokenEqual, "Expect '=' after constant name.")
	if p.panicMode {
		return
	}
	value, ok := p.constantExpression(name)
	p.consume(TokenSemicolon, "Expect ';' after constant declaration.")
	if !ok || p.panicMode {
		return
	}
	if p.scopeDepth > 0 {
		p.constants = append(p.constants, namedConstant{name: name.Lexeme, depth: p.scopeDepth, value: value})
		return
	}
	p.pendingConstants[name.Lexeme] = value
	if p.lint != nil {
		p.lint.declarations[name.Lexeme] = struct{}{} // Offer it in "Did you mean" suggestions.
	}
}

// globalConstantConflict explains why a top-level name cannot become a
// constant. Code compiled earlier refers to a global binding by ID, and a
// constant has none, so a name any earlier code used is off limits.
func (p *parser) globalConstantConflict(name string) string {
	if p.family(name) != nil {
		return "Can't redeclare exception family '" + name + "'."
	}
	if p.exceptionName(name) {
		return "Can't redeclare exception '" + name + "'."
	}
	if _, ok := p.globalConstant(name); ok {
		return "Can't redeclare constant '" + name + "'."
	}
	id, used := p.vm.globals.ids[name]
	if p.definedGlobals[name] || used && p.vm.globals.bindings[id].defined {
		return "Can't redeclare variable '" + name + "' as a constant."
	}
	if used {
		return "Constant '" + name + "' must be declared before any code that uses its name."
	}
	return ""
}

// constantExpression compiles the initializer as usual, evaluates the
// bytecode it emitted, and then removes that bytecode. The source is still
// read once, with no syntax tree.
func (p *parser) constantExpression(name Token) (Value, bool) {
	start := len(p.chunk.Code)
	p.folding = true
	p.parsePrecedence(precAssignment)
	p.folding = false
	if p.panicMode {
		p.chunk.truncate(start)
		return Value{}, false
	}
	value, message := p.foldConstant(start)
	p.chunk.truncate(start)
	if message != "" {
		// The bytecode no longer knows which operator failed, so point at the name.
		p.errorAt(name, message)
		return Value{}, false
	}
	return value, true
}

// foldConstant runs the instructions a constant expression can emit. The
// folding hooks have already rejected any source that needs more.
func (p *parser) foldConstant(start int) (Value, string) {
	code := p.chunk.Code
	var stack []Value
	for ip := start; ip < len(code); {
		instruction := code[ip]
		ip++
		top := len(stack) - 1
		switch instruction {
		case OpConstant:
			stack = append(stack, p.chunk.Constants.Values[code[ip]])
			ip++
		case OpConstantLong:
			index, _ := p.chunk.readOperand(ip, 3)
			stack = append(stack, p.chunk.Constants.Values[index])
			ip += 3
		case OpNil:
			stack = append(stack, Value{})
		case OpTrue, OpFalse:
			stack = append(stack, BoolValue(instruction == OpTrue))
		case OpPop:
			stack = stack[:top]
		case OpJump, OpJumpIfFalse:
			distance, _ := p.chunk.readOperand(ip, 2)
			ip += 2
			if instruction == OpJump || stack[top].isFalsey() {
				ip += distance
			}
		case OpNegate, OpNot:
			if message := unaryOperation(instruction, &stack[top]); message != "" {
				return Value{}, message
			}
		case OpEqual, OpNotEqual, OpAdd, OpSubtract, OpMultiply, OpDivide, OpModulo, OpPower, OpLess, OpGreater, OpLessEqual, OpGreaterEqual:
			left, right := &stack[top-1], &stack[top]
			if instruction == OpAdd && left.kind == stringKind && right.kind == stringKind {
				// Both operands are in the constant pool. Put the result there
				// too before anything else allocates, so the collector keeps it.
				*left = p.vm.concatenate(left.asString(), right.asString())
				p.chunk.AddConstant(*left)
			} else if message := binaryOperation(instruction, left, right); message != "" {
				return Value{}, message
			}
			stack = stack[:top]
		default:
			return Value{}, "Constant expression is not supported."
		}
	}
	return stack[len(stack)-1], ""
}

// resolveConstant finds the constant a name refers to. A variable in a
// deeper scope, or in a nearer function, hides an outer constant.
func (p *parser) resolveConstant(name Token) (Value, bool) {
	for compiler := p.functionCompiler; compiler != nil; compiler = compiler.enclosing {
		localDepth := -1
		for i := len(compiler.locals) - 1; i >= 0; i-- {
			if compiler.locals[i].name == name.Lexeme {
				localDepth = compiler.locals[i].depth
				break
			}
		}
		for i := len(compiler.constants) - 1; i >= 0; i-- {
			if constant := compiler.constants[i]; constant.name == name.Lexeme {
				if constant.depth > localDepth {
					return constant.value, true
				}
				break
			}
		}
		if localDepth >= 0 {
			return Value{}, false
		}
	}
	return p.globalConstant(name.Lexeme)
}

func (p *parser) globalConstant(name string) (Value, bool) {
	if value, ok := p.pendingConstants[name]; ok {
		return value, true
	}
	value, ok := p.vm.constants[name]
	return value, ok
}

func (p *parser) emitValue(value Value, line int) {
	switch value.kind {
	case nilKind:
		p.chunk.Write(OpNil, line)
	case boolKind:
		if value.boolean {
			p.chunk.Write(OpTrue, line)
		} else {
			p.chunk.Write(OpFalse, line)
		}
	default:
		if err := p.chunk.WriteConstant(value, line); err != nil {
			p.errorAt(p.previous, err.Error())
		}
	}
}

func (p *parser) defineVariable(name Token) {
	if p.scopeDepth == 0 {
		p.emitGlobal(OpDefineGlobal, name)
	} else {
		// The value already occupies the local's stack slot.
		p.locals[len(p.locals)-1].initialized = true
	}
}

func (p *parser) classDeclaration(exception bool) {
	p.consume(TokenIdentifier, "Expect class name.")
	if p.panicMode {
		return
	}
	name := p.previous
	if exception {
		if name.Lexeme == "family" && p.current.Type == TokenIdentifier {
			p.familyDeclaration()
			return
		}
		if p.scopeDepth != 0 {
			p.errorAt(name, "Declare exceptions at top level.")
			return
		}
		id, used := p.vm.globals.ids[name.Lexeme]
		if p.globalUses[name.Lexeme] || used && p.vm.globals.bindings[id].defined {
			p.ruleError(name, "Declare the exception before use and only once.")
		}
	}
	if p.scopeDepth > 0 && !p.declareLocal(name) {
		return
	}
	p.emitNameInstruction(OpClass, OpClassLong, name)
	if p.panicMode {
		return
	}
	short := exception && p.match(TokenSemicolon)
	if exception {
		p.chunk.Write(OpException, name.Line)
		if short {
			p.chunk.Write(1, name.Line)
		} else {
			p.chunk.Write(0, name.Line)
		}
	}
	p.defineTypedVariable(name, staticType{kind: typeClass, name: name.Lexeme})
	if p.effects != nil && p.scopeDepth == 0 {
		// An explicit initializer replaces the empty constructor in enter.
		p.effects.named[name.Lexeme+".init"] = &mutationFunction{name: name.Lexeme + ".init"}
	}
	if exception {
		p.exceptions[name.Lexeme] = true
	}
	if short {
		return
	}
	enclosingClass := p.className
	p.className = name.Lexeme
	defer func() { p.className = enclosingClass }()
	p.classDelegates[name.Lexeme] = nil
	p.consume(TokenLeftBrace, "Expect '{' before class body.")
	// Keep the class on the stack while its methods are installed. Its name
	// is already defined, so method bodies may refer to a global class itself.
	p.namedVariable(name, false)
	p.classDepth++
	defer func() { p.classDepth-- }()
	var delegates []delegateSpec
	methods := make(map[string]bool)
	listed := make(map[string]string)
	shape := &ObjClass{name: StringValue(name.Lexeme).asString()}
	known := p.function == nil && p.scopeDepth == 0
	for !p.panicMode && p.current.Type != TokenRightBrace && p.current.Type != TokenEOF {
		if p.match(TokenDelegate) {
			spec := p.delegateDeclaration(name)
			if exception && diagnosticField(spec.field) {
				p.ruleError(name, "Reserved exception property.")
			}
			target := p.knownClasses[spec.typeName]
			if known && target != nil {
				for _, method := range spec.methods {
					if target.resolve(method).depth < 0 {
						p.ruleError(name, fmt.Sprintf("%s forwards %s to %s, but %s has no method %s.", name.Lexeme, method, spec.field, spec.typeName, method))
					}
				}
				shape.delegates = append(shape.delegates, classDelegate{delegateSpec: spec, class: target})
			} else {
				known = false
			}
			for _, d := range delegates {
				if d.field == spec.field {
					p.ruleError(name, "Duplicate delegate field '"+spec.field+"'.")
				}
			}
			for _, method := range spec.methods {
				if previous, ok := listed[method]; ok && previous != spec.field {
					p.ruleError(name, fmt.Sprintf("%s lists %s for both %s and %s.", name.Lexeme, method, previous, spec.field))
				}
				listed[method] = spec.field
			}
			delegates = append(delegates, spec)
			p.classDelegates[name.Lexeme] = delegates
			continue
		}
		mutable := p.matchMut()
		p.consume(TokenIdentifier, "Expect method name.")
		if p.panicMode {
			break
		}
		method := p.previous
		if exception && diagnosticField(method.Lexeme) {
			p.ruleError(method, "Reserved exception property.")
		}
		methods[method.Lexeme] = true
		shape.methods.Set(StringValue(method.Lexeme), Value{})
		p.functionBody(method, true, mutable)
		if !p.panicMode {
			p.emitNameInstruction(OpMethod, OpMethodLong, method)
		}
	}
	if p.panicMode {
		// A broken member header leaves the parser inside the body. Resume
		// after the class, so later members are not read as statements.
		p.skipBraces(1)
		p.panicMode = false
	} else {
		p.consume(TokenRightBrace, "Expect '}' after class body.")
	}
	if len(delegates) > 0 && !methods["init"] {
		p.ruleError(name, fmt.Sprintf("%s must define init to set %s.", name.Lexeme, delegates[0].field))
	}
	for _, d := range delegates {
		for _, method := range d.methods {
			if methods[method] && method != "init" { // a listed init is already reported
				p.ruleError(name, fmt.Sprintf("%s defines %s itself, so %s's list cannot name %s.", name.Lexeme, method, d.field, method))
			}
		}
	}
	if known && !p.hadError {
		p.knownClasses[name.Lexeme] = shape
	}
	p.chunk.span = name.sourceSpan
	p.chunk.Write(OpEndClass, name.Line)
	p.chunk.Write(OpPop, name.Line)
}

func (p *parser) delegateDeclaration(class Token) delegateSpec {
	p.consume(TokenIdentifier, "Expect delegate field name.")
	field := p.previous
	p.consume(TokenColon, "Expect ':' and a class name after delegate field.")
	p.consume(TokenIdentifier, "Expect a class name after ':'.")
	typeName := p.previous
	spec := delegateSpec{field: field.Lexeme, typeName: typeName.Lexeme}
	if typeName.Lexeme == class.Lexeme {
		p.ruleError(typeName, class.Lexeme+" cannot delegate to itself.")
	}
	if p.match(TokenLeftParen) {
		for !p.panicMode {
			p.consume(TokenIdentifier, "Expect a method name in delegate list.")
			if p.panicMode {
				break
			}
			method := p.previous
			if method.Lexeme == "init" {
				p.ruleError(method, "init cannot be forwarded.")
			}
			for _, previous := range spec.methods {
				if previous == method.Lexeme {
					p.ruleError(method, "Duplicate method in delegate list.")
				}
			}
			spec.methods = append(spec.methods, method.Lexeme)
			if !p.match(TokenComma) {
				break
			}
		}
		p.consume(TokenRightParen, "Expect ')' after delegate methods.")
	}
	p.consume(TokenSemicolon, "Expect ';' after delegate declaration.")
	if p.panicMode {
		// Skip only this declaration, so the rest of the class body is still
		// parsed as methods instead of as top-level statements.
		for p.previous.Type != TokenSemicolon && p.current.Type != TokenRightBrace && p.current.Type != TokenEOF {
			p.advance()
		}
		p.panicMode = false
		return spec
	}
	p.namedVariable(typeName, false)
	index := len(p.chunk.delegates)
	if index > maxLongOperand {
		p.errorAt(field, "Too many delegate declarations.")
		return spec
	}
	p.chunk.delegates = append(p.chunk.delegates, spec)
	p.chunk.span = field.sourceSpan
	if index <= 255 {
		p.chunk.Write(OpDelegate, field.Line)
		p.chunk.Write(byte(index), field.Line)
	} else {
		p.chunk.writeLongInstruction(OpDelegateLong, index, field.Line)
	}
	return spec
}

func (p *parser) emitNameInstruction(short, long byte, name Token) {
	index, err := p.chunk.addBytecodeConstant(p.vm.intern(name.Lexeme, true))
	if err != nil {
		p.errorAt(name, err.Error())
		return
	}
	if index <= 0xFF {
		p.chunk.Write(short, name.Line)
		p.chunk.Write(byte(index), name.Line)
	} else {
		p.chunk.writeLongInstruction(long, index, name.Line)
	}
}

func (p *parser) declareLocal(name Token) bool {
	if p.declaredInScope(name) {
		return false
	}
	if len(p.locals) > maxLongOperand {
		p.errorAt(name, "Too many local variables in scope.")
		return false
	}
	p.locals = append(p.locals, local{name: name.Lexeme, depth: p.scopeDepth})
	if p.effects != nil {
		delete(p.effects.current.locals, len(p.locals)-1)
	}
	return true
}

// declaredInScope reports a variable or constant with this name in the
// innermost scope.
func (p *parser) declaredInScope(name Token) bool {
	for i := len(p.locals) - 1; i >= 0 && p.locals[i].depth == p.scopeDepth; i-- {
		if p.locals[i].name == name.Lexeme {
			p.errorAt(name, "Already a variable with this name in this scope.")
			return true
		}
	}
	for i := len(p.constants) - 1; i >= 0 && p.constants[i].depth == p.scopeDepth; i-- {
		if p.constants[i].name == name.Lexeme {
			p.errorAt(name, "Already a variable with this name in this scope.")
			return true
		}
	}
	return false
}

// skipBraces advances past the brace that closes depth open braces,
// counting the braces it meets on the way.
func (p *parser) skipBraces(depth int) {
	for p.current.Type != TokenEOF {
		switch p.current.Type {
		case TokenLeftBrace:
			depth++
		case TokenRightBrace:
			depth--
		}
		p.advance()
		if depth <= 0 {
			return
		}
	}
}

func (p *parser) synchronize() {
	if !p.panicMode {
		return
	}
	defer func() { p.panicMode = false }()
	for p.current.Type != TokenEOF {
		if p.scopeDepth > 0 && p.current.Type == TokenRightBrace {
			return
		}
		if p.previous.Type == TokenSemicolon && p.current.Type != TokenError {
			return
		}
		switch p.current.Type {
		case TokenClass, TokenFun, TokenVar, TokenConst, TokenAssert, TokenFor, TokenIf, TokenSwitch, TokenWhile, TokenNext, TokenBreak, TokenBegin, TokenRetry, TokenPrint, TokenReturn, TokenLeftBrace, TokenUse:
			return
		}
		p.advance()
	}
}

func (p *parser) statement() {
	if p.startsTryBlock() {
		p.advance()
		p.hadError = true
		p.reportError(p.previous, "Use 'begin' to start a rescue block.", p.previous,
			"\nThere is no 'try'. Only 'begin'.\n\nAnd, somewhat ironically, 'retry'.")
		// Parse the rest as a protected block so its rescue isn't a second error.
		p.beginStatement()
		return
	}
	if p.startsDefer() {
		p.advance()
		p.deferStatement()
		return
	}
	if p.startsContract() {
		p.errorAt(p.current, "Write contracts at the start of a function or method.")
		p.advance()
		return
	}
	switch p.current.Type {
	case TokenUse:
		p.advance()
		p.useStatement()
		return
	case TokenRaise:
		p.advance()
		p.raiseStatement()
		return
	case TokenIgnore:
		p.advance()
		p.ruleError(p.previous, "EH005: Use 'ignore;' alone in a rescue naming concrete exceptions.")
		p.consume(TokenSemicolon, "Expect ';' after 'ignore'.")
		return
	case TokenReturn:
		p.advance()
		p.returnStatement()
		return
	case TokenWhile:
		p.advance()
		p.whileStatement()
		return
	case TokenFor:
		p.advance()
		p.forStatement()
		return
	case TokenNext, TokenBreak:
		p.advance()
		p.loopJumpStatement()
		return
	case TokenBegin:
		p.advance()
		p.beginStatement()
		return
	case TokenRetry:
		p.advance()
		p.retryStatement()
		return
	case TokenAssert:
		p.advance()
		p.assertStatement()
		return
	}
	if p.match(TokenIf) {
		p.ifStatement()
		return
	}
	if p.match(TokenSwitch) {
		p.switchStatement()
		return
	}
	if p.match(TokenLeftBrace) {
		p.block()
		return
	}
	if p.match(TokenPrint) {
		p.parsePrecedence(precAssignment)
		p.consume(TokenSemicolon, "Expect ';' after value.")
		p.chunk.Write(OpPrint, p.previous.Line)
		return
	}
	p.statementStart = p.current
	p.parsePrecedence(precAssignment)
	p.consume(TokenSemicolon, "Expect ';' after expression.")
	p.statementStart = Token{}
	p.chunk.Write(OpPop, p.previous.Line)
}

// assertStatement checks its condition every time it runs. The failure
// message is built while compiling: the given string, or the condition's
// own source text.
func (p *parser) assertStatement() {
	keyword := p.previous
	start := p.scanner.Start // The scanner has just read the condition's first token.
	p.parsePrecedence(precAssignment)
	// A condition written over several lines is shown on one.
	lines := strings.Split(p.scanner.Source[start:p.scanner.Start], "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	message := strings.TrimSpace(strings.Join(lines, " "))
	if p.match(TokenComma) {
		p.consume(TokenString, "Expect a string message after ','.")
		if p.panicMode {
			return
		}
		message = stringText(p.previous)
	}
	p.consume(TokenSemicolon, "Expect ';' after assertion.")
	if p.panicMode {
		return
	}
	if !strings.HasSuffix(message, ".") && !strings.HasSuffix(message, "!") && !strings.HasSuffix(message, "?") {
		message += "."
	}
	index, err := p.chunk.addBytecodeConstant(p.vm.intern("Assertion failed: "+message, false))
	if err != nil {
		p.errorAt(keyword, err.Error())
		return
	}
	p.chunk.span = keyword.sourceSpan
	p.chunk.writeLongInstruction(OpAssert, index, keyword.Line)
}

func (p *parser) whileStatement() {
	keyword := p.previous
	start := len(p.chunk.Code)
	p.consume(TokenLeftParen, "Expect '(' after 'while'.")
	p.parsePrecedence(precAssignment)
	p.consume(TokenRightParen, "Expect ')' after condition.")
	if p.panicMode {
		return
	}
	exit := p.emitJump(OpJumpIfFalse, keyword.Line)
	p.chunk.Write(OpPop, keyword.Line)
	p.loopBody(start, exit, keyword)
	p.chunk.compileLoop(start, start, exit)
}

func (p *parser) forStatement() {
	keyword := p.previous
	firstLocal := len(p.locals)
	p.scopeDepth++
	defer p.endScope(firstLocal)

	p.consume(TokenLeftParen, "Expect '(' after 'for'.")
	switch {
	case p.match(TokenSemicolon):
	case p.match(TokenVar):
		p.consume(TokenIdentifier, "Expect variable name.")
		if p.panicMode {
			return
		}
		if name := p.previous; p.match(TokenIn) {
			p.forInStatement(keyword, name)
			return
		}
		p.varDeclarationNamed(p.previous)
	case p.match(TokenConst):
		// The increment would assign it. Read it as a var so the rest of the
		// loop parses normally and this is the only error.
		p.ruleError(p.previous, "Use 'var' in a for loop initializer, not 'const'.")
		p.varDeclaration()
	default:
		p.parsePrecedence(precAssignment)
		p.consume(TokenSemicolon, "Expect ';' after loop initializer.")
		p.chunk.Write(OpPop, keyword.Line)
	}
	if p.panicMode {
		return
	}

	start := len(p.chunk.Code)
	exit := -1
	if !p.match(TokenSemicolon) {
		p.parsePrecedence(precAssignment)
		p.consume(TokenSemicolon, "Expect ';' after loop condition.")
		if p.panicMode {
			return
		}
		exit = p.emitJump(OpJumpIfFalse, keyword.Line)
		p.chunk.Write(OpPop, keyword.Line)
	}

	loopTarget := start
	if !p.match(TokenRightParen) {
		// The first iteration skips the increment. Later iterations enter here.
		body := p.emitJump(OpJump, keyword.Line)
		loopTarget = len(p.chunk.Code)
		p.parsePrecedence(precAssignment)
		p.consume(TokenRightParen, "Expect ')' after for clauses.")
		if p.panicMode {
			return
		}
		p.chunk.Write(OpPop, keyword.Line)
		p.emitLoop(start, keyword)
		p.patchJump(body, keyword)
	}
	if p.panicMode {
		return
	}
	p.loopBody(loopTarget, exit, keyword)
	if exit >= 0 {
		p.chunk.compileLoop(start, loopTarget, exit)
	}
}

func (p *parser) loopBody(target, conditionExit int, keyword Token) {
	outer := p.loop
	loop := &loopContext{jumpTarget: jumpTarget{offset: target, localCount: len(p.locals), handlerDepth: len(p.exits)}}
	p.loop = loop
	p.statement()
	p.loop = outer
	p.emitLoop(target, keyword)
	if conditionExit >= 0 {
		p.patchJump(conditionExit, keyword)
		p.chunk.Write(OpPop, keyword.Line)
	}
	// A break has no condition to pop, but still needs the loop's scope cleanup.
	for _, exit := range loop.breaks {
		p.patchJump(exit, keyword)
	}
}

func (p *parser) loopJumpStatement() {
	keyword := p.previous
	p.consume(TokenSemicolon, "Expect ';' after '"+keyword.Lexeme+"'.")
	if p.panicMode {
		return
	}
	if p.loop == nil {
		p.errorAt(keyword, "Can't use '"+keyword.Lexeme+"' outside a loop.")
		return
	}
	// Only this path leaves these scopes and handlers.
	p.chunk.span = keyword.sourceSpan
	p.emitExits(p.loop.handlerDepth, keyword.Line)
	p.popLocals(p.loop.localCount, keyword.Line)
	if keyword.Type == TokenBreak {
		p.loop.breaks = append(p.loop.breaks, p.emitJump(OpJump, keyword.Line))
	} else {
		p.emitLoop(p.loop.offset, keyword)
	}
}

func (p *parser) emitLoop(target int, keyword Token) {
	distance := len(p.chunk.Code) + 3 - target
	if distance > 0xFFFF {
		p.errorAt(keyword, "Loop body too large.")
		return
	}
	p.chunk.Write(OpLoop, keyword.Line)
	p.chunk.Write(byte(distance>>8), keyword.Line)
	p.chunk.Write(byte(distance), keyword.Line)
}

func (p *parser) ifStatement() {
	keyword := p.previous
	p.consume(TokenLeftParen, "Expect '(' after 'if'.")
	p.parsePrecedence(precAssignment)
	p.consume(TokenRightParen, "Expect ')' after condition.")
	if p.panicMode {
		return
	}

	falseJump := p.emitJump(OpJumpIfFalse, keyword.Line)
	p.chunk.Write(OpPop, keyword.Line)
	p.statement()
	if p.panicMode {
		return
	}
	endJump := p.emitJump(OpJump, keyword.Line)
	p.patchJump(falseJump, keyword)
	p.chunk.Write(OpPop, keyword.Line)

	if p.match(TokenElse) {
		p.statement()
	}
	p.patchJump(endJump, keyword)
}

func (p *parser) switchStatement() {
	keyword := p.previous
	p.consume(TokenLeftParen, "Expect '(' after 'switch'.")
	p.parsePrecedence(precAssignment)
	p.consume(TokenRightParen, "Expect ')' after switch value.")
	p.consume(TokenLeftBrace, "Expect '{' before switch cases.")
	if p.panicMode {
		return
	}
	defer func() {
		// Resume after the switch, so its closing brace is not read as a
		// stray statement.
		if p.panicMode {
			p.skipBraces(1)
			p.panicMode = false
		}
	}()

	var endJumps []int
	for p.match(TokenCase) {
		label := p.previous
		p.chunk.Write(OpDup, label.Line)
		p.parsePrecedence(precAssignment)
		p.consume(TokenColon, "Expect ':' after case value.")
		if p.panicMode {
			return
		}
		p.chunk.Write(OpEqual, label.Line)
		nextCase := p.emitJump(OpJumpIfFalse, label.Line)
		p.chunk.Write(OpPop, label.Line) // Discard the comparison result.
		p.chunk.Write(OpPop, label.Line) // Discard the switch value before running the body.
		p.switchBody()
		if p.panicMode {
			return
		}
		endJumps = append(endJumps, p.emitJump(OpJump, label.Line))
		p.patchJump(nextCase, label)
		p.chunk.Write(OpPop, label.Line) // Keep the switch value for the next comparison.
		if p.panicMode {
			return
		}
	}

	p.chunk.Write(OpPop, keyword.Line) // No case matched.
	if p.match(TokenDefault) {
		p.consume(TokenColon, "Expect ':' after 'default'.")
		p.switchBody()
		if p.current.Type == TokenCase || p.current.Type == TokenDefault {
			p.errorAt(p.current, "The default clause must be last.")
		}
	}
	p.consume(TokenRightBrace, "Expect '}' after switch cases.")
	for _, jump := range endJumps {
		p.patchJump(jump, keyword)
	}
}

func (p *parser) switchBody() {
	for !p.panicMode {
		switch p.current.Type {
		case TokenCase, TokenDefault, TokenRightBrace, TokenEOF:
			return
		}
		p.statement()
	}
}

func (p *parser) emitJump(opcode byte, line int) int {
	p.chunk.Write(opcode, line)
	operand := len(p.chunk.Code)
	p.chunk.Write(0xFF, line)
	p.chunk.Write(0xFF, line)
	return operand
}

func (p *parser) patchJump(operand int, keyword Token) {
	distance := len(p.chunk.Code) - (operand + 2)
	if distance > 0xFFFF {
		p.errorAt(keyword, "Too much code to jump over.")
		return
	}
	p.chunk.Code[operand] = byte(distance >> 8)
	p.chunk.Code[operand+1] = byte(distance)
}

func (p *parser) block() {
	p.scopeDepth++
	firstLocal := len(p.locals)
	p.blockContents()
	p.endScope(firstLocal)
}

func (p *parser) blockContents() {
	for p.current.Type != TokenRightBrace && p.current.Type != TokenEOF {
		p.declaration()
	}
	p.consume(TokenRightBrace, "Expect '}' after block.")
}

func (p *parser) endScope(firstLocal int) {
	p.popLocals(firstLocal, p.previous.Line)
	p.locals = p.locals[:firstLocal]
	for len(p.constants) > 0 && p.constants[len(p.constants)-1].depth == p.scopeDepth {
		p.constants = p.constants[:len(p.constants)-1]
	}
	p.scopeDepth--
}

func (p *parser) popLocals(firstLocal, line int) {
	for range p.locals[firstLocal:] {
		p.chunk.Write(OpPop, line)
	}
}

func (p *parser) match(kind TokenType) bool {
	if p.current.Type != kind {
		return false
	}
	p.advance()
	return true
}

func (p *parser) advance() {
	p.previous = p.current
	p.current = p.scanner.ScanToken()
	if p.current.Type == TokenError {
		p.errorAt(p.current, p.current.Lexeme)
	}
}

func (p *parser) consume(kind TokenType, message string) {
	if p.panicMode {
		return
	}
	if p.match(kind) {
		return
	}
	p.errorAt(p.current, message)
}

func (p *parser) errorAt(token Token, message string) {
	if p.panicMode {
		return
	}
	p.panicMode = true
	p.hadError = true
	p.reportError(token, message, p.statementStart, p.keywordHint(token))
}

func (p *parser) reportError(token Token, message string, hintAt Token, hint string) {
	if p.report != nil {
		if hint != "" {
			p.report(hintAt.sourceSpan, message+" "+strings.TrimSpace(hint))
			return
		}
		p.report(token.sourceSpan, message)
		return
	}
	location := ""
	switch token.Type {
	case TokenEOF:
		location = " at end"
	case TokenError:
	default:
		location = fmt.Sprintf(" at '%s'", token.Lexeme)
	}
	loc := p.chunk.source.location(token.sourceSpan)
	fmt.Fprintf(os.Stderr, "[line %d] Error%s: %s\n", loc.line, location, message)
	loc.writeLocation(os.Stderr, p.vm.excerpts)
	if hint != "" {
		fmt.Fprintln(os.Stderr, hint)
	}
}

// ruleError reports a rule broken by code that parsed correctly. Parsing
// continues without synchronizing, so the rest of the declaration is read
// normally and does not produce follow-on syntax errors.
func (p *parser) ruleError(token Token, message string) {
	if p.panicMode {
		return
	}
	p.errorAt(token, message)
	p.panicMode = false
}

func (p *parser) parsePrecedence(minimum precedence) {
	if p.panicMode {
		return
	}
	// Leave statement boundaries for synchronization.
	switch p.current.Type {
	case TokenPrint, TokenVar, TokenConst, TokenAssert, TokenReturn, TokenClass, TokenIf, TokenSwitch, TokenWhile, TokenFor, TokenNext, TokenBreak, TokenBegin, TokenRetry, TokenUse:
		p.errorAt(p.current, "Expect expression.")
		return
	}
	if p.scopeDepth > 0 && p.current.Type == TokenRightBrace {
		p.errorAt(p.current, "Expect expression.")
		return
	}
	if p.current.Type == TokenLeftBrace {
		// A brace group cannot be an expression. Skip all of it, so the
		// statements inside are not compiled as if they followed the error.
		p.errorAt(p.current, "Expect expression.")
		p.skipBraces(0)
		return
	}
	marker := p.current
	marked := p.matchMut()
	if marked {
		if p.deferStart == marker.start && p.deferStart != 0 {
			p.deferStart = p.current.start
		}
		p.effects.receivers[p.current.start] = marker
	}
	p.advance()
	start := p.previous.start
	p.exprType = staticType{}
	expected := p.expected
	p.expected = staticType{}
	canAssign := minimum == precAssignment && p.clause == ""
	if p.previous.Type == TokenFun || p.arrowHead() {
		if p.folding || p.clause != "" {
			p.errorAt(p.previous, "Can't create a function in a constant or contract.")
			return
		}
		name := p.previous
		if name.Type != TokenFun {
			name.Type = TokenArrow
		}
		name.Lexeme = "<anonymous>"
		p.exprType = staticType{kind: typeFun, signature: p.functionBody(name, false, false)}
	} else if p.previous.Type == TokenIdentifier {
		p.variable(canAssign)
	} else if p.previous.Type == TokenLeftBracket {
		p.listLiteral(expected)
		if p.effects != nil {
			p.effects.refs[start] = mutationRef{fresh: true}
		}
	} else if p.previous.Type == TokenThis {
		if p.classDepth == 0 {
			p.errorAt(p.previous, "Can't use 'this' outside of a class.")
			return
		}
		p.variable(false)
	} else {
		prefix := ruleFor(p.previous.Type).prefix
		if prefix == nil {
			p.errorAt(p.previous, "Expect expression.")
			return
		}
		prefix(p)
	}

	for !p.panicMode {
		rule := ruleFor(p.current.Type)
		if rule.precedence < minimum {
			break
		}
		if p.clause != "" && p.current.Type == TokenLeftParen {
			p.errorAt(p.current, "Contracts can call only built-in len and has.")
			return
		}
		p.advance()
		switch p.previous.Type {
		case TokenLeftParen:
			p.call(start)
		case TokenDot:
			p.dot(start, canAssign)
		case TokenLeftBracket:
			p.subscript(start, canAssign)
		default:
			if p.effects != nil {
				delete(p.effects.refs, start)
			}
			rule.infix(p)
		}
	}
	if marked && p.effects.receivers[start].Lexeme != "" {
		p.ruleError(marker, "Expect a method call after 'mut'.")
	}
	if p.clause != "" && isAssignment(p.current.Type) {
		p.errorAt(p.current, "Can't assign in a contract.")
	}
	if canAssign && !p.panicMode && isAssignment(p.current.Type) {
		p.advance()
		p.errorAt(p.previous, "Invalid assignment target.")
	}
}

var compoundOperators = map[TokenType]TokenType{
	TokenPlusEqual: TokenPlus, TokenMinusEqual: TokenMinus, TokenStarEqual: TokenStar,
	TokenSlashEqual: TokenSlash, TokenPercentEqual: TokenPercent,
}

func isAssignment(kind TokenType) bool {
	_, compound := compoundOperators[kind]
	return kind == TokenEqual || compound
}

// For compound stores the caller has already loaded the old value, keeping
// any receiver and key underneath it for the final store.
func (p *parser) assignmentValue(left staticType) {
	operator := p.previous
	if operator.Type == TokenEqual {
		p.expected = left
	} else {
		operator.Type = compoundOperators[operator.Type]
	}
	p.parsePrecedence(precAssignment)
	if operator.Type != TokenEqual && !p.panicMode {
		p.emitBinary(operator, left)
	}
}

// Keep mut available as a name, including in f(mut), f(mut[i]) and f(mut()).
func (p *parser) matchMut() bool {
	if p.current.Type != TokenIdentifier || p.current.Lexeme != "mut" {
		return false
	}
	s := p.scanner
	s.modes = slices.Clone(s.modes)
	switch s.ScanToken().Type {
	case TokenIdentifier, TokenThis:
		p.advance()
		return true
	}
	return false
}

// Distinguish (x, y) => ... from a grouped expression without consuming it.
func (p *parser) arrowHead() bool {
	if p.previous.Type == TokenIdentifier {
		return p.current.Type == TokenArrow
	}
	if p.previous.Type != TokenLeftParen {
		return false
	}
	s := p.scanner
	s.modes = slices.Clone(s.modes)
	t := p.current
	for t.Type == TokenIdentifier {
		modifier := t.Lexeme == "mut"
		t = s.ScanToken()
		if modifier && t.Type == TokenIdentifier {
			t = s.ScanToken()
		}
		if t.Type != TokenComma {
			break
		}
		t = s.ScanToken()
	}
	return t.Type == TokenRightParen && s.ScanToken().Type == TokenArrow
}

func (p *parser) variable(canAssign bool) {
	if p.clause != "" && p.contractVariable(p.previous) {
		return
	}
	p.namedVariable(p.previous, canAssign)
}

func (p *parser) namedVariable(name Token, canAssign bool) {
	if value, ok := p.resolveConstant(name); ok {
		if canAssign && isAssignment(p.current.Type) {
			p.errorAt(name, "Can't assign to constant '"+name.Lexeme+"'.")
			return
		}
		p.emitValue(value, name.Line)
		p.exprType = typeOfValue(value)
		return
	}
	if p.folding {
		action := "read variable"
		if p.current.Type == TokenLeftParen {
			action = "call"
		}
		p.errorAt(name, fmt.Sprintf("Constant expression cannot %s '%s'.", action, name.Lexeme))
		return
	}
	slot := p.resolveLocal(name)
	if slot < 0 {
		if index, binding := p.capture(p.functionCompiler, name); binding != nil {
			if canAssign && isAssignment(p.current.Type) {
				p.errorAt(name, "Can't assign to captured variable '"+name.Lexeme+"'.")
				return
			}
			p.chunk.writeLongInstruction(OpGetCapture, index, name.Line)
			p.exprType = binding.typ
			return
		}
	}
	get, set := OpGetGlobal, OpSetGlobal
	if slot >= 0 {
		get, set = OpGetLocal, OpSetLocal
		if slot > 0xFF {
			get, set = OpGetLocalLong, OpSetLocalLong
		}
	}
	var typ staticType
	if slot >= 0 {
		typ = p.locals[slot].typ
	} else {
		typ = p.globalType(name.Lexeme)
	}
	opcode := get
	if p.effects != nil {
		p.effects.variable(name, slot, canAssign && isAssignment(p.current.Type))
	}
	if canAssign && isAssignment(p.current.Type) {
		readsBefore := p.globalReads
		if slot >= 0 {
			if p.locals[slot].captured {
				p.errorAt(name, "Can't assign to captured variable '"+name.Lexeme+"'.")
				return
			}
			p.locals[slot].assigned = true
		}
		p.advance()
		if p.previous.Type != TokenEqual {
			p.emitVariable(get, slot, name)
		}
		p.assignmentValue(typ)
		opcode = set
		if p.panicMode {
			return
		}
		// A global checks its own stores while running.
		p.checkStore(name, typ, slot < 0, readsBefore)
		if typ.signature != nil {
			// Later calls cannot rely on the declared function's signature.
			typ.signature = nil
			if slot >= 0 {
				p.locals[slot].typ = typ
			} else {
				p.pendingGlobalTypes[name.Lexeme] = typ
			}
		}
	} else {
		p.exprType = typ
	}
	p.emitVariable(opcode, slot, name)
}

func (p *parser) emitVariable(opcode byte, slot int, name Token) {
	if p.panicMode {
		return
	}
	if slot >= 0 {
		if slot > 0xFF {
			p.chunk.writeLongInstruction(opcode, slot, name.Line)
			return
		}
		p.chunk.Write(opcode, name.Line)
		p.chunk.Write(byte(slot), name.Line)
		return
	}
	p.emitGlobal(opcode, name)
}

func (p *parser) resolveLocal(name Token) int {
	for i := len(p.locals) - 1; i >= 0; i-- {
		local := p.locals[i]
		if local.name == name.Lexeme {
			if !local.initialized {
				p.errorAt(name, "Can't read local variable in its own initializer.")
			}
			return i
		}
	}
	return -1
}

func (p *parser) capture(fn *functionCompiler, name Token) (int, *local) {
	parent := fn.enclosing
	if parent == nil {
		return -1, nil
	}
	var binding *local
	var source captureSource
	for i := len(parent.locals) - 1; i >= 0; i-- {
		if parent.locals[i].name != name.Lexeme {
			continue
		}
		binding = &parent.locals[i]
		if !binding.initialized {
			p.errorAt(name, "Can't read local variable in its own initializer.")
		}
		if binding.assigned {
			p.errorAt(name, "Can't capture reassigned variable '"+name.Lexeme+"'.")
		}
		binding.captured = true
		source.slot = i
		break
	}
	if binding == nil {
		source.slot, binding = p.capture(parent, name)
		if binding == nil {
			return -1, nil
		}
		source.forwarded = true
	}
	for i, existing := range fn.function.sources {
		if existing == source {
			return i, binding
		}
	}
	fn.function.sources = append(fn.function.sources, source)
	return len(fn.function.sources) - 1, binding
}

func (p *parser) emitGlobal(opcode byte, name Token) {
	if p.family(name.Lexeme) != nil {
		p.ruleError(name, "Exception family '"+name.Lexeme+"' can only be used as a rescue filter.")
	}
	if opcode != OpGetGlobal && p.exceptionName(name.Lexeme) {
		p.ruleError(name, "Can't rebind exception '"+name.Lexeme+"'.")
	}
	p.globalUses[name.Lexeme] = true
	if opcode == OpGetGlobal && p.function != nil {
		p.globalReads++
	}
	if opcode == OpDefineGlobal {
		if _, ok := p.globalConstant(name.Lexeme); ok {
			p.errorAt(name, "Can't redeclare constant '"+name.Lexeme+"'.")
			return
		}
		p.definedGlobals[name.Lexeme] = true
		delete(p.knownClasses, name.Lexeme)
	} else if opcode == OpSetGlobal {
		clear(p.knownClasses)
		if name.Lexeme == "len" || name.Lexeme == "has" {
			if p.reboundQueries == nil {
				p.reboundQueries = make(map[string]bool)
			}
			p.reboundQueries[name.Lexeme] = true
		}
	}
	id, ok := p.vm.globals.intern(name.Lexeme)
	if !ok {
		p.errorAt(name, "Too many global names.")
		return
	}
	if p.effects != nil && opcode == OpDefineGlobal {
		p.effects.definitions[name.Lexeme]++
		if p.vm.globals.bindings[id].defined {
			// A call may reach the built-in before its replacement executes.
			p.effects.definitions[name.Lexeme] = 2
		}
	}
	p.chunk.globals = &p.vm.globals
	p.chunk.span = name.sourceSpan
	p.chunk.writeLongInstruction(opcode, id, name.Line)
	if opcode != OpDefineGlobal && !p.definedGlobals[name.Lexeme] && !p.vm.globals.bindings[id].defined && p.report == nil {
		p.rememberLookup(name, id)
	}
	if p.lint != nil {
		if opcode == OpDefineGlobal {
			p.lint.declarations[name.Lexeme] = struct{}{}
		} else {
			p.lint.references = append(p.lint.references, name)
		}
	}
}

func (p *parser) number() {
	token := p.previous
	value, err := strconv.ParseFloat(token.Lexeme, 64)
	if err != nil {
		p.errorAt(token, "Invalid number literal.")
		return
	}
	if err := p.chunk.WriteConstant(NumberValue(value), token.Line); err != nil {
		p.errorAt(token, err.Error())
	}
	p.exprType = staticType{kind: typeNum}
}

func typeOfValue(value Value) staticType {
	switch value.kind {
	case numberKind:
		return staticType{kind: typeNum}
	case stringKind:
		return staticType{kind: typeStr}
	case boolKind:
		return staticType{kind: typeBool}
	case nilKind:
		return staticType{kind: typeNil}
	}
	return staticType{}
}

var stringEscapes = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\n`, "\n", `\r`, "\r", `\t`, "\t", `\${`, `${`)

func stringText(token Token) string {
	text := token.Lexeme
	if token.Type == TokenString {
		text = text[1 : len(text)-1]
	}
	return stringEscapes.Replace(text)
}

func (p *parser) stringLiteral() {
	token := p.previous
	if err := p.chunk.WriteConstant(p.vm.intern(stringText(token), true), token.Line); err != nil {
		p.errorAt(token, err.Error())
	}
	p.exprType = staticType{kind: typeStr}
}

func (p *parser) interpolatedString() {
	if p.folding {
		p.errorAt(p.previous, "Constant expression cannot interpolate a string.")
		return
	}
	first := true
	for !p.panicMode && !p.match(TokenStringEnd) {
		if p.match(TokenStringText) {
			p.stringLiteral()
		} else {
			start := p.current
			p.consume(TokenInterpStart, "Expect '${' in string.")
			// Bind the native directly: a local named str cannot change interpolation.
			if err := p.chunk.WriteConstant(Value{kind: nativeKind, native: strNative}, start.Line); err != nil {
				p.errorAt(start, err.Error())
				return
			}
			p.parsePrecedence(precAssignment)
			p.consume(TokenInterpEnd, "Expect '}' after interpolation expression.")
			if p.panicMode {
				return
			}
			p.chunk.span = sourceSpan{start.start, p.previous.end}
			p.chunk.Write(OpCall, start.Line)
			p.chunk.Write(1, start.Line)
		}
		if !first {
			p.chunk.Write(OpAdd, p.previous.Line)
		}
		first = false
	}
	p.exprType = staticType{kind: typeStr}
}

func (p *parser) literal() {
	token := p.previous
	switch token.Type {
	case TokenNil:
		p.chunk.Write(OpNil, token.Line)
		p.exprType = staticType{kind: typeNil}
	case TokenTrue:
		p.chunk.Write(OpTrue, token.Line)
		p.exprType = staticType{kind: typeBool}
	case TokenFalse:
		p.chunk.Write(OpFalse, token.Line)
		p.exprType = staticType{kind: typeBool}
	}
}

func (p *parser) grouping() {
	open, inner := p.previous.start, p.current.start
	p.parsePrecedence(precAssignment)
	if p.effects != nil {
		p.effects.refs[open] = p.effects.refs[inner]
	}
	p.consume(TokenRightParen, "Expect ')' after expression.")
}

func (p *parser) call(start int) {
	if p.folding {
		p.errorAt(p.previous, "Constant expression cannot call a value.")
		return
	}
	callee := p.exprType
	count, types, starts := p.argumentList(callee)
	if p.panicMode {
		return
	}
	p.chunk.span = sourceSpan{start, p.previous.end}
	if p.deferStart != 0 && start == p.deferStart && p.current.Type == TokenSemicolon {
		p.chunk.Write(OpDefer, p.previous.Line)
		p.deferStart = 0
	} else {
		p.chunk.Write(OpCall, p.previous.Line)
	}
	p.chunk.Write(byte(count), p.previous.Line)
	if p.effects != nil && p.clause == "" {
		p.recordCall(starts, "", "")
	}
	p.exprType = staticType{}
	switch {
	case listNative(callee) != "":
		p.checkListCall(listNative(callee), count, types, starts)
	case callee.kind == typeClass:
		p.exprType = staticType{kind: typeInstance, name: callee.name}
	case callee.kind == typeFun && callee.signature != nil && !callee.nilable:
		sig := callee.signature
		if count != len(sig.params) {
			p.ruleError(p.previous, fmt.Sprintf("Expected %d arguments but got %d.", len(sig.params), count))
			break
		}
		for i, param := range sig.params {
			if accepts(param.typ, types[i]) == verdictNo {
				p.ruleError(starts[i], argumentMessage(sig.name, param, types[i].String()))
			}
		}
		p.exprType = sig.result
	}
}

// listNative names the list built-in a callee is, or returns "".
func listNative(callee staticType) string {
	for _, typ := range listNativeTypes {
		if callee.signature != nil && callee.signature == typ.signature {
			return typ.signature.name
		}
	}
	return ""
}

// checkListCall checks push, pop, insert and remove against the list's item
// type, and gives pop and remove the item type as their result.
func (p *parser) checkListCall(name string, count int, types []staticType, starts []Token) {
	arity := map[string]int{"push": 2, "pop": 1, "insert": 3, "remove": 2}[name]
	if count != arity {
		p.ruleError(p.previous, fmt.Sprintf("Expected %d arguments but got %d.", arity, count))
		return
	}
	list := types[0]
	if certain(list) && list.kind != typeList {
		p.ruleError(starts[0], "First argument to "+name+" must be a list.")
		return
	}
	if (name == "insert" || name == "remove") && certain(types[1]) && types[1].kind != typeNum {
		p.ruleError(starts[1], "List index must be a whole number.")
	}
	if list.item == nil {
		return
	}
	if value := count - 1; name == "push" || name == "insert" {
		if accepts(*list.item, types[value]) == verdictNo {
			p.ruleError(starts[value], listItemMessage(*list.item, types[value].String()))
		}
	} else {
		p.exprType = *list.item
	}
}

// argumentList returns the number of arguments, with each one's type and
// first token for messages. Each argument may be a list literal that takes
// its item type from the parameter it is passed to.
func (p *parser) argumentList(callees ...staticType) (int, []staticType, []Token) {
	var sig *signature
	if len(callees) > 0 && callees[0].kind == typeFun {
		sig = callees[0].signature
	}
	if p.clause == "" {
		clear(p.knownClasses) // A user call can rebind any global class name.
	}
	count := 0
	var types []staticType
	var starts []Token
	if p.current.Type != TokenRightParen {
		for {
			if count == 255 {
				p.errorAt(p.current, "Can't have more than 255 arguments.")
				return count, types, starts
			}
			if p.matchMut() {
				if p.clause != "" {
					p.ruleError(p.previous, "Contracts cannot grant mutation permission.")
				}
				p.effects.marked[p.current.start] = true
			}
			starts = append(starts, p.current)
			switch {
			case sig != nil && listNative(callees[0]) != "":
				// The value pushed or inserted can take the list's item type.
				if isValue := count == len(sig.params)-1 && count > 0; isValue && types[0].item != nil {
					p.expected = *types[0].item
				}
			case sig != nil && count < len(sig.params):
				p.expected = sig.params[count].typ
			}
			p.parsePrecedence(precAssignment)
			types = append(types, p.exprType)
			count++
			if !p.match(TokenComma) {
				break
			}
		}
	}
	p.consume(TokenRightParen, "Expect ')' after arguments.")
	return count, types, starts
}

func (p *parser) dot(start int, canAssign bool) {
	if p.folding {
		p.errorAt(p.previous, "Constant expression cannot access fields or map entries.")
		return
	}
	p.consume(TokenIdentifier, "Expect property name after '.'.")
	if p.panicMode {
		return
	}
	name := p.previous
	receiver := p.exprType
	short, long := OpGetProperty, OpGetPropertyLong
	if canAssign && isAssignment(p.current.Type) {
		p.advance()
		if p.previous.Type != TokenEqual {
			p.chunk.span = sourceSpan{start, name.end}
			p.chunk.Write(OpDup, name.Line)
			p.emitNameInstruction(short, long, name)
		}
		p.assignmentValue(staticType{})
		short, long = OpSetProperty, OpSetPropertyLong
		if p.effects != nil {
			p.effects.write(sourceSpan{start, name.end}, "."+name.Lexeme)
		}
		if receiver.kind == typeInstance && !receiver.nilable {
			p.checkDelegateField(receiver.name, name)
		}
	} else if p.clause == "" && (p.deferStart == 0 || start != p.deferStart) && p.match(TokenLeftParen) {
		count, _, starts := p.argumentList()
		if !p.panicMode {
			p.chunk.span = sourceSpan{start, p.previous.end}
			p.emitNameInstruction(OpInvoke, OpInvokeLong, name)
			p.chunk.Write(byte(count), p.previous.Line)
			if p.effects != nil {
				p.recordCall(starts, receiver.name, name.Lexeme)
			}
		}
		p.exprType = staticType{}
		return
	} else {
		if p.effects != nil {
			p.effects.extend(start, "."+name.Lexeme)
		}
		p.exprType = staticType{}
	}
	if !p.panicMode {
		p.chunk.span = sourceSpan{start, name.end}
		p.emitNameInstruction(short, long, name)
	}
}

// checkDelegateField rejects a value of a known non-instance type stored in
// a delegate field of a class declared in this input. Instances are checked
// while running, because another class may answer every method.
func (p *parser) checkDelegateField(class string, field Token) {
	for _, d := range p.classDelegates[class] {
		if d.field == field.Lexeme && p.exprType.known() && p.exprType.kind != typeInstance {
			p.ruleError(field, fmt.Sprintf("Field '%s' expects %s, got %s.", d.field, d.typeName, p.exprType))
		}
	}
}

func (p *parser) subscript(receiverStart int, canAssign bool) {
	if p.folding {
		p.errorAt(p.previous, "Constant expression cannot access fields or map entries.")
		return
	}
	receiver := p.exprType
	start := p.current
	if start.Type == TokenColon {
		p.emitValue(NumberValue(0), start.Line)
		p.exprType = staticType{kind: typeNum}
	} else {
		p.parsePrecedence(precAssignment)
	}
	if p.match(TokenColon) {
		if certain(receiver) && receiver.kind != typeStr {
			p.ruleError(p.previous, "Only strings can be sliced.")
		}
		if certain(p.exprType) && p.exprType.kind != typeNum {
			p.ruleError(start, "String bounds must be whole numbers.")
		}
		op := OpSliceFrom
		if p.current.Type != TokenRightBracket {
			end := p.current
			p.parsePrecedence(precAssignment)
			if certain(p.exprType) && p.exprType.kind != typeNum {
				p.ruleError(end, "String bounds must be whole numbers.")
			}
			op = OpSlice
		}
		p.consume(TokenRightBracket, "Expect ']' after string slice.")
		p.chunk.span = sourceSpan{receiverStart, p.previous.end}
		p.chunk.Write(op, p.previous.Line)
		p.exprType = staticType{kind: typeStr}
		return
	}
	p.consume(TokenRightBracket, "Expect ']' after field name.")
	closeBracket := p.previous
	var item staticType // A typed list's items have a known type.
	if receiver.kind == typeStr && !receiver.nilable {
		if certain(p.exprType) && p.exprType.kind != typeNum {
			p.ruleError(start, "String index must be a whole number.")
		}
		if canAssign && isAssignment(p.current.Type) {
			p.errorAt(p.current, "Strings are immutable.")
			return
		}
		item = staticType{kind: typeStr}
	}
	if receiver.kind == typeList && !receiver.nilable {
		if certain(p.exprType) && p.exprType.kind != typeNum {
			p.ruleError(start, "List index must be a whole number.")
		}
		if receiver.item != nil {
			item = *receiver.item
		}
	}
	opcode := OpGetIndex
	if canAssign && isAssignment(p.current.Type) {
		p.advance()
		valueStart := p.current
		if p.previous.Type != TokenEqual {
			p.chunk.span = sourceSpan{receiverStart, closeBracket.end}
			p.chunk.Write(OpDupPair, closeBracket.Line)
			p.chunk.Write(OpGetIndex, closeBracket.Line)
		}
		p.assignmentValue(item)
		opcode = OpSetIndex
		if p.effects != nil {
			p.effects.write(sourceSpan{receiverStart, closeBracket.end}, "[]")
		}
		if accepts(item, p.exprType) == verdictNo {
			p.ruleError(valueStart, listItemMessage(item, p.exprType.String()))
		}
	} else if p.clause == "" && (p.deferStart == 0 || receiverStart != p.deferStart) && p.match(TokenLeftParen) {
		count, _, starts := p.argumentList()
		if !p.panicMode {
			p.chunk.span = sourceSpan{receiverStart, p.previous.end}
			p.chunk.Write(OpInvokeIndex, closeBracket.Line)
			p.chunk.Write(byte(count), p.previous.Line)
			if p.effects != nil {
				p.recordCall(starts, "", "[]")
			}
		}
		p.exprType = staticType{}
		return
	} else {
		if p.effects != nil {
			p.effects.extend(receiverStart, "[]")
		}
		p.exprType = item
	}
	if !p.panicMode {
		p.chunk.span = sourceSpan{receiverStart, closeBracket.end}
		p.chunk.Write(opcode, closeBracket.Line)
	}
}

func (p *parser) unary() {
	operator := p.previous
	p.parsePrecedence(precUnary)
	if p.panicMode {
		return
	}
	p.chunk.span = operator.sourceSpan
	switch operator.Type {
	case TokenMinus:
		if certain(p.exprType) && p.exprType.kind != typeNum {
			p.typeError(operator, "Operand must be a number.")
		}
		p.chunk.Write(OpNegate, operator.Line)
		p.exprType = staticType{kind: typeNum}
	case TokenBang:
		p.chunk.Write(OpNot, operator.Line)
		p.exprType = staticType{kind: typeBool}
	}
}

// certain reports a type that cannot also be nil or unknown.
func certain(t staticType) bool { return t.known() && !t.nilable }

// typeError reports an operator mistake found while compiling. Constant
// folding reports the same mistakes itself, at the constant's name.
func (p *parser) typeError(operator Token, message string) {
	if !p.folding {
		p.ruleError(operator, message)
	}
}

// binaryType checks the operand types of a binary operator and returns the
// result's type. An operator only succeeds on numbers (or strings for +),
// so its result type is known even when one operand's type is not.
func (p *parser) binaryType(operator Token, left, right staticType) staticType {
	num := func(t staticType) bool { return certain(t) && t.kind == typeNum }
	str := func(t staticType) bool { return certain(t) && t.kind == typeStr }
	switch operator.Type {
	case TokenEqualEqual, TokenBangEqual:
		return staticType{kind: typeBool}
	case TokenPlus:
		wrong := func(t staticType) bool { return certain(t) && t.kind != typeNum && t.kind != typeStr }
		if wrong(left) || wrong(right) || num(left) && str(right) || str(left) && num(right) {
			p.typeError(operator, "Operands must be two numbers or two strings.")
			return staticType{} // Avoid a second error about the result.
		}
		switch {
		case num(left) || num(right):
			return staticType{kind: typeNum}
		case str(left) || str(right):
			return staticType{kind: typeStr}
		}
		return staticType{}
	}
	if certain(left) && left.kind != typeNum || certain(right) && right.kind != typeNum {
		p.typeError(operator, "Operands must be numbers.")
		return staticType{}
	}
	switch operator.Type {
	case TokenMinus, TokenStar, TokenSlash, TokenPercent, TokenStarStar:
		return staticType{kind: typeNum}
	}
	return staticType{kind: typeBool}
}

// sameType is the type of an expression that gives one of two values.
func sameType(a, b staticType) staticType {
	if a.kind == b.kind && a.name == b.name && a.nilable == b.nilable && a.signature == b.signature {
		return a
	}
	return staticType{}
}

func (p *parser) binary() {
	operator := p.previous
	left := p.exprType
	minimum := ruleFor(operator.Type).precedence
	if operator.Type != TokenStarStar {
		minimum++ // Only powers group from the right.
	}
	p.parsePrecedence(minimum)
	if !p.panicMode {
		p.emitBinary(operator, left)
	}
}

func (p *parser) emitBinary(operator Token, left staticType) {
	p.exprType = p.binaryType(operator, left, p.exprType)
	var opcode byte
	switch operator.Type {
	case TokenPlus:
		opcode = OpAdd
	case TokenMinus:
		opcode = OpSubtract
	case TokenStar:
		opcode = OpMultiply
	case TokenSlash:
		opcode = OpDivide
	case TokenPercent:
		opcode = OpModulo
	case TokenStarStar:
		opcode = OpPower
	case TokenEqualEqual:
		opcode = OpEqual
	case TokenBangEqual:
		opcode = OpNotEqual
	case TokenLess:
		opcode = OpLess
	case TokenGreater:
		opcode = OpGreater
	case TokenLessEqual:
		opcode = OpLessEqual
	case TokenGreaterEqual:
		opcode = OpGreaterEqual
	}
	p.chunk.span = operator.sourceSpan
	p.chunk.Write(opcode, operator.Line)
}

func (p *parser) logicalAnd() {
	operator := p.previous
	left := p.exprType
	end := p.emitJump(OpJumpIfFalse, operator.Line)
	p.chunk.Write(OpPop, operator.Line)
	p.parsePrecedence(precAnd + 1)
	p.patchJump(end, operator)
	p.exprType = sameType(left, p.exprType)
}

func (p *parser) logicalOr() {
	operator := p.previous
	left := p.exprType
	right := p.emitJump(OpJumpIfFalse, operator.Line)
	end := p.emitJump(OpJump, operator.Line)
	p.patchJump(right, operator)
	p.chunk.Write(OpPop, operator.Line)
	p.parsePrecedence(precOr + 1)
	p.patchJump(end, operator)
	p.exprType = sameType(left, p.exprType)
}

// conditional compiles c ? a : b like if/else, so only the chosen operand runs.
func (p *parser) conditional() {
	// The Pratt loop has already compiled the condition and consumed '?'.
	question := p.previous
	elseJump := p.emitJump(OpJumpIfFalse, question.Line)
	p.chunk.Write(OpPop, question.Line)
	// The middle operand sits between '?' and ':', so it may be an assignment.
	p.parsePrecedence(precAssignment)
	middle := p.exprType
	p.consume(TokenColon, "Expect ':' after the middle operand.")
	colon := p.previous
	endJump := p.emitJump(OpJump, colon.Line)
	p.patchJump(elseJump, question)
	p.chunk.Write(OpPop, colon.Line)
	// Allow another conditional in the final operand for right associativity.
	p.parsePrecedence(precConditional)
	p.patchJump(endJump, colon)
	p.exprType = sameType(middle, p.exprType)
}

// listLiteral compiles [a, b, c]. The list's item type is the expected one
// when the literal is stored in a typed place, or else the items' shared
// type. Mixed or unknown items, and [], give a flexible list.
func (p *parser) listLiteral(expected staticType) {
	open := p.previous
	if p.folding {
		p.errorAt(open, "Constant expression cannot create a list.")
		return
	}
	var want *staticType
	if expected.kind == typeList {
		want = expected.item
	}
	count := 0
	var shared staticType
	mixed := false
	for p.current.Type != TokenRightBracket && !p.panicMode {
		if count == 255 {
			p.errorAt(p.current, "Can't have more than 255 items in a list literal.")
			return
		}
		start := p.current
		if want != nil {
			p.expected = *want
		}
		p.parsePrecedence(precAssignment)
		switch {
		case want != nil:
			if accepts(*want, p.exprType) == verdictNo {
				p.ruleError(start, listItemMessage(*want, p.exprType.String()))
			}
		case count == 0:
			shared = p.exprType
			shared.signature = nil // Items need not share one function's signature.
		case !shared.sameAs(p.exprType):
			mixed = true
		}
		count++
		if !p.match(TokenComma) {
			break
		}
	}
	p.consume(TokenRightBracket, "Expect ']' after list items.")
	if p.panicMode {
		return
	}
	var item staticType
	switch {
	case want != nil:
		item = *want
	case expected.kind == typeList: // A flexible list was asked for.
	case count > 0 && !mixed && shared.known() && shared.kind != typeNil:
		item = shared
	}
	index := len(p.chunk.typeChecks)
	if index > maxLongOperand {
		p.errorAt(open, "Too many list literals.")
		return
	}
	p.chunk.typeChecks = append(p.chunk.typeChecks, typedName{typ: item})
	p.chunk.span = sourceSpan{open.start, p.previous.end}
	p.chunk.Write(OpList, open.Line)
	p.chunk.Write(byte(count), open.Line)
	p.chunk.writeOperand(index, 3, open.Line)
	p.exprType = staticType{kind: typeList}
	if item.known() {
		p.exprType.item = &item
	}
}

// OP_FOR_EACH finds the source, cursor and item in adjacent locals. The
// leading spaces keep the first two names inaccessible to user code.
func (p *parser) forInStatement(keyword, name Token) {
	p.parsePrecedence(precAssignment)
	source := p.exprType
	p.consume(TokenRightParen, "Expect ')' after the value to loop over.")
	if p.panicMode {
		return
	}
	var item staticType
	switch source.kind {
	case typeList:
		if source.item != nil {
			item = *source.item
		}
	case typeStr:
		item = staticType{kind: typeStr}
	case typeMap, typeUnknown:
		// Each key can have a different type.
	default:
		if certain(source) {
			p.ruleError(keyword, iterationError)
		}
	}
	slot := len(p.locals)
	for _, hidden := range []string{" source", " position"} {
		if hidden == " position" {
			p.emitValue(NumberValue(0), keyword.Line)
		}
		if !p.declareLocal(Token{Type: TokenIdentifier, Lexeme: hidden, Line: keyword.Line}) {
			return
		}
		p.locals[len(p.locals)-1].initialized = true
	}
	p.chunk.Write(OpNil, name.Line)
	if !p.declareLocal(name) {
		return
	}
	p.locals[len(p.locals)-1].initialized = true
	p.locals[len(p.locals)-1].typ = item
	start := len(p.chunk.Code)
	p.chunk.span = keyword.sourceSpan
	p.chunk.Write(OpForEach, keyword.Line)
	p.chunk.writeOperand(slot, 3, keyword.Line)
	exit := len(p.chunk.Code)
	p.chunk.Write(0xFF, keyword.Line)
	p.chunk.Write(0xFF, keyword.Line)
	p.loopBody(start, -1, keyword)
	p.patchJump(exit, keyword)
}
