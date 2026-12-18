package main

import "testing"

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
