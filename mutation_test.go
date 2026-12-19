package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestMutationPermissions(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"alias", `fun edit(xs) { var y = xs.items; y[0].score += 1; }`, "Declare 'mut xs'"},
		{"forward", `fun outer(xs) { var y = xs; edit(mut y); } fun edit(mut a) { a.x = 1; }`, "Declare 'mut xs'"},
		{"extra permission", `fun read(xs) { return len(xs); } var x = []; read(mut x);`, "Remove 'mut'"},
		{"builtin", `fun edit(mut xs) { push(xs, 1); }`, "Argument 1 of 'push' requires 'mut'"},
		{"deferred", `fun edit(xs) { defer pop(mut xs); }`, "Declare 'mut xs'"},
		{"nested", `fun edit(xs) { delete(mut xs[0], "key"); }`, "Declare 'mut xs'"},
		{"callback", `fun edit(f, xs) { f(mut xs); }`, "Declare 'mut xs'"},
		{"receiver", `class C { change() { this.x = 2; } }`, "Declare 'mut change'"},
		{"method", `fun call(x) { var y = x; mut y.run(); }`, "Declare 'mut x'"},
		{"forward receiver", `class C { run() { mut this.change(); } mut change() {} }`, "Declare 'mut run'"},
		{"partial signature", `fun edit(mut a, b) { b.x = 3; }`, "Declare 'mut b'"},
		{"reinitialize", `class Box { init() { this.n = 0; } } var b = Box(); b.init();`, "requires 'mut' before the receiver"},
		{"escape", `fun id(x) { return x; } fun edit(xs) { id(xs)[0] = 1; }`, "unresolved write target"},
		{"reassigned", `fun edit(x, mut y) { var z = y; z = x; z.x = 1; }`, "unresolved write target"},
		{"stored alias", `fun put(mut box) { box[0][0] = 1; } fun edit(x) { var b = [x]; put(mut b); }`, "unresolved mutation target"},
		{"capture", `fun edit(xs) { return fun() { pop(mut xs); }; }`, "unresolved mutation target"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var messages []string
			report := func(_ sourceSpan, msg string) { messages = append(messages, msg) }
			if !compileWithReporter(tc.source, &Chunk{}, &VM{}, nil, report) {
				t.Fatalf("ordinary compile: %v", messages)
			}
			if compileWithReporter(tc.source, &Chunk{}, &VM{Strict: true}, nil, report) || !strings.Contains(strings.Join(messages, "\n"), tc.want) {
				t.Fatalf("strict compile: got %v, want %q", messages, tc.want)
			}
		})
	}
}

func TestMissingMutationGrants(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`fun edit(a, mut b) {} var x = []; edit(mut x, x);`, "Argument 2 of 'edit' requires 'mut'"},
		{`fun call(xs) { edit(xs); } fun edit(mut xs) {}`, "Argument 1 of 'edit' requires 'mut'"},
		{`fun recur(mut xs) { recur(xs); }`, "Argument 1 of 'recur' requires 'mut'"},
		{`class C { mut run() {} } var x = C(); x.run();`, "Method 'run' requires 'mut'"},
		{`class C { mut run(mut y) {} } var x = C(); mut x.run(x);`, "Argument 1 of 'run' requires 'mut'"},
		{`class C { init(mut y) {} } var x = []; C(x);`, "Argument 1 of 'C' requires 'mut'"},
		{`var x = []; mut x;`, "Expect a method call"},
	} {
		for _, strict := range []bool{false, true} {
			var messages []string
			report := func(_ sourceSpan, msg string) { messages = append(messages, msg) }
			if compileWithReporter(tc.source, &Chunk{}, &VM{Strict: strict}, nil, report) || !strings.Contains(strings.Join(messages, "\n"), tc.want) {
				t.Errorf("strict=%v: %s: got %v, want %q", strict, tc.source, messages, tc.want)
			}
		}
	}
}

func TestGradualMutation(t *testing.T) {
	var vm VM
	if vm.Interpret(`
class C { change() { this.x = 4; } }
fun edit(mut a, b) { a[0] = 1; push(b, 2); }
var x = [0]; var y = []; var c = C();
edit(mut x, y); edit(mut x, mut y);
c.change(); mut c.change();
assert c.x == 4; assert x == [1]; assert y == [2, 2];`) != InterpretOK {
		t.Fatal("omitted permissions must remain independent")
	}
}

