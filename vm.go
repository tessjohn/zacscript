package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// InterpretResult describes the outcome of interpreting a chunk, not an OS exit code.
type InterpretResult int

const InterpretOK InterpretResult = 0
const InterpretCompileError InterpretResult = 1
const InterpretRuntimeError InterpretResult = 2

const maxCallFrames = 64

const iterationError = "Can only loop over a list, HashMap or string."

var clockStart = time.Now()

// VM holds the state needed to execute a chunk of bytecode.
type VM struct {
	Chunk          *Chunk
	IP             int     // Byte offset of the next byte to read.
	Stack          []Value // During execution only Stack[:StackTop] is live.
	StackTop       int     // Index of the next unused stack slot.
	TraceExecution bool
	Contracts      bool // Used only when compiling source.
	Strict         bool // Check mutation permissions before execution.
	sourcePath     string
	excerpts       bool
	reported       bool
	hadViolation   bool // A saved exception can outlive the failing REPL submission.
	strings        Table
	globals        globalTable
	constants      map[string]Value // Global constants; the compiler inlines them, so no instruction reads them.
	families       map[string][]int // Rescue filters available to later REPL compilations.
	handlers       []errorHandler
	frames         []callFrame
	deferred       []deferredCall
	fieldHints     [64]uint8 // Last inline slot at a property read, indexed by bytecode offset.
	compiling      *Chunk
	stringBytes    uint64 // Estimated managed object and payload bytes, not Go heap usage.
	nextGC         uint64
	stressGC       bool
	lint           *globalLint
	// For -test: run only top-level fun, class, exception and const declarations.
	declarationsOnly bool
	dispatchDepth    int
	failureKind      string // Set by the failing operation, never inferred from its message.
	failureHint      string
	// Internal opt-in experiment. Set before the VM's first allocation;
	// nil retains the synchronous collector and its allocation layout.
	concurrent *concurrentCollector
}

type errorHandler struct {
	clauses  []rescueClause
	stackTop int
	frames   int
	managed  bool
	rescuing bool // The hidden original exception lives at stackTop.
	resuming bool // Cleanup is running with the original failure saved at stackTop.
}

// VM.Chunk and VM.IP cache the active frame's instruction stream. A caller's
// IP is saved here before entering a callee. Indices survive stack growth.
type callFrame struct {
	function          *ObjFunction // nil for the script/legacy chunk frame.
	chunk             *Chunk
	ip                int
	base              int
	floor             int // First slot above the callee and parameters.
	handlerBase       int
	deferSite         int     // IP after registration while executing a deferred call.
	originalArgs      []Value // Strict mode snapshots borrowed slots only on parameter reassignment.
	constantsInterned bool
}

type globalBinding struct {
	referenced bool // Successful compilation, unlike interning during a failed submission.
	exception  bool
	name       string
	value      Value
	defined    bool
	// The compiler's type for the name. A fixed type is also checked on
	// every store, so code compiled earlier cannot change it.
	static staticType
}

type globalTable struct {
	ids      map[string]int
	bindings []globalBinding
}

// Only these two built-ins are also available in contract expressions.
func queryBinding(name string) globalBinding {
	binding := globalBinding{name: name, defined: true}
	switch name {
	case "has":
		binding.value = Value{kind: nativeKind, native: hasNative}
		binding.static = nativeType(name, 2, staticType{kind: typeBool})
	case "len":
		binding.value = Value{kind: nativeKind, native: lenNative}
		binding.static = nativeType(name, 1, staticType{kind: typeNum})
	}
	return binding
}

func (g *globalTable) intern(name string) (int, bool) {
	if id, ok := g.ids[name]; ok {
		return id, true
	}
	id := len(g.bindings)
	if id > maxLongOperand {
		return 0, false
	}
	if g.ids == nil {
		g.ids = make(map[string]int)
	}
	name = strings.Clone(name)
	g.ids[name] = id
	g.bindings = append(g.bindings, initialBinding(name))
	return id, true
}

func initialBinding(name string) globalBinding {
	binding := globalBinding{name: name}
	// Bind field helpers lazily so existing global IDs stay unchanged. Like
	// ordinary globals, these names can be redeclared or shadowed by locals.
	switch name {
	case "filter", "map", "reduce", "find", "any", "all", "sortBy", "groupBy", "mapKeys", "mapValues":
		return collectionBinding(name)
	case "hasField":
		binding.value = Value{kind: nativeKind, native: hasFieldNative}
		binding.defined = true
		binding.static = nativeType(name, 2, staticType{kind: typeBool})
	case "delete":
		binding.value = Value{kind: nativeKind, native: deleteNative}
		binding.defined = true
		binding.static = nativeType(name, 2, staticType{})
	case "clock":
		binding.value = Value{kind: nativeKind, native: clockNative}
		binding.defined = true
		binding.static = nativeType(name, 0, staticType{kind: typeNum})
	case "str":
		binding.value = Value{kind: nativeKind, native: strNative}
		binding.defined = true
		binding.static = nativeType(name, 1, staticType{kind: typeStr})
	case "HashMap":
		binding.value = Value{kind: nativeKind, native: hashMapNative}
		binding.defined = true
		binding.static = nativeType(name, 0, staticType{kind: typeMap})
	case "has", "len":
		binding = queryBinding(name)
	case "push", "pop", "insert", "remove":
		native := map[string]nativeFunction{"push": pushNative, "pop": popNative, "insert": insertNative, "remove": removeNative}[name]
		binding.value = Value{kind: nativeKind, native: native}
		binding.defined = true
		binding.static = listNativeTypes[native]
	default:
		if builtinExceptions[name] {
			binding.defined, binding.exception = true, true
			binding.value = ClassValue(StringValue(name).asString())
			binding.value.asClass().exception, binding.value.asClass().shortException = true, true
			binding.static = staticType{kind: typeClass, name: name}
		}
	}
	return binding
}

// Interpret compiles and executes a script or a standalone expression.
func (vm *VM) Interpret(source string) InterpretResult {
	return vm.interpretSource(source, nil)
}

func (vm *VM) interpretSource(source string, lint *globalLint) InterpretResult {
	vm.lint = lint
	// The previous execution is no longer active, including after an error.
	vm.Chunk = nil
	vm.truncateStack(0)
	vm.Stack = vm.Stack[:0]
	vm.handlers = vm.handlers[:0]
	var chunk Chunk
	if !compile(source, &chunk, vm, lint) {
		return InterpretCompileError
	}
	if lint != nil {
		lint.warn(os.Stderr, vm, chunk.source)
	}
	result := vm.interpretChunk(&chunk, true)
	if result != InterpretOK {
		// Execution may have stopped before defining a family's exception classes.
		for name, members := range vm.families {
			for _, id := range members {
				if !vm.globals.bindings[id].exception {
					delete(vm.families, name)
					break
				}
			}
		}
	}
	return result
}

