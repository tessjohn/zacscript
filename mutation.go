package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Parameter numbers follow compiler slots: 1..arity, with this in slot 0.
// A path describes access through a root, not a new binding for the field.
type mutationRef struct {
	name, path                     string
	resultOf                       string // A direct call may resolve to a constructor after parsing.
	parameter                      int
	receiver, global, fresh, alias bool
}

type mutationFact struct {
	ref      mutationRef
	origin   sourceSpan
	argument int
	store    bool // A field/index assignment, rather than mutation of its contents.
	indirect bool
	unknown  string
}

type mutationCall struct {
	span          sourceSpan
	callee        mutationRef
	class, method string
	starts        []Token
	grants        []int
	args          []mutationRef
	facts         []mutationFact
}

type mutationFunction struct {
	name           string
	span           sourceSpan
	locals         map[int]mutationRef
	mutable        []int // Declared positions, including slot zero for a mut method.
	calls          []*mutationCall
	writes         []mutationFact
	facts          []mutationFact // Direct writes plus effects propagated from calls.
	visiting, done bool
}

type mutationAnalysis struct {
	current     *mutationFunction
	functions   []*mutationFunction
	named       map[string]*mutationFunction
	definitions map[string]int // Only a single, never rebound declaration can resolve by name.
	// The Pratt parser passes the same starting offset through a chain of
	// property reads, subscripts and calls. Nested arguments have unique starts.
	refs      map[int]mutationRef
	marked    map[int]bool    // Argument starts preceded by mut.
	receivers map[int]Token   // Receiver prefix, consumed by the first call in a chain.
	fields    map[string]bool // A field assignment may shadow a method.
}

func newMutationAnalysis() *mutationAnalysis {
	script := &mutationFunction{locals: make(map[int]mutationRef)}
	return &mutationAnalysis{current: script, functions: []*mutationFunction{script}, marked: make(map[int]bool),
		receivers: make(map[int]Token), fields: make(map[string]bool),
		named: make(map[string]*mutationFunction), definitions: make(map[string]int), refs: make(map[int]mutationRef)}
}

func (a *mutationAnalysis) enter(name Token, method bool, class string, depth int) func() {
	outer := a.current
	f := &mutationFunction{name: name.Lexeme, span: name.sourceSpan, locals: make(map[int]mutationRef)}
	if method {
		f.name = class + "." + f.name
		f.locals[0] = mutationRef{name: "this", receiver: true}
	}
	if depth == 0 && name.Type == TokenIdentifier {
		a.named[f.name] = f
	}
	a.functions = append(a.functions, f)
	a.current = f
	return func() { a.current = outer }
}

func (a *mutationAnalysis) bind(slot int, name string, start int) {
	r := a.refs[start]
	if (r.fresh || r.resultOf != "") && r.name == "" {
		r.name = name
	} else {
		r.alias = true
	}
	a.current.locals[slot] = r
}

func (a *mutationAnalysis) variable(name Token, slot int, assign bool) {
	if assign {
		// A conditional assignment can leave either value in the binding.
		if slot < 0 {
			a.definitions[name.Lexeme] = 2
			a.current.writes = append(a.current.writes, mutationFact{origin: name.sourceSpan, unknown: "global reassignment"})
		} else {
			delete(a.current.locals, slot)
		}
		return
	}
	r := a.current.locals[slot]
	if slot < 0 {
		r = mutationRef{name: name.Lexeme, global: true}
	}
	a.refs[name.start] = r
}

func (a *mutationAnalysis) extend(start int, field string) {
	r := a.refs[start]
	// A fresh container can still hold a caller's object.
	if r.fresh || r.resultOf != "" && r.path != "" {
		delete(a.refs, start)
		return
	}
	r.path += field
	a.refs[start] = r
}

func (a *mutationAnalysis) write(span sourceSpan, field string) {
	a.fields[field] = true
	r := a.refs[span.start]
	delete(a.refs, span.start)
	if r.fresh {
		return
	}
	if r.resultOf != "" && r.path != "" {
		r = mutationRef{} // The constructor proves freshness only at the root.
	}
	r.path += field
	a.current.writes = append(a.current.writes, mutationFact{ref: r, origin: span, store: true})
}

func (p *parser) recordCall(starts []Token, class, method string) {
	c := p.effects.call(p.chunk.span, starts, class, method)
	if len(c.grants) != 0 {
		if p.chunk.grants == nil {
			p.chunk.grants = make(map[int][]int)
		}
		p.chunk.grants[len(p.chunk.Code)] = c.grants
	}
}

