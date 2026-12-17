# Conformance suite

**Each file here is a complete program with its expected behavior written in its comments.** `go test` runs them through the CLI as `TestConformance`, so CI checks them on every push. Run just this suite with:

```sh
go test -run TestConformance .
```

`zacscript/` holds Zacscript's own fixtures, one per area of the [grammar](../../docs/grammar.md), plus one file for each kind of compile and runtime error. All of them must pass.

`lox/` holds the [Crafting Interpreters](https://github.com/munificent/craftinginterpreters) test corpus, unchanged. It is the set the book's clox suite runs, which leaves out benchmarks and the early scanning and expression chapters. 165 of 246 fixtures pass. [DIVERGENCES](lox/DIVERGENCES) lists the other 81 with a reason each, such as no inheritance, read-only closures, stable variable types or error wording. A listed fixture must still fail, so fixing a difference fails the test until you delete its line.

## Write a fixture

Fixtures use the upstream comment format, so a Lox file and a Zacscript file read the same way:

| Comment | Expects |
|---|---|
| `// expect: text` | The next line of standard output. Lines must appear in order. |
| `// Error at 'x': message` | A compile error at `x` on this line. The run must exit with status 65 and report no other errors. |
| `// [line 3] Error at end: message` | A compile error on another line. |
| `// expect runtime error: Kind: message` | An uncaught error raised on this line. The run must exit with status 70. Lox fixtures leave out the `Kind: ` prefix. |
| `// flags: -contracts` | CLI flags for this file. It must be a whole line. |

A fixture can expect compile errors or a runtime error, not both. Without either it must exit with status 0. Write each expectation from the language guide and grammar, then run the test. Copying the interpreter's current output into a fixture would only record what it does today.

To update the upstream corpus, copy its `test` directory over `lox/`, leaving out `benchmark`, `scanning` and `expressions`. Update the commit in [lox/LICENSE](lox/LICENSE), run the suite, and give each new failure a line in `DIVERGENCES`.