// InterpretChunk executes a non-nil chunk, starting at its first byte.
// Each call starts with an empty stack. OpHalt ends a script quietly, and
// OpReturn prints and pops the result of a standalone expression before stopping.
// Global operands refer to the VM that compiled the chunk. Invalid bytecode,
// stack underflow, or a missing terminator produce InterpretRuntimeError.
func (vm *VM) InterpretChunk(chunk *Chunk) InterpretResult {
	return vm.interpretChunk(chunk, false)
}

func (vm *VM) interpretChunk(chunk *Chunk, constantsInterned bool) InterpretResult {
	vm.reported = false
	vm.Chunk = chunk
	vm.IP = 0
	vm.truncateStack(0)
	vm.Stack = vm.Stack[:cap(vm.Stack)]
	vm.handlers = vm.handlers[:0]
	vm.frames = append(vm.frames[:0], callFrame{chunk: chunk, constantsInterned: constantsInterned})
	defer func() {
		vm.Stack = vm.Stack[:vm.StackTop]
		clear(vm.deferred)
		vm.deferred = vm.deferred[:0]
		clear(vm.frames)
		vm.frames = vm.frames[:0]
	}()
	return vm.run()
}

func (vm *VM) truncateStack(top int) {
	clear(vm.Stack[top:vm.StackTop])
	vm.StackTop = top
}

// Replace the receiver or callee and release the remaining operands.
func (vm *VM) replaceOperands(slot int, result Value) {
	vm.Stack[slot] = result
	if slot+1 < vm.StackTop {
		vm.truncateStack(slot + 1)
	}
}

func (vm *VM) push(value Value) {
	if vm.StackTop == len(vm.Stack) {
		vm.Stack = append(vm.Stack, value)
		vm.Stack = vm.Stack[:cap(vm.Stack)]
	} else {
		vm.Stack[vm.StackTop] = value
	}
	vm.StackTop++
}

// Only the reference can retain an object. Push overwrites the entire slot.
func (vm *VM) drop() {
	vm.StackTop--
	vm.Stack[vm.StackTop].ref = nil
}

// Callers check that the stack contains a value before popping.
func (vm *VM) pop() Value {
	value := vm.Stack[vm.StackTop-1]
	vm.drop()
	return value
}

