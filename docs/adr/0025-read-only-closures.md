# Capture effectively final locals in closures

**Status:** Implemented in the interpreter and WASM playground.

## Context

A reusable predicate such as `atLeast(70)` needs to remember its threshold after the call returns. A global threshold would give every predicate the same state. A class with a field and a bound method works, but adds a declaration for a one-line decision.

```javascript
fun atLeast(minimum) { return score => score >= minimum; }
var passes = atLeast(70);
var excellent = atLeast(90);
print filter([62, 75, 90], passes);    // [75, 90]
print filter([62, 75, 90], excellent); // [90]
```

## Decision

Named functions, anonymous `fun` expressions and arrows use lexical scope. A captured parameter or local must be effectively final: the compiler rejects any assignment to that binding after initialization, even before the closure appears or in an untaken branch. Capturing an object copies its reference. Its fields or entries can still change. Globals remain live, and constants stay inline. Each `for … in` iteration captures its current item.

Ruby blocks and Go function literals can reassign an enclosing variable. Python nested functions can do so with `nonlocal`. We chose a narrower rule: use an explicit accumulator for `reduce` or a shared object for changing state. This avoids the shared mutable cells and stack-slot closing rules used by [Crafting Interpreters, chapter 25](https://craftinginterpreters.com/closures.html), including during exception unwinding.

## Execution and cost

The compiler records each distinct source once, forwarding through intermediate functions. `OP_CLOSURE` shares compiled code and copies just those values into a new function instance. `OP_GET_CAPTURE` reads by index. Neither string collector needs to keep an entire stack frame alive. Functions without captures keep the existing constant path. Capturing a large collection can still keep that entire collection alive.

The [collection library](../../collections.zac) compiles once on first use. It calls callbacks through ordinary VM frames so exceptions, cleanup and contracts follow existing rules. Private primitives check collection kinds, report duplicate keys and sort decorated items. Compared with a handwritten loop, helpers pay for callback calls and eager intermediate collections. No speedup is assumed. The experimental numeric Go generator does not support captures.

Follow [ADR 0024](0024-collection-iteration.md) for iteration and mutation. HashMap order is unspecified, so `mapKeys` rejects collisions instead of silently choosing a winner. `sortBy` evaluates the key once per item and preserves ties. See the [callback reference](../functions.md#collection-callbacks).
