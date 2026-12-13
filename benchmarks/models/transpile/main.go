// What compiling Zacscript to Go source could achieve, written by hand the way a
// compiler would emit it. "dynamic" keeps Zacscript's semantics for untyped code:
// every value is a tagged Value and every + and < checks types at run time.
// "typed" is what `fun run(n: num): num` allows: plain float64.
// Run from benchmarks/models: go run ./transpile
package main

import (
	"errors"
	"fmt"
	"time"
	"unsafe"
)

type Value struct {
	kind   uint8
	number float64
	ptr    unsafe.Pointer
}

const (
	nilK uint8 = iota
	numK
	boolK
)

var errType = errors.New("Operands must be numbers.")

func add(a, b Value) (Value, error) {
	if a.kind != numK || b.kind != numK {
		return Value{}, errType
	}
	return Value{kind: numK, number: a.number + b.number}, nil
}

func less(a, b Value) (Value, error) {
	if a.kind != numK || b.kind != numK {
		return Value{}, errType
	}
	if a.number < b.number {
		return Value{kind: boolK, number: 1}, nil
	}
	return Value{kind: boolK}, nil
}

func truthy(v Value) bool { return !(v.kind == nilK || (v.kind == boolK && v.number == 0)) }

// fun run(n) { var total = 0; var i = 0; while (i < n) { total = total + i; i = i + 1; } return total; }
func runDynamic(n Value) (Value, error) {
	total, i := Value{kind: numK}, Value{kind: numK}
	for {
		c, err := less(i, n)
		if err != nil {
			return Value{}, err
		}
		if !truthy(c) {
			break
		}
		if total, err = add(total, i); err != nil {
			return Value{}, err
		}
		if i, err = add(i, Value{kind: numK, number: 1}); err != nil {
			return Value{}, err
		}
	}
	return total, nil
}

// fun run(n: num): num { ... }
func runTyped(n float64) float64 {
	total, i := 0.0, 0.0
	for i < n {
		total += i
		i++
	}
	return total
}

var depth int

const maxDepth = 64

// fun fib(n) { if (n < 2) return n; return fib(n - 1) + fib(n - 2); }
func fibDynamic(n Value) (Value, error) {
	if depth == maxDepth {
		return Value{}, errors.New("Stack overflow.")
	}
	depth++
	defer func() { depth-- }()
	c, err := less(n, Value{kind: numK, number: 2})
	if err != nil {
		return Value{}, err
	}
	if truthy(c) {
		return n, nil
	}
	a, err := add(n, Value{kind: numK, number: -1})
	if err != nil {
		return Value{}, err
	}
	x, err := fibDynamic(a)
	if err != nil {
		return Value{}, err
	}
	b, err := add(n, Value{kind: numK, number: -2})
	if err != nil {
		return Value{}, err
	}
	y, err := fibDynamic(b)
	if err != nil {
		return Value{}, err
	}
	return add(x, y)
}

// fun fib(n: num): num { ... }
func fibTyped(n float64) float64 {
	if n < 2 {
		return n
	}
	return fibTyped(n-1) + fibTyped(n-2)
}

func best(f func() float64) (float64, time.Duration) {
	d := time.Duration(1 << 62)
	var r float64
	for range 5 {
		s := time.Now()
		r = f()
		d = min(d, time.Since(s))
	}
	return r, d
}

func main() {
	const n = 20_000_000
	r, d := best(func() float64 { v, _ := runDynamic(Value{kind: numK, number: n}); return v.number })
	fmt.Printf("loop dynamic  %5.2f ns/iteration  %.0f\n", float64(d.Nanoseconds())/n, r)
	r, d = best(func() float64 { return runTyped(n) })
	fmt.Printf("loop typed    %5.2f ns/iteration  %.0f\n", float64(d.Nanoseconds())/n, r)
	r, d = best(func() float64 { v, _ := fibDynamic(Value{kind: numK, number: 30}); return v.number })
	fmt.Printf("fib dynamic   %5d ms  %.0f\n", d.Milliseconds(), r)
	r, d = best(func() float64 { return fibTyped(30) })
	fmt.Printf("fib typed     %5d ms  %.0f\n", d.Milliseconds(), r)
}
