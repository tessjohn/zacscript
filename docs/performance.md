# Performance

**The VM now uses a 32-byte `Value` on amd64 and evaluates arithmetic in place.** To measure the combined change from `f782abe`, run `BENCHTIME=250ms benchmarks/run.sh compare f782abe all`. The [runner](benchmarking.md) applies the same current harness and inputs to both builds. This includes three application workloads and stricter string checks that the earlier experiments lacked.

## Historical measurements cover three intermediate builds

The [archived samples](../benchmarks/history/stages) reproduce the calculations for [compact values](adr/0021-compact-runtime-values.md), stack reuse and guarded execution. We did not preserve the exact intermediate source revisions or harnesses. Treat the figures as observations from separate experiments. They cannot establish individual contributions, and adding or multiplying their percentages would misrepresent the combined result.

### Guarded execution experiment: 37.6% lower geometric mean time

[ADR 0022](adr/0022-guarded-execution.md) covers call and field optimizations, incremental string hashing, specialized instructions and Go closures for numeric loops. The table compares the default VM before and after these changes, **excluding Go source generation**. We alternated the two test binaries on the same Linux amd64 machine (Go 1.27.4), ten samples per program at `-benchtime=250ms`. [BenchmarkPrograms](benchmarking.md) measures execution only. Times are medians.

| Program | Stack optimization (ms) | Guarded execution (ms) | Time saved |
|---|---:|---:|---:|
| calls | 3.016 | 2.355 | 22% |
| lists | 26.19 | 25.40 | Inconclusive |
| loop | 10.351 | 2.048 | 80% |
| maps | 11.63 | 10.97 | Within spread |
| objects | 17.05 | 12.69 | 26% |
| strings | 6.221 | 1.576 | 75% |
| awfy/list | 5.743 | 4.692 | 18% |
| awfy/sieve | 3.416 | 2.818 | 18% |
| awfy/towers | 14.48 | 11.51 | 21% |

The object benchmark allocated 2.44 MiB per run instead of 13.12 MiB. All seven reported time reductions had p < 0.001 in `benchstat`. Lists had p = 0.315. The 5.7% map reduction (p = 0.035) was smaller than the 10–17% spread.

Measure the [experimental Go emitter](aot.md) separately with `benchmarks/compare/run.sh loop` and `benchmarks/compare/run.sh fib`. These compare full processes including startup but excluding Go generation and build time. The emitter currently supports a numeric subset only.

### Stack reuse experiment: 25% lower loop time

The [VM](../vm.go) grows the stack only when it runs out of slots. Each frame records where its protected arguments end. Arithmetic writes into the left operand, and popping a slot releases its object reference immediately. Both collectors trace only the live stack. Short local and constant indexes now decode in one byte without a loop.

Compared with ADR 0021 alone, the 100,000-iteration loop fell from 14.25 to 10.75 ms, recursive calls from 3.90 to 3.12 ms and maps from 15.31 to 12.16 ms. The geometric mean of execution times across all nine programs fell 14.9%. The string change was smaller than the run-to-run spread. These are alternating runs of the two test binaries on the same Linux amd64 machine with Go 1.27.4, ten samples per program per version at `-benchtime=250ms`, compared with `benchstat`.

## Original performance study

The VM copies values on and off its stack several times per instruction. Shrinking the value to 24 bytes and tuning the stack could make loops about 10× faster without changing the language. Compiling closures instead of dispatching through a `switch` could reach Lua 5.4's speed. Getting close to Go or Java needs machine code, and compiling Zacscript to Go source is the practical way to get it.

All numbers come from a 2-vCPU Linux virtual machine (Intel Xeon 2.6 GHz, Go 1.27.4) at commit `5d2a22a`, December 2026. Runs on that machine vary by 4–11%, so small differences are noise. The models cited below are small Go programs in [`benchmarks/models`](../benchmarks/models), and the cross-language programs are in [`benchmarks/compare`](../benchmarks/compare). [Benchmarking](benchmarking.md) explains how to measure a change.

## Why a VM is still slow

Zacscript is compiled, but to bytecode for its own virtual machine, not to machine code. The VM is a Go program that reads each bytecode instruction and carries it out, so every Zacscript step costs many real CPU steps. Compiling to bytecode only saves re-reading the source, which happens once.

`while (i < n) { total = total + i; i = i + 1; }` inside a function compiles to 16 instructions per iteration (from `-trace`):

```text
GET_LOCAL 2, CONSTANT n, LESS, JUMP_IF_FALSE, POP,
GET_LOCAL 1, GET_LOCAL 2, ADD, SET_LOCAL 1, POP,
GET_LOCAL 2, CONSTANT 1, ADD, SET_LOCAL 2, POP, LOOP
```

