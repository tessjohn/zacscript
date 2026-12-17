# Defer a call until the function exits

**Status:** Implemented in the interpreter. [Run the example](../../testdata/defer.zac) with `go run . -test testdata/defer.zac`. Caller-defined `defer … ensure …` remains a proposal.

## It's not procrastination. It's `defer`.

> If someone else can do it, delegate it.\
> If it can wait, defer it.\
> Either way, make sure it gets done.

What I like about [Go's `defer`](https://go.dev/doc/effective_go#defer) is where I get to write the cleanup. The moment I add an item to a list, I know whether I owe the caller a `pop`. Why make me remember that at every return?

## Decision: register the call now, run it on the way out

Write `defer call(...);` inside a function or method. Only the final call waits. Here the postcondition checks the list length after cleanup:

```javascript
fun formatPath(path: [str], name: str): str {
    ensure len(path) == old(len(path));
    push(path, name);
    defer pop(path);

    if (len(path) == 1) return name;
    var text = path[0];
    for (var i = 1; i < len(path); i += 1) text += "/" + path[i];
    return text;
}
```

The caller lends us a list of parent names. We need the new name on the list while we build the string. Both returns hand the caller a string and leave its list as we found it. If formatting raises an exception, the same `pop` runs. If `push` itself fails, we never reach `defer`, so we never remove a parent by mistake.

### What the call remembers

Evaluate the callable and arguments once, in ordinary evaluation order, when execution reaches `defer`. If evaluation fails, register nothing. Save values, not expressions. Reassigning `path` later cannot redirect the `pop`; mutating the saved list is visible to it. No snapshot or rollback occurs.

Use ordinary [saved method rules](../language-specification.md#replace-parts-without-invalidating-saved-forwarders). A bound method keeps its receiver. A saved forwarder follows that receiver's current delegate when called. Use `use` when cleanup must stay bound to the exact part that acquired a resource.

Keep ordinary compile-time call checks. Perform runtime call checks when invoking the saved call. Reject a bare value, an arbitrary block or a top-level `defer`. Discard the return value: returning `false` does not signal a cleanup failure.

### When calls run

Each invocation owns its own stack of calls. Run each registration once, newest first, on explicit return, fallthrough or an escaping exception. The caller waits for cleanup. A local `rescue`, `retry`, `break` or `next` does not exit the function. Reaching `defer` again registers another call, even in a loop or a retried block.

On return, evaluate and type-check the return value first. Exit active `use` blocks, run deferred calls, then check enabled function `ensure` clauses before delivering the saved result. This lets a postcondition observe the restored list. A deferred call that needs an active manager belongs inside the `use` block as an ordinary call, since the manager has already released by function exit.

On failure, finish unwinding the function's inner scopes first. Run its deferred calls before handing the failure to the caller. A handler in a function we have already exited cannot catch a failure from its own deferred calls.

### What if cleanup fails?

Follow [ADR 0019](0019-preserve-failures-during-recovery-and-cleanup.md). Keep attempting older calls. If a failure is already escaping, preserve its identity and trace and append cleanup failures to `err.cleanupFailures` in execution order. Otherwise the first cleanup failure replaces the pending return and later failures attach to it. Skip normal postconditions on a failed exit. A contract violation stays fatal.

## Who owns cleanup, and who checks it?

| Choice | Who chooses the action? | When does it run? | How can I check the outcome? |
| --- | --- | --- | --- |
| `use` | The manager defines `release(error)`. | On leaving the block after successful acquisition, including before a retry. | Put `ensure` on `release` to check its normal return even during exception handling. |
| `defer` | The caller registers a call. | On leaving the function, after active managers release. | Put `ensure` on the cleanup function, or check the final state on the enclosing function's normal return. |
| Verified `defer` (proposal only) | The caller would also specify a condition at the registration site. | Immediately after that individual cleanup returns. | Would allow different callers to demand different outcomes without changing the cleanup function. |

[ADR 0015](0015-add-structured-exceptions.md) sketched function-scoped `defer`. [ADR 0017](0017-managed-scopes-with-use.md) chose block-scoped `use` instead. Keep that decision for managed resources. A manager defines `acquire()` and `release(error)` once. The VM saves the release method, registers it only after successful acquisition and calls it on block exit, including early returns and exceptional exits.

The difference is who knows how long the work should last. A logging manager knows how to restore a setting for each attempt. The author of `formatPath` knows that one particular `push` is temporary. A list should not have to implement a resource protocol to express that.

The [logging example](../../testdata/use.zac) illustrates why the location of the check matters. In a test with restoration removed, `release` ran but left logging enabled. Adding `ensure this.settings.verbose == this.previous;` to `release` caught the mistake with contracts enabled. When the body also raised `IndexError`, that error stayed primary and the contract violation appeared under `cleanupFailures`. An enclosing function's postcondition alone cannot check an exceptional exit. Contracts are optional; cleanup always runs on language-level exits.

## Implementation and verification

`OP_DEFER` saves the callable, arguments, source location and owning frame depth on a VM stack. Both collectors trace the saved values. Each exit pops a registration before dispatch, so a failed call cannot run twice. During exception propagation the VM drains only frames deeper than the next handler. It uses the same failure preservation rules as `use`. On a successful return, `OP_RUN_DEFERS` runs before enabled postconditions. A loop can retain many registrations until return. Prefer `use` for per-iteration resources.

The [Gobra pilot](../../verification/gobra.py) checks the actual [selection helper](../../defer.go) with overflow checking. An empty stack or a surviving owner yields no call. Otherwise the helper selects the last valid index. A separate loop model proves that repeatedly removing that index for one exiting frame visits each registration once in reverse order and terminates. This is not a proof that the VM always reaches cleanup or that user code terminates or succeeds.

The [interpreter tests](../../defer_test.go) cover those integration boundaries: registration side effects, recursion, saved forwarders, retries, both collectors, return values, nested failures and contracts. No guarantee covers abrupt process termination.

## What waits

Start with plain `defer`. It promises an attempt, not success. A future proposal for `defer … ensure …` must decide when `old` takes its snapshot and whether verification runs when ordinary contracts are disabled. Success-only and failure-only calls, cancellation and automatic rollback are separate decisions.
