# Benchmarking

**Use `benchmarks/run.sh compare HEAD` to measure uncommitted VM changes against the last commit.** For committed work, replace `HEAD` with a local base revision such as `origin/main`. For a command-line comparison with Python and Ruby, use `benchmarks/compare/run.sh fib`. These measure different things.

## Choose the question before the benchmark

| Question | Workload | What the timer includes |
|---|---|---|
| Which VM operation changed? | [micro](../benchmarks/micro) | One small self-checking program, compiled once |
| Does the change help mixed algorithms? | [awfy](../benchmarks/awfy) | One verified Sieve, Towers or List iteration |
| Does application logic run faster? | [apps](../benchmarks/apps) | In-memory batches of orders, invoices or parsed HTTP logs, including answer checks |
| Did compilation or recovery regress? | [Go benchmarks](../exception_bench_test.go) | Compilation of the smoke script or execution of individual exception scenarios, separately |
| Did the table implementation improve? | [Table benchmarks](../hash_table_bench_test.go), [grouped probes](../grouped_table_bench_test.go), [Python and Ruby controls](../benchmarks/compare/tables) | Selected table operations; separate from program timings |
| How long does a user wait? | [compare](../benchmarks/compare) | New process, startup, script compilation where applicable, execution and output |
| Is a design worth prototyping? | [models](../benchmarks/models) | Isolated Go experiments, never reported as VM performance |

## Run the suite and compare two versions

From the repository root, use Bash, Git, tar and Go 1.27 or newer. Timed runs fetch a pinned version of `benchstat` through Go on first use. `check` needs no extra tool download.

```sh
benchmarks/run.sh check                 # CI: check answers without speed thresholds
benchmarks/run.sh run micro             # six focused workloads
benchmarks/run.sh run awfy              # three algorithm workloads
benchmarks/run.sh compare HEAD apps     # three application workloads
benchmarks/run.sh compare HEAD          # all twelve, current tree vs last commit
benchmarks/run.sh compare origin/main awfy
```

The [runner](../benchmarks/run.sh) builds the comparison revision from `git archive` with the **current harness**. Both binaries read the same current `.zac` files. It never stashes changes or switches branches. Choose a trusted revision compatible with the harness. Keep the checkout unchanged during a run.

Each of ten rounds starts a fresh process per build, reversing the order each round. Within a process the [harness](../programs_bench_test.go) compiles each program once, runs one untimed warm-up, then lets Go calibrate the timed loop to about one second. Every iteration checks its answer. For exploration, prefix a command with `BENCHTIME=250ms`. Repeat important results at the default duration on an idle machine.

Each run writes a new ignored directory under `benchmarks/results/`. Keep `metadata.txt` (revision, working tree status, platform, Go version and input hashes), raw `current.txt` and `base.txt` when comparing, and `summary.txt` together. The raw files include CPU, time, allocated bytes and allocations per operation. Use a clean commit when publishing a result. The [historical baseline](../benchmarks/history/5d2a22a.txt) predates the explicit warm-up; remeasure instead of comparing across machines or harness versions.

| Program | What it exercises |
|---|---|
| `loop` | Arithmetic and local variables in a `while` loop |
| `calls` | Recursive calls and returns (`fib(20)`) |
| `objects` | Object creation, field reads and writes, method calls |
| `maps` | HashMap inserts and reads with number keys |
| `lists` | `push` and indexed reads |
| `strings` | Building a string one piece at a time, then using it as a map key |
| `awfy/sieve`, `awfy/towers`, `awfy/list` | One inner iteration of each Are We Fast Yet benchmark |
| `apps/fulfillment` | Replay 8,000 order events, checking duplicates and available inventory before debiting stock |
| `apps/invoices` | Price 6,000 baskets in cents with discounts, tax and delivery |
| `apps/requests` | Aggregate 12,000 parsed requests into route counts, errors and mean latency |

## Automated comparisons on GitHub