func (a *mutationAnalysis) call(span sourceSpan, starts []Token, class, method string) *mutationCall {
	c := &mutationCall{span: span, callee: a.refs[span.start], class: class, method: method, starts: starts}
	if marker, ok := a.receivers[span.start]; ok {
		c.grants = append(c.grants, 0)
		c.span.start = marker.start
		delete(a.receivers, span.start)
	}
	for i, start := range starts {
		if a.marked[start.start] {
			c.grants = append(c.grants, i+1)
		}
		r := a.refs[start.start]
		if r.fresh && r.name == "" {
			r.name = "list literal"
		}
		c.args = append(c.args, r)
	}
	a.current.calls = append(a.current.calls, c)
	delete(a.refs, span.start)
	if method == "" && c.callee.global && !c.callee.alias && c.callee.path == "" {
		a.refs[span.start] = mutationRef{resultOf: c.callee.name}
	}
	return c
}

func (a *mutationAnalysis) constructor(name string) bool {
	return name == "HashMap" && a.definitions[name] == 0 || a.definitions[name] == 1 && a.named[name+".init"] != nil
}

// Only constructors prove a fresh result. Other functions may return an alias.
func (a *mutationAnalysis) resolveRef(r mutationRef) mutationRef {
	if r.resultOf == "" {
		return r
	}
	if !a.constructor(r.resultOf) {
		return mutationRef{}
	}
	r.fresh = true
	if r.name == "" {
		r.name = r.resultOf + "()"
	}
	return r
}

func (a *mutationAnalysis) summarize(f *mutationFunction) {
	if f.done {
		return
	}
	f.visiting = true
	for _, fact := range f.writes {
		fact.ref = a.resolveRef(fact.ref)
		if fact.ref.fresh {
			continue
		}
		if fact.ref.name == "" && fact.unknown == "" {
			fact = mutationFact{origin: fact.origin, unknown: "unresolved write target"}
		}
		f.facts = append(f.facts, fact)
	}
	f.writes = f.facts
	seen := make(map[mutationFact]bool)
	for _, c := range f.calls {
		for i, r := range c.args {
			if r.resultOf != "" && r.path != "" {
				c.args[i] = mutationRef{}
			} else {
				c.args[i] = a.resolveRef(r)
			}
		}
		c.facts = a.resolve(c)
		for _, fact := range c.facts {
			fact.argument = 0 // The caller will supply its own argument positions.
			if !fact.ref.fresh && !seen[fact] {
				seen[fact] = true
				f.facts = append(f.facts, fact)
			}
		}
	}
	f.visiting, f.done = false, true
}

func (fact mutationFact) directStore() bool {
	return fact.store && strings.Count(fact.ref.path, ".")+strings.Count(fact.ref.path, "[]") == 1
}

// Permissions need only a signature. Do not expand the call graph for an
// ordinary compile, or rely on a recursive effect summary to know a signature.
func (a *mutationAnalysis) target(c *mutationCall) (*mutationFunction, string) {
	if c.method != "" {
		return a.named[c.class+"."+c.method], ""
	}
	name := c.callee.name
	if !c.callee.global || c.callee.path != "" || c.callee.alias || a.definitions[name] > 1 {
		return nil, ""
	}
	if a.definitions[name] == 0 {
		switch name {
		case "len", "has", "hasField", "str", "clock", "HashMap", "push", "pop", "insert", "remove", "delete":
			return nil, name
		}
	}
	if a.constructor(name) {
		return a.named[name+".init"], ""
	}
	return a.named[name], ""
}

func mutatingBuiltin(name string) bool {
	switch name {
	case "push", "pop", "insert", "remove", "delete":
		return true
	}
	return false
}

func (a *mutationAnalysis) resolve(c *mutationCall) []mutationFact {
	unknown := func(reason string) []mutationFact {
		return []mutationFact{{origin: c.span, unknown: reason}}
	}
	f, builtin := a.target(c)
	var facts []mutationFact
	if c.method != "" {
		// Instance fields may shadow methods even on a known class.
		facts = unknown("dynamic dispatch")
	} else if builtin != "" {
		if !mutatingBuiltin(builtin) {
			return nil
		}
		if len(c.args) == 0 || c.args[0].name == "" {
			return unknown("unresolved mutation target")
		}
		return []mutationFact{{ref: c.args[0], argument: 1, origin: c.span}}
	}
	if f == nil {
		if c.method != "" {
			return facts
		}
		return unknown("unresolved call")
	}
	if f.visiting {
		return unknown("recursive call")
	}
	a.summarize(f)
	for _, fact := range f.facts {
		if len(facts) >= 256 {
			// Distinct field paths can grow exponentially across a fan-out of calls.
			return append(facts, unknown("mutation path limit")...)
		}
		fact.indirect = true
		r := fact.ref
		if fact.unknown == "" && !r.global {
			var actual mutationRef
			if r.receiver {
				if c.method == "" {
					if !fact.directStore() {
						facts = append(facts, unknown("nested initializer write")...)
					}
					continue
				}
				actual = c.callee
			} else if r.parameter > 0 && r.parameter <= len(c.args) {
				actual = c.args[r.parameter-1]
				fact.argument = r.parameter
			}
			if actual.name == "" || actual.fresh && r.path != "" && !fact.directStore() {
				fact.unknown = "unresolved mutation target"
				fact.ref = mutationRef{}
			} else {
				actual.path += r.path
				actual.alias = actual.alias || r.alias
				fact.ref = actual
			}
		}
		facts = append(facts, fact)
	}
	return facts
}