func TestMutationDispatch(t *testing.T) {
	const source = `
class Account {
  init(n) { this.balance = n; }
  mut deposit(n) { this.balance += n; }
  mut transfer(mut dest, n) { this.balance -= n; mut dest.deposit(n); }
  read() { return this.balance; }
}
class Proxy { delegate part: Account (deposit); init(a) { this.part = a; } }
var a = Account(100); var b = Account(0); var proxy = Proxy(b);
mut a.transfer(mut b, 15);
var saved = proxy.deposit;
begin { saved(1000); assert false; } rescue TypeError(e) {
  assert e.message == "Method 'deposit' requires 'mut' before the receiver.";
}
mut saved(1); mut proxy.deposit(2); mut b["deposit"](3);
fun later(mut obj) { defer mut obj.deposit(4); }
later(mut b);
assert a.read() == 85; assert b.read() == 25;
fun make() {
  var local = Account(10);
  var add = local.deposit;
  mut add(2);
  defer mut local.deposit(3);
  return local;
}
assert make().balance == 15;
fun edit(mut xs) { push(mut xs, 9); }
fun apply(f, mut xs) { f(mut xs); }
fun recurse(mut xs, n) { if (n > 0) { apply(edit, mut xs); recurse(mut xs, n-1); } }
var xs = [];
recurse(mut xs, 2);
a.deposit = edit;
begin { a.deposit(xs); assert false; } rescue TypeError(e) {
  assert e.message == "Argument 1 of 'edit' requires 'mut'.";
}
a.deposit(mut xs);
var change = (mut x) => pop(mut x);
begin { change(xs); assert false; } rescue TypeError(e) {
  assert e.message == "Argument 1 of '<anonymous>' requires 'mut'.";
}
assert change(mut xs) == 9;
assert xs == [9, 9];
assert map(xs, n => n+1) == [10, 10];`
	for _, strict := range []bool{false, true} {
		vm := VM{Strict: strict}
		if result := vm.Interpret(source); result != InterpretOK {
			t.Fatalf("strict=%v: %v", strict, result)
		}
	}
}

func TestStrictDynamicAliases(t *testing.T) {
	vm := VM{Strict: true}
	if vm.Interpret(`
fun store(mut box) { box[0][0] = 99; }
fun erase(mut box) { pop(mut box[0]); }
fun forward(xs, callback) {
  var box = [xs];
  var scratch = [];
  xs = scratch;
  push(mut scratch, 1);
  callback(mut box);
}
var scores = [10];
begin { forward(scores, store); assert false; } rescue TypeError(e) {
  assert e.message == "Can't modify a read-only argument or receiver.";
}
begin { forward(scores, erase); assert false; } rescue TypeError(e) {
  assert e.message == "Can't modify a read-only argument or receiver.";
}
assert scores == [10];
fun copy(from, mut to) { push(mut to, from[0]); }
copy(scores, mut scores);
assert scores == [10, 10];`) != InterpretOK {
		t.Fatal("dynamic alias permissions")
	}
}

func TestStrictDynamicConstructor(t *testing.T) {
	vm := VM{Strict: true}
	if vm.Interpret(`class Empty {} exception Failed;
var create = Empty; var fail = Failed; var msg = "oops";
begin { mut create(); assert false; } rescue TypeError(e) {
  assert e.message == "'Empty' does not require a mutable receiver. Remove 'mut'.";
}
begin { fail(mut msg); assert false; } rescue TypeError(e) {
  assert e.message == "Argument 1 of 'Failed' is read-only. Remove 'mut'.";
}`) != InterpretOK {
		t.Fatal("extra permissions on indirect constructors")
	}
}

func TestStrictDynamicBuiltin(t *testing.T) {
	vm := VM{Strict: true}
	if vm.Interpret(`var xs = [1]; fun f(x) { pop(x); }
begin { f(xs); assert false; } rescue TypeError(e) { assert len(xs) == 1; }
fun pop(x) { return len(x); }
assert pop(xs) == 1;`) != InterpretOK {
		t.Fatal("check the actual target before and after rebinding")
	}
}

func TestExplicitMutation(t *testing.T) {
	const source = `fun edit(first, mut xs: [num]) { var y = xs; y[0] = first; }
fun forward(mut xs) { edit(9, mut xs); push(mut xs, len(xs)); }
fun local() { var xs = [0]; forward(mut xs); return xs; }
fun read(mut) { return mut[0]; }
var mut = local();
assert read(mut) == 9;
assert mut[1] == 1;
fun build() { var m = HashMap(); m["x"] = 1; delete(mut m, "x"); return m; }
assert len(build()) == 0;
class Box { init(mut xs) { this.item = pop(mut xs); } }
var box = Box(mut mut);
assert box.item == 1;
assert len(mut) == 1;`
	for _, strict := range []bool{false, true} {
		vm := VM{Strict: strict}
		if result := vm.Interpret(source); result != InterpretOK {
			t.Fatalf("strict=%v: %v", strict, result)
		}
	}
}

