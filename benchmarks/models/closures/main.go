// Can Go remove switch dispatch without generating machine code?
// The same loop, `while (i < n) { total = total + i; i = i + 1; }`, three ways,
// all with a 24-byte value and a type check on every + and <.
// Run from benchmarks/models: go run ./closures
package main

import (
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

type frame struct{ slots [8]Value }

func check(a, b Value) {
	if a.kind != numK || b.kind != numK {
		panic("Operands must be numbers.")
	}
}

// ---- 1. Tuned switch over stack bytecode (the earlier model).
const (
	getLocal byte = iota
	constant
	less
	jumpIfFalse
	pop
	add
	setLocal
	loop
)

func switchVM(n float64) float64 {
	code := []byte{
		getLocal, 2, constant, 0, less, jumpIfFalse, 26, pop,
		getLocal, 1, getLocal, 2, add, setLocal, 1, pop,
		getLocal, 2, constant, 1, add, setLocal, 2, pop, loop, 0,
	}
	consts := [2]Value{{kind: numK, number: n}, {kind: numK, number: 1}}
	var st [64]Value
	st[1], st[2] = Value{kind: numK}, Value{kind: numK}
	sp := 3
	for ip := 0; ip < len(code); {
		switch code[ip] {
		case getLocal:
			st[sp] = st[code[ip+1]]
			sp++
			ip += 2
		case constant:
			st[sp] = consts[code[ip+1]&1]
			sp++
			ip += 2
		case setLocal:
			st[code[ip+1]] = st[sp-1]
			ip += 2
		case pop:
			sp--
			ip++
		case add:
			check(st[sp-2], st[sp-1])
			st[sp-2].number += st[sp-1].number
			sp--
			ip++
		case less:
			check(st[sp-2], st[sp-1])
			b := 0.0
			if st[sp-2].number < st[sp-1].number {
				b = 1
			}
			st[sp-2] = Value{kind: boolK, number: b}
			sp--
			ip++
		case jumpIfFalse:
			if t := st[sp-1]; t.kind == nilK || (t.kind == boolK && t.number == 0) {
				ip = int(code[ip+1])
			} else {
				ip += 2
			}
		case loop:
			ip = int(code[ip+1])
		}
	}
	return st[1].number
}

// ---- 2. Closure compilation: at load time, each expression and statement
// becomes a Go closure with its operands already decoded. Running the program
// calls closures; there is no instruction fetch and no switch.
type expr func(f *frame) Value
type stmt func(f *frame)

func local(slot int) expr          { return func(f *frame) Value { return f.slots[slot] } }
func konst(v Value) expr           { return func(*frame) Value { return v } }
func setLocalS(slot int, e expr) stmt { return func(f *frame) { f.slots[slot] = e(f) } }
func addE(a, b expr) expr {
	return func(f *frame) Value {
		x, y := a(f), b(f)
		check(x, y)
		return Value{kind: numK, number: x.number + y.number}
	}
}
func lessE(a, b expr) expr {
	return func(f *frame) Value {
		x, y := a(f), b(f)
		check(x, y)
		if x.number < y.number {
			return Value{kind: boolK, number: 1}
		}
		return Value{kind: boolK}
	}
}
func block(ss ...stmt) stmt {
	return func(f *frame) {
		for _, s := range ss {
			s(f)
		}
	}
}
func while(cond expr, body stmt) stmt {
	return func(f *frame) {
		for {
			c := cond(f)
			if c.kind == nilK || (c.kind == boolK && c.number == 0) {
				return
			}
			body(f)
		}
	}
}

func closureVM(n float64) float64 {
	one := Value{kind: numK, number: 1}
	program := while(lessE(local(2), konst(Value{kind: numK, number: n})),
		block(setLocalS(1, addE(local(1), local(2))), setLocalS(2, addE(local(2), konst(one)))))
	var f frame
	f.slots[1], f.slots[2] = Value{kind: numK}, Value{kind: numK}
	program(&f)
	return f.slots[1].number
}

// ---- 3. Closures plus specialisation: the compiler sees `local + local`
// and `local + constant` and emits one closure for each pattern.
func addLocals(dst, a, b int) stmt {
	return func(f *frame) {
		x, y := f.slots[a], f.slots[b]
		check(x, y)
		f.slots[dst] = Value{kind: numK, number: x.number + y.number}
	}
}
func addLocalConst(dst, a int, k float64) stmt {
	return func(f *frame) {
		x := f.slots[a]
		if x.kind != numK {
			panic("Operands must be numbers.")
		}
		f.slots[dst] = Value{kind: numK, number: x.number + k}
	}
}
func whileLocalLessConst(a int, k float64, body stmt) stmt {
	return func(f *frame) {
		for {
			x := f.slots[a]
			if x.kind != numK {
				panic("Operands must be numbers.")
			}
			if !(x.number < k) {
				return
			}
			body(f)
		}
	}
}

func specialisedVM(n float64) float64 {
	program := whileLocalLessConst(2, n, block(addLocals(1, 1, 2), addLocalConst(2, 2, 1)))
	var f frame
	f.slots[1], f.slots[2] = Value{kind: numK}, Value{kind: numK}
	program(&f)
	return f.slots[1].number
}

func main() {
	const n = 20_000_000
	for _, v := range []struct {
		name string
		fn   func(float64) float64
	}{{"tuned switch, stack bytecode", switchVM}, {"closures", closureVM}, {"closures + specialised patterns", specialisedVM}} {
		best := time.Duration(1 << 62)
		var r float64
		for range 5 {
			s := time.Now()
			r = v.fn(n)
			best = min(best, time.Since(s))
		}
		fmt.Printf("%-32s %6.2f ns/iteration  %.0f\n", v.name, float64(best.Nanoseconds())/n, r)
	}
}