// The caller and the resolved target use the same slot numbers. A declaration
// requires a grant even when the current body never exercises that permission.
func permissionMismatch(name string, required, granted []int, strict bool) (int, string) {
	if slices.Equal(required, granted) {
		return 0, ""
	}
	for _, slot := range required {
		if !slices.Contains(granted, slot) {
			if slot == 0 {
				return slot, fmt.Sprintf("Method '%s' requires 'mut' before the receiver.", name)
			}
			return slot, fmt.Sprintf("Argument %d of '%s' requires 'mut'.", slot, name)
		}
	}
	if strict {
		for _, slot := range granted {
			if !slices.Contains(required, slot) {
				if slot == 0 {
					return slot, fmt.Sprintf("'%s' does not require a mutable receiver. Remove 'mut'.", name)
				}
				return slot, fmt.Sprintf("Argument %d of '%s' is read-only. Remove 'mut'.", slot, name)
			}
		}
	}
	return 0, ""
}

func (a *mutationAnalysis) checkCall(c *mutationCall, strict bool) (int, string) {
	f, builtin := a.target(c)
	if f == nil {
		if !strict || builtin == "" {
			return 0, "" // Dynamic targets are checked at entry.
		}
		var required []int
		if mutatingBuiltin(builtin) {
			required = []int{1}
		}
		return permissionMismatch(builtin, required, c.grants, strict)
	}
	name, required := c.callee.name, f.mutable
	if c.method != "" {
		if a.definitions[c.class] != 1 || a.fields["."+c.method] || a.fields["[]"] {
			return 0, "" // A field may shadow this method.
		}
		name = c.method
		if strict && name == "init" {
			required = append([]int{0}, required...)
		}
	}
	return permissionMismatch(name, required, c.grants, strict)
}

func (p *parser) checkMutationPermissions() {
	a := p.effects
	strict := p.vm.Strict
	report := func(span sourceSpan, message string) {
		p.ruleError(Token{Type: TokenIdentifier, Lexeme: p.scanner.Source[span.start:span.end], sourceSpan: span}, message)
	}
	for _, f := range a.functions {
		if strict {
			a.summarize(f)
		}
		check := func(r mutationRef, span sourceSpan) {
			switch {
			case r.name == "":
				report(span, "Can't verify mutation permission: unresolved mutation target.")
			case r.parameter > 0 && !slices.Contains(f.mutable, r.parameter):
				report(span, fmt.Sprintf("'%s' modifies its parameter '%s'. Declare 'mut %s' to allow modification.", f.name, r.name, r.name))
			case r.receiver && !slices.Contains(f.mutable, 0):
				_, method, _ := strings.Cut(f.name, ".")
				if method == "init" {
					report(span, "Only direct initialization of 'this' is allowed without receiver permission.")
				} else {
					report(span, fmt.Sprintf("'%s' modifies its receiver 'this'. Declare 'mut %s' to allow modification.", f.name, method))
				}
			}
		}
		for _, fact := range f.writes {
			if !strict || fact.ref.receiver && strings.HasSuffix(f.name, ".init") && fact.directStore() {
				continue
			}
			if fact.unknown != "" {
				report(fact.origin, "Can't verify mutation permission: "+fact.unknown+".")
			} else {
				check(fact.ref, fact.origin)
			}
		}
		for _, c := range f.calls {
			if slot, message := a.checkCall(c, strict); message != "" {
				if slot > 0 && slot <= len(c.starts) {
					p.ruleError(c.starts[slot-1], message)
				} else {
					report(c.span, message)
				}
			}
			if !strict {
				continue
			}
			// Recursion and dynamic dispatch may hide effects, but the signature
			// is checked at entry. The caller must still own every grant.
			for _, slot := range c.grants {
				if slot == 0 {
					r := a.resolveRef(c.callee)
					if r.fresh && r.path != "" && c.method != "" {
						r = mutationRef{} // A saved method binds the root; a field may be borrowed.
					}
					check(r, c.span)
				} else {
					check(c.args[slot-1], c.starts[slot-1].sourceSpan)
				}
			}
			for _, fact := range c.facts {
				if fact.unknown == "mutation path limit" || fact.unknown != "" && fact.argument > 0 && c.args[fact.argument-1].fresh {
					report(c.span, "Can't verify mutation permission: "+fact.unknown+".")
					break
				}
			}
		}
	}
}

