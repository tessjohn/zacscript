# Zacscript reliability features

**Zacscript lets a function state its promises, limits how often failed work can restart, and keeps the original error visible when cleanup also fails.** The combination distinguishes it from Ruby, Python, Go and Rust.

Consider a checkout that charges a card, sends a receipt and closes a connection. If closing fails after a declined payment, the caller still needs to see the decline. If receipt delivery times out, retrying the whole checkout could charge the customer twice.

## Which guarantees come with the language?

| Behavior | Zacscript | Ruby | Python | Go | Rust |
| --- | --- | --- | --- | --- | --- |
| Check inputs | `require` | Guard or gem | Guard or decorator | Explicit check | Types, check or crate |
| Check successful return | `ensure` with `result` | Check or gem | Check or decorator | Check before return | Check or crate |
| Compare with prior state | `old(expr)` | Save value | Save value | Save value | Copy or clone |
| Restart protected work | `retry` | `retry` | Loop | Loop | Loop |
| Cap retries | `retry(2)` | Counter | Loop or library | Loop or library | Loop or crate |
| Select failures | Exact classes and closed families | Class hierarchy | Class hierarchy or tuple | `errors.Is` / `As` | Match variants |
| Ignore a named failure | Explicit `ignore;` | Empty handler possible | `pass` | Discard or check | Explicit discard or match |
| Release resources | `use` per block, `defer` per function | Block or `ensure` | `with` or `finally` | `defer` | `Drop` |
| Keep both failures | Primary plus `cleanupFailures` | Cleanup may replace original with cause | Cleanup may replace original with context | Combine with `errors.Join` | Return cleanup errors explicitly; `Drop` cannot return a `Result` |

Ruby’s `ensure` runs cleanup. Zacscript’s `ensure` checks a promise after a successful return and cleanup. Rust’s type system can prevent some invalid inputs before execution, while Zacscript’s behavioral checks run when enabled. Libraries can provide similar behavior in the other languages.

## What happens during checkout?

| Situation | Zacscript behavior |
| --- | --- |
| A quantity violates a precondition | With contracts enabled, `require quantity > 0;` stops the call before the body. Contract violations bypass `rescue`. Use ordinary validation for expected customer errors. |
| An operation promises to remove one item | `ensure len(items) == old(len(items)) - 1;` compares with the entry count. `old(items)` alone keeps a reference to the same mutable list. |
| Sending the receipt times out | `retry(2)` allows the initial attempt plus two restarts. Put only receipt delivery inside the protected block. Retry does not roll back effects. |
| Payment and cleanup both fail | The payment error stays primary. Inspect `err.cleanupFailures` for release errors, innermost first. Rescue filters match the primary error. |
| Cleanup fails before a retry starts | A failed release cancels the restart. The cancelled attempt does not consume the retry budget. |

**Contracts are opt-in for ordinary runs.** `-debug` and `-test` enable them by default; `-contracts` enables them explicitly. `assert` and fixed-type checks remain active independently.

## Full five-language comparison

Download the [interactive comparison](feature-comparison.html) and open it in a browser to search 238 feature rows across 10 groups. Select **Errors, resources and contracts** for 25 detailed rows.

This snapshot covers [Zacscript a28b084](https://github.com/tessjohn/zacscript/commit/a28b0842a1deba622f38e9f8f86996cd6cada661). See the design decisions for [contracts](adr/0014-add-function-contracts.md), [exceptions](adr/0015-add-structured-exceptions.md), [managed scopes](adr/0017-managed-scopes-with-use.md), [exception families](adr/0018-classify-errors-with-exception-families.md) and [cleanup failures](adr/0019-preserve-failures-during-recovery-and-cleanup.md), plus the [contract](../contracts_test.go), [managed scope](../use_test.go) and [recovery tests](../recovery_test.go). The checkout illustrates language rules, not a payment integration.
