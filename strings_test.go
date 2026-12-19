package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStringsCLI(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	binary, script := filepath.Join(dir, "zacscript"), filepath.Join(dir, "strings.zac")
	if output, err := exec.CommandContext(ctx, "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	for _, test := range []struct {
		name, source, output, diagnostic string
		status                           int
	}{
		{"unicode access", `var s = "a茶😀z"; print len(s); print len("é"); print s[1]; print s[2];
			print s[1:3]; print s[:2]; print s[2:]; print s[:]; print s[1:][1];
			assert ""[:] == ""; assert s[4:] == ""; assert s[2:2] == "";
			assert s[true ? 1 : 0 : len(s)-1] == "茶😀";`, "4\n2\n茶\n😀\n茶😀\na茶\n😀z\na茶😀z\n😀\n", "", 0},
		{"strict bounds", `var errors = 0; var s = "茶";
			begin { s[1]; } rescue IndexError { errors += 1; }
			begin { s[-1]; } rescue IndexError { errors += 1; }
			begin { s[1:0]; } rescue IndexError { errors += 1; }
			begin { s[:2]; } rescue IndexError { errors += 1; }
			begin { s[0.5:]; } rescue IndexError { errors += 1; }
			begin { s[0/0]; } rescue IndexError { errors += 1; }
			begin { s[1/0]; } rescue IndexError { errors += 1; }
			print errors;`, "7\n", "", 0},
		{"dynamic strings", `fun read(s) { return s[1:] + s[0]; } print read("茶a");
			fun write(s) { s[0] = "x"; } begin { write("a"); } rescue TypeError(e) { print e.message; }
			begin { read([1]); } rescue TypeError(e) { print e.message; }`, "a茶\nStrings are immutable.\nOnly strings can be sliced.\n", "", 0},
		{"indexed call checks position after arguments", `var n=0;
			begin { "a"[1](n+=1); } rescue IndexError { print n; }
			begin { "a"[0](); } rescue TypeError(e) { print e.message; }`, "1\nCan only call functions and classes.\n", "", 0},
		{"immutable index", `var s="tea"; s[0] += "x";`, "", "Strings are immutable.", 65},
		{"slice type", `var n:num = "tea"[:];`, "", "cannot hold str", 65},
		{"bad bound", `print "tea"[:nil];`, "", "String bounds must be whole numbers.", 65},
		{"combined expressions", `var name = "Zacscript"; var total = 0;
			for (var i=1; i<=100; i+=1) {
				if (i%2 != 0) next;
				total += i**2;
				if (total > 1000) break;
			}
			print "Language: ${name[:3]}\nLength: ${len(name)}\nTotal: ${total}";`, "Language: Zac\nLength: 9\nTotal: 1140\n", "", 0},
		{"decimal conversion preserves print", `print 1000000; var n:str = str(1000000);
			print "n=" + n; print "${-0} ${1/8} ${0.0000001} ${1/0} ${-1/0} ${0/0}";`,
			"1e+06\nn=1000000\n-0 0.125 0.0000001 +Inf -Inf NaN\n", "", 0},
		{"cycles and quoted items", `var a = ["tea", 1000000, nil, true]; push(a,a);
			var m = HashMap(); m[nil] = m; print str(a); print "${a} ${m}";`,
			"[\"tea\", 1000000, nil, true, [...]]\n[\"tea\", 1000000, nil, true, [...]] <HashMap>\n", "", 0},
		{"ordered evaluation and shadowing", `var i = 0; fun tick() { i = i+1; return i; }
			var saved = str; { var str = nil; print "${tick()}${tick()} ${saved(i)}"; }
			var a = [1]; print "${a} ${a[0] = 2} ${a}";`, "12 2\n[1] 2 [2]\n", "", 0},
		{"nested expressions", `print "x=${1+2} ${true ? "茶${4 /* } */}" : missing}";
			assert "${42}" == str(42);`, "x=3 茶4\n", "", 0},
		{"rescue rethrow inside interpolation", `exception E;
			begin {
				print "value=${(fun() {
					begin { raise E("original"); }
					rescue E { raise; }
					rescue { return 8; }
				})()}";
			} rescue E (e) { print e.message; }`, "original\n", "", 0},
		{"escapes and paths", `const path = "C:\\new\\tea\q"; print path;
			print "\"\${x}\"\n\t\\${3}\r!"; print "\\";`, "C:\\new\\tea\\q\n\"${x}\"\n\t\\3\r!\n\\\n", "", 0},
		{"assertion literal", `begin { assert false, "\"bad\"\n\${x}!"; } rescue AssertionError (e) { print e.message; }`,
			"Assertion failed: \"bad\"\n${x}!\n", "", 0},
		{"runtime failure stops evaluation", `var n=0; begin { print "${missing}${n=1}"; } rescue NameError { print n; }`, "0\n", "", 0},
		{"contract expression", `fun f(x) { require "${x}" == "1"; return x; } print f(1);`, "1\n", "", 0},
		{"arity", `str();`, "", "Expected 1 arguments but got 0.", 65},
		{"dynamic arity", `fun f(g) { g(1,2); } f(str);`, "", "Expected 1 arguments but got 2.", 70},
		{"typed result", `var n:num = str(1);`, "", "cannot hold str", 65},
		{"strict addition", `print "n=" + 1;`, "", "Operands must be two numbers or two strings.", 65},
		{"literal message only", `assert true, "${1}";`, "", "Expect a string message", 65},
		{"constant initializer", `const x = "${1}";`, "", "Constant expression cannot interpolate", 65},
		{"empty expression", `print "${}";`, "", "Expect expression.", 65},
		{"extra expression", `print "${1 2}";`, "", "Expect '}' after interpolation expression.", 65},
		{"missing end", `print "${1`, "", "Unterminated interpolation.", 65},
		{"escaped closing quote", `print "abc\"`, "", "Unterminated string.", 65},
		{"physical lines", `print "\n\"
${1 + }";`, "", script + ":2:7", 65},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(script, []byte(test.source), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, binary, script)
			var out, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &stderr
			cmd.Run()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != test.status || out.String() != test.output ||
				!strings.Contains(stderr.String(), test.diagnostic) || test.status == 0 && stderr.Len() != 0 {
				t.Fatalf("got %v stdout=%q stderr=%q; want exit=%d stdout=%q diagnostic=%q", cmd.ProcessState, out.String(), stderr.String(), test.status, test.output, test.diagnostic)
			}
		})
	}
}
