package main

import "testing"

func TestEscapingClosures(t *testing.T) {
	withCollectors(t, func(t *testing.T, vm *VM) {
		vm.stressGC = true
		if vm.Interpret(`
            fun make(prefix) { return x => () => prefix + x; }
            var saved = make("a"+"b")("c");
            var funcs = [];
            for (var x in [3, 7]) push(funcs, () => x);
            fun makeSum(base) {
                fun sum(n) { if (n == 0) return base; return n + sum(n-1); }
                return sum;
            }
            var sum = makeSum(10);
            fun appendTo(xs) { return fun(x) { push(xs,x); }; }
            var items = []; var add = appendTo(items);
        `) != InterpretOK {
			t.Fatal("creating closures")
		}
		vm.collectGarbage()
		vm.waitForGC()
		if vm.Interpret(`
            assert saved() == "abc";
            assert funcs[0]() == 3; assert funcs[1]() == 7;
            assert sum(4) == 20;
            add(9); assert items == [9];
        `) != InterpretOK {
			t.Fatal("using closures after collection")
		}
	})
}

func TestCaptureRestrictions(t *testing.T) {
	for _, source := range []string{
		`fun f(n) { return () => n += 1; }`,
		`fun f(n) { n = 2; return () => n; }`,
		`fun f(n) { var g = () => n; n += 2; }`,
		`fun f() { var g = () => g; }`,
		`const f = n => n;`,
		`var f = (n,n) => n;`,
	} {
		var vm VM
		if vm.Interpret(source) != InterpretCompileError {
			t.Errorf("accepted %s", source)
		}
	}
}

func TestCollectionCallbacks(t *testing.T) {
	withCollectors(t, func(t *testing.T, vm *VM) {
		vm.stressGC = true
		if vm.Interpret(`
            var xs = [3,1,2];
            fun above(min) { return x => x > min; }
            assert map(filter(xs,above(1)), x => x*x) == [9,4];
            assert reduce(xs,10,(a,n) => a-n) == 4;
            assert reduce([],42,(a,n) => a+n) == 42;
            assert find(xs,above(3)) == nil;
            assert !any([],above(0)); assert all([],above(0));
            var calls = 0;
            fun first(x) { calls += 1; return x == 3; }
            assert any(xs,first); assert calls == 1;
            assert sortBy(xs,x => x%2) == [2,3,1];
            assert sortBy(["b","a"],x => x) == ["a","b"];
            assert groupBy(xs,x => x%2)[1] == [3,1];
            assert xs == [3,1,2];
            var m = HashMap(); m["a"] = 4; m["b"] = 8;
            var kept = filter(m,(k,v) => v>5);
            assert len(kept) == 1; assert kept["b"] == 8;
            assert find(m,(k,v) => k=="a") == ["a",4];
            assert all(m,(k,v) => v>3); assert any(m,(k,v) => k=="b");
            assert reduce(m,1,(a,k,v) => a+v) == 13;
            assert mapValues(m,(k,v) => v*2)["a"] == 8;
            assert mapKeys(m,(k,v) => k+k)["bb"] == 8;
            assert m["a"] == 4; assert len(m) == 2;
            var caught = 0;
            begin { mapKeys(m,(k,v) => 0); } rescue TypeError { caught += 1; }
            begin { sortBy(xs,x => nil); } rescue TypeError { caught += 1; }
            begin { map(xs,fun(x) { raise TypeError("bad"); }); } rescue TypeError { caught += 1; }
            assert caught == 3;
            var push = nil;
            assert map(xs,x => map([2], y => x*y)) == [[6],[2],[4]];
        `) != InterpretOK {
			t.Fatal("collection callback contract")
		}
	})
}
