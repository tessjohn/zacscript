# Benchmarking

**Measure every performance change with `BenchmarkPrograms` and `benchstat`, and compare only results recorded on the same machine.** The suite runs small Zacscript programs that each check their own result, so a change that computes the wrong answer fails instead of looking fast. A baseline from the interpreter at commit `5d2a22a` is in [`benchmarks/baseline.txt`](../benchmarks/baseline.txt).

The suite follows how Go and Ruby benchmark themselves, described below, and includes the first three [Are We Fast Yet](https://github.com/smarr/are-we-fast-yet) benchmarks. [Performance](performance.md) explains why Zacscript is slow and what to change.

## Run the suite and compare two versions

`BenchmarkPrograms` in [`programs_bench_test.go`](../programs_bench_test.go) runs every `benchmarks/*.zac` and `benchmarks/awfy/*.zac` program. Each program is compiled once, and only execution is timed, the same way `BenchmarkHashMapPrograms` already works. Every program ends with an `assert` on its result, and each also runs on its own with `go run . benchmarks/loop.zac`.

| Program | What it exercises |
|---|---|
| `loop` | Arithmetic and local variables in a `while` loop |
| `calls` | Recursive calls and returns (`fib(20)`) |
| `objects` | Object creation, field reads and writes, method calls |
| `maps` | HashMap inserts and reads with number keys |
| `lists` | `push` and indexed reads |
| `strings` | Building a string one piece at a time, then using it as a map key |
| `awfy/sieve`, `awfy/towers`, `awfy/list` | One inner iteration of each Are We Fast Yet benchmark |

To compare a change with the current `main`, record both on the same machine, 10 runs each, and let `benchstat` decide whether the difference is real:

```sh
go test -run '^$' -bench '^BenchmarkPrograms$' -benchmem -count=10 > new.txt
git stash
go test -run '^$' -bench '^BenchmarkPrograms$' -benchmem -count=10 > old.txt
git stash pop
go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt
```

Trust a change only when `benchstat` reports p < 0.05 and the difference is larger than the spread; it prints `~` for noise. On a shared cloud machine runs vary by 4–11%, which can confirm a 2× change but not a 5% one. Use a dedicated machine for small changes, as the Go and Ruby teams do.

To find out why a program is slow, profile one benchmark and read the hot lines and the machine code:

```sh
go test -run '^$' -bench 'BenchmarkPrograms/loop' -cpuprofile cpu.prof -memprofile mem.prof
go tool pprof -lines -top cpu.prof
go tool pprof -sample_index=alloc_space -top mem.prof
GODEBUG=gctrace=1 go run . benchmarks/maps.zac
go build -o /tmp/zac . && go tool objdump -s 'VM\).run$' /tmp/zac
```

When a profile suggests a cause, test it with a small model before rewriting the VM, as the programs in [`benchmarks/models`](../benchmarks/models) do.

## The baseline

Recorded with the interpreter at commit `5d2a22a` on a 2-vCPU Linux virtual machine (Intel Xeon 2.6 GHz, Go 1.27.4), 10 runs each. Medians with the spread `benchstat` reports:

| Program | Time per run | Memory per run | Allocations per run |
|---|---:|---:|---:|
| `calls` | 5.6 ms ± 6% | 66 B | 0 |
| `lists` | 56.0 ms ± 4% | 19.1 MiB | 27 |
| `loop` | 25.2 ms ± 5% | 30 B | 0 |
| `maps` | 22.9 ms ± 9% | 9.5 MiB | 14 |
| `objects` | 28.7 ms ± 3% | 25.3 MiB | 40,000 |
| `strings` | 7.1 ms ± 4% | 3.1 MiB | 4,023 |
| `awfy/list` | 9.6 ms ± 7% | 44 KiB | 70 |
| `awfy/sieve` | 8.2 ms ± 5% | 1.3 MiB | 21 |
| `awfy/towers` | 20.0 ms ± 4% | 24 KiB | 37 |

`objects` makes two allocations per object, about 1,328 bytes each time, because every instance gets its own field table. Use this file as a reference for that machine only; on any other machine, record `old.txt` yourself.

## Compare with other languages

[`benchmarks/compare`](../benchmarks/compare) holds the same five programs (`fib`, `loop`, `map`, `objects`, `strings`) in Zacscript, Python, Ruby, Lua, JavaScript, Go, Rust and Java. `benchmarks/compare/run.sh fib` builds what it needs and runs every installed implementation with `hyperfine`. Check that each version prints the same result before trusting the times, measure startup separately, and label JIT and non-JIT runs. Rust's loop shows why: LLVM replaced it with a formula and finished in 1 ms.

## How Go and Ruby benchmark themselves

Both projects work in three layers. Small benchmarks live in the main repository and run in seconds. A separate suite of real programs runs for minutes to hours. Dedicated machines track results over time. Neither trusts a single run.

**Go builds benchmarks into its test framework.** A benchmark is a `BenchmarkXxx(b *testing.B)` function run by `go test -bench`. Since Go 1.24, `for b.Loop() { ... }` times only the loop body and stops the compiler from deleting unused work. Output lines such as `BenchmarkRandInt-8  68453040  17.8 ns/op` follow a written standard, so `benchstat` can compare any two runs. Larger benchmarks live in `golang.org/x/benchmarks`: `sweet` runs real applications such as `etcd`, `cockroachdb`, `esbuild` and the Go compiler against two toolchains, and its README asks for dedicated hardware because cloud noise hides small changes. Results are plotted across commits at `perf.golang.org/dashboard`.

**Ruby uses benchmark files and a harness.** The `benchmark/` directory in ruby/ruby holds plain `.rb` files and YAML files that separate setup (`prelude`) from the measured code (`benchmark`), with a `loop_count`. The `benchmark-driver` gem runs them, and `make benchmark COMPARE_RUBY=...` compares a fresh build with another Ruby. The separate `ruby/ruby-bench` repository groups benchmarks into `headline` (real apps such as `activerecord` and `liquid-render`), `other` and `micro`. Its harness discards 15 warm-up iterations, then measures at least 10 iterations and 10 seconds, and reports timings with standard deviation and a speedup ratio.

**Zacscript takes Go's first layer directly**, because the interpreter is written in Go, **and Ruby's layout**: plain benchmark programs in one directory with one harness that finds and runs them.

## Are We Fast Yet can be integrated in stages

[Are We Fast Yet](https://github.com/smarr/are-we-fast-yet) is a suite of 14 benchmarks written in a small core language of objects, closures, arrays and strings, ported to ten languages including Python, Ruby, JavaScript and Lua. Each port has a harness that takes `Name iterations innerIterations` and prints lines such as `Sieve: iterations=1 runtime: 550100us`, a `Benchmark` base with `benchmark()` and `verifyResult(result)`, and one file per benchmark. The ReBench tool reads those lines, and its `rebench.conf` sets each benchmark's size.

Sieve, Towers and List are ported in [`benchmarks/awfy`](../benchmarks/awfy) from the Lua versions. Zacscript reserves `next` as a keyword, so their `next` fields are named `rest`. At the suite's standard sizes, timed with each language's own harness:

| Benchmark | Zacscript | CPython 3.13 | Ruby 3.3 | Lua 5.4 |
|---|---:|---:|---:|---:|
| Sieve (3000 inner iterations) | 18.1 s | 1.69 s | 1.84 s | 0.55 s |
| Towers (600) | 10.9 s | 0.89 s | 0.83 s | 0.78 s |
| List (1500) | 12.7 s | 0.92 s | 1.01 s | 0.59 s |

Queens and Permute need only lists, objects and recursion, so they can be ported next. The rest need language features first:

| Missing feature | Benchmarks it blocks |
|---|---|
| `%` or bitwise AND, for the shared random-number generator | Bounce, Storage |
| Bitwise operators | Mandelbrot, Richards |
| `sqrt` | NBody, CD |
| Closures, which the suite requires for `forEach` | CD, DeltaBlue, Havlak, Richards |
| Reading a string's characters | Json |

The remaining steps, in order:

1. Port Queens and Permute into `benchmarks/awfy/`.
2. Once Zacscript can turn numbers into strings and read command-line arguments, write the harness in Zacscript so it prints the lines ReBench reads, then add a Zacscript entry to a local `rebench.conf` and run it alongside Lua, Python and Ruby.
3. Port the remaining benchmarks as `%`, `sqrt`, closures and string access arrive, and offer the port upstream; the project asks for new language ports.
