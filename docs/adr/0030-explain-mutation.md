# Explain mutation at the call site

**Status:** Accepted. Explicit permissions apply in both modes. Strict checking of omitted permissions is opt-in.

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

Explanations and permission checks share the compiler's lexical bindings, expression boundaries, calls and source positions. Record parameter and receiver paths, then substitute actual arguments at known calls. Retain the original write location through aliases and forwarding calls. Only declared and granted positions travel into the VM. Human and versioned JSON reports use the same static result without executing the program.

Mutation is information. Reserve lint warnings for actionable risks and errors for broken guarantees. Never guess intent from a function name. A write in the source doesn't mean a branch will run. Report possible mutations and explicitly mark unresolved behaviour unknown. No findings is not a purity guarantee.

## Read the report

Save the example as `scores.zac`. Run `zacscript -explain scores.zac:6` to select entries starting on line 6, or omit `:6` to include the function definition. The call may modify `scores` because of the indexed write on line 3.

`zacscript -explain -json scores.zac` writes one object to stdout with `schemaVersion: 1` and source-ordered `entries`. Each entry has an `expression`, `location` and `effects`. Locations and origins use `file`, `line` and `column`, counting from one. Diagnostics stay on stderr. No new lint diagnostics are introduced.

- Optional `declaredMut` on a definition and `grantedMut` on a call list explicit positions. Zero means the receiver. Arguments start at one. A permission may appear even when `effects` is empty.
- `kind: mutation` identifies a `target` and optional `path` (`.field` or `[]` for an index). `parameter` counts from one in the enclosing function; `argument` counts from one at the call. `receiver` identifies `this`. `alias` marks a local alias and `indirect` marks propagation through a function. Omitted flags are false.
- `certainty: established` identifies a direct write in a body, including a known mutating built-in. It doesn't predict execution. Call sites and propagated writes use `possible`. `origin` points to the write.
- `kind: unknown` with `certainty: unknown` gives a `reason` and the unresolved operation's origin. This includes recursion edges, callbacks, captured targets, unresolved aliases and dynamic calls. A method can have both a known candidate and unknown effects because a field can shadow it. Propagation stops after 256 paths per call and reports uncertainty.

The first phase follows simple local aliases and uniquely defined top-level functions. It does not prove reachability, track object identity across stores, or infer general effects such as I/O or escaping exceptions. It skips writes confined to fresh local lists. Empty `effects` means no mutation detected within this scope.

## The meaning of `mut` stays the same in both modes

**Infer first. Enforce when asked.** A declaration requests permission and a call grants it. `mut scores` and `mut scores: [num]` request the same permission. Changing a function body within its permissions never silently changes what callers grant.

| For each parameter or receiver | Normal | `-strict` |
|---|---|---|
| Declared `mut` | Caller must grant `mut` | Caller must grant `mut` |
| Unmarked | Infer writes. Caller may acknowledge them. | Read-only. Reject writes and extra grants. |
| Mutating built-in | Existing calls still work | Mark the first argument `mut` |

```javascript
class Account {
    init(balance) { this.balance = balance; }
    mut transfer(mut destination, amount) {
        this.balance -= amount;
        destination.balance += amount;
    }
}
var alice = Account(100);
var bob = Account(0);
mut alice.transfer(mut bob, 25);
```

The first `mut` at the call grants permission for `alice` (slot zero, `this`). The second grants permission for `bob` (slot one). Neither changes how the VM selects a method. Construction creates a new receiver, so direct initialization needs no grant. Calling `init` again on an existing object is different: strict mode requires receiver permission.

## Check a call when its target is known

Check known signatures before execution, including recursive edges. Check the actual callable before entering its body when a field, callback, saved method or delegate determines the target at runtime. A missing runtime grant raises `TypeError` after argument evaluation. A deferred call uses the grants at registration. `-check` cannot predict the outcome of runtime dispatch.

In strict mode, verify the caller can grant each marked position even when the target is unknown. Follow local aliases and reject unresolved write targets. A fresh container can still hold borrowed objects. At a write the VM also checks whether an active call received that object only in read-only positions. Passing the same object twice with one mutable position still allows writes through that position. These are [permissions on access paths](../language-specification.md#mutation-permissions), not exclusive ownership or a guarantee of object immutability. Explanations retain uncertainty about effects even when the declared permissions suffice to check a call.
