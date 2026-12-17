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