20 million iterations take 4.2 s, about 209 ns per iteration or 13 ns per instruction. Go runs the same loop in 0.3 ns because its compiler keeps `i` and `total` in CPU registers. Each Zacscript instruction does more work than it looks like:

- `push` is `vm.Stack = append(vm.Stack, value)`: a capacity check, a store of the slice header with a garbage-collector write-barrier check, and a 72-byte copy.
- `pop` copies 72 bytes out, writes 72 zero bytes back, and reslices.
- `ADD` copies both operands, pops twice, then calls `binaryOperation`, which takes two 72-byte values and returns a third plus a string.
- A `Value` cannot travel in registers. It needs 10 integer registers (seven pointers and three small fields) and Go's amd64 calling convention has 9, so every pass and return goes through memory. `run` has a 4.3 KB stack frame (`SUBQ $0x10b0, SP` in `go tool objdump`) and reloads the `vm` pointer from memory on every push.

The CPU profile of the loop (`pprof -lines`) agrees: the `append` line in `push` takes 21% of the time, the `binaryOperation` call 14%, and the zeroing line in `pop` 11%.

## A 24-byte value makes loops about 5× faster

`Value` is the Go struct that holds every Zacscript value. Today it reserves one field for every kind of object, so even a plain number takes 72 bytes. A tagged union keeps a kind, a number and one pointer that serves whichever object kind the tag names:

```go
// Today: 72 bytes for every value
type Value struct {
	object      *ObjString      // used only for strings
	class       *ObjClass       // used only for classes
	instance    *ObjInstance    // ...one pointer per kind,
	function    *ObjFunction    //    six of them always empty
	boundMethod *ObjBoundMethod
	hashMap     *ObjHashMap
	list        *ObjList
	number      float64
	kind        valueKind
	boolean     bool
	native      nativeFunction
}

// Proposed: 24 bytes
type Value struct {
	kind   valueKind      // what this value is
	number float64        // numbers, and booleans as 0 or 1
	ptr    unsafe.Pointer // the one object; Go's garbage collector still sees it
}
```

Every accessor must check `kind` before converting `ptr`. Today, reading the wrong field gives `nil`, and some code relies on that; without the check, `unsafe.Pointer` would reinterpret one object type as another. If you prefer to avoid `unsafe`, `ptr any` gives a 32-byte value that still fits in registers and makes the wrong-kind case safe through a comma-ok type assertion.

[`valuemodel`](../benchmarks/models/valuemodel) runs the same 16-instruction bytecode with the same push and pop style, changing only the value layout. Its 72-byte version lands close to the real VM, which supports the model.

| Value layout | Size | ns per iteration |
|---|---:|---:|
| Zacscript today | 72 B | 246–266 |
| Tagged union | 24 B | 41–53 |
| NaN boxing (numbers and booleans only) | 8 B | 37–47 |

NaN boxing is slightly faster, but Go's garbage collector cannot see pointers hidden inside a `uint64`, so it would need object handles instead of Go pointers.

Three throwaway patches to the real VM confirmed the direction on a 5-million-iteration loop: skipping the zeroing in `pop` saved 16%, and adding `+` and `<` in place on the stack brought the total to 1.75× faster. `benchstat` gave −37% for a loop benchmark and −29% for a call benchmark. The patches only measured the cost; they broke error classes and kept dead objects alive.

The change is a mechanical refactor of about 240 field reads in 12 files. Do it in two steps that each keep the tests passing: first route every field read through an accessor method without changing behaviour, then change the struct behind the accessors.

## Maps use memory because of the value size, not the table design

A table `Entry` is two `Value`s plus a hash and a state: 152 bytes. Tables grow by doubling at 75% full, so 1 million entries need 2,097,152 slots, or 319 MB. While a table grows, the old one is still alive, and earlier tables wait for the garbage collector, which explains the 627 MB peak. Python used 114 MB for the same map.

[`mapmem`](../benchmarks/models/mapmem) stores 1 million number keys and values. Live is the memory still in use after the map is built and a collection runs.

| Map | Live | Per entry | Peak | Time |
|---|---:|---:|---:|---:|
| Zacscript's table | 304 MB | 318 B | 626 MB | 1,894 ms |
| Go map with Zacscript's 72-byte value | 303 MB | 318 B | 403 MB | 1,229 ms |
| Go map with a 24-byte value | 111 MB | 117 B | 148 MB | 703 ms |
| Zacscript-style table with a 24-byte value, control bytes, 7/8 load and a mask | 98 MB | 102 B | 200 MB | 577 ms |
| Go `map[any]any` | 95 MB | 99 B | 119 MB | 747 ms |
| Go `map[float64]float64` | 35 MB | 37 B | 54 MB | 291 ms |