func (vm *VM) run() InterpretResult {
	// Clauses cannot call user code, so observations never nest.
	var contract string
	for vm.IP < len(vm.Chunk.Code) {
		frame := &vm.frames[len(vm.frames)-1]
		available := vm.StackTop - frame.floor
		if vm.TraceExecution {
			fmt.Print("stack:")
			for i := 0; i < vm.StackTop; i++ {
				fmt.Print(" [ ")
				PrintValue(vm.Stack[i])
				fmt.Print(" ]")
			}
			fmt.Println()
			DisassembleInstruction(vm.Chunk, vm.IP)
		}

		instruction := vm.Chunk.Code[vm.IP]
		vm.IP++
		var errorMessage string
		vm.failureKind = "TypeError"

		switch instruction {
		case OpException:
			short, ok := vm.Chunk.readOperand(vm.IP, 1)
			if !ok || short > 1 || available < 1 || vm.Stack[vm.StackTop-1].kind != classKind {
				return InterpretRuntimeError
			}
			vm.IP++
			class := vm.Stack[vm.StackTop-1].asClass()
			if class == nil {
				return InterpretRuntimeError
			}
			class.exception, class.shortException = true, short == 1
		case OpRetry:
			limit, ok := vm.Chunk.readOperand(vm.IP, 3)
			i := len(vm.handlers) - 1
			for i >= frame.handlerBase && !vm.handlers[i].rescuing {
				i--
			}
			if !ok || i < frame.handlerBase {
				return InterpretRuntimeError
			}
			vm.IP += 3
			slot := vm.handlers[i].stackTop
			if slot <= frame.floor || slot >= vm.StackTop || vm.Stack[slot-1].kind != numberKind {
				return InterpretRuntimeError
			}
			if limit == 0 || vm.Stack[slot-1].number < float64(limit) {
				continue
			}
			// Exhaustion exits intervening tries but still owes every release(error).
			kept := vm.handlers[:i]
			for _, h := range vm.handlers[i+1:] {
				if h.managed {
					kept = append(kept, h)
				}
			}
			vm.handlers = kept
			if !vm.propagate(vm.Stack[slot].asInstance()) {
				return InterpretRuntimeError
			}
		case OpCommitRetry:
			if available < 1 || vm.Stack[vm.StackTop-1].kind != numberKind {
				return InterpretRuntimeError
			}
			vm.Stack[vm.StackTop-1].number++
		case OpRaise:
			if available < 1 {
				return InterpretRuntimeError
			}
			value := vm.pop()
			if value.kind != instanceKind || value.asInstance() == nil || value.asInstance().failure == nil {
				errorMessage = "Can only raise an exception instance."
			} else if !vm.propagate(value.asInstance()) {
				return InterpretRuntimeError
			}
		case OpConstant, OpConstantLong:
			operandBytes := 1
			if instruction != OpConstant {
				operandBytes = 3
			}
			index, ok := vm.Chunk.readOperand(vm.IP, operandBytes)
			if !ok || index >= len(vm.Chunk.Constants.Values) {
				return InterpretRuntimeError
			}
			vm.IP += operandBytes
			constant := vm.Chunk.Constants.Values[index]
			if !frame.constantsInterned && constant.kind == stringKind {
				constant = vm.intern(constant.asString().text, false)
			}
			vm.push(constant)
		case OpClass, OpClassLong:
			width := 1
			if instruction == OpClassLong {
				width = 3
			}
			index, ok := vm.Chunk.readOperand(vm.IP, width)
			if !ok || index >= len(vm.Chunk.Constants.Values) {
				return InterpretRuntimeError
			}
			vm.IP += width
			name := vm.Chunk.Constants.Values[index]
			if name.kind != stringKind || name.asString() == nil {
				return InterpretRuntimeError
			}
			if !frame.constantsInterned {
				name = vm.intern(name.asString().text, false)
			}
			vm.push(ClassValue(name.asString()))
		case OpDelegate, OpDelegateLong:
			width := 1
			if instruction == OpDelegateLong {
				width = 3
			}
			index, ok := vm.Chunk.readOperand(vm.IP, width)
			if !ok || index >= len(vm.Chunk.delegates) || available < 2 {
				return InterpretRuntimeError
			}
			vm.IP += width
			spec := vm.Chunk.delegates[index]
			target := vm.pop()
			outer := vm.Stack[vm.StackTop-1]
			if outer.kind != classKind || outer.asClass() == nil {
				return InterpretRuntimeError
			}
			if target.kind != classKind || target.asClass() == nil {
				errorMessage = fmt.Sprintf("Delegate type '%s' must be a class.", spec.typeName)
				break
			}
			if target.asClass() == outer.asClass() {
				errorMessage = outer.asClass().name.text + " cannot delegate to itself."
				break
			}
			for _, name := range spec.methods {
				r := target.asClass().resolve(name)
				if r.depth < 0 {
					errorMessage = fmt.Sprintf("%s forwards %s to %s, but %s has no method %s.", outer.asClass().name.text, name, spec.field, spec.typeName, name)
					break
				}
			}
			if errorMessage == "" {
				outer.asClass().delegates = append(outer.asClass().delegates, classDelegate{delegateSpec: spec, class: target.asClass()})
			}
		case OpEndClass:
			if available < 1 || vm.Stack[vm.StackTop-1].kind != classKind {
				return InterpretRuntimeError
			}
			class := vm.Stack[vm.StackTop-1].asClass()
			class.resolutions = make(map[string]methodResolution)
			if vm.lint != nil && len(class.delegates) > 0 {
				for _, name := range class.methodNames() {
					if r := class.resolve(name); len(r.paths) > 1 {
						line, _ := vm.Chunk.GetLine(vm.IP - 1)
						fmt.Fprintf(os.Stderr, "[line %d] Warning: %s\n", line, class.ambiguity(name, r.paths))
						vm.lint.emitted++
					}
				}
			}
		case OpMethod, OpMethodLong, OpInvoke, OpInvokeLong, OpInvokeIndex:
			var name Value
			indexed := instruction == OpInvokeIndex
			if !indexed {
				width := 1
				if instruction == OpMethodLong || instruction == OpInvokeLong {
					width = 3
				}
				index, ok := vm.Chunk.readOperand(vm.IP, width)
				if !ok || index >= len(vm.Chunk.Constants.Values) {
					return InterpretRuntimeError
				}
				vm.IP += width
				name = vm.Chunk.Constants.Values[index]
				if name.kind != stringKind || name.asString() == nil {
					return InterpretRuntimeError
				}
				if !frame.constantsInterned {
					name = vm.intern(name.asString().text, false)
				}
			}
			if instruction == OpMethod || instruction == OpMethodLong {
				if available < 2 {
					return InterpretRuntimeError
				}
				class, method := vm.Stack[vm.StackTop-2], vm.Stack[vm.StackTop-1]
				if class.kind != classKind || class.asClass() == nil || method.kind != functionKind || method.asFunction() == nil {
					return InterpretRuntimeError
				}
				class.asClass().methods.set(name, method, name.asString().hash)
				vm.drop()
				break
			}
			count, ok := vm.Chunk.readOperand(vm.IP, 1)
			operands := count + 1
			if indexed {
				operands++
			}
			if !ok || available < operands {
				return InterpretRuntimeError
			}
			vm.IP++
			slot := vm.StackTop - operands
			if indexed && vm.Stack[slot].kind == stringKind {
				// Arguments have run. Check the index before rejecting the call.
				vm.truncateStack(slot + 2)
				errorMessage = vm.stringRange(slot, instruction)
				break
			}
			if indexed {
				name = vm.Stack[slot+1]
				// Remove the key, leaving the receiver followed by arguments.
				copy(vm.Stack[slot+1:], vm.Stack[slot+2:vm.StackTop])
				vm.drop()
			}
			if indexed && vm.Stack[slot].kind == hashMapKind {
				var callee Value
				callee, errorMessage = vm.Stack[slot].asHashMap().get(name)
				if errorMessage != "" && name.mapKeyError() == "" {
					vm.failureKind = "KeyError"
				}
				if errorMessage == "" {
					vm.Stack[slot] = callee
					errorMessage = vm.callValue(callee, count, slot)
				}
			} else if indexed && vm.Stack[slot].kind == listKind {
				list := vm.Stack[slot].asList()
				var index int
				if index, errorMessage = list.index(name, false); errorMessage == "" {
					vm.Stack[slot] = list.items[index]
					errorMessage = vm.callValue(list.items[index], count, slot)
				} else {
					vm.failureKind = "IndexError"
				}
			} else {
				errorMessage = vm.invoke(name, count, slot)
			}
		case OpCall, OpDefer:
			count, ok := vm.Chunk.readOperand(vm.IP, 1)
			if !ok || available < count+1 {
				return InterpretRuntimeError
			}
			vm.IP++
			slot := vm.StackTop - count - 1
			if instruction == OpDefer {
				if frame.function == nil {
					return InterpretRuntimeError
				}
				values := append([]Value(nil), vm.Stack[slot:vm.StackTop]...)
				vm.deferred = append(vm.deferred, deferredCall{owner: len(vm.frames), site: vm.IP, values: values})
				vm.truncateStack(slot)
				continue
			}
			// Direct functions cannot recurse through forwarding dispatch.
			if fn := vm.Stack[slot].asFunction(); fn != nil {
				errorMessage = vm.callFunction(fn, count, slot, false)
			} else {
				errorMessage = vm.callValue(vm.Stack[slot], count, slot)
			}
		case OpSlice, OpSliceFrom:
			operands := 2
			if instruction == OpSlice {
				operands++
			}
			if available < operands {
				return InterpretRuntimeError
			}
			slot := vm.StackTop - operands
			if vm.Stack[slot].kind != stringKind {
				errorMessage = "Only strings can be sliced."
				break
			}
			errorMessage = vm.stringRange(slot, instruction)
		case OpGetProperty, OpGetPropertyLong, OpSetProperty, OpSetPropertyLong, OpGetIndex, OpSetIndex:
			set := instruction == OpSetProperty || instruction == OpSetPropertyLong || instruction == OpSetIndex
			indexed := instruction == OpGetIndex || instruction == OpSetIndex
			operands := 1
			if set {
				operands++
			}
			if indexed {
				operands++
			}
			if available < operands {
				return InterpretRuntimeError
			}
			slot := vm.StackTop - operands
			receiver := vm.Stack[slot]
			if set && vm.Strict && vm.readOnlyBorrow(receiver) {
				errorMessage = "Can't modify a read-only argument or receiver."
				break
			}
			var name Value
			if indexed {
				name = vm.Stack[slot+1]
			} else {
				width := 1
				if instruction == OpGetPropertyLong || instruction == OpSetPropertyLong {
					width = 3
				}
				index, ok := vm.Chunk.readOperand(vm.IP, width)
				if !ok || index >= len(vm.Chunk.Constants.Values) {
					return InterpretRuntimeError
				}
				vm.IP += width
				name = vm.Chunk.Constants.Values[index]
				if name.kind != stringKind || name.asString() == nil {
					return InterpretRuntimeError
				}
				if !frame.constantsInterned {
					name = vm.intern(name.asString().text, false)
				}
			}
			if indexed && receiver.kind == stringKind {
				if set {
					errorMessage = "Strings are immutable."
				} else {
					errorMessage = vm.stringRange(slot, instruction)
				}
				break
			}
			if indexed && receiver.kind == listKind {
				list := receiver.asList()
				var index int
				if index, errorMessage = list.index(name, false); errorMessage != "" {
					vm.failureKind = "IndexError"
					break
				}
				result := vm.Stack[vm.StackTop-1]
				if set {
					if !vm.matches(list.item, result) {
						errorMessage = listItemMessage(list.item, valueTypeName(result))
						break
					}
					list.items[index] = result
				} else {
					result = list.items[index]
					if result.kind == stringKind {
						result = vm.intern(result.asString().text, false)
					}
				}
				vm.replaceOperands(slot, result)
				break
			}
			if indexed && receiver.kind == hashMapKind {
				var result Value
				if set {
					if errorMessage = name.mapKeyError(); errorMessage != "" {
						break
					}
					result = vm.Stack[vm.StackTop-1]
					if receiver.asHashMap().entries.set(name, result, hashKey(name)) {
						receiver.asHashMap().size++
					}
				} else {
					result, errorMessage = receiver.asHashMap().get(name)
					if errorMessage != "" {
						if name.mapKeyError() == "" {
							vm.failureKind = "KeyError"
						}
						break
					}
					if result.kind == stringKind {
						result = vm.intern(result.asString().text, false)
					}
				}
				vm.replaceOperands(slot, result)
				break
			}
			if receiver.kind != instanceKind {
				errorMessage = "Only instances have properties."
				if set {
					errorMessage = "Only instances have fields."
				}
				break
			}
			if name.kind != stringKind {
				errorMessage = "Field name must be a string."
				break
			}
			var result Value
			if set {
				result = vm.Stack[vm.StackTop-1]
				errorMessage = receiver.asInstance().setField(name, result)
				if errorMessage != "" {
					break
				}
			} else {
				instance := receiver.asInstance()
				hint := &vm.fieldHints[vm.IP%len(vm.fieldHints)]
				// Validate the name on every hit: deletion, a different layout,
				// or another chunk sharing this offset can change the slot.
				if instance.failure == nil && instance.fields.slots[*hint].name == name.asString() {
					result = instance.fields.slots[*hint].value
				} else {
					*hint ^= 1
					result, errorMessage = instance.getProperty(name, &vm.failureHint)
				}
				if errorMessage != "" {
					vm.failureKind = "PropertyError"
					break
				}
				if result.kind == stringKind {
					// Caller-owned instances may contain noncanonical strings.
					// Intern before publication, keeping the receiver rooted.
					result = vm.intern(result.asString().text, false)
				}
			}
			vm.replaceOperands(slot, result)
		case OpGetGlobal, OpSetGlobal, OpDefineGlobal:
			pc := vm.IP - 1
			id, ok := vm.Chunk.readOperand(vm.IP, 3)
			if !ok || vm.Chunk.globals != &vm.globals || id >= len(vm.globals.bindings) {
				return InterpretRuntimeError
			}
			vm.IP += 3
			binding := &vm.globals.bindings[id]
			if instruction != OpDefineGlobal && !binding.defined {
				vm.failureKind = "NameError"
				vm.failureHint = vm.nameSuggestion(pc)
				errorMessage = fmt.Sprintf("Undefined variable '%s'.", binding.name)
				break
			}
			if instruction == OpGetGlobal {
				vm.push(binding.value)
			} else {
				if available == 0 {
					return InterpretRuntimeError
				}
				if binding.exception {
					errorMessage = "Can't rebind exception '" + binding.name + "'."
					break
				}
				if instruction == OpDefineGlobal {
					binding.static = vm.Chunk.globalTypes[pc]
					binding.value = vm.pop()
					binding.exception = binding.value.kind == classKind && binding.value.asClass().exception && binding.name == binding.value.asClass().name.text
					binding.defined = true
				} else {
					value := vm.Stack[vm.StackTop-1]
					if !vm.matches(binding.static, value) {
						errorMessage = holdMessage(binding.name, binding.static, valueTypeName(value))
						break
					}
					binding.value = value
					binding.static.signature = nil
				}
			}
		case OpClosure:
			if available == 0 || vm.Stack[vm.StackTop-1].asFunction() == nil {
				return InterpretRuntimeError
			}
			// Share the compiled code. Publish the instance first so local
			// recursion captures the instance rather than the prototype.
			top := &vm.Stack[vm.StackTop-1]
			closure := *top.asFunction()
			closure.captures = make([]Value, len(closure.sources))
			top.ref = &closure
			for i, source := range closure.sources {
				if source.forwarded {
					if frame.function == nil || source.slot >= len(frame.function.captures) {
						return InterpretRuntimeError
					}
					closure.captures[i] = frame.function.captures[source.slot]
				} else {
					if frame.base+source.slot >= vm.StackTop {
						return InterpretRuntimeError
					}
					closure.captures[i] = vm.Stack[frame.base+source.slot]
				}
			}
		case OpGetCapture:
			i, ok := vm.Chunk.readOperand(vm.IP, 3)
			if !ok || frame.function == nil || i >= len(frame.function.captures) {
				return InterpretRuntimeError
			}
			vm.IP += 3
			vm.push(frame.function.captures[i])
		case OpGetLocal, OpSetLocal, OpGetLocalLong, OpSetLocalLong:
			operandBytes := 1
			if instruction == OpGetLocalLong || instruction == OpSetLocalLong {
				operandBytes = 3
			}
			slot, ok := vm.Chunk.readOperand(vm.IP, operandBytes)
			slot += frame.base
			if !ok || slot >= vm.StackTop {
				return InterpretRuntimeError
			}
			vm.IP += operandBytes
			if instruction == OpGetLocal || instruction == OpGetLocalLong {
				// Fuse a numeric load and binary operation without changing the
				// instruction stream used by tracing or the error path.
				if !vm.TraceExecution && vm.Stack[slot].kind == numberKind && vm.fuseNumeric(frame.base, slot) {
					continue
				}
				vm.push(vm.Stack[slot])
			} else {
				if available == 0 {
					return InterpretRuntimeError
				}
				if vm.Strict && slot < frame.floor && frame.originalArgs == nil {
					frame.originalArgs = append([]Value(nil), vm.Stack[frame.base:frame.floor]...)
				}
				vm.Stack[slot] = vm.Stack[vm.StackTop-1]
			}
		case OpDup:
			if available == 0 {
				return InterpretRuntimeError
			}
			vm.push(vm.Stack[vm.StackTop-1])
		case OpDupPair:
			if available < 2 {
				return InterpretRuntimeError
			}
			slot := vm.StackTop - 2
			vm.push(vm.Stack[slot])
			vm.push(vm.Stack[slot+1])
		case OpEnterUse:
			if available < 1 {
				return InterpretRuntimeError
			}
			errorMessage = vm.enterUse(vm.StackTop - 1)
		case OpRegisterUse:
			if available < 2 || vm.Stack[vm.StackTop-2].kind != boundMethodKind {
				return InterpretRuntimeError
			}
			vm.handlers = append(vm.handlers, errorHandler{managed: true, stackTop: vm.StackTop - 1, frames: len(vm.frames)})
		case OpExitUse:
			last := len(vm.handlers) - 1
			if last < frame.handlerBase {
				return InterpretRuntimeError
			}
			h := vm.handlers[last]
			if !h.managed || h.resuming || h.stackTop > vm.StackTop {
				return InterpretRuntimeError
			}
			vm.handlers = vm.handlers[:last]
			errorMessage = vm.callRelease(h, Value{})
		case OpEndTry:
			if len(vm.handlers) == frame.handlerBase || vm.handlers[len(vm.handlers)-1].managed {
				return InterpretRuntimeError
			}
			vm.handlers = vm.handlers[:len(vm.handlers)-1]
		case OpTry:
			index, ok := vm.Chunk.readOperand(vm.IP, 3)
			if !ok || index >= len(vm.Chunk.rescues) {
				return InterpretRuntimeError
			}
			vm.IP += 3
			vm.handlers = append(vm.handlers, errorHandler{clauses: vm.Chunk.rescues[index], stackTop: vm.StackTop, frames: len(vm.frames)})
		case OpJump, OpJumpIfFalse, OpLoop:
			distance, ok := vm.Chunk.readOperand(vm.IP, 2)
			if !ok {
				return InterpretRuntimeError
			}
			vm.IP += 2
			if instruction == OpLoop {
				if distance < 3 || distance > vm.IP {
					return InterpretRuntimeError
				}
				vm.IP -= distance
				if vm.Chunk.loops != nil && !vm.TraceExecution && frame.constantsInterned {
					if loop := vm.Chunk.loops[vm.IP]; loop != nil {
						vm.IP = loop(vm.Stack[frame.base:vm.StackTop])
					}
				}
				continue
			}
			if distance >= len(vm.Chunk.Code)-vm.IP {
				return InterpretRuntimeError
			}
			if instruction == OpJumpIfFalse {
				if available == 0 {
					return InterpretRuntimeError
				}
				if !vm.Stack[vm.StackTop-1].isFalsey() {
					continue
				}
			}
			vm.IP += distance
		case OpList:
			count, ok := vm.Chunk.readOperand(vm.IP, 1)
			index, typeOK := vm.Chunk.readOperand(vm.IP+1, 3)
			if !ok || !typeOK || index >= len(vm.Chunk.typeChecks) || available < count {
				return InterpretRuntimeError
			}
			vm.IP += 4
			list := &ObjList{items: make([]Value, count), item: vm.Chunk.typeChecks[index].typ}
			copy(list.items, vm.Stack[vm.StackTop-count:vm.StackTop])
			for _, item := range list.items {
				if !vm.matches(list.item, item) {
					errorMessage = listItemMessage(list.item, valueTypeName(item))
					break
				}
			}
			if errorMessage != "" {
				break
			}
			vm.truncateStack(vm.StackTop - count)
			vm.push(Value{kind: listKind, ref: list})
		case OpForEach:
			slot, ok := vm.Chunk.readOperand(vm.IP, 3)
			distance, jumpOK := vm.Chunk.readOperand(vm.IP+3, 2)
			slot += frame.base
			if !ok || !jumpOK || slot+2 >= vm.StackTop {
				return InterpretRuntimeError
			}
			vm.IP += 5
			source, cursor := vm.Stack[slot], &vm.Stack[slot+1]
			switch source.kind {
			case listKind:
				items := source.asList().items
				position := int(cursor.number)
				if position >= len(items) {
					vm.IP += distance
					break
				}
				vm.Stack[slot+2] = items[position]
				cursor.number++
			case stringKind:
				// Advance by bytes so each code point is decoded only once.
				text := source.asString().text[int(cursor.number):]
				_, width := utf8.DecodeRuneInString(text)
				if width == 0 {
					vm.IP += distance
					break
				}
				vm.Stack[slot+2] = vm.intern(text[:width], true)
				cursor.number += float64(width)
			case hashMapKind:
				key, found := source.asHashMap().nextKey(cursor)
				if !found {
					vm.IP += distance
					break
				}
				vm.Stack[slot+2] = key
			default:
				errorMessage = iterationError
			}
		case OpCheckType:
			index, ok := vm.Chunk.readOperand(vm.IP, 3)
			if !ok || index >= len(vm.Chunk.typeChecks) || available < 1 {
				return InterpretRuntimeError
			}
			vm.IP += 3
			check := vm.Chunk.typeChecks[index]
			if value := vm.Stack[vm.StackTop-1]; !vm.matches(check.typ, value) {
				errorMessage = holdMessage(check.name, check.typ, valueTypeName(value))
			}
		case OpContract, OpAssert:
			index, ok := vm.Chunk.readOperand(vm.IP, 3)
			if !ok || index >= len(vm.Chunk.Constants.Values) {
				return InterpretRuntimeError
			}
			vm.IP += 3
			message := vm.Chunk.Constants.Values[index]
			if message.kind != stringKind || message.asString() == nil {
				return InterpretRuntimeError
			}
			if instruction == OpContract {
				contract = message.asString().text
				continue
			}
			if available < 1 {
				return InterpretRuntimeError
			}
			if vm.pop().isFalsey() {
				vm.failureKind = "AssertionError"
				errorMessage = message.asString().text
			}
		case OpEndCapture:
			contract = ""
		case OpCheckContract:
			if available < 1 || contract == "" {
				return InterpretRuntimeError
			}
			condition := vm.pop()
			if condition.kind != boolKind {
				errorMessage = "Contract condition must be a bool."
			} else if !condition.boolean {
				errorMessage = "Condition was false."
			} else {
				contract = ""
			}
		case OpNil, OpTrue, OpFalse:
			if instruction == OpNil {
				vm.push(Value{})
			} else {
				vm.push(BoolValue(instruction == OpTrue))
			}
		case OpNegate, OpNot:
			if available < 1 {
				return InterpretRuntimeError
			}
			errorMessage = unaryOperation(instruction, &vm.Stack[vm.StackTop-1])
			if errorMessage != "" {
				vm.drop()
			}
		case OpEqual, OpNotEqual, OpAdd, OpSubtract, OpMultiply, OpDivide, OpModulo, OpPower, OpLess, OpGreater, OpLessEqual, OpGreaterEqual:
			if available < 2 {
				return InterpretRuntimeError
			}
			// Keep both operands rooted while concatenation can collect.
			right := &vm.Stack[vm.StackTop-1]
			left := &vm.Stack[vm.StackTop-2]
			if instruction == OpAdd && left.kind == stringKind && right.kind == stringKind {
				*left = vm.concatenate(left.asString(), right.asString())
			} else {
				errorMessage = binaryOperation(instruction, left, right)
				if errorMessage != "" && instruction == OpModulo && left.kind == numberKind && right.kind == numberKind {
					vm.failureKind = "ArithmeticError"
				}
			}
			vm.drop()
			if errorMessage != "" {
				vm.drop()
			}
		case OpCheckReturn, OpReturn:
			if available < 1 {
				return InterpretRuntimeError
			}
			if frame.function != nil {
				if frame.function.initializer {
					errorMessage = vm.Stack[frame.base].asInstance().checkInitialized()
					if errorMessage != "" {
						break
					}
				}
				if result := vm.Stack[vm.StackTop-1]; frame.function.result.known() && !vm.matches(frame.function.result, result) {
					errorMessage = returnMessage(frame.function.name.text, frame.function.result, valueTypeName(result))
					break
				}
				if instruction == OpCheckReturn {
					continue
				}
			} else {
				if instruction != OpReturn || len(vm.handlers) != 0 {
					return InterpretRuntimeError
				}
				PrintValue(vm.pop())
				fmt.Println()
				return InterpretOK
			}
			fallthrough
		case OpFinishReturn, OpRunDefers:
			if frame.function == nil || available < 1 {
				return InterpretRuntimeError
			}
			vm.handlers = vm.handlers[:frame.handlerBase]
			if i := vm.pendingDefer(len(vm.frames) - 1); i >= 0 {
				vm.IP-- // Resume the exit after this call, with the result still rooted.
				errorMessage = vm.callDeferred(i)
				break
			}
			if instruction == OpRunDefers {
				continue
			}
			vm.replaceOperands(frame.base, vm.Stack[vm.StackTop-1])
			vm.frames[len(vm.frames)-1] = callFrame{}
			vm.frames = vm.frames[:len(vm.frames)-1]
			caller := &vm.frames[len(vm.frames)-1]
			vm.Chunk, vm.IP = caller.chunk, caller.ip
			if last := len(vm.handlers) - 1; last >= 0 && vm.handlers[last].resuming && vm.handlers[last].frames == len(vm.frames) {
				vm.handlers = vm.handlers[:last]
				vm.drop() // Ignore release's result and resume the saved failure.
				if !vm.propagate(vm.pop().asInstance()) {
					return InterpretRuntimeError
				}
			} else if caller.deferSite != 0 {
				caller.deferSite = 0
				vm.drop()
			}
			continue
		case OpPrint, OpPop:
			if available < 1 {
				return InterpretRuntimeError
			}
			if instruction == OpPop {
				vm.drop()
			} else {
				PrintValue(vm.pop())
				fmt.Println()
			}
		case OpHalt:
			if frame.function != nil || len(vm.handlers) != 0 {
				return InterpretRuntimeError
			}
			return InterpretOK
		default:
			return InterpretRuntimeError
		}
		if errorMessage != "" {
			hint := vm.failureHint
			vm.failureHint = ""
			if contract != "" {
				vm.hadViolation = true
				info := &exceptionInfo{fatal: true, message: "Contract violation: " + contract + ". " + errorMessage}
				contract = ""
				if !vm.propagate(&ObjInstance{class: ClassValue(StringValue("ContractViolation").asString()).asClass(), failure: info}) {
					return InterpretRuntimeError
				}
				continue
			}
			id, ok := vm.globals.intern(vm.failureKind)
			if !ok || !vm.propagate(&ObjInstance{class: vm.globals.bindings[id].value.asClass(), failure: &exceptionInfo{message: errorMessage, suggestion: hint}}) {
				return InterpretRuntimeError
			}
		}
	}
	return InterpretRuntimeError
}

