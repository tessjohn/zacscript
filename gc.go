package main

import (
	"math"
	"unsafe"
)

const initialGCThreshold = 1024 * 1024

func (vm *VM) intern(text string, borrowed bool) Value {
	return vm.internString(ObjString{text: text, hash: hashString(text)}, borrowed)
}

func (vm *VM) concatenate(left, right *ObjString) Value {
	// FNV-1a can resume at the end of the already hashed prefix.
	return vm.internString(ObjString{text: left.text + right.text, hash: extendHash(left.hash, right.text)}, false)
}

// internString is the only VM-owned string allocation point.
func (vm *VM) internString(key ObjString, borrowed bool) Value {
	if vm.concurrent != nil {
		return vm.internConcurrent(key, borrowed)
	}
	if entry := vm.strings.lookup(internedStringValue(&key), key.hash); entry != nil {
		return entry.key
	}
	size := uint64(len(key.text)) + uint64(unsafe.Sizeof(ObjString{}))
	if vm.nextGC == 0 {
		vm.nextGC = initialGCThreshold
	}
	// Subtract instead of adding to avoid overflow in the threshold check.
	if vm.stressGC || vm.stringBytes >= vm.nextGC || size > vm.nextGC-vm.stringBytes {
		vm.collectGarbage()
	}
	value := vm.strings.insertString(key, borrowed)
	vm.stringBytes += size
	return value
}

// markValue marks the VM's canonical string, not a possibly foreign object in
// a caller-owned chunk. Strings have no outgoing language-object references.
func (vm *VM) markValue(value Value) {
	if value.kind == stringKind {
		if entry := vm.strings.lookup(value, value.asString().hash); entry != nil {
			entry.key.asString().marked = true
		}
	}
}