// A callback or delegate can reach a caller's argument through another object.
// Check active bindings at the write, allowing the same object to be passed in
// both read-only and explicitly mutable positions of a single call.
func (vm *VM) readOnlyBorrow(target Value) bool {
	if target.ref == nil {
		return false
	}
	for _, frame := range vm.frames[1:] {
		fn := frame.function
		args := frame.originalArgs
		if args == nil {
			args = vm.Stack[frame.base:frame.floor]
		}
		borrowed := false
		for i, arg := range args {
			if arg.ref != target.ref {
				continue
			}
			if i == 0 && fn.initializer || slices.Contains(fn.mutable, i) {
				borrowed = false
				break
			}
			borrowed = true
		}
		if borrowed {
			return true
		}
	}
	return false
}

type effectLocation struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type effectInfo struct {
	Kind      string         `json:"kind"`
	Certainty string         `json:"certainty"`
	Target    string         `json:"target,omitempty"`
	Path      string         `json:"path,omitempty"`
	Parameter int            `json:"parameter,omitempty"`
	Argument  int            `json:"argument,omitempty"`
	Receiver  bool           `json:"receiver,omitempty"`
	Alias     bool           `json:"alias,omitempty"`
	Indirect  bool           `json:"indirect,omitempty"`
	Reason    string         `json:"reason,omitempty"`
	Origin    effectLocation `json:"origin"`
}

type explanation struct {
	Expression string         `json:"expression"`
	Location   effectLocation `json:"location"`
	Effects    []effectInfo   `json:"effects"`
	Declared   []int          `json:"declaredMut,omitempty"`
	Granted    []int          `json:"grantedMut,omitempty"`
}

func (a *mutationAnalysis) explanations(source *sourceFile) []explanation {
	location := func(span sourceSpan) effectLocation {
		l := source.location(span)
		return effectLocation{l.file, l.line, l.column}
	}
	entries := []explanation{}
	add := func(span sourceSpan, expression string, facts []mutationFact, call bool, positions []int) {
		e := explanation{Expression: expression, Location: location(span), Effects: []effectInfo{}}
		if call {
			e.Granted = positions
		} else {
			e.Declared = positions
		}
		for _, fact := range facts {
			r := fact.ref
			info := effectInfo{
				Kind: "mutation", Certainty: "possible", Target: r.name, Path: r.path,
				Parameter: r.parameter, Argument: fact.argument, Receiver: r.receiver,
				Alias: r.alias, Indirect: fact.indirect, Origin: location(fact.origin),
			}
			if fact.unknown != "" {
				info.Kind, info.Certainty, info.Reason = "unknown", "unknown", fact.unknown
			} else if !call && !fact.indirect {
				info.Certainty = "established"
			}
			e.Effects = append(e.Effects, info)
		}
		entries = append(entries, e)
	}
	for _, f := range a.functions {
		a.summarize(f)
		if f.name != "" {
			add(f.span, f.name, f.facts, false, f.mutable)
		}
		for _, c := range f.calls {
			add(c.span, source.text[c.span.start:c.span.end], c.facts, true, c.grants)
		}
	}
	slices.SortStableFunc(entries, func(x, y explanation) int {
		return cmp.Or(cmp.Compare(x.Location.Line, y.Location.Line), cmp.Compare(x.Location.Column, y.Location.Column))
	})
	return entries
}

// printMutationExplanations is shared by the CLI and the WASM playground.
func printMutationExplanations(path string, entries []explanation) {
	if len(entries) == 0 {
		fmt.Println("No calls or functions here.")
	}
	for _, e := range entries {
		fmt.Printf("%s:%d:%d  %s\n", path, e.Location.Line, e.Location.Column, e.Expression)
		positions, action := e.Declared, "Requires"
		if len(e.Granted) != 0 {
			positions, action = e.Granted, "Grants"
		}
		for _, slot := range positions {
			if slot == 0 {
				fmt.Printf("  %s mut for the receiver.\n", action)
			} else {
				fmt.Printf("  %s mut for argument %d.\n", action, slot)
			}
		}
		if len(e.Effects) == 0 {
			fmt.Println("  No mutation detected.")
		}
		for _, effect := range e.Effects {
			if effect.Kind == "unknown" {
				fmt.Printf("  Unknown effects: %s", effect.Reason)
			} else {
				fmt.Printf("  May modify %s%s", effect.Target, strings.TrimSuffix(effect.Path, "[]"))
			}
			fmt.Printf(" (%s:%d:%d)\n", effect.Origin.File, effect.Origin.Line, effect.Origin.Column)
		}
	}
}
