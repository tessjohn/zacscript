# Getting started with ZacScript

[Back to ZacScript](../README.md)

## Get started

With Go 1.27 or newer, save this as `greet.zac` in the repository root. The `///` line is both an example for the next reader and a test they can run.

```javascript
/// assert greet("Zac") == "Hello, Zac!";
fun greet(name: str): str {
  return "Hello, " + name + "!";
}

print greet("Zac");
```

```sh
go run . greet.zac        # Hello, Zac!
go run . -test greet.zac  # 1 passed.
go run .                  # start the line-oriented REPL
```

Try `print 6 * 7;` at the prompt. To run your own script, use `go run . path/to/script.zac`. For a larger program, run `go run . testdata/smoke.zac`.

The interpreter supports functions, [closures](adr/0025-read-only-closures.md), recursion, classes, initializers, bound methods, `this`, `delegate`, `const`, conditional expressions with `?:`, inferred types with optional annotations, lists and HashMaps. See [Calls and functions](functions.md) for examples, limits, garbage collection, the [HashMap API](functions.md#hashmaps) and [collection callbacks](functions.md#collection-callbacks).

The [language guide](language-specification.md) explains the current rules through small Zacscript examples and expected output. It also covers deliberate differences from Lox and unsupported features. Precise limits and test references appear at the end; rule identifiers support future test mapping, not a claim of complete coverage.

Compare [contracts, retries and cleanup](reliability-features.md) with Ruby, Python, Go and Rust. For all 238 features, download the [interactive comparison](feature-comparison.html) and open it in a browser.

## Try Zacscript in your browser

Open the [Zacscript Playground](https://tessjohn.github.io/zacscript/) to explore guided lessons and run code locally with WebAssembly. Try typing `var total = ;`. The compiler underlines the semicolon before you press **Run**. Add a value, as in `var total = 42;`, and the underline disappears.

For an optional explanation, select code or choose a compiler error under **Explain**. On supported desktops with Chrome 148 or later, **Allow once & explain** lets Chrome check for Gemini Nano and use the previewed text with Zacscript guide notes on your device. Chrome may download several GB. You can cancel at any time.

![The Explain dialog previews the compiler error “Expect expression.” at the semicolon and offers Cancel or Allow once & explain.](playground-explain.png)

Explanations can be wrong. The compiler remains authoritative, and Explain never edits or runs your code. The editor, compiler and Run work without AI. See [playground security and privacy](playground-security.md#explain-asks-before-every-request) for details.

## Optional function contracts

Use `require` to check a caller's promise and `ensure` to check the result or a change in state. Contracts run with `-debug`, `-contracts` or `-test`. Normal runs omit them. An explicit `-contracts=false` overrides the defaults without disabling `assert` or runtime safety checks.

Try the [withdrawal and undo examples](../testdata/contracts.zac) with `go run . -debug testdata/contracts.zac` or run their tests with `go run . -test testdata/contracts.zac`. See [function contracts](language-specification.md#function-contracts) for `old`, `result` and when to use an ordinary `if`.

## Structured exceptions

Use `rescue KeyError (err)` to handle a missing key without hiding invalid arithmetic. `raise;` preserves the original trace, `retry(2);` allows two more attempts and `ignore;` explicitly accepts a named failure. Empty rescues are now compile errors. See the [migration rules and examples](language-specification.md#handle-only-the-failures-you-understand).

Use `exception family LookupFailure { KeyError, IndexError }` to share a list of rescue filters across functions. `rescue LookupFailure (err)` receives the original exception. See [exception families](language-specification.md#exception-families).

If recovery fails, `err.cause` keeps the previous exception. If cleanup fails during an error, `err.cleanupFailures` keeps each release failure on the original exception. Read `err.frames` for structured call sites. The CLI reports the exception class and `file:line:column`; use `-debug` to include source excerpts even when redirecting stderr. See [failure preservation](adr/0019-preserve-failures-during-recovery-and-cleanup.md) and [source diagnostics](adr/0020-source-aware-diagnostics-and-stack-traces.md).

```sh
go run . -check -lint testdata/exceptions.zac  # compile without running
go run . testdata/exceptions.zac               # run the receipt example
go run . -test testdata/exceptions.zac         # run its assertions
```

## Managed scopes with `use`

`use VerboseLogging(settings) as active { ... }` turns on detailed logging for one block. Zacscript calls `acquire()` on entry and `release(error)` on exit, even on an early return or an exception. `use` is now a reserved word. Run `go run . -test testdata/use.zac` or read the [managed scope example](language-specification.md#managed-scopes-with-use).