Open **Actions → Performance comparisons** and select a run. The job summary shows the measured revisions, time, allocated bytes and allocation counts. Download the `performance-<commit>-<attempt>` artifact for the offline dashboard, raw samples, metadata and `benchstat` report. Extract it before opening `dashboard.html`.

| Trigger | What runs |
|---|---|
| Pull request | Compare the exact PR head with the event's base commit, not GitHub's merge commit. Use 250 ms per workload per round. A new revision cancels the previous PR run. |
| Push to `main` | Compare the new tip with the tip before the push, or record a baseline when the branch is created. |
| Nightly at 03:17 UTC or release publication | Record a baseline for the default branch or released revision. |
| Run workflow | Select the revision to measure and optionally enter a base commit SHA or tag for a paired comparison. |

All runs use ten rounds. Outside PRs, the workflow uses one second per workload per round and measures startup, peak RSS and GC latency for the selected revision only. Each dashboard includes the current run and archived history in the checkout. GitHub retains the downloadable results according to repository settings. The workflow does not commit results or publish a site.

Timing changes are advisory on shared runners. A failed build, missing comparison revision, incorrect answer or broken report still fails the job. Check the logs before using artifacts from a failed run because they can be incomplete.

## Separate startup, memory and pauses from VM time

Run `benchmarks/run.sh resources` with Python 3 on Linux and GNU time at `/usr/bin/time`, or choose a single measurement below. The runner builds before sampling and saves raw values, revision, working tree state, OS and Go version in a new `resources.json` under `benchmarks/results/`.

| Command | Sample | Interpretation |
|---|---|---|
| `benchmarks/run.sh startup` | 30 fresh launches after one untimed launch | Wall time from process creation through empty script compilation and exit. OS caches may be warm. |
| `benchmarks/run.sh memory` | 10 fresh processes per application | GNU time reports each process's peak resident set in KiB, including the Go runtime, compiler and VM. Only this command requires Linux and GNU time. |
| `benchmarks/run.sh gc` | 100 individual forced synchronous collections | Each [fixture](../gc_bench_test.go) interns 4,096 strings and keeps 1,024 live. The timer excludes building the fixture and validating survivors. This measures Zacscript's string collector, not Go GC pauses, automatic collection frequency or concurrent mode. |

## Keep a performance history

Run `benchmarks/run.sh dashboard` with Python 3.9+ and open `benchmarks/results/dashboard.html` in a browser. It works offline. Rerun the command after each measurement to refresh the page. It reads completed VM runs and resource samples, skips `BENCHTIME=1x` smoke runs and keeps the legacy baseline labeled separately. Each bar shows the median. The second number is the nearest-rank 95th percentile for startup and GC, or the maximum for ten-sample runs.

The dashboard checks the full set of program names against the recorded input files before removing Go's CPU suffix. Preserve `metadata.txt` alongside the samples. On pushes and pull requests, CI runs `python3 benchmarks/test_benchmarks.py -v` to check numeric workload names on one and two CPUs and verify that incorrect concatenation fails both string benchmarks. It also builds the dashboard from archived history and checks that the `5d2a22a` baseline appears without local results.

Local results are ignored by Git. To share history across checkouts, copy selected **complete timestamped directories** from `benchmarks/results/` into `benchmarks/history/` without renaming them and commit those copies. Review metadata before sharing. Use clean revisions, the same machine, inputs, toolchain and duration. A single measurement establishes a baseline, not a trend. Use paired `compare` runs to attribute a change to code.

## Read the comparison

In the `sec/op` table, a change from 10 ms to 8 ms is 20% less time or 1.25× the speed. Read `B/op` and `allocs/op` separately: allocated bytes do not measure peak memory. Look at individual rows for regressions before quoting the geometric mean. Application workloads simulate business logic with fixed data. They exclude network, database and file I/O.

Report a change only when `benchstat` reports p < 0.05 and the difference exceeds the spread. `~` means there is insufficient evidence of a change. For small effects, repeat on dedicated hardware. CI verifies the answers, not a timing threshold.