func BenchmarkMutationPermissions(b *testing.B) {
	for _, mode := range []string{"implicit", "explicit", "strict"} {
		b.Run(mode, func(b *testing.B) {
			source := `class C { init() { this.n = 0; } mut inc() { this.n += 1; } }
var c = C(); var step = c.inc;`
			body := `mut step();`
			if mode == "implicit" {
				source = strings.ReplaceAll(source, "mut ", "")
				body = "step();"
			}
			vm := VM{Strict: mode == "strict"}
			var chunk Chunk
			if vm.Interpret(source) != InterpretOK || !compile(body, &chunk, &vm, nil) {
				b.Fatal("prepare saved method")
			}
			b.ReportAllocs()
			for b.Loop() {
				if vm.interpretChunk(&chunk, true) != InterpretOK {
					b.Fatal("call saved method")
				}
			}
			if vm.Interpret(fmt.Sprintf("assert c.n == %d;", b.N)) != InterpretOK {
				b.Fatal("incorrect number of writes")
			}
		})
	}
}

func TestMutationExplanations(t *testing.T) {
	const source = `fun edit(a, b) {
  var alias = b.items;
  alias[0].score += 1;
}
fun forward(x, y) { edit(y, x); }
forward(scores, scores);
class Account {
  charge() { this.balance -= 2; }
}
var account = Account();
account.charge();
fun size(xs) { return len(xs); }
fun scratch(xs) { var temp = []; push(temp, xs); temp[0] = nil; }
fun recur(xs) { recur(xs); pop(xs); }
fun callback(f, xs) { f(xs); }
fun shadow(push, xs) { push(xs, 1); }
fun erase(xs) { defer pop(xs); }
fun mystery(xs) { var temp = [xs]; temp[0][1] = 2; }
fun closure(xs) { return fun() { pop(xs); }; }
fun replace(xs, ys) { var z = xs; z = ys; z[0] = 1; }
fun managed(x) { use x {} }
fun nested(xs) { push(xs[0], 1); }
fun wrap(ys) { nested([ys]); }
push([], 1);
`
	var chunk Chunk
	a := newMutationAnalysis()
	if !compileSource(source, &chunk, &VM{sourcePath: "test.zac"}, nil, nil, a) {
		t.Fatal("compile failed")
	}
	entries := map[string][]effectInfo{}
	for _, e := range a.explanations(chunk.source) {
		entries[e.Expression] = e.Effects
	}
	for _, name := range []string{"size", "scratch"} {
		if effects, ok := entries[name]; !ok || len(effects) != 0 {
			t.Errorf("%s: %v", name, effects)
		}
	}
	for _, name := range []string{"callback", "recur", "shadow", "mystery", "<anonymous>", "replace", "managed", "account.charge()", "wrap"} {
		found := false
		for _, e := range entries[name] {
			if e.Kind == "unknown" && e.Certainty == "unknown" && e.Reason != "" {
				found = true
			}
		}
		if !found {
			t.Errorf("missing uncertainty for %s: %v", name, entries[name])
		}
	}
	for _, tc := range []struct {
		name, target, path        string
		parameter, argument, line int
		alias, receiver, indirect bool
	}{
		{"edit", "b", ".items[].score", 2, 0, 3, true, false, false},
		{"edit(y, x)", "x", ".items[].score", 1, 2, 3, true, false, true},
		{"forward", "x", ".items[].score", 1, 0, 3, true, false, true},
		{"forward(scores, scores)", "scores", ".items[].score", 0, 1, 3, true, false, true},
		{"Account.charge", "this", ".balance", 0, 0, 8, false, true, false},
		{"account.charge()", "account", ".balance", 0, 0, 8, false, false, true},
		{"recur", "xs", "", 1, 0, 14, false, false, false},
		{"erase", "xs", "", 1, 0, 17, false, false, false},
		{"push([], 1)", "list literal", "", 0, 1, 24, false, false, false},
	} {
		var writes []effectInfo
		for _, e := range entries[tc.name] {
			if e.Kind == "mutation" {
				writes = append(writes, e)
			}
		}
		if len(writes) != 1 {
			t.Errorf("%s: %v", tc.name, entries[tc.name])
			continue
		}
		e := writes[0]
		if e.Target != tc.target || e.Path != tc.path || e.Parameter != tc.parameter || e.Argument != tc.argument || e.Origin.Line != tc.line || e.Alias != tc.alias || e.Receiver != tc.receiver || e.Indirect != tc.indirect {
			t.Errorf("%s: got %+v, want %+v", tc.name, e, tc)
		}
	}
}