Go's own map with the same 72-byte value uses exactly as much memory, so the table design is not the problem. Go's lower peak comes from growing in small pieces instead of copying the whole table at once. In the CPU profile of the map benchmark, rehashing takes 30%, lookups 22% (partly two `%` divisions per probe, where a power-of-two capacity could use a mask), and the garbage collector about 21% scanning 14 pointer fields per entry.

Objects store their fields in the same table, so the first field assignment allocates 8 entries, or 1,216 bytes. Strings are slow for a different reason: every concatenation result is interned, which hashes the whole new string, so building a 20,000-character string one character at a time hashes about 200 million bytes.

## Fixes in order of payoff

Steps 1–5 change no syntax and no program's behaviour, so they keep Zacscript exactly as simple to write. Each step is cheaper than the next. Gains marked as measured come from the models on this page; the rest are estimates.

| Step | What changes | Expected gain |
|---|---|---|
| 1. 24-byte `Value` | Tagged union instead of seven pointers | Loop about 5× (model); maps a third of the memory and time (measured) |
| 2. Tuned stack | Fixed stack, integer top, number arithmetic in place, clear slots on return instead of on every `pop` | Loop 8–10× in total, 20–26 ns (model) |
| 3. Cheaper calls | Fewer value copies; no `defer` or parameter type loop for untyped functions | Up to 3× on call-heavy code, judging by gopher-lua's 140 ns per call against Zacscript's 500 ns |
| 4. Hidden classes and inline caches | Objects that gain the same fields in the same order share one layout, found at run time as V8 does, and each property instruction remembers the slot it found last | Close to the declared-slot model (170 ns to 18 ns per object) plus a layout check; estimate |
| 5. Strings and tables | Intern concatenations only when used as keys; power-of-two tables with a mask | String building from quadratic to linear; tables about 18% beyond step 1 (measured) |
| 6. Specialised instructions | Rewrite `ADD` to a numbers-only `ADD` once it has seen numbers; fuse common pairs | CPython 3.11 reported about 1.25× on average from this |
| 7. Closure compilation | Each function's bytecode becomes Go closures with operands already decoded, plus specialised closures for common patterns | About 3× over step 2 on loops, to Lua 5.4's speed (model) |
| 8. JIT compiler | Hot loops compiled to machine code at run time | 10× on numeric loops, almost nothing on map-heavy code (measured on LuaJIT) |

**A JIT should come last, if ever.** Running the same Lua programs under Lua 5.4 and LuaJIT, the JIT made a numeric loop 10× faster (135 ms to 14 ms) and object creation about 130× faster by removing the allocations entirely, but left a map benchmark unchanged (123 ms to 119 ms). Map work is hashing, probing and memory, which machine code does not speed up. A JIT is also the most expensive step: it needs a code generator for each CPU, executable memory and cooperation with Go's garbage collector.

## How fast an interpreter can get

The same 20-million-iteration loop and `fib(30)` on 11 implementations and three models. Times are medians of 5 runs with `hyperfine`, including process startup, except Java's loop after warm-up, which was timed inside one process. The model rows come from [`ceiling`](../benchmarks/models/ceiling) and [`closures`](../benchmarks/models/closures), which keep a type check on every `+` and `<`; a full VM also checks frames, handlers and typed boundaries, so expect real results somewhat slower than the models.

| Implementation | Kind | Loop, ns per iteration | `fib(30)` |
|---|---|---:|---:|
| Zacscript today | Stack bytecode VM in Go | 209 | 669 ms |
| starlark-go (`for` over `range`) | Tree-walking interpreter in Go | 131 | 386 ms |
| goja | JavaScript bytecode VM in Go | 82 | 286 ms |
| CPython 3.13 | Stack bytecode VM in C | 43 | 90 ms |
| Ruby 3.3, no YJIT | Stack bytecode VM in C | 30 | 92 ms |
| gopher-lua | Register VM in Go | 28 | 185 ms |
| *Model: 24-byte value, tuned stack* | *Go* | *20–26* | |
| *Model: closures* | *Go* | *13* | |
| Java 25, interpreter only (`-Xint`) | Typed stack bytecode, template interpreter | 11 | 90 ms |
| Lua 5.4 | Register VM in C | 8.6 | 36 ms |
| *Model: closures plus specialised patterns* | *Go* | *6–7* | |
| Node 26 | V8 JIT | about 4, mostly startup | 31 ms |
| Java 25, after warm-up | HotSpot JIT | 0.62 | 54 ms |
| LuaJIT | Tracing JIT | 0.7 | 8 ms |
| Go | Native code | 0.3 | 4 ms |