## Add or profile a benchmark

Add one deterministic, standalone `.zac` file to `micro/`, `awfy/` or `apps/`. Include a comment describing the workload, fixed inputs and an `assert` with an independently derived answer. Reset state on every execution. Avoid printing in timed programs. The harness discovers files automatically and preserves historical names such as `loop` and `awfy/list`. Run `benchmarks/run.sh check` before collecting times. If the workload size or meaning changes, give it a distinct name or rerun both builds with the updated workload.

To find out why a program is slow, profile one benchmark and read the hot lines and the machine code:

```sh
go test -run '^$' -bench 'BenchmarkPrograms/loop' -cpuprofile cpu.prof -memprofile mem.prof
go tool pprof -lines -top cpu.prof
go tool pprof -sample_index=alloc_space -top mem.prof
GODEBUG=gctrace=1 go run . benchmarks/micro/maps.zac
go build -o /tmp/zac . && go tool objdump -s 'VM\).run$' /tmp/zac
```

When a profile suggests a cause, test it with a small model before rewriting the VM, as the programs in [`benchmarks/models`](../benchmarks/models) do.

## Historical baseline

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

At that revision, `objects` made two allocations per object because every instance got its own field table. [Performance](performance.md) covers the subsequent VM changes.

## Compare with other languages

Install [hyperfine](https://github.com/sharkdp/hyperfine) and run `benchmarks/compare/run.sh fib` or choose `loop`, `map`, `objects` or `strings`. The runner builds Zacscript and Go, includes installed ports where available, and adds the experimental `zacscript-aot` for `fib` and `loop`. Each implementation must print the expected numeric answer before any timing begins. Two warm-up processes precede ten measured processes per implementation. The runner saves `times.json` and `metadata.txt` under `benchmarks/results/`.

These are **whole-process** measurements. Builds are excluded and each launch starts a new runtime. Warm-up processes cannot warm a new process's JIT. Record JIT settings separately and check for compiler shortcuts: LLVM can replace the Rust counting loop with a formula. Matching output alone does not prove equal work.

## Practices borrowed from Python, Ruby and Go

[Python's pyperformance](https://pyperformance.readthedocs.io/custom_benchmarks.html) groups workloads separately from the runner. [pyperf](https://pyperf.readthedocs.io/en/stable/cli.html) separates calibration and warm-ups from recorded values, saves metadata and compares repeated measurements. Zacscript uses directories to group workloads and Go's benchmark format for the samples.

**Go builds benchmarks into its test framework.** A benchmark is a `BenchmarkXxx(b *testing.B)` function run by `go test -bench`. Since Go 1.24, `for b.Loop() { ... }` times only the loop body and stops the compiler from deleting unused work. Output lines such as `BenchmarkRandInt-8  68453040  17.8 ns/op` follow a written standard, so `benchstat` can compare any two runs. Larger benchmarks live in `golang.org/x/benchmarks`: `sweet` runs real applications such as `etcd`, `cockroachdb`, `esbuild` and the Go compiler against two toolchains, and its README asks for dedicated hardware because cloud noise hides small changes. Results are plotted across commits at `perf.golang.org/dashboard`.

**Ruby uses benchmark files and a harness.** The `benchmark/` directory in ruby/ruby holds plain `.rb` files and YAML files that separate setup (`prelude`) from the measured code (`benchmark`), with a `loop_count`. The `benchmark-driver` gem runs them, and `make benchmark COMPARE_RUBY=...` compares a fresh build with another Ruby. The separate `ruby/ruby-bench` repository groups benchmarks into `headline` (real apps such as `activerecord` and `liquid-render`), `other` and `micro`. Its harness discards 15 warm-up iterations, then measures at least 10 iterations and 10 seconds, and reports timings with standard deviation and a speedup ratio.

See [ruby-bench](https://github.com/ruby/ruby-bench) for Ruby's category selection and [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat) for Go's comparisons.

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
