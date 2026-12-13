// Memory for 1M number keys -> number values, the workload of bench/map.zac.
// live = heap still in use after the map is built and a GC runs.
// allocated = every byte allocated while building, including tables discarded on growth.
// Peak memory: run under /usr/bin/time -f %M.
// Run from benchmarks/models: go run ./mapmem <mode>, with mode one of
// today, compact, go-int, go-float, go-any, go-value24, go-value72
package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"time"
	"unsafe"
)

const n = 1_000_000

type obj struct{ s string }

// Value72 mirrors Zacscript's Value.
type Value72 struct {
	a, b, c, d, e, f, g *obj
	number              float64
	kind                uint8
	boolean             bool
	native              uint8
}

// Value24: a tag, a number and one pointer, all GC-visible.
type Value24 struct {
	kind   uint8
	number float64
	ptr    *obj
}

// ---- Zacscript's current table, copied: AoS entries, 3/4 load, modulo, rehash everything on growth.
type Entry152 struct {
	key, value Value72
	hash       uint32
	state      uint8
}

type today struct {
	count   int
	entries []Entry152
}

func fnv(f float64) uint32 {
	h := uint32(2166136261)
	w := math.Float64bits(f)
	for range 8 {
		h ^= uint32(byte(w))
		w >>= 8
		h *= 16777619
	}
	return h ^ (h >> 16)
}

func (t *today) find(es []Entry152, k Value72, h uint32) *Entry152 {
	i := int(uint64(h) % uint64(len(es)))
	for {
		e := &es[i]
		if e.state == 0 || (e.state == 1 && e.hash == h && e.key == k) {
			return e
		}
		i = (i + 1) % len(es)
	}
}

func (t *today) set(k, v Value72) {
	if t.count+1 > len(t.entries)-len(t.entries)/4 {
		old := t.entries
		t.entries = make([]Entry152, max(8, len(old)*2))
		for _, e := range old {
			if e.state == 1 {
				*t.find(t.entries, e.key, e.hash) = e
			}
		}
	}
	h := fnv(k.number)
	e := t.find(t.entries, k, h)
	if e.state == 0 {
		t.count++
	}
	*e = Entry152{key: k, value: v, hash: h, state: 1}
}

func (t *today) get(k Value72) Value72 { return t.find(t.entries, k, fnv(k.number)).value }

// ---- Proposed table: 24-byte values, separate control bytes, 7/8 load, power-of-two mask.
// ctrl: 0 = empty, 1 = deleted, 0x80|h7 = occupied with 7 hash bits.
type slot struct{ key, value Value24 }

type compact struct {
	count int
	ctrl  []uint8
	slots []slot
}

func (t *compact) find(ctrl []uint8, slots []slot, k Value24, h uint32) int {
	mask := len(ctrl) - 1
	tag := uint8(0x80 | h&0x7f)
	i := int(h>>7) & mask
	for {
		c := ctrl[i]
		if c == 0 || (c == tag && slots[i].key == k) {
			return i
		}
		i = (i + 1) & mask
	}
}

func (t *compact) set(k, v Value24) {
	if (t.count+1)*8 > len(t.ctrl)*7 {
		oc, os := t.ctrl, t.slots
		size := max(8, len(oc)*2)
		t.ctrl, t.slots = make([]uint8, size), make([]slot, size)
		for i, c := range oc {
			if c&0x80 != 0 {
				j := t.find(t.ctrl, t.slots, os[i].key, fnv(os[i].key.number))
				t.ctrl[j], t.slots[j] = c, os[i]
			}
		}
	}
	h := fnv(k.number)
	i := t.find(t.ctrl, t.slots, k, h)
	if t.ctrl[i] == 0 {
		t.count++
	}
	t.ctrl[i], t.slots[i] = uint8(0x80|h&0x7f), slot{k, v}
}

func (t *compact) get(k Value24) Value24 {
	h := fnv(k.number)
	return t.slots[t.find(t.ctrl, t.slots, k, h)].value
}

var keep any

func main() {
	mode := os.Args[1]
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	sum := 0.0
	switch mode {
	case "today":
		t := &today{}
		for i := range n {
			t.set(Value72{number: float64(i), kind: 1}, Value72{number: float64(i * 2), kind: 1})
		}
		for i := range n {
			sum += t.get(Value72{number: float64(i), kind: 1}).number
		}
		keep = t
	case "compact":
		t := &compact{}
		for i := range n {
			t.set(Value24{number: float64(i), kind: 1}, Value24{number: float64(i * 2), kind: 1})
		}
		for i := range n {
			sum += t.get(Value24{number: float64(i), kind: 1}).number
		}
		keep = t
	case "go-int":
		m := map[int]int{}
		for i := range n {
			m[i] = i * 2
		}
		for i := range n {
			sum += float64(m[i])
		}
		keep = m
	case "go-float":
		m := map[float64]float64{}
		for i := range n {
			m[float64(i)] = float64(i * 2)
		}
		for i := range n {
			sum += m[float64(i)]
		}
		keep = m
	case "go-any":
		m := map[any]any{}
		for i := range n {
			m[float64(i)] = float64(i * 2)
		}
		for i := range n {
			sum += m[float64(i)].(float64)
		}
		keep = m
	case "go-value24":
		m := map[Value24]Value24{}
		for i := range n {
			m[Value24{number: float64(i), kind: 1}] = Value24{number: float64(i * 2), kind: 1}
		}
		for i := range n {
			sum += m[Value24{number: float64(i), kind: 1}].number
		}
		keep = m
	case "go-value72":
		m := map[Value72]Value72{}
		for i := range n {
			m[Value72{number: float64(i), kind: 1}] = Value72{number: float64(i * 2), kind: 1}
		}
		for i := range n {
			sum += m[Value72{number: float64(i), kind: 1}].number
		}
		keep = m
	}
	elapsed := time.Since(start)
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	live := after.HeapAlloc - before.HeapAlloc
	fmt.Printf("%-11s live=%4d MB (%4d B/entry) allocated=%4d MB time=%4d ms sum=%.0f sizes: Value72=%d Value24=%d\n",
		mode, live>>20, live/n, (after.TotalAlloc-before.TotalAlloc)>>20, elapsed.Milliseconds(), sum,
		unsafe.Sizeof(Value72{}), unsafe.Sizeof(Value24{}))
	runtime.KeepAlive(keep)
}