// Walk UTF-8 boundaries without allocating a rune array. Keep the source on
// the stack until the result has been interned, since interning can collect.
func (vm *VM) stringRange(slot int, op byte) string {
	text := vm.Stack[slot].asString().text
	vm.failureKind = "IndexError"
	for _, bound := range vm.Stack[slot+1 : vm.StackTop] {
		if bound.kind != numberKind || bound.number != math.Trunc(bound.number) {
			return "String index or slice bound must be a whole number."
		}
		if bound.number < 0 || bound.number > float64(len(text)) {
			return "String index or slice bound is out of range."
		}
	}
	start := int(vm.Stack[slot+1].number)
	end := start + 1
	if op == OpSlice {
		end = int(vm.Stack[slot+2].number)
		if end < start {
			return "String slice ends before it starts."
		}
	} else if op == OpSliceFrom {
		end = start
	}
	lo, hi := 0, 0
	for i := 0; i < end; i++ {
		_, width := utf8.DecodeRuneInString(text[hi:])
		if width == 0 {
			return "String index or slice bound is out of range."
		}
		hi += width
		if i < start {
			lo = hi
		}
	}
	if op == OpSliceFrom {
		hi = len(text)
	}
	if op == OpInvokeIndex {
		vm.failureKind = "TypeError"
		return "Can only call functions and classes."
	}
	vm.replaceOperands(slot, vm.intern(text[lo:hi], true))
	return ""
}

