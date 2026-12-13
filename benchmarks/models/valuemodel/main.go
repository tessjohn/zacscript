// Model: the same 16-instruction loop Zacscript compiles for
//   while (i < n) { total = total + i; i = i + 1; }
// run by one tiny stack VM in which only the Value layout changes.
// Push and pop copy Zacscript's style: append on push, zero the slot on pop.
// Run from benchmarks/models: go run ./valuemodel 20000000
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"time"
	"unsafe"
)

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

// Same instruction sequence as `zac -trace` shows for the loop; jump operands are absolute.
var code = []byte{
	getLocal, 2, constant, 0, less, jumpIfFalse, 26, pop, // 0..7
	getLocal, 1, getLocal, 2, add, setLocal, 1, pop, // 8..15
	getLocal, 2, constant, 1, add, setLocal, 2, pop, // 16..23
	loop, 0, // 24..25
}

type obj struct{ s string }

// Value72 mirrors Zacscript's Value: seven typed pointers, a float and three small fields.
type Value72 struct {
	a, b, c, d, e, f, g *obj
	number              float64
	kind                uint8
	boolean             bool
	native              uint8
}

// Value24 is a tagged union: a tag, a number and one object pointer.
type Value24 struct {
	kind   uint8
	number float64
	ptr    *obj
}

// Value8 is NaN boxing; this model only needs numbers and booleans.
type Value8 uint64

const (
	numKind  = 1
	boolKind = 2
	qnan     = 0x7ffc000000000000
	trueV    = Value8(qnan | 3)
	falseV   = Value8(qnan | 2)
)

type value interface{ Value72 | Value24 | Value8 }

type ops[V value] struct {
	num   func(float64) V
	get   func(V) float64
	isNum func(V) bool
	boo   func(bool) V
	falsy func(V) bool
}

var ops72 = ops[Value72]{
	num:   func(f float64) Value72 { return Value72{number: f, kind: numKind} },
	get:   func(v Value72) float64 { return v.number },
	isNum: func(v Value72) bool { return v.kind == numKind },
	boo:   func(b bool) Value72 { return Value72{boolean: b, kind: boolKind} },
	falsy: func(v Value72) bool { return v.kind == boolKind && !v.boolean },
}

var ops24 = ops[Value24]{
	num:   func(f float64) Value24 { return Value24{number: f, kind: numKind} },
	get:   func(v Value24) float64 { return v.number },
	isNum: func(v Value24) bool { return v.kind == numKind },
	boo: func(b bool) Value24 {
		if b {
			return Value24{kind: boolKind, number: 1}
		}
		return Value24{kind: boolKind}
	},
	falsy: func(v Value24) bool { return v.kind == boolKind && v.number == 0 },
}

var ops8 = ops[Value8]{
	num:   func(f float64) Value8 { return Value8(math.Float64bits(f)) },
	get:   func(v Value8) float64 { return math.Float64frombits(uint64(v)) },
	isNum: func(v Value8) bool { return uint64(v)&qnan != qnan },
	boo: func(b bool) Value8 {
		if b {
			return trueV
		}
		return falseV
	},
	falsy: func(v Value8) bool { return v == falseV },
}

func run[V value](o ops[V], n float64) (float64, time.Duration) {
	consts := []V{o.num(n), o.num(1)}
	stack := []V{o.num(0), o.num(0), o.num(0)} // callee slot, total, i
	push := func(v V) { stack = append(stack, v) }
	popv := func() V {
		var zero V
		v := stack[len(stack)-1]
		stack[len(stack)-1] = zero
		stack = stack[:len(stack)-1]
		return v
	}
	start := time.Now()
	for ip := 0; ip < len(code); {
		op := code[ip]
		ip++
		switch op {
		case getLocal:
			push(stack[code[ip]])
			ip++
		case constant:
			push(consts[code[ip]])
			ip++
		case setLocal:
			stack[code[ip]] = stack[len(stack)-1]
			ip++
		case pop:
			popv()
		case less, add:
			r, l := popv(), popv()
			if !o.isNum(l) || !o.isNum(r) {
				panic("operands must be numbers")
			}
			if op == less {
				push(o.boo(o.get(l) < o.get(r)))
			} else {
				push(o.num(o.get(l) + o.get(r)))
			}
		case jumpIfFalse:
			if o.falsy(stack[len(stack)-1]) {
				ip = int(code[ip])
			} else {
				ip++
			}
		case loop:
			ip = int(code[ip])
		}
	}
	return o.get(stack[1]), time.Since(start)
}

func main() {
	n := 20_000_000.0
	if len(os.Args) > 1 {
		n, _ = strconv.ParseFloat(os.Args[1], 64)
	}
	report := func(name string, size uintptr, total float64, d time.Duration) {
		fmt.Printf("%-24s %3d B  %7.1f ns/iteration  total=%.0f\n", name, size, float64(d.Nanoseconds())/n, total)
	}
	t, d := run(ops72, n)
	report("72-byte struct (today)", unsafe.Sizeof(Value72{}), t, d)
	t, d = run(ops24, n)
	report("24-byte tagged union", unsafe.Sizeof(Value24{}), t, d)
	t, d = run(ops8, n)
	report("8-byte NaN box", unsafe.Sizeof(Value8(0)), t, d)
}
