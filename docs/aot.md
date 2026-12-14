# Experimental Go back end

`zacscript -emit-go path` writes a standalone Go program to stdout without
running the script. Build it outside the Zacscript package, for example from
the repository root:

```sh
out=$(mktemp -d)
go build -o "$out/zacscript" .
for name in loop calls; do
  "$out/zacscript" -emit-go "benchmarks/micro/$name.zac" > "$out/$name.go" &&
    go build -o "$out/$name" "$out/$name.go" &&
    "$out/$name" || exit 1
done
```

Both benchmarks assert their answers and print nothing on success. The
generated files import only the Go standard library. `-emit-go` requires one
file and cannot be combined with other flags. Regular execution uses the VM.

This tests the [performance study's Go compiler idea](performance.md), not a
JIT. The normal compiler produces the script and function chunks. The emitter
follows branches to compute the stack height at each reachable instruction,
then writes Go operations on fixed frame slots, labels and jumps. Function
values select generated Go functions by ID. Even annotated functions use
tagged values and runtime checks, not specialized `float64` signatures.

## Scope

- Numbers, booleans, nil, arithmetic, comparisons, truthiness, short-circuit
  logic, locals, globals, branches, numeric loops, function calls including
  recursion, returns, `print`, standalone expressions and `assert`.
- Runtime annotations for non-nullable `num`, `bool` and `fun`. Contracts are
  off as in normal file execution. Assertion messages are diagnostic data;
  strings as runtime values, collections, classes, built-ins (including
  rebinding their global names), exceptions and `use` are unsupported.
- Unsupported reachable bytecode, constants or type checks stop emission with
  status 65 and no Go output. This includes function bodies even if never
  called. The emitter assumes fresh compiler output, not arbitrary bytecode.
- Generated runtime errors, including failed assertions, exit with status 70.
  Messages are abbreviated and omit VM stack traces and source locations.

`go test -run '^TestAOT$' .` builds the CLI and generated programs and compares
their stdout and exit status with the interpreter. It also checks rejection
of unsupported programs.
