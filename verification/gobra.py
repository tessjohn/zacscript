"""Emit a Gobra input from the current gofmt-formatted Go helpers (ADR 0027)."""

from pathlib import Path


def function(source, signature, result, contract):
    # Require the exact signature and preserve the body, including nested blocks.
    start = source.index("\n" + signature + " {") + 1
    end = source.index("\n", start)
    if not source[start:end].endswith("}"):
        end = source.index("\n}", start) + 2
    prefix, return_type = signature.rsplit(" ", 1)
    print(contract.strip())
    print(f"{prefix} ({result} {return_type})" + source[start + len(signature):end])


scanner = Path("scanner.go").read_text()
types = Path("types.go").read_text()
print(types[:types.index("\nvar builtinTypes")])
print(types[types.index("type verdict uint8"):types.index("// accepts compares")])

function(scanner, "func isDigit(c byte) bool", "ok", """
ensures ok == (48 <= c && c < 58)
decreases
""")
function(scanner, "func isAlpha(c byte) bool", "ok", """
ensures ok == ((65 <= c && c < 91) || (97 <= c && c < 123) || c == 95)
decreases
""")
function(types, "func (t staticType) known() bool", "b", """
ensures b == (t.kind != typeUnknown)
""")
function(types, "func (t staticType) fixed() staticType", "r", """
ensures t.kind == typeNil ==> r == staticType{}
ensures t.kind != typeNil ==> r == t
""")

# List comparison is outside the proof. Any reachable call must fail verification.
print("requires false\nfunc (t staticType) sameAs(other staticType) bool")
function(types, "func accepts(want, got staticType) verdict", "v", """
requires want.kind == typeNum || want.kind == typeStr || want.kind == typeBool
ensures got.kind == typeUnknown ==> v == verdictMaybe
ensures got.kind == typeNil ==> v == (want.nilable ? verdictYes : verdictNo)
ensures got.kind != typeUnknown && got.kind != typeNil && got.kind != want.kind ==> v == verdictNo
ensures got.kind == want.kind ==> v == (got.nilable && !want.nilable ? verdictMaybe : verdictYes)
""")

function(Path("defer.go").read_text(), "func nextDeferred(count, owner, keep int) int", "i", """
requires count >= 0 && owner >= 0 && keep >= 0
ensures (i == -1) == (count == 0 || owner <= keep)
ensures i != -1 ==> 0 <= i && i < count && i + 1 == count
decreases
""")

# Model popping a single frame's registrations before dispatch. The result
# of a call cannot change which of the original indices comes next.
print("""
requires 0 <= n && n <= 9223372036854775807 && owner > keep && keep >= 0
ensures attempted == n
decreases
func drainFrame(n, owner, keep int) (attempted int) {
    remaining := n
    attempted = 0
    invariant 0 <= remaining && remaining <= n
    invariant attempted == n - remaining
    decreases remaining
    for remaining > 0 {
        i := nextDeferred(remaining, owner, keep)
        assert i == n - attempted - 1
        remaining = i
        attempted++
    }
    return attempted
}
""")