Zacscript is built like the JVM's first stage: a compiler turns source into stack bytecode, and a loop runs it. `javap -c` shows Java's version of this loop as 13 stack instructions per iteration, close to Zacscript's 16. Java's interpreter alone is still about 19× faster, because its bytecode is typed (`dadd` adds two doubles with no runtime check), its slots are 8 bytes, and HotSpot generates machine code for each instruction's handler at startup. Run five times in one process, Java's loop went from 2.8 ns (first JIT tier) to 0.62 ns (optimising tier).

Go cannot generate machine code for each handler without writing a small JIT, but compiling to closures removes the same `switch` overhead in plain Go. PlanetScale rebuilt Vitess's SQL evaluator this way and reported it up to 20× faster than their original evaluator and close to MySQL's C++ one ([Faster interpreters in Go](https://planetscale.com/blog/faster-interpreters-in-go-catching-up-with-cpp), March 2025). For Zacscript, the compiler and bytecode would stay, and one extra step would turn each function's bytecode into closures after compilation. Bytecode remains the format for `-trace`, the disassembler and the tests. The work lies in keeping `rescue`, `retry`, `use` cleanup and stack-trace positions exactly as they are.

Even after these steps, an interpreter stays behind compiled code for four reasons: a stack VM runs many instructions that only move values (16 per iteration here, against Lua's 4), every instruction pays a dispatch cost, every operation checks types at run time, and nothing becomes machine code.

## Getting close to Go needs a compiler, and Zacscript's types make one practical

No interpreter gets close to Java or Go. In the [Are We Fast Yet results](https://github.com/smarr/are-we-fast-yet/blob/master/docs/performance.md), Ruby's interpreter is 46× slower than Java, JRuby compiled to JVM bytecode 14× slower, and the fastest dynamic-language implementations 2–3× slower.

Zacscript is written in Go and already has types, so it could compile to Go source and let the Go compiler produce machine code. [`transpile`](../benchmarks/models/transpile) is that output written by hand, the way a compiler would emit it, including runtime type checks and error returns for untyped code:

| Code | Loop, ns per iteration | `fib(30)` |
|---|---:|---:|
| Zacscript interpreter today | 209 | 669 ms |
| Compiled to Go, untyped (tagged values, type check on every `+`) | 1.9 | 10 ms |
| Compiled to Go, typed (`fun run(n: num): num` becomes `float64`) | 0.5 | 2–4 ms |
| Go, written by hand | 0.3 | 4 ms |

The result would be two back ends behind one front end: **a bytecode interpreter for development and an ahead-of-time compiler that targets Go.** The interpreter starts a script in about 1.2 ms and serves the REPL, `-test`, `-check` and `-trace`. The compiler needs `go build` (about 50 ms after an edit, 5.5 s with an empty cache) and produces a static binary for production. The scanner, parser and type checker, and one runtime library for values, tables, exceptions and cleanup, would serve both. Running every test program through both back ends and comparing output, error class and exit code catches any drift between them. mypyc takes the same approach for type-annotated Python, and Dart ships a JIT for development and an ahead-of-time compiler for release.

Compiling straight to machine code, as Rust does through LLVM, would add little on top of that: Rust beat Go by about 1.5× on maps and objects in [`benchmarks/compare`](../benchmarks/compare) and was even on `fib(30)`, and only typed code could benefit. An LLVM or C back end would also need its own garbage collector, which Go provides for free. Crystal uses the Boehm collector, and Are We Fast Yet measured it 8.7× slower than Java on the garbage-collection-heavy Storage benchmark.

## Two language changes would make more code fast

[`types`](../benchmarks/models/types) measures each in Go:

| Operation | Today's rule | With the change | Gain |
|---|---:|---:|---:|
| Loop counter and sum | 0.56 ns, `float64` | 0.28 ns, `int64` | 2× |
| List read `xs[i]` | 2.1 ns, float index checked as a whole number | 0.8 ns, integer index | about 2.5× |
| Create a `Point` and read 2 fields | 170 ns and 408 B, a hash table per object | 18 ns and 48 B, declared slots | about 9× |
| Same, compiled to Go with typed fields | | 9 ns and 16 B, a plain struct | about 18× |

An integer add takes one CPU cycle where a float add takes about four, and a loop that feeds each result into the next iteration waits for each add. Declared fields let the compiler turn `p.x` into slot 0 once, instead of hashing the name `"x"` on every access.

**Hidden classes (step 4) give most of the declared-field speed without syntax.** Optional field declarations such as `x: num;` in a class body would fit Zacscript's TypeScript-style optional types, catch typos like `p.xx`, and let the Go compiler emit a plain struct. A separate integer type costs the most simplicity, because it needs rules for `7 / 2`, mixing integers with floats, and overflow. Defer it until real programs show they need it; printing whole numbers without an exponent and adding `%` fix the most visible number problems without it.
