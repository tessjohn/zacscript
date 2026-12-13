// What an integer type and declared fields would buy.
// Run from benchmarks/models: go run ./types
package main

import (
	"fmt"
	"math"
	"runtime"
	"time"
	"unsafe"
)

type Value struct { // the proposed 24-byte value
	kind   uint8
	number float64
	ptr    unsafe.Pointer
}

const numK = 1

var sinkF float64
var sinkI int64
var keep any

func timeit(name string, n int, f func()) {
	runtime.GC()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	best := time.Duration(1 << 62)
	for range 5 {
		s := time.Now()
		f()
		best = min(best, time.Since(s))
	}
	runtime.ReadMemStats(&b)
	fmt.Printf("%-44s %7.2f ns/op  %6.0f B/op\n", name, float64(best.Nanoseconds())/float64(n),
		float64(b.TotalAlloc-a.TotalAlloc)/5/float64(n))
}

// ---- Integers
// Zacscript's list index today: a float that must be checked as a whole number.
func floatIndex(items []Value, key float64) (Value, bool) {
	if key != math.Trunc(key) || key < 0 || key >= float64(len(items)) {
		return Value{}, false
	}
	return items[int(key)], true
}

func intIndex(items []Value, key int) (Value, bool) {
	if uint(key) >= uint(len(items)) {
		return Value{}, false
	}
	return items[key], true
}

// ---- Fields
// Today: every instance owns a hash table keyed by field name (modelled with Go's map).
type instanceTable struct{ fields map[string]Value }

// Declared fields, interpreter: the compiler turns p.x into slot 0.
type instanceSlots struct{ fields [2]Value }

// Declared and typed fields, compiled to Go: class Point { x: num; y: num; }
type Point struct{ x, y float64 }

func main() {
	const n = 20_000_000
	timeit("loop sum, float64 counter (today)", n, func() {
		t, i := 0.0, 0.0
		for i < n {
			t += i
			i++
		}
		sinkF = t
	})
	timeit("loop sum, int64 counter", n, func() {
		var t, i int64
		for i < n {
			t += i
			i++
		}
		sinkI = t
	})
	items := make([]Value, 1000)
	for i := range items {
		items[i] = Value{kind: numK, number: float64(i)}
	}
	const reads = 20_000_000
	timeit("list read xs[i], float index (today)", reads, func() {
		s := 0.0
		for r := 0; r < reads; r++ {
			v, _ := floatIndex(items, float64(r%1000))
			s += v.number
		}
		sinkF = s
	})
	timeit("list read xs[i], integer index", reads, func() {
		s := 0.0
		for r := 0; r < reads; r++ {
			v, _ := intIndex(items, r%1000)
			s += v.number
		}
		sinkF = s
	})

	const objs = 2_000_000
	timeit("new Point + read 2 fields, hash table (today)", objs, func() {
		t := 0.0
		for i := 0; i < objs; i++ {
			p := &instanceTable{fields: map[string]Value{}}
			p.fields["x"] = Value{kind: numK, number: float64(i)}
			p.fields["y"] = Value{kind: numK, number: 1}
			t += p.fields["x"].number + p.fields["y"].number
			keep = p
		}
		sinkF = t
	})
	timeit("new Point + read 2 fields, declared slots", objs, func() {
		t := 0.0
		for i := 0; i < objs; i++ {
			p := &instanceSlots{}
			p.fields[0] = Value{kind: numK, number: float64(i)}
			p.fields[1] = Value{kind: numK, number: 1}
			t += p.fields[0].number + p.fields[1].number
			keep = p
		}
		sinkF = t
	})
	timeit("new Point + read 2 fields, typed struct", objs, func() {
		t := 0.0
		for i := 0; i < objs; i++ {
			p := &Point{x: float64(i), y: 1}
			t += p.x + p.y
			keep = p
		}
		sinkF = t
	})
}