// visitRoots traverses the reachable object graph only on the VM thread,
// including while compiling. The concurrent worker receives string pointers,
// never mutable instances or their field tables. Its snapshot cost therefore
// includes this traversal. Go reclaims functions, chunks, classes and instances.
func (vm *VM) visitRoots(visit func(Value)) {
	var pending []Value
	var seenInstances map[*ObjInstance]bool
	var seenFunctions map[*ObjFunction]bool
	var seenClasses map[*ObjClass]bool
	var seenMaps map[*ObjHashMap]bool
	var seenLists map[*ObjList]bool
	visitRoot := func(value Value) {
		visit(value)
		switch value.kind {
		case listKind:
			if seenLists == nil {
				seenLists = make(map[*ObjList]bool)
			}
			if value.asList() != nil && !seenLists[value.asList()] {
				seenLists[value.asList()] = true
				pending = append(pending, value)
			}
		case hashMapKind:
			if seenMaps == nil {
				seenMaps = make(map[*ObjHashMap]bool)
			}
			if value.asHashMap() != nil && !seenMaps[value.asHashMap()] {
				seenMaps[value.asHashMap()] = true
				pending = append(pending, value)
			}
		case classKind:
			if seenClasses == nil {
				seenClasses = make(map[*ObjClass]bool)
			}
			if value.asClass() != nil && !seenClasses[value.asClass()] {
				seenClasses[value.asClass()] = true
				pending = append(pending, value)
			}
		case boundMethodKind:
			if value.asBoundMethod() != nil {
				pending = append(pending, value)
			}
		case instanceKind:
			if seenInstances == nil {
				seenInstances = make(map[*ObjInstance]bool)
			}
			if !seenInstances[value.asInstance()] {
				seenInstances[value.asInstance()] = true
				pending = append(pending, value)
			}
		case functionKind:
			if seenFunctions == nil {
				seenFunctions = make(map[*ObjFunction]bool)
			}
			if value.asFunction() != nil && !seenFunctions[value.asFunction()] {
				seenFunctions[value.asFunction()] = true
				pending = append(pending, value)
			}
		}
	}
	for _, value := range vm.Stack[:vm.StackTop] {
		visitRoot(value)
	}
	for _, binding := range vm.globals.bindings {
		if binding.defined {
			visitRoot(binding.value)
		}
	}
	for _, value := range vm.constants { // Later inputs still inline these.
		visitRoot(value)
	}
	for _, chunk := range []*Chunk{vm.Chunk, vm.compiling} {
		if chunk != nil {
			for _, value := range chunk.Constants.Values {
				visitRoot(value)
			}
		}
	}
	for _, call := range vm.deferred {
		for _, value := range call.values {
			visitRoot(value)
		}
	}
	for _, frame := range vm.frames {
		if frame.function != nil {
			visitRoot(Value{kind: functionKind, ref: frame.function})
		} else {
			for _, value := range frame.chunk.Constants.Values {
				visitRoot(value)
			}
		}
	}
	// Use a worklist rather than recursion: user graphs may be deep or cyclic.
	for len(pending) > 0 {
		last := len(pending) - 1
		value := pending[last]
		pending[last] = Value{}
		pending = pending[:last]
		if value.kind == boundMethodKind {
			visitRoot(Value{kind: instanceKind, ref: value.asBoundMethod().receiver})
			visitRoot(Value{kind: functionKind, ref: value.asBoundMethod().method})
			continue
		}
		if value.kind == listKind {
			for _, item := range value.asList().items {
				visitRoot(item)
			}
			continue
		}
		if value.kind == functionKind {
			function := value.asFunction()
			if function.name != nil {
				visit(internedStringValue(function.name))
			}
			for _, constant := range function.chunk.Constants.Values {
				visitRoot(constant)
			}
			for _, captured := range function.captures {
				visitRoot(captured)
			}
			continue
		}
		var table *Table
		if value.kind == hashMapKind {
			table = &value.asHashMap().entries
		} else if value.kind == classKind {
			visit(internedStringValue(value.asClass().name))
			for _, d := range value.asClass().delegates {
				visitRoot(Value{kind: classKind, ref: d.class})
				for class := range d.checked {
					visitRoot(Value{kind: classKind, ref: class})
				}
			}
			table = &value.asClass().methods
		} else {
			instance := value.asInstance()
			visitRoot(Value{kind: classKind, ref: instance.class})
			if info := instance.failure; info != nil {
				if info.cause != nil {
					visitRoot(Value{kind: instanceKind, ref: info.cause})
				}
				for _, failure := range info.cleanup {
					visitRoot(Value{kind: instanceKind, ref: failure})
				}
			}
			for _, field := range instance.fields.slots {
				if field.name != nil {
					visit(internedStringValue(field.name))
					visitRoot(field.value)
				}
			}
			table = &instance.fields.overflow
		}
		for _, entry := range table.entries {
			if entry.state == bucketOccupied {
				visitRoot(entry.key)
				visitRoot(entry.value)
			}
		}
	}
}

func (vm *VM) collectGarbage() {
	if vm.concurrent != nil {
		vm.waitForGC()
		vm.startConcurrentGC()
		vm.waitForGC()
		return
	}
	vm.visitRoots(vm.markValue)

	// The intern table is an allocation inventory, not a root. Remove dead
	// references before letting Go reclaim their physical storage.
	live, removed := 0, false
	vm.stringBytes = 0
	for i := range vm.strings.entries {
		entry := &vm.strings.entries[i]
		if entry.state != bucketOccupied {
			continue
		}
		object := entry.key.asString()
		if !object.marked {
			*entry = Entry{state: bucketDeleted}
			removed = true
			continue
		}
		object.marked = false
		live++
		vm.stringBytes += uint64(len(object.text)) + uint64(unsafe.Sizeof(ObjString{}))
	}
	if live == 0 {
		vm.strings = Table{}
	} else if removed {
		capacity := 8
		for live > capacity-capacity/4 {
			capacity *= 2
		}
		vm.strings.resize(capacity)
	}
	vm.nextGC = nextGCThreshold(vm.stringBytes)
}

func nextGCThreshold(liveBytes uint64) uint64 {
	if liveBytes > math.MaxUint64/2 {
		return math.MaxUint64
	}
	return max(initialGCThreshold, liveBytes*2)
}
