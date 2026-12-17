package main

import (
	"maps"
	"slices"
	"strings"
)

// Keep names, never local values or closures. The same unresolved spelling can
// occur in different scopes, including functions called by a later REPL input.
type nameLookup struct {
	name   string
	locals []string
	warned string
}

func (p *parser) rememberLookup(token Token, id int) {
	f := p.chunk.source
	if f.lookups == nil {
		f.lookups = make(map[uint32]nameLookup)
	}
	// Many unresolved uses (including forward calls) can share a scope.
	// Never overwrite a suffix still referenced by an earlier lookup.
	n := 0
	add := func(name string) {
		if len(name) > maxSpellingBytes {
			return
		}
		if n < len(p.lookupScope) && p.lookupScope[n] != name {
			p.lookupScope = slices.Clone(p.lookupScope[:n])
		}
		if n == len(p.lookupScope) {
			p.lookupScope = append(p.lookupScope, strings.Clone(name))
		}
		n++
	}
	for fn := p.functionCompiler; fn != nil; fn = fn.enclosing {
		for _, l := range fn.locals {
			if l.initialized && l.name != "" && (fn == p.functionCompiler || !l.assigned) {
				add(l.name)
			}
		}
		for _, c := range fn.constants {
			add(c.name)
		}
	}
	f.lookups[uint32(token.start)] = nameLookup{name: p.vm.globals.bindings[id].name, locals: p.lookupScope[:n:n]}
}

func (vm *VM) visibleGlobals() map[string]struct{} {
	// Built-ins are interned on first use. Listing them must not create bindings.
	names := make(map[string]struct{})
	for _, name := range []string{"hasField", "delete", "clock", "str", "HashMap", "has", "len", "push", "pop", "insert", "remove", "filter", "map", "reduce", "find", "any", "all", "sortBy", "groupBy", "mapKeys", "mapValues"} {
		names[name] = struct{}{}
	}
	for name := range builtinExceptions {
		names[name] = struct{}{}
	}
	for name := range vm.constants {
		names[name] = struct{}{}
	}
	for _, b := range vm.globals.bindings {
		if b.defined {
			names[b.name] = struct{}{}
		}
	}
	return names
}

func (ref nameLookup) suggestion(names map[string]struct{}) string {
	if len(ref.locals) != 0 {
		names = maps.Clone(names)
		for _, name := range ref.locals {
			names[name] = struct{}{}
		}
	}
	return closestName(ref.name, names)
}

func (vm *VM) nameSuggestion(pc int) string {
	site := vm.Chunk.traceSite(pc)
	if site.source == nil {
		return ""
	}
	ref, ok := site.source.lookups[site.span.start]
	if !ok {
		return ""
	}
	hint := ref.suggestion(vm.visibleGlobals())
	if hint == ref.warned {
		return ""
	}
	return hint
}

func (instance *ObjInstance) propertySuggestion(name string, call bool) string {
	names := make(map[string]struct{})
	for _, method := range instance.class.methodNames() {
		if instance.availableMethod(method, call) {
			names[method] = struct{}{}
		}
	}
	add := func(field string, value Value) {
		if call && !value.callable() {
			return
		}
		// Dynamic fields can contain arbitrary text, not just identifiers.
		s := NewScanner(field)
		if token := s.ScanToken(); token.Type == TokenIdentifier && token.Lexeme == field {
			names[field] = struct{}{}
		}
	}
	for _, slot := range instance.fields.slots {
		if slot.name != nil {
			add(slot.name.text, slot.value)
		}
	}
	for _, entry := range instance.fields.overflow.entries {
		if entry.state == bucketOccupied {
			add(entry.key.asString().text, entry.value)
		}
	}
	return closestName(name, names)
}

func (v Value) callable() bool {
	return v.kind == classKind || v.kind == functionKind || v.kind == boundMethodKind || v.kind == nativeKind
}

// A delegate can be replaced, or have a field shadow the promised method.
// Follow the same path as invoke without calling user code.
func (instance *ObjInstance) availableMethod(name string, call bool) bool {
	key := StringValue(name)
	for {
		if field, ok := instance.fields.Get(key); ok {
			return !call || field.callable()
		}
		r := instance.class.resolve(name)
		if r.depth <= 0 {
			return r.depth == 0
		}
		if len(r.paths) > 1 {
			return false
		}
		part, ok := instance.fields.Get(StringValue(instance.class.delegates[r.delegate].field))
		if !ok {
			return false
		}
		instance = part.asInstance()
	}
}
