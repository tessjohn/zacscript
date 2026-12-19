package main

import (
	"cmp"
	"slices"
	"strings"
)

// Parameter numbers follow compiler slots: 1..arity, with this in slot 0.
// A path describes access through a root, not a new binding for the field.
type mutationRef struct {
	name, path                     string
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
	args          []mutationRef
	facts         []mutationFact
}

type mutationFunction struct {
	name           string
	span           sourceSpan
	locals         map[int]mutationRef
	calls          []*mutationCall
	facts          []mutationFact
	visiting, done bool
}

type mutationAnalysis struct {
	current     *mutationFunction
	functions   []*mutationFunction
	named       map[string]*mutationFunction
	definitions map[string]int // Only a single, never rebound declaration can resolve by name.
	// The Pratt parser passes the same starting offset through a chain of
	// property reads, subscripts and calls. Nested arguments have unique starts.
	refs map[int]mutationRef
}

func newMutationAnalysis() *mutationAnalysis {
	script := &mutationFunction{locals: make(map[int]mutationRef)}
	return &mutationAnalysis{current: script, functions: []*mutationFunction{script},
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
	if r.fresh && r.name == "" {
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
			a.current.facts = append(a.current.facts, mutationFact{origin: name.sourceSpan, unknown: "global reassignment"})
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
	if r.fresh {
		delete(a.refs, start)
		return
	}
	r.path += field
	a.refs[start] = r
}

func (a *mutationAnalysis) write(span sourceSpan, field string) {
	r := a.refs[span.start]
	delete(a.refs, span.start)
	if r.fresh {
		return
	}
	r.path += field
	fact := mutationFact{ref: r, origin: span, store: true}
	if r.name == "" {
		fact = mutationFact{origin: span, unknown: "unresolved write target"}
	}
	a.current.facts = append(a.current.facts, fact)
}

func (a *mutationAnalysis) call(span sourceSpan, starts []Token, class, method string) {
	c := &mutationCall{span: span, callee: a.refs[span.start], class: class, method: method}
	for _, start := range starts {
		r := a.refs[start.start]
		if r.fresh && r.name == "" {
			r.name = "list literal"
		}
		c.args = append(c.args, r)
	}
	a.current.calls = append(a.current.calls, c)
	delete(a.refs, span.start)
}

func (a *mutationAnalysis) summarize(f *mutationFunction) {
	if f.done {
		return
	}
	f.visiting = true
	seen := make(map[mutationFact]bool)
	for _, c := range f.calls {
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

func (a *mutationAnalysis) resolve(c *mutationCall) []mutationFact {
	unknown := func(reason string) []mutationFact {
		return []mutationFact{{origin: c.span, unknown: reason}}
	}
	name := c.callee.name
	var facts []mutationFact
	if c.method != "" {
		// Instance fields may shadow methods even on a known class.
		name = c.class + "." + c.method
		facts = unknown("dynamic dispatch")
	} else if !c.callee.global || c.callee.path != "" || c.callee.alias || a.definitions[name] > 1 {
		return unknown("unresolved call")
	} else if a.definitions[name] == 0 {
		switch name {
		case "len", "has", "hasField", "str", "clock", "HashMap":
			return nil
		case "push", "pop", "insert", "remove", "delete":
			if len(c.args) == 0 || c.args[0].name == "" {
				return unknown("unresolved mutation target")
			}
			return []mutationFact{{ref: c.args[0], argument: 1, origin: c.span}}
		}
	}
	f := a.named[name]
	constructor := f == nil && c.method == "" && a.named[name+".init"] != nil
	if constructor {
		f = a.named[name+".init"]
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
				if constructor {
					if !fact.store || strings.Count(r.path, ".") > 1 || strings.Contains(r.path, "[]") {
						facts = append(facts, unknown("nested initializer write")...)
					}
					continue
				}
				actual = c.callee
			} else if r.parameter > 0 && r.parameter <= len(c.args) {
				actual = c.args[r.parameter-1]
				fact.argument = r.parameter
			}
			if actual.name == "" || actual.fresh && r.path != "" && !(fact.store && r.path == "[]") {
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

type mutationReport struct {
	SchemaVersion int           `json:"schemaVersion"`
	Entries       []explanation `json:"entries"`
}

type explanation struct {
	Expression string         `json:"expression"`
	Location   effectLocation `json:"location"`
	Effects    []effectInfo   `json:"effects"`
}

func (a *mutationAnalysis) explanations(source *sourceFile) []explanation {
	location := func(span sourceSpan) effectLocation {
		l := source.location(span)
		return effectLocation{l.file, l.line, l.column}
	}
	entries := []explanation{}
	add := func(span sourceSpan, expression string, facts []mutationFact, call bool) {
		e := explanation{expression, location(span), []effectInfo{}}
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
			add(f.span, f.name, f.facts, false)
		}
		for _, c := range f.calls {
			add(c.span, source.text[c.span.start:c.span.end], c.facts, true)
		}
	}
	slices.SortStableFunc(entries, func(x, y explanation) int {
		return cmp.Or(cmp.Compare(x.Location.Line, y.Location.Line), cmp.Compare(x.Location.Column, y.Location.Column))
	})
	return entries
}
