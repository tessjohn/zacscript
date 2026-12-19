# Explain mutation at the call site

**Status:** First phase: static explanations. Mutation permissions and strict mode are future work.

## Nothing consequential should be hidden in plain sight.

Passing information can give someone permission to change it. Today, looking at `adjust(scores)` alone won't tell you whether that happens. Let the compiler explain the consequences without requiring new syntax.

```javascript
fun adjust(numbers) {
    var alias = numbers;
    alias[0] = 100;
}
var scores = [10, 20];
adjust(scores);
```

## Collect evidence once

Only `-explain` requests mutation analysis. Reuse the compiler's lexical bindings, expression boundaries, calls and source positions. Record parameter and receiver paths, then substitute actual arguments at known calls. Retain the original write location through aliases and forwarding calls. Keep these facts out of the VM. Human and versioned JSON reports use the same result; neither executes the program or asks a model to interpret it.

Mutation is information. Reserve lint warnings for actionable risks and errors for broken guarantees. Never guess intent from a function name. A write in the source doesn't mean a branch will run. Report possible mutations and explicitly mark unresolved behaviour unknown. No findings is not a purity guarantee.

## Read the report

Save the example as `scores.zac`. Run `zacscript -explain scores.zac:6` to select entries starting on line 6, or omit `:6` to include the function definition. The call may modify `scores` because of the indexed write on line 3.

`zacscript -explain -json scores.zac` writes one object to stdout with `schemaVersion: 1` and source-ordered `entries`. Each entry has an `expression`, `location` and `effects`. Locations and origins use `file`, `line` and `column`, counting from one. Diagnostics stay on stderr. No new lint diagnostics are introduced.

- `kind: mutation` identifies a `target` and optional `path` (`.field` or `[]` for an index). `parameter` counts from one in the enclosing function; `argument` counts from one at the call. `receiver` identifies `this`. `alias` marks a local alias and `indirect` marks propagation through a function. Omitted flags are false.
- `certainty: established` identifies a direct write in a body, including a known mutating built-in. It doesn't predict execution. Call sites and propagated writes use `possible`. `origin` points to the write.
- `kind: unknown` with `certainty: unknown` gives a `reason` and the unresolved operation's origin. This includes recursion edges, callbacks, captured targets, unresolved aliases and dynamic calls. A method can have both a known candidate and unknown effects because a field can shadow it. Propagation stops after 256 paths per call and reports uncertainty.

The first phase follows simple local aliases and uniquely defined top-level functions. It does not prove reachability, track object identity across stores, or infer general effects such as I/O or escaping exceptions. It skips writes confined to fresh local lists. Empty `effects` means no mutation detected within this scope.

The WASM playground exposes the same versioned report through **Effects**. It analyzes the current draft without running it, supports showing the whole program or the selected lines, and keeps the optional AI Explain action separate. See [Playground security and privacy](../playground-security.md#effects-explains-possible-mutations-without-executing-the-draft).

## Preserve permission information from day one

Keep parameter positions distinct from names, receiver fields distinct from arguments, and direct writes distinct from propagation through aliases and calls. Retain certainty and source origins. Test these distinctions now so later checks can use the same analysis, including when two parameters receive the same object.

A future `mut` could express permission independently of type annotations (`mut scores` or `mut scores: [num]`). An explicit read-only promise would need to cover indirect writes too. A future `-strict` mode could require permission at declaration and call sites. Unknown behaviour must never count as proof of read-only access. Before enforcing these rules, address dynamic dispatch, shared references, escaping values and recursive calls. None of these proposals changes today's syntax, successful builds or runtime contracts.
