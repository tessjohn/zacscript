# Iterate over strings and HashMap keys with `for … in`

**Status** Implemented

## Decision

Extend `for (var item in source)` to strings and HashMaps. Strings yield one string per Unicode code point, matching `len` and indexing. Maps yield keys in unspecified order, resolving the [open question in ADR 0013](0013-add-lists.md#open-questions). A single loop variable can represent every key, including `nil`, without introducing tuples or destructuring.

## How other languages iterate

These are common built-in types and idioms. Other container types in the same language may make different choices.

| Language | Map iteration | Order | Text iteration |
|---|---|---|---|
| Zacscript | `for (var k in m)` gives keys | Unspecified | `for (var ch in s)` gives one-code-point strings |
| [Python](https://docs.python.org/3/library/stdtypes.html#mapping-types-dict) | `for k in d` gives keys; `d.items()` gives pairs | Insertion | `for ch in s` gives one-code-point strings |
| [Ruby](https://docs.ruby-lang.org/en/master/Hash.html) | `each` gives pairs; `each_key` gives keys | Insertion | `each_char` gives characters in the string's encoding |
| [Go](https://go.dev/ref/spec#For_range) | `range m` gives keys or keys and values | Unspecified | Two-variable `range s` gives byte offsets and runes; one variable gets offsets |
| [JavaScript](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Map) | `for…of` on `Map` gives pairs; `keys()` gives keys | Insertion | `for…of` gives code-point strings |
| [Rust](https://doc.rust-lang.org/std/collections/struct.HashMap.html) | `&HashMap` gives key and value references | Arbitrary | `chars()` gives Unicode scalar values |
| [Java](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/util/HashMap.html) | `keySet()` or `entrySet()` on `HashMap` | Unspecified | `codePoints()` gives integers; `charAt` reads UTF-16 units |
| [C#](https://learn.microsoft.com/en-us/dotnet/api/system.collections.generic.dictionary-2) | `foreach` on `Dictionary` gives key/value pairs | Unspecified by contract | `foreach` on strings gives UTF-16 units; `EnumerateRunes()` gives scalar values |
| [Swift](https://docs.swift.org/swift-book/documentation/the-swift-programming-language/stringsandcharacters/) | `Dictionary` gives pairs | Unspecified | `Character` represents an extended grapheme cluster, which can contain several code points |

## Implementation and trade-offs

The compiler evaluates the source once. `OP_FOR_EACH` uses three adjacent locals: source, cursor and current item. Existing scope cleanup handles `next`, `break`, returns and exceptions. Lists retain their live numeric index, including visits to appended items.

For a string the cursor is a UTF-8 byte offset. Decode the next code point and advance by its encoded width. A full pass scans the text once without materializing a character list. The cursor uses constant space; the VM interns the yielded strings as usual.

For a map the cursor becomes a private list of starting keys that both garbage collectors already trace. Building it scans the table capacity and stores one value per live key, even if the loop breaks early. Each step removes a pending key and checks whether it still exists. This costs an extra lookup but resizing cannot skip or duplicate an original key. The loop sees updated values through ordinary map reads and ignores new keys. A key deleted and reinserted before its turn is present again.

Python discourages adding or deleting keys during dictionary iteration. Ruby rejects adding new keys during iteration. Go allows inserted keys to appear or be skipped. Zacscript fixes the candidate keys at entry so a loop that adds a fresh key on every step still terminates. Insertion order would require extra bookkeeping on ordinary map writes and deletes; this choice charges only loops for the snapshot.
