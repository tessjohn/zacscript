// How fast can a Go bytecode interpreter run Zacscript's loop?
//   while (i < n) { total = total + i; i = i + 1; }
// Every variant keeps dynamic type checks on each arithmetic operation.
// Run from benchmarks/models: go run ./ceiling 20000000
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
	"unsafe"
)

type Value struct { // 24-byte tagged union
	kind   uint8
	number float64
	ptr    unsafe.Pointer
}

const (
	nilK uint8 = iota
	numK
	boolK
)

// ---- A: stack VM, same 16 instructions as Zacscript, tuned: fixed stack, sp in a local,
// in-place arithmetic, no zeroing on pop.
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

var stackCode = []byte{
	getLocal, 2, constant, 0, less, jumpIfFalse, 26, pop,
	getLocal, 1, getLocal, 2, add, setLocal, 1, pop,
	getLocal, 2, constant, 1, add, setLocal, 2, pop,
	loop, 0,
}

func stackVM(n float64) float64 {
	consts := [2]Value{{kind: numK, number: n}, {kind: numK, number: 1}}
	var stack [256]Value
	stack[1] = Value{kind: numK}
	stack[2] = Value{kind: numK}
	sp := 3
	code := stackCode
	for ip := 0; ip < len(code); {
		op := code[ip]
		switch op {
		case getLocal:
			stack[sp] = stack[code[ip+1]]
			sp++
			ip += 2
		case constant:
			stack[sp] = consts[code[ip+1]&1]
			sp++
			ip += 2
		case setLocal:
			stack[code[ip+1]] = stack[sp-1]
			ip += 2
		case pop:
			sp--
			ip++
		case add:
			l, r := &stack[sp-2], &stack[sp-1]
			if l.kind != numK || r.kind != numK {
				panic("operands must be numbers")
			}
			l.number += r.number
			sp--
			ip++
		case less:
			l, r := &stack[sp-2], &stack[sp-1]
			if l.kind != numK || r.kind != numK {
				panic("operands must be numbers")
			}
			b := 0.0
			if l.number < r.number {
				b = 1
			}
			*l = Value{kind: boolK, number: b}
			sp--
			ip++
		case jumpIfFalse:
			if t := stack[sp-1]; t.kind == nilK || (t.kind == boolK && t.number == 0) {
				ip = int(code[ip+1])
			} else {
				ip += 2
			}
		case loop:
			ip = int(code[ip+1])
		}
	}
	return stack[1].number
}

// ---- B: register VM, as Lua compiles the same loop: 4 instructions per iteration.
// Instruction: op | a<<8 | b<<16 | c<<24 (b/c with high bit = constant).
const (
	opLtJump = iota // if !(R[a] < RK[b]) jump to c
	opAdd           // R[a] = R[b] + RK[c]
	opJump          // jump to a
)

func rk(r []Value, k []Value, x uint32) *Value {
	if x&0x80 != 0 {
		return &k[x&0x7f]
	}
	return &r[x]
}

func registerVM(n float64) float64 {
	k := []Value{{kind: numK, number: n}, {kind: numK, number: 1}}
	r := make([]Value, 8)
	r[1] = Value{kind: numK} // total
	r[2] = Value{kind: numK} // i
	code := []uint32{
		opLtJump | 2<<8 | 0x80<<16 | 4<<24,
		opAdd | 1<<8 | 1<<16 | 2<<24,
		opAdd | 2<<8 | 2<<16 | (0x80|1)<<24,
		opJump | 0<<8,
	}
	for pc := 0; pc < len(code); {
		ins := code[pc]
		a, b, c := ins>>8&0xff, ins>>16&0xff, ins>>24
		switch ins & 0xff {
		case opLtJump:
			l, rr := &r[a], rk(r, k, b)
			if l.kind != numK || rr.kind != numK {
				panic("operands must be numbers")
			}
			if l.number < rr.number {
				pc++
			} else {
				pc = int(c)
			}
		case opAdd:
			l, rr := rk(r, k, b), rk(r, k, c)
			if l.kind != numK || rr.kind != numK {
				panic("operands must be numbers")
			}
			r[a] = Value{kind: numK, number: l.number + rr.number}
			pc++
		case opJump:
			pc = int(a)
		}
	}
	return r[1].number
}

func main() {
	n := 20_000_000.0
	if len(os.Args) > 1 {
		n, _ = strconv.ParseFloat(os.Args[1], 64)
	}
	for _, v := range []struct {
		name string
		fn   func(float64) float64
	}{{"tuned stack VM, 24 B value, 16 ops", stackVM}, {"register VM, 24 B value, 4 ops", registerVM}} {
		best := time.Duration(1 << 62)
		var total float64
		for range 3 {
			s := time.Now()
			total = v.fn(n)
			best = min(best, time.Since(s))
		}
		fmt.Printf("%-36s %6.1f ns/iteration  total=%.0f\n", v.name, float64(best.Nanoseconds())/n, total)
	}
}
