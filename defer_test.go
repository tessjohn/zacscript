package main

import "testing"

func TestDeferredCalls(t *testing.T) {
	const prelude = `
        var log = [];
        fun record(v) { push(log, v); return false; }
        exception Failed;
        fun fail(v) { raise Failed(v); }
        class Scope {
            acquire() {}
            release(err) { record(err == nil ? "release" : "failure"); }
        }
    `
	for _, tc := range []struct{ name, source string }{
		{"evaluate once and save values", `
            fun make() { record("make"); return record; }
            fun arg() { record("arg"); return "old"; }
            fun f() {
                var xs = [1]; var alias = xs;
                defer make()(arg());
                defer record(xs);
                xs = [3]; push(alias, 2);
                return len(log);
            }
            assert f() == 2; assert log == ["make", "arg", [1, 2], "old"];
        `},
		{"recursion and native calls", `
            fun f(n) {
                defer push(log, n);
                if (n > 0) f(n - 1);
                record(-n);
            }
            f(2); assert log == [0, 0, -1, 1, -2, 2];
        `},
		{"register only after successful evaluation", `
            fun f() {
                defer record("first");
                begin { defer record(fail("arg")); } rescue Failed { record("caught"); }
                assert log == ["caught"];
            }
            f(); assert log == ["caught", "first"];
        `},
		{"release per retry and defer per function", `
            fun f() {
                var n = 0;
                begin {
                    use Scope() {
                        n += 1; defer record(n);
                        if (n == 1) fail("retry");
                        return n;
                    }
                } rescue Failed { retry(1); }
            }
            assert f() == 2; assert log == ["failure", "release", 2, 1];
        `},
		{"forwarders, fields and computed callees", `
            class Part {
                init(v) { this.v = v; }
                save() { record(this.v); }
            }
            class Owner {
                delegate part: Part;
                init() { this.part = Part("old"); }
                run() {
                    defer this.save(); defer this.part["save"]();
                    this.part = Part("new");
                }
            }
            Owner().run(); assert log == ["old", "new"];
        `},
		{"caller catches only after inner frames drain", `
            fun inner() { defer record(2); fail("body"); }
            fun middle() { defer push(log, 1); inner(); }
            fun outer() {
                defer record(0);
                begin { middle(); } rescue Failed { assert log == [2, 1]; }
                record(3);
            }
            outer(); assert log == [2, 1, 3, 0];
        `},
		{"first cleanup cancels return and all others run", `
            fun f() {
                defer record(1); defer fail("older");
                begin { defer fail("first"); return 4; }
                rescue Failed { record("wrong handler"); }
            }
            begin { f(); assert false; } rescue Failed (e) {
                assert e.message == "first"; assert e.cleanupFailures[0].message == "older";
            }
            assert log == [1];
        `},
		{"body failure survives deferred script and native failures", `
            fun nested() { defer record("nested"); fail("cleanup"); }
            fun f() {
                defer push(log, "done"); defer pop([]); defer nested();
                use Scope() { fail("body"); }
            }
            begin { f(); } rescue Failed (e) {
                assert e.message == "body"; assert len(e.cleanupFailures) == 2;
                assert e.cleanupFailures[0].message == "cleanup";
                assert e.cleanupFailures[1].kind == "IndexError";
            }
            assert log == ["failure", "nested", "done"];
        `},
		{"dynamic type checks run at exit and point to registration", `
            fun typed(n: num) { record(n); }
            fun f(callback) {
                defer record("last");
                defer callback("bad");
                record("body");
            }
            begin { f(typed); } rescue TypeError (e) {
                assert e.function == "f"; record("caught");
            }
            assert log == ["body", "last", "caught"];
        `},
		{"defer remains an ordinary function name", `
            fun defer(x) { record(x); }
            fun f() { defer defer(2); defer(1); }
            f(); assert log == [1, 2];
        `},
		{"deferred roots outlive block locals", `
            fun make(s) { return x => record(s + x); }
            fun run() {
                { var fn = make("a" + "b"); defer fn("c" + "d"); }
                for (var i = 0; i < 5; i += 1) { defer record(i); str(i); }
            }
            run(); assert log == [4, 3, 2, 1, 0, "abcd"];
        `},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withCollectors(t, func(t *testing.T, vm *VM) {
				vm.stressGC = true
				if vm.Interpret(prelude+tc.source) != InterpretOK {
					t.Fatal("deferred call failed")
				}
			})
		})
	}
}

func TestDeferContracts(t *testing.T) {
	vm := VM{Contracts: true}
	if vm.Interpret(`
        fun f(xs) {
            ensure result == 2;
            ensure len(xs) == old(len(xs));
            push(xs, 2); defer pop(xs); return len(xs);
        }
        var xs = [1]; assert f(xs) == 2; assert xs == [1];
    `) != InterpretOK {
		t.Fatal("postconditions must observe completed cleanup")
	}
	if vm.Interpret(`
        fun broken(xs) { ensure len(xs) == 0; }
        fun bad() { defer pop(xs); defer broken(xs); assert false; }
        begin { bad(); } rescue { print "unexpected rescue"; }
    `) != InterpretRuntimeError || !vm.hadViolation {
		t.Fatal("a deferred contract violation must stay fatal")
	}
	if vm.Interpret(`assert len(xs) == 0;`) != InterpretOK {
		t.Fatal("fatal cleanup skipped the older registration")
	}
}

func TestDeferUnhandledExit(t *testing.T) {
	var vm VM
	if vm.Interpret(`
        var log = [];
        fun save() { push(log, 1); }
        fun run() { defer push(log, 2); defer save(); assert false; }
        run();
    `) != InterpretRuntimeError {
		t.Fatal("cleanup swallowed the unhandled failure")
	}
	if vm.Interpret(`assert log == [1, 2];`) != InterpretOK {
		t.Fatal("cleanup did not finish before the next input")
	}
}

func TestDeferValidation(t *testing.T) {
	for _, source := range []string{
		`defer clock();`, `fun f() { defer clock; }`, `fun f() { defer clock() + 1; }`,
		`fun f() { defer clock(1); }`, `fun f() { defer pop(1); }`, `fun f() { defer {} }`,
	} {
		var vm VM
		if vm.Interpret(source) != InterpretCompileError {
			t.Errorf("accepted %s", source)
		}
	}
}
