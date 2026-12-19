# Philosophy in practice

[Back to ZacScript](../README.md) · [Try the playground](https://tessjohn.github.io/zacscript/)

Longer examples and the reasoning behind the six principles.

## 1. No inheritance. Just delegation.

Zac is very good at delegation. So even before I knew how to implement a class, I had a question. Do I really have to implement inheritance? Can't I just delegate?

Say I want my car to go 10 km/h faster. I ask the car. The car asks the engine.

```javascript
class Car {
  delegate engine: Engine (accelerate);
  init(engine) { this.engine = engine; }
}
```

That's the entire `Car` class. It names the part and the job. I can replace the engine without rewriting the car. Zacscript checks that the replacement has an `accelerate` method. So far, so good.

[Read the delegation design on GitHub (ADR 0009)](adr/0009-add-delegation.md) for why Zacscript chose forwarding and what happens when two parts offer to do the same job.

## 2. Trust but verify.

Zac used to say this all the time. So I delegated the work to the engine. Then I delegated the checking to Zacscript.

- [Contracts](adr/0014-add-function-contracts.md) borrow `require` and `ensure` from Eiffel's [Design by Contract](https://archive.eiffel.com/doc/manuals/technology/contract/). I have to keep my end of the bargain too.
- [TypeScript-style type inference](adr/0011-add-optional-types.md) catches a wrong type. A perfectly good number can still be the wrong answer.
- [Assertions](adr/0010-add-assertions.md) check what I expect. Turning off contracts doesn't turn off `assert`.
- [Rust-style documentation tests](adr/0012-add-tests-in-comments.md) let `-test` run examples in `///` comments. Even the comments have to tell the truth.
- [List bounds checks](adr/0013-add-lists.md) raise an error if I ask for a fourth item in a list of three.

Back to the car. We're doing 40. I ask for another 10 km/h. The engine says we're doing 50. Are we?

```javascript
require by > 0;                             // Did I ask for an increase?
ensure this.speed == old(this.speed) + by;  // Did I get the increase I asked for?
ensure result == this.speed;                // Did the engine report it correctly?
```

Why two `ensure` clauses? **Doing what I asked and telling me what you did are two different promises.**

<details>
<summary>Run the example and break either promise</summary>

Save this as `car.zac`:

```javascript
class Engine {
  init(speed) { this.speed = speed; }

  accelerate(by: num): num {
    require by > 0;
    ensure this.speed == old(this.speed) + by;
    ensure result == this.speed;

    this.speed = this.speed + by;
    return this.speed;
  }
}

/// var car = Car(Engine(40)); assert car.accelerate(10) == 50; assert car.engine.speed == 50;
class Car {
  delegate engine: Engine (accelerate);
  init(engine) { this.engine = engine; }
}

var car = Car(Engine(40));
print car.accelerate(10);  // 50
```

Run `go run . -contracts car.zac` to see `50`, or `go run . -test car.zac` to run the comment. Add 5 instead of `by` and the first `ensure` fails. Restore the calculation but return 45 and the second one fails.

</details>

Contracts run with `-contracts`, `-debug` or `-test`. Ordinary runs skip them. A replacement engine doesn't inherit these guarantees. `delegate` checks the method name.

**May the Type Be With You.** Zac likes Star Wars. I like Rust.

Next on my wish list is an idea from Rust's `Option`. I can already write [`str?`](language-specification.md#types) to say a string might be `nil`. I'd like the compiler to insist I check, then remember that I did. That last bit is TypeScript-style narrowing. Both checks are still proposals.

## 3. It is what it is.

I knew this one had to be about exceptions. My only question was, how many times do we try before we say it?

Suppose I've paid for my coffee. The payment went through, but the machine won't print my receipt. By all means, try printing it again. Please don't charge me for three coffees.

```javascript
exception PrinterOffline;

fun printReceipt() {
  begin {
    print "Trying to print the receipt";
    raise PrinterOffline("Printer still offline");
  } rescue PrinterOffline {
    retry(2);
  }
}

print "Coffee paid for";
begin {
  printReceipt();
} rescue PrinterOffline (err) {
  print err.message;
  print "It is what it is.";
}
```

Save this as `coffee.zac` and run `go run . coffee.zac`. One payment, three attempts to print, and still no receipt. At this point I'd like my coffee.

Here's the part I like about Zacscript. Before you can say **“It is what it is,” you have to say what *it* is.** `rescue PrinterOffline` handles that one problem. Anything else goes to the caller. Even if you decide to [ignore a failure](adr/0015-add-structured-exceptions.md), you have to name it. An [empty rescue won't compile](adr/0016-opinionated-compiler-and-safe-refactoring.md).

Try the [receipt delivery example](../testdata/exceptions.zac) to see what happens when the next attempt succeeds, and how Zacscript [keeps the original cause](adr/0019-preserve-failures-during-recovery-and-cleanup.md) when recovery fails.

## 4. It's not procrastination. It's defer.

> If someone else can do it, delegate it.\
> If it can wait, defer it.\
> Either way, make sure it gets done.

When I write `push(path, name);`, I already know I owe the caller a `pop`. I can write `defer pop(path);` right there. Zacscript runs it when the function exits, even on an early return or exception. Try `go run . -test testdata/defer.zac` or see [when to choose `use` or `defer`](adr/0028-defer-calls-until-function-exit.md#who-owns-cleanup-and-who-checks-it).

## 5. Nothing consequential should be hidden in plain sight.

Make consequences visible, not syntax louder. If I ask a function to count my chocolates, I don't expect it to eat one. The compiler's static mutation analysis can trace potential changes at call sites without running the script.

Run `zacscript -explain path/to/script.zac` to inspect potential mutations and their origins. Unknown effects remain unknown; no detected mutation is not a guarantee of purity. See [ADR 0030](adr/0030-explain-mutation.md).

**Infer first. Enforce when asked.** `zacscript -explain scores.zac` shows which arguments a call may change without running the file. Ordinary runs infer changes to unmarked parameters. Once a function requests `mut`, callers must grant it in both modes.

For example, `adjust` asks for permission and the caller grants it:

```javascript
fun adjust(mut scores: [num]) { scores[0] = 100; }
var scores = [10];
adjust(mut scores);
print scores; // [100]
```

Remove both markers and ordinary runs still print `[100]`. `zacscript -strict scores.zac` rejects the write because an unmarked parameter is read-only in strict mode. The same rule applies to the object a method changes: `mut alice.transfer(mut bob, 25)` grants permission for both accounts. See [mutation permissions](language-specification.md#mutation-permissions).

## 6. Why should a programming language be boring?

Zac likes Star Wars. I thought the compiler could use a little personality.

Type `try {` where Zacscript expects `begin {` and the compiler points to the mistake, tells you how to fix it, then admits a small inconsistency:

```text
There is no 'try'. Only 'begin'.

And, somewhat ironically, 'retry'.
```

Run `zacscript -check -lint main.zac` and the compiler reads your code without running it. If it finds three things to worry about, it explains all three first. Then it says:

```text
3 warnings.

I have a bad feeling about this.
```

Fix all three and check again.

> May the Force be with you.

Open the [diagnostic lessons](https://tessjohn.github.io/zacscript/#diagnostics). Check rejects invalid syntax, Check & lint adds advisory warnings, and Run can report runtime exceptions. The source line is highlighted for the current draft; actual compiler diagnostic text includes the location or warning line. Try misspelling a keyword or a variable, or replacing unlimited retry with a bounded retry. The compiler writes the punchlines.

**Helpful first. Humorous second.** A clean check is not proof of runtime correctness.