// unaryOperation and binaryOperation are shared by the VM and constant
// folding, so a constant gets the same value or error it would at runtime.
// The caller handles string concatenation, which allocates.
func unaryOperation(instruction byte, operand *Value) string {
	if instruction == OpNot {
		*operand = BoolValue(operand.isFalsey())
		return ""
	}
	if operand.kind != numberKind {
		return "Operand must be a number."
	}
	operand.number = -operand.number
	return ""
}

func binaryOperation(instruction byte, left, right *Value) string {
	if instruction == OpEqual || instruction == OpNotEqual {
		equal := valuesEqual(*left, *right, nil)
		if instruction == OpNotEqual {
			equal = !equal
		}
		*left = BoolValue(equal)
		return ""
	}
	if left.kind != numberKind || right.kind != numberKind {
		if instruction == OpAdd {
			return "Operands must be two numbers or two strings."
		}
		return "Operands must be numbers."
	}
	if instruction == OpModulo && right.number == 0 {
		return "Modulo by zero."
	}
	numericOperation(instruction, left, right.number)
	return ""
}

func numericOperation(instruction byte, left *Value, b float64) {
	a := left.number
	switch instruction {
	case OpAdd:
		left.number = a + b
	case OpSubtract:
		left.number = a - b
	case OpMultiply:
		left.number = a * b
	case OpDivide:
		left.number = a / b
	case OpPower:
		left.number = math.Pow(a, b)
	case OpModulo:
		r := math.Mod(a, b)
		if r == 0 {
			r = math.Copysign(0, b)
		} else if (r < 0) != (b < 0) {
			r += b
		}
		left.number = r
	case OpLess:
		*left = BoolValue(a < b)
	case OpGreater:
		*left = BoolValue(a > b)
	case OpLessEqual:
		*left = BoolValue(a <= b)
	default:
		*left = BoolValue(a >= b)
	}
}

