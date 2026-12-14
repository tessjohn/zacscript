package main

import (
	"strconv"
	"testing"
)

// Use -benchtime=1x for individual pauses rather than averages over cycles.
func BenchmarkStringGC(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		var vm VM
		for i := range 4096 {
			v := vm.intern("record-"+strconv.Itoa(i), false)
			if i%4 == 0 {
				vm.push(v)
			}
		}
		if vm.strings.count != 4096 {
			b.Fatal("unexpected collection during setup")
		}
		b.StartTimer()
		vm.collectGarbage()
		b.StopTimer()
		if vm.strings.count != 1024 {
			b.Fatalf("got %d survivors, want 1024", vm.strings.count)
		}
		for _, root := range vm.Stack[:vm.StackTop] {
			entry := vm.strings.lookup(root, root.asString().hash)
			if entry == nil || entry.key != root {
				b.Fatal("lost live string")
			}
		}
		b.StartTimer()
	}
}
