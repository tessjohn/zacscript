# Suggest misspelled names with DidYouMean

**Status:** Implemented. See [output and diagnostics](../language-specification.md#output-and-diagnostics) and the [Ruby compatibility tests](../../suggest_test.go).

## A suggestion belongs beside the error

Save this as `customer.zac`:

```javascript
var customerName = "Zac";
print custmerName;
```

`-check -lint` suggests `customerName` without executing the file. Running `go run . -debug customer.zac` also shows the hint:

```text
NameError: Undefined variable 'custmerName'.
  --> customer.zac:2:7
  2 | print custmerName;
    |       ^^^^^^^^^^^
Did you mean 'customerName'?
```

Keep the [original diagnostic and trace](0020-source-aware-diagnostics-and-stack-traces.md). Offer one spelling when there is a clear winner. Never rewrite source, retry a lookup with a different name, or turn a valid identifier into a keyword.

## Collect names where the lookup failed

The matcher knows about spelling. The compiler and VM know which names would work. Give the matcher distinct, visible spellings, not every identifier in the file.

| Failure | Candidates | Exclude |
| --- | --- | --- |
| Undefined variable or function | Locals, parameters and enclosing bindings visible at that reference, constants, defined globals and built-ins. Include class names for constructor calls. | Expired blocks, later locals, unrelated functions and names interned but never defined. Respect shadowing. |
| Missing method | Callable members of that receiver, including unambiguous methods exposed by [delegation](../../delegation.go). | Hidden or ambiguous forwards, unrelated classes and keywords. Keep a more specific delegation explanation instead of guessing. |
| Missing property | The receiver's live [fields](../../fields.go) and readable methods. | Deleted fields, fields belonging to other instances and nested fields that require an explicit path. A new field assignment is legal. |
| Syntax error after a possible keyword | Only keywords legal at that position. Point the hint at the misspelling even if the parser noticed the next token. | Valid statements, declared identifiers, strings, comments and names after a dot. |

Retain lexical name information at unresolved references while the compiler still knows the scope. Do not capture a value just to suggest its name. Lint can see later global declarations; execution must still report a read before definition. If the exact name is declared later, do not suggest renaming it. Use the original failure context on rethrow, even if fields or globals have changed.

## Match Ruby's spelling tests before tuning the policy

Pin the reference to [`did_you_mean` 1.6.3](https://github.com/ruby/did_you_mean/blob/v1.6.3/lib/did_you_mean/spell_checker.rb). Compare the **ordered candidate list** separately from the **one hint Zacscript prints**. A single cutoff of 0.90, as used by lint today, loses `doo` → `foo`. Replacing Ruby's edit metric everywhere would also change which candidates survive.

1. For comparison, lowercase names and remove `@` as Ruby does. Preserve the original spelling for display. Exclude exact spelling matches. Normal lookup remains case-sensitive.
2. Keep normalized Jaro–Winkler scores of at least 0.77 for inputs up to three characters and 0.834 otherwise. Rank descending as Ruby does, comparing the original candidate to the normalized input. Check the [score fixtures](https://github.com/ruby/did_you_mean/blob/v1.6.3/test/edit_distance/test_jaro_winkler.rb) before reusing the existing scorer. Ruby rounds the transposition count down after halving it.
3. Keep candidates whose ordinary Levenshtein distance on normalized names is at most one quarter of the input length, rounded up. Only if none qualify, Ruby returns the first ranked candidate whose distance is less than the shorter normalized length. Preserve that fallback in the reference cases.
4. For display, suppress a tied best score, including ties before fallback truncation. Never let Go map iteration decide. Collapse duplicate spellings first. Suppress fallback-only guesses more than two edits away: Ruby can suggest `totalProfit` for `totalPrice` when it is the only candidate. A suggestion is optional.

Use **restricted Damerau–Levenshtein** for a narrow exception: when parsing fails and no ordinary keyword match survives, allow one insertion, deletion, substitution or adjacent swap to a unique legal keyword. This catches `fi` → `if` before a condition and `fr` → `for` before a loop header, which Ruby's first filter rejects. Require the surrounding grammar to support the correction. Do not run this rule on arbitrary missing names.

## Keep suggestions out of program state

Attach the hint to the diagnostic, never to `err.message`. A script can already assign `this.corrections` on a custom exception. Reserving `err.corrections` would break it. Keep exception kinds, handlers, causes, cleanup failures, frames, exit codes and stdout unchanged. Do not print a hint for a handled failure. An explicit lint warning is independent of execution.

Keep the existing `-lint` warning format and once-per-name rule. If lint already gave the same hint for the same reference, do not repeat it at runtime. The playground should show the same hint in Run output and on applicable compiler diagnostics while editing. Draft analysis must not execute code to discover receiver fields. Skip suggestions for user-raised errors, contract failures and missing map keys: keys are program data, not identifiers.

## Acceptance tests

Use the upstream dictionaries unchanged in matcher tests, including distractors and ordering. The following table covers all 24 assertions in Ruby's [four spelling tests](https://github.com/ruby/did_you_mean/blob/v1.6.3/test/test_spell_checker.rb). Comma-separated outputs are ordered lists. Test punctuation as plain matcher input, not new Zacscript syntax.

| Input | Ruby matcher result |
| --- | --- |
| `doo` | `foo` |
| `meail` | `email` |
| `fial`, `afil` | `fail` for each |
| `eavl`, `veal` | `eval` for each |
| `suv!`, `suv` | `sub!` and `sub`, respectively |
| `FOo` with `Foo` and `FOo` | `Foo` |
| `gsuv!` | `gsub!`, `gsub` |
| `ssub!` | `sub!`, `sub`, `gsub!` |
| `group` | `groups` |
| `GroupMemberhip`, `GroupMemberhipDecorator` | `GroupMembership` and `GroupMembershipDecorator`, respectively |
| `first_name_change!` | `first_name_change`, `first_name_changed?`, `first_name_will_change!` |
| `product_path` against `proc`, `fooo` against `fork` | None for either |
| `dependents`, `drag`, `set_result` | `descendants`, `drag_to`, `set_result_count`, respectively |
| `name123456` | `name12345`, `name1234`, `name123` |
| Exact `input` in all three string/symbol combinations | None. Symbols become their spelling at the Go test boundary. |

Compare all 11 ASCII Jaro–Winkler pairs rounded to four decimal places. Ruby's four Unicode score cases are outside Zacscript's ASCII identifier grammar. Do not change the scanner to accommodate fixtures.

Adapt the [Ruby lookup tests](https://github.com/ruby/did_you_mean/tree/v1.6.3/test/spell_checking) to observable Zacscript behavior. Extend [lint tests](../../lint_test.go) and [CLI tests](../../main_test.go) before changing the matcher.

| Case | Expected result |
| --- | --- |
| `custmerName` in a local block, nested closure and later REPL input | Suggest the visible `customerName` in each case. Do not suggest a local after its block ends. Test constants, class names, built-ins and undefined assignments too. |
| `score` with `score1` and `score2`, then with `score1` and `score12` | No hint for the tie; `score1` for the unique winner. Reverse insertion order and repeat. Shadowed duplicates count once. |
| `car.strat()` with `start` and `stop` | Suggest `start` directly and through an allowed delegate. Check filtered and ambiguous delegates, a non-callable field, and a receiver without that method. |
| `car.speeed` | Suggest `speed` in either inline field slot and in overflow storage. Delete it and retry: no stale suggestion. Writing a new field produces no hint. |
| `prnit "Hi";`, `fi (true) {}`, `fr (;;) { break; }` | Suggest `print`, `if`, `for`. Keep `var prnit = 5; print prnit;` valid. Never suggest a keyword for `car.prnit()`. |
| Catch, retry, rethrow and nested failures | No unsolicited output in a handler. At most one hint per reported failure, even after repeated formatting. Preserve `err.message` and a user-defined `corrections` field. |
| CLI, redirected stderr, `-debug`, `-check`, `-lint`, playground | Preserve locations, excerpt policy and exit codes 65/70. Check the editor range after non-ASCII string text. A syntax error must not execute the script. |

Ruby's namespaces, private methods, writer suffixes, pattern keys, `require` paths, directory trees, Ractors and exception serialization are not Zacscript features to add. Test their applicable principles here: visibility, legal access, deduplication and preservation of the original error. No Ruby installation should be required by the Go suite.

The [matcher](../../suggest.go) skips spellings over 256 bytes to bound the cost of each comparison. Longer identifiers remain legal. [Unresolved references](../../lookup.go) share lexical name snapshots without retaining local values. Successful lookups do not score candidates. Use `go test -run '^$' -bench '^Benchmark(CompileSmoke|ClosestName)$' -benchmem` to compare compilation and matching costs; run `-bench '^BenchmarkExceptions$/^Plain$'` separately for successful calls.