// A deferred call executes at a return or unwind, not at its registration IP.
func (vm *VM) callGrants() []int {
	ip := vm.IP
	if site := vm.frames[len(vm.frames)-1].deferSite; site != 0 {
		ip = site
	}
	return vm.Chunk.grants[ip]
}

// All calls share frame/arity checks. Methods differ only in slot zero: it
// contains the receiver instead of the function being called.
func (vm *VM) callFunction(function *ObjFunction, count, slot int, constructing bool) string {
	if function == nil || function.arity < 0 || function.arity > 255 {
		return "Invalid function."
	}
	if count != function.arity {
		return fmt.Sprintf("Expected %d arguments but got %d.", function.arity, count)
	}
	if vm.Strict || len(function.mutable) != 0 {
		required := function.mutable
		if vm.Strict && function.initializer && !constructing {
			required = append([]int{0}, required...)
		}
		if _, message := permissionMismatch(function.name.text, required, vm.callGrants(), vm.Strict); message != "" {
			return message
		}
	}
	for i, param := range function.params {
		if argument := vm.Stack[slot+1+i]; !vm.matches(param.typ, argument) {
			name := function.name.text
			if function.initializer {
				name = vm.Stack[slot].asInstance().class.name.text
			}
			return argumentMessage(name, param, valueTypeName(argument))
		}
	}
	if len(vm.frames) == maxCallFrames {
		vm.failureKind = "StackOverflowError"
		return "Stack overflow."
	}
	vm.frames[len(vm.frames)-1].ip = vm.IP
	vm.frames = append(vm.frames, callFrame{
		function: function, chunk: &function.chunk, base: slot, floor: slot + count + 1,
		handlerBase: len(vm.handlers), constantsInterned: function.chunk.globals == &vm.globals,
	})
	vm.Chunk, vm.IP = &function.chunk, 0
	return ""
}

