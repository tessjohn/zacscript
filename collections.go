package main

import (
	_ "embed"
	"math"
	"sort"
	"strings"
	"sync"
)

//go:embed collections.zac
var collectionSource string

var collectionOnce sync.Once
var collectionFunctions globalTable

// Compile once in isolation. Library functions use only local slots and
// constants, so user globals cannot replace their primitives or leak across VMs.
func collectionBinding(name string) globalBinding {
	collectionOnce.Do(func() {
		vm := VM{sourcePath: "collections.zac", constants: map[string]Value{
			"isMap":        {kind: nativeKind, native: isMapNative},
			"sorted":       {kind: nativeKind, native: sortedNative},
			"duplicateKey": {kind: nativeKind, native: duplicateKeyNative},
		}}
		for _, builtin := range []string{"push", "has", "HashMap"} {
			vm.constants[builtin] = initialBinding(builtin).value
		}
		if vm.Interpret(collectionSource) != InterpretOK {
			panic("invalid collection library")
		}
		// The prefix prevents recursive built-in lookup during compilation.
		// Expose only the public names in diagnostics and stack traces.
		for i := range vm.globals.bindings {
			b := &vm.globals.bindings[i]
			b.name = strings.TrimPrefix(b.name, "lib_")
			b.value.asFunction().name = vm.intern(b.name, true).asString()
			b.static.signature.name = b.name
		}
		collectionFunctions = vm.globals
	})
	return collectionFunctions.bindings[collectionFunctions.ids["lib_"+name]]
}

func collectionIntrinsic(op nativeFunction, args []Value) (Value, string) {
	switch op {
	case duplicateKeyNative:
		return Value{}, "mapKeys produced a duplicate key."
	case isMapNative:
		if len(args) != 1 || (args[0].kind != listKind && args[0].kind != hashMapKind) {
			return Value{}, "Expected a list or HashMap."
		}
		return BoolValue(args[0].kind == hashMapKind), ""
	}
	if len(args) != 1 || args[0].kind != listKind {
		return Value{}, "Expected sortBy pairs."
	}
	pairs := args[0].asList().items
	for i, pair := range pairs {
		key := pair.asList().items[0]
		if (key.kind != numberKind && key.kind != stringKind) || (key.kind == numberKind && math.IsNaN(key.number)) || (i > 0 && key.kind != pairs[0].asList().items[0].kind) {
			return Value{}, "sortBy keys must be all numbers or all strings."
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		a, b := pairs[i].asList().items[0], pairs[j].asList().items[0]
		if a.kind == stringKind {
			return a.asString().text < b.asString().text
		}
		return a.number < b.number
	})
	for i, pair := range pairs {
		pairs[i] = pair.asList().items[1]
	}
	return args[0], ""
}
