# Production readiness review

**Zacscript is not ready for production use, and the gap is missing capabilities, not polish.** A Zacscript program cannot read input, turn a number into text, import another file, or recurse deeper than 63 calls. It runs 5–12 times slower than CPython on loops, calls, maps and objects. Its error handling, contracts and built-in tests are better designed than what Python and Ruby give you by default. Today it is a carefully built teaching and experimental language with a few ideas worth keeping.

This review compares Zacscript at commit `5d2a22a` (December 2026) with Python 3.13, Ruby 3.3, Go 1.27 and Rust 1.100. It is based on the language guide, the ADRs and the VM source, the test suite, probe programs run through the built CLI, matching benchmarks in all five languages, and 4,500 mutated programs fed to the interpreter. [Performance](performance.md) explains the speed results in detail, and [Benchmarking](benchmarking.md) explains how to measure changes.

## Zacscript trails all four everywhere except error-handling design

| | Zacscript | Python | Ruby | Go | Rust |
|---|---|---|---|---|---|
| Maturity | Started November 2026, no releases | 30+ years | 30 years | 14 years, Go 1 compatibility promise | 11 years, editions |
| Types | Inferred and annotated, checked at compile time and at typed boundaries at runtime | Hints, not enforced at runtime | Dynamic; RBS and Sorbet are separate tools | Static | Static, with ownership |
| Error handling | Typed `rescue`, families, causes, cleanup failures, bounded `retry(n)` | Exceptions with chaining and groups | Exceptions, unbounded `retry` | Error values | `Result` with `?` |
| Concurrency | None; one VM, one caller | Threads (GIL), asyncio | Threads (GVL), fibers, Ractors | Goroutines, channels | Threads, async, no data races at compile time |
| Speed | Slowest | Baseline | Near Python | 10–600× Python | 10–1,500× Python |
| Standard library and I/O | `print` and 10 built-ins; no input, files, strings or math | Very large | Large | Large, network-first | Small core, large crate ecosystem |
| Code organisation | One file; no modules or imports | Modules, pip | Gems | Modules | Crates, Cargo |
| Tooling | `-check`, `-lint`, `-test`, `-trace`, REPL one line per input | Mature IDEs, debuggers, formatters | Same | gopls, gofmt, delve | rust-analyzer, rustfmt, clippy |
| Embedding and deployment | Ships only as a CLI (`package main`); no host API | Embeddable C API | Embeddable | Single static binary | Single static binary |

## Programs cannot talk to the outside world

These gaps block real programs regardless of speed. Each one was confirmed by running the CLI.

- No input of any kind: no stdin, files, command-line arguments, environment, network, or exit-code control other than an unhandled error.
- No way to build text from numbers. `print "Score: " + 95;` is a compile error, and there is no conversion function, string interpolation or escape sequence (`"a\nb"` prints a backslash). `len` rejects strings.
- `print 1000000;` prints `1e+06` and `print 2500000;` prints `2.5e+06`, because numbers use Go's `%g`. Every number is a `float64`, so integers above 2^53 lose precision.
- No closures, inheritance, `break`, map iteration, sorting, or modules. A `while (true)` loop can only end through `return` or an exception.
- At most 63 nested user calls (`maxCallFrames = 64` in `vm.go`). `depth(100)` fails with `StackOverflowError` and prints all 64 frames.

## Zacscript is 5–12× behind CPython and 100× or more behind Go and Rust

Median wall-clock times in milliseconds, including process startup, from [`benchmarks/compare`](../benchmarks/compare). Python and Ruby ran without a JIT. Go and Rust use `int64` where Zacscript uses `float64`.

| Benchmark | Zacscript | Python | Ruby | Go | Rust |
|---|---:|---:|---:|---:|---:|
| `fib(30)`, recursive calls | 669 | 90 | 92 | 4 | 3 |
| 20M-iteration loop in a function | 4,173 | 858 | 601 | 6 | see note |
| 1M map inserts and reads | 2,075 | 179 | 320 | 150 | 99 |
| 2M object creations and method calls | 2,284 | 321 | 302 | 26 | 15 |
| 20,000 string appends | 527 | 15 | 105 | 53 | 2 |

Rust's loop finished in 1 ms because LLVM replaced it with a formula, so it measures nothing. String building is 35× slower than Python because every intermediate string is hashed and interned. On the object-heavy [Are We Fast Yet](benchmarking.md#are-we-fast-yet-can-be-integrated-in-stages) ports, Zacscript is 11–14× slower than CPython.

The value representation causes most of this. `Value` is a 72-byte struct with seven pointer fields, one per object kind, and the VM copies values constantly. Each hash-table `Entry` holds two of them, so the 1M-entry map peaked at 627 MB against Python's 114 MB. See [Performance](performance.md).

## The implementation is careful, but young and not embeddable

The engineering quality is high for the project's age. `go test ./...` passes with 78.9% statement coverage (which excludes the CLI subprocess tests), CI runs vet and race checks, and 20 ADRs record each design choice. Mutation fuzzing of the four `testdata` programs ran 4,500 cases in normal and `-test` modes with no Go panics; the one timeout was an unbounded `retry;` loop doing what the program asked. Error messages carry `file:line:column` and a stack trace.

Two things still stop a team from adopting it. There are no releases or tags, and the language guide says its output formats are "observations of the current implementation, not claims that each was separately chosen as permanent language policy", so nothing is stable yet. And because everything lives in `package main`, a Go program cannot embed the interpreter, which rules out the most natural production use.

## Error handling, contracts and tests are the ideas worth keeping

Zacscript's error model is stricter than any of the four by default. An empty `rescue` is a compile error, where Python and Ruby accept `except: pass` and `rescue nil` and leave it to linters. `retry(2)` bounds retries in the syntax, where Ruby's `retry` is unbounded. `err.cleanupFailures` keeps every failed release alongside the original error, which Python only approaches with exception groups. Exception families give a reusable name to a set of rescue filters.

Contracts with `require`, `ensure`, `old()` and `result` have no built-in equivalent in any of the four; Rust's `debug_assert!` is the closest. Types are gradual like Python's, but unlike Python they are enforced at runtime wherever an unknown value reaches a typed parameter, return or variable. Tests in `///` comments match Rust doctests, Python's `doctest` and Go's example tests, so they are on par rather than ahead. `use` matches Python's `with` and Go's `defer`, and `delegate` is close to Go's struct embedding.

Two of these choices cut both ways in production. `assert` can never be turned off, which is safer but costs every run. Contracts are off in normal runs, so they behave like Rust's `debug_assert!` and catch nothing in production unless you pass `-contracts`.

## What it would take, in order

The realistic production target is an embedded rules or scripting language inside a Go service, in the space of Starlark or Expr, not a general-purpose rival to these four. Reaching that needs, in order:

1. A host API outside `package main`, with a way to pass values in and out and to bound run time and memory.
2. String conversion and formatting, integer-friendly number printing, escapes and interpolation.
3. Closures, `break`, map iteration and modules or imports.
4. Call frames that grow like the value stack does, instead of a fixed 64.
5. The interpreter speed-ups in [Performance](performance.md#fixes-in-order-of-payoff), starting with a 24-byte `Value`.
6. A first tagged release with a stated compatibility policy.