func (vm *VM) callValue(callee Value, count, slot int) string {
	// A field may hold a saved forwarder back to itself. Bound this dispatch
	// recursion too; it can occur without entering a bytecode call frame.
	if vm.dispatchDepth >= maxCallFrames {
		vm.failureKind = "StackOverflowError"
		return "Stack overflow."
	}
	vm.dispatchDepth++
	defer func() { vm.dispatchDepth-- }()
	var result Value
	switch callee.kind {
	case functionKind:
		return vm.callFunction(callee.asFunction(), count, slot, false)
	case boundMethodKind:
		method := callee.asBoundMethod()
		if method == nil || method.receiver == nil {
			return "Invalid bound method."
		}
		vm.Stack[slot] = Value{kind: instanceKind, ref: method.receiver}
		if method.forwardName != "" {
			return vm.invoke(StringValue(method.forwardName), count, slot)
		}
		return vm.callFunction(method.method, count, slot, false)
	case classKind:
		class := callee.asClass()
		if class == nil {
			return "Invalid class."
		}
		// Constructors without a function body never enter callFunction.
		initializer, hasInit := class.methods.Get(StringValue("init"))
		if vm.Strict && (class.shortException || !hasInit) {
			if _, message := permissionMismatch(class.name.text, nil, vm.callGrants(), true); message != "" {
				return message
			}
		}
		instance := &ObjInstance{class: class}
		result = Value{kind: instanceKind, ref: instance}
		vm.Stack[slot] = result
		if class.exception {
			info := &exceptionInfo{message: class.name.text}
			instance.failure = info
			if class.shortException {
				if count < 1 || count > 2 || vm.Stack[slot+1].kind != stringKind {
					return "Expected an exception message and optional cause."
				}
				info.message = vm.Stack[slot+1].asString().text
				if count == 2 {
					cause := vm.Stack[slot+2]
					if cause.kind != instanceKind || cause.asInstance().failure == nil {
						return "Cause must be an exception."
					}
					info.cause = cause.asInstance()
					cause.asInstance().failure.usedAsCause = true
				}
				break
			}
		}
		if hasInit {
			if initializer.kind != functionKind {
				return "Invalid initializer."
			}
			return vm.callFunction(initializer.asFunction(), count, slot, true)
		}
		if count != 0 {
			return fmt.Sprintf("Expected 0 arguments but got %d.", count)
		}
		if message := instance.checkInitialized(); message != "" {
			return message
		}
	case nativeKind:
		if vm.Strict {
			var required []int
			switch callee.native {
			case pushNative, popNative, insertNative, removeNative, deleteNative:
				required = []int{1}
			}
			if _, message := permissionMismatch("built-in", required, vm.callGrants(), true); message != "" {
				return message
			}
			if len(required) != 0 && count > 0 && vm.readOnlyBorrow(vm.Stack[slot+1]) {
				return "Can't modify a read-only argument or receiver."
			}
		}
		if callee.native == isMapNative || callee.native == sortedNative || callee.native == duplicateKeyNative {
			var message string
			result, message = collectionIntrinsic(callee.native, vm.Stack[slot+1:slot+1+count])
			if message != "" {
				return message
			}
			break
		}
		if callee.native == strNative {
			if count != 1 {
				return fmt.Sprintf("Expected 1 arguments but got %d.", count)
			}
			result = vm.intern(valueText(vm.Stack[slot+1]), false)
			break
		}
		if callee.native == hashMapNative || callee.native == lenNative {
			expected := 0
			if callee.native == lenNative {
				expected = 1
			}
			if count != expected {
				return fmt.Sprintf("Expected %d arguments but got %d.", expected, count)
			}
			if callee.native == hashMapNative {
				result = Value{kind: hashMapKind, ref: &ObjHashMap{}}
			} else {
				value := vm.Stack[slot+1]
				switch value.kind {
				case hashMapKind:
					result = NumberValue(float64(value.asHashMap().size))
				case listKind:
					result = NumberValue(float64(len(value.asList().items)))
				case stringKind:
					result = NumberValue(float64(utf8.RuneCountInString(value.asString().text)))
				default:
					return "Argument to len must be a string, list or HashMap."
				}
			}
			break
		}
		if callee.native == clockNative {
			if count != 0 {
				return fmt.Sprintf("Expected 0 arguments but got %d.", count)
			}
			result = NumberValue(time.Since(clockStart).Seconds())
			break
		}
		switch callee.native {
		case pushNative, popNative, insertNative, removeNative:
			var message string
			if result, message = vm.callListNative(callee.native, count, slot); message != "" {
				return message
			}
			vm.replaceOperands(slot, result)
			return ""
		}
		if callee.native != hasFieldNative && callee.native != deleteNative && callee.native != hasNative {
			return "Invalid native function."
		}
		if count != 2 {
			return fmt.Sprintf("Expected 2 arguments but got %d.", count)
		}
		receiver, name := vm.Stack[slot+1], vm.Stack[slot+2]
		if callee.native == hasNative || (callee.native == deleteNative && receiver.kind == hashMapKind) {
			if receiver.kind != hashMapKind {
				return "First argument to has must be a HashMap."
			}
			if message := name.mapKeyError(); message != "" {
				return message
			}
			found := false
			if callee.native == hasNative {
				_, found = receiver.asHashMap().entries.Get(name)
			} else {
				found = receiver.asHashMap().entries.Delete(name)
				if found {
					receiver.asHashMap().size--
				}
			}
			result = BoolValue(found)
			break
		}
		if receiver.kind != instanceKind {
			if callee.native == deleteNative {
				return "First argument to delete must be an instance or HashMap."
			}
			return "First argument must be an instance."
		}
		if name.kind != stringKind {
			return "Field name must be a string."
		}
		found := false
		if receiver.asInstance().failure != nil && diagnosticField(name.asString().text) {
			if callee.native == deleteNative {
				return "Exception properties are read-only."
			}
			found = true
		} else if callee.native == hasFieldNative {
			_, found = receiver.asInstance().fields.Get(name)
		} else {
			if receiver.asInstance().class.delegateField(name.asString().text) != nil {
				return fmt.Sprintf("Can't delete delegate field '%s'.", name.asString().text)
			}
			found = receiver.asInstance().fields.Delete(name)
		}
		result = BoolValue(found)
	default:
		return "Can only call functions and classes."
	}
	vm.replaceOperands(slot, result)
	return ""
}

