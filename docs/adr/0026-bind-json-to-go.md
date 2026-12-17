# Use Go’s encoding/json for Zacscript JSON

**Status:** Proposed. The examples describe the intended API for the CLI and WASM playground.

```javascript
var cart = jsonParse("{\"items\":[{\"qty\":2}]}");
cart["items"][0]["qty"] += 1;
print jsonStringify(cart); // {"items":[{"qty":3}]}
```

## Decision

Expose two ordinary one-argument built-ins through the [VM’s native function mechanism](../../vm.go), following the collection functions in [ADR 0013](0013-add-lists.md). `jsonParse(text)` accepts a string and returns a dynamically typed value. `jsonStringify(value)` returns a compact JSON string. Neither requires new syntax, bytecode or a JSON type.

Go is the **host language** because it runs the Zacscript interpreter. A **binding** is the Go code that connects a Zacscript call to a Go function. For example, `jsonParse("[true, null]")` gives Go’s decoder the text `[true, null]`. The binding turns the tokens into a Zacscript list containing `true` and `nil`. Scripts never import Go packages or see Go pointers, and they cannot call arbitrary Go functions.

## Go reads and writes JSON; Zacscript defines the values

Use [RFC 8259](https://www.rfc-editor.org/rfc/rfc8259.html) for syntax and Go’s [encoding/json](https://pkg.go.dev/encoding/json) for tokenization, number syntax, escaping and serialization. Parse the runtime string after Zacscript has processed source escapes. Require exactly one value, including a scalar, followed only by JSON whitespace and end of input.

| JSON | Zacscript rule |
| --- | --- |
| Object | Build a fresh `HashMap`. Reject duplicate decoded names, including `"a"` and `"\u0061"` in the same object. Serialize only string keys, in sorted order. |
| Array | Build a fresh flexible list. Preserve order and distinguish `[]` from `{}` and `null`. |
| String, boolean, null | Use `str`, `bool` and `nil`. A key whose value is `nil` still exists. |
| Number | Use `num` with normal `float64` rounding for fractions. Reject overflow, non-finite values and integers outside ±9,007,199,254,740,991 in either direction. Use strings for larger identifiers. |

Read with `Decoder.Token()` and `UseNumber()`. Check names before insertion and numeric range before conversion, including exponent notation. A direct `json.Unmarshal` into `any` can overwrite a duplicate key or round `9007199254740993` to `9007199254740992` before the binding can report it. Intern strings and keep partially built containers reachable during allocation under both collectors ([ADR 0021](0021-compact-runtime-values.md)).

For output, convert only supported data to Go values and call `json.Marshal`. Reject functions, classes, instances and other unsupported values. Track containers on the current path: a list containing itself fails, while two references to the same child serialize twice. Bound nesting and expanded output during traversal, before allocating the full result.

## Failures are distinguishable from null

Use `TypeError` for a non-string argument to `jsonParse`. Raise a recoverable `JsonError` for malformed JSON, duplicate names, range or resource limits, cycles and unsupported output. Include a byte offset for syntax errors or a value path for conversion failures. This lets callers use [selective rescue](0015-add-structured-exceptions.md) without confusing an error with `jsonParse("null")`.

## Why reuse Go?

The [Expr language](https://github.com/expr-lang/expr/blob/master/builtin/builtin.go) and [GopherLua’s JSON extension](https://github.com/layeh/gopher-json/blob/master/json.go) also expose Go’s JSON library through language functions. A handwritten parser would duplicate string, number and nesting rules. Calling JavaScript’s `JSON.parse` in the browser would leave the CLI needing a second implementation. One Go binding serves both targets without an external dependency.

Run the example and the same failure cases in the CLI and WASM worker. For supported values within the limits, parsing serialized output must preserve scalar values, list order and map entries recursively. Compare map contents rather than object identity. Original spacing, number spelling and shared references need not survive.
