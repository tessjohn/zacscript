# Contributing to ZacScript

Read the [language specification](docs/language-specification.md) and [design decisions](docs/adr/) before changing language behaviour. See [local setup](docs/getting-started.md) for running ZacScript.

## Testing the current language

Use Go 1.27 or newer and run these commands from the repository root:

```sh
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
```

Run `go test -run '^$' -bench '^(BenchmarkExceptions|BenchmarkCompileSmoke)$' -benchmem` to measure exception handling and compilation separately. The runtime cases exclude compilation and construction of the existing cause chain.

`main_test.go` builds the real interpreter and runs source programs through its CLI, checking standard output, diagnostics and exit codes. It covers expressions, scope, control flow, functions, recursion, classes, methods, forwarding with `delegate`, HashMaps and error recovery, including invalid programs and implementation limits. Other tests cover scanner tokens, bytecode encoding and execution, linting, hash-table behaviour and garbage collection. The race run checks the Go implementation for data races; it does not make a VM safe for concurrent interpreting callers.

For a focused language check, run `go test -run '^TestCLI$' -v -count=1`. For statement coverage of the Go tests, run `go test ./... -count=1 -cover`; the CLI test builds a separate, uninstrumented interpreter, so that percentage does not include its subprocess execution. Benchmarks are separate from correctness tests; see [HashMap testing and benchmarks](docs/functions.md#testing-and-comparison-with-go).

Add a regression case whenever a language feature or bug fix changes what a program prints, which error it reports or whether it succeeds. Include a valid program, an invalid program and meaningful boundary cases. Most source cases currently live inside Go tests rather than a standalone `.zac` conformance corpus, and there are no Go fuzz targets yet. A useful next step is a small `testdata/` collection of `.zac` programs with expected output, diagnostics and exit status, run through the same CLI. Fuzzing the scanner and compiler can follow.

`.github/workflows/ci.yml` runs vet, the full test suite and the race checks on GitHub Actions for pushes and pull requests. It uses an Ubuntu runner and the Go version declared in `go.mod`. A failed check fails the job. No deployment, test-download or report-artifact behaviour is configured.

## End-to-end smoke test

Run the self-checking [Zacscript program](testdata/smoke.zac) through the actual CLI:

```sh
go run . testdata/smoke.zac
```

It checks values, arithmetic, scopes, control flow, functions, recursion, classes, initializers, saved methods, forwarding and replacement parts, dynamic fields, HashMaps, error recovery and retry, types and lists, plus retained object graphs under string-allocation pressure. Success prints `PASS` for each section, the check count, and `ALL CHECKS PASSED`. A failed assertion prints its label and raises an unhandled runtime error, making the process fail.

`go test ./...` also runs this file through a freshly built CLI and checks its exact output, empty stderr and successful exit status. This is a broad smoke test, not proof of every edge case: the Go tests separately cover closures, compiler/bytecode limits, malformed inputs, CLI errors, REPL reuse, GC reclamation and the experimental concurrent collector.

## Performance and production readiness

Zacscript is not ready for production use yet: programs cannot read input or import other files. The [production readiness review](docs/production-review.md) compares the original VM with Python, Ruby, Go and Rust. The VM now supports [string conversion, escapes and interpolation](docs/language-specification.md#strings-are-text-between-double-quotes) and uses [32-byte values](docs/adr/0021-compact-runtime-values.md) on amd64 and [guarded execution](docs/adr/0022-guarded-execution.md) for common operations. See [performance measurements](docs/performance.md).

For numeric scripts, `go run . -emit-go benchmarks/micro/loop.zac` prints standalone Go source. The [experimental Go compiler](docs/aot.md) supports only a subset of Zacscript. Normal scripts still run on the VM.

Check benchmark answers or compare the working tree with a local Git revision without switching branches:

```sh
benchmarks/run.sh check
benchmarks/run.sh compare HEAD
benchmarks/run.sh resources  # Python 3, Linux and GNU time
benchmarks/run.sh dashboard  # open benchmarks/results/dashboard.html
```

The [benchmark guide](docs/benchmarking.md) covers application workloads, startup, peak memory, GC latency, saving performance history and comparing command-line performance with Python and Ruby.