// callListNative runs push, pop, insert or remove on the list argument.
func (vm *VM) callListNative(native nativeFunction, count, slot int) (Value, string) {
	name := [...]string{pushNative: "push", popNative: "pop", insertNative: "insert", removeNative: "remove"}[native]
	arity := [...]int{pushNative: 2, popNative: 1, insertNative: 3, removeNative: 2}[native]
	if count != arity {
		return Value{}, fmt.Sprintf("Expected %d arguments but got %d.", arity, count)
	}
	if vm.Stack[slot+1].kind != listKind {
		return Value{}, "First argument to " + name + " must be a list."
	}
	list := vm.Stack[slot+1].asList()
	switch native {
	case pushNative:
		value := vm.Stack[slot+2]
		if !vm.matches(list.item, value) {
			return Value{}, listItemMessage(list.item, valueTypeName(value))
		}
		list.items = append(list.items, value)
	case popNative:
		if len(list.items) == 0 {
			vm.failureKind = "IndexError"
			return Value{}, "Can't pop from an empty list."
		}
		last := list.items[len(list.items)-1]
		list.items[len(list.items)-1] = Value{}
		list.items = list.items[:len(list.items)-1]
		return last, ""
	case insertNative:
		index, message := list.index(vm.Stack[slot+2], true)
		if message != "" {
			vm.failureKind = "IndexError"
			return Value{}, message
		}
		value := vm.Stack[slot+3]
		if !vm.matches(list.item, value) {
			return Value{}, listItemMessage(list.item, valueTypeName(value))
		}
		list.items = append(list.items, Value{})
		copy(list.items[index+1:], list.items[index:])
		list.items[index] = value
	case removeNative:
		index, message := list.index(vm.Stack[slot+2], false)
		if message != "" {
			vm.failureKind = "IndexError"
			return Value{}, message
		}
		removed := list.items[index]
		copy(list.items[index:], list.items[index+1:])
		list.items[len(list.items)-1] = Value{}
		list.items = list.items[:len(list.items)-1]
		return removed, ""
	}
	return Value{}, ""
}

func (vm *VM) invoke(name Value, count, slot int) string {
	receiver := vm.Stack[slot]
	if receiver.kind != instanceKind {
		return "Only instances have methods."
	}
	if name.kind != stringKind {
		return "Field name must be a string."
	}
	for {
		// Fields shadow methods, including nil and other noncallable fields.
		if field, found := receiver.asInstance().fields.Get(name); found {
			vm.Stack[slot] = field
			return vm.callValue(field, count, slot)
		}
		if method, found := receiver.asInstance().class.methods.Get(name); found {
			if method.kind != functionKind {
				return "Invalid method."
			}
			return vm.callFunction(method.asFunction(), count, slot, false)
		}
		part, message := receiver.asInstance().forwardingTarget(name, true, &vm.failureHint)
		if message != "" {
			vm.failureKind = "PropertyError"
			return message
		}
		receiver = Value{kind: instanceKind, ref: part}
		vm.Stack[slot] = receiver
	}
}
