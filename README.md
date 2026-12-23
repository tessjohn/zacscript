# ZacScript

**Some people inspire poetry. Zac inspired a programming language. Naturally, it supports delegation.**

An experimental programming language inspired by one person's philosophy of life and another person's curiosity about compilers.

**[Try ZacScript in your browser](https://tessjohn.github.io/zacscript/)** · [Language reference](docs/language-specification.md) · [Design decisions](docs/adr/)

No installation needed to explore the guided lessons or write and run your own programs in the playground.

## The philosophy of ZacScript

### 1. No inheritance. Just delegation.

**Delegate responsibilities, not surprises.**

Zac delegates the meetings, not the decisions. A car can delegate acceleration to its engine without inheriting everything an engine does.

```javascript
class Car {
    delegate engine: Engine (accelerate);
    init(engine) { this.engine = engine; }
}
```

Choose which methods to forward, keep state with the component, and check replacements before accepting them. [Why forwarding instead of inheritance?](docs/adr/0009-add-delegation.md)

### 2. Trust but verify.

**Don't defend against everything. Agree on what must be true.**

```javascript
fun accelerate(speed: num, by: num): num {
    require by > 0;
    ensure result == speed + by;

    return speed + by;
}
```

The caller and implementation each make a promise. Contracts can be switched off; assertions and runtime safety checks cannot. Even comments must tell the truth: documentation tests turn examples into executable checks.

[Design by contract](docs/adr/0014-add-function-contracts.md) · [Documentation tests](docs/adr/0012-add-tests-in-comments.md)

### 3. It is what it is.

**Failure is inevitable. Recovery is a decision.**

The coffee is paid for. The receipt printer is offline. Retry the receipt, not the payment.

```javascript
exception PrinterOffline;

fun printReceipt() {
    begin {
        raise PrinterOffline("Printer still offline");
    } rescue PrinterOffline {
        retry(2);
    }
}
```

Handle failures you understand, retry deliberately, and preserve the original cause. Empty rescue blocks are compile errors. To ignore a named failure, say so explicitly.

[Structured exceptions](docs/adr/0015-add-structured-exceptions.md) · [Preserving failures](docs/adr/0019-preserve-failures-during-recovery-and-cleanup.md)

### 4. It's not procrastination. It's defer.

**If someone else can do it, delegate it. If it can wait, defer it. Either way, make sure it gets done.**

```javascript
fun visit(path, name) {
    push(path, name);
    defer pop(path);
    return path[len(path) - 1];
}
```

Register cleanup when you acquire the responsibility, not at every possible exit. `defer` attempts cleanup at function exit; `use` manages a shorter, block-scoped lifetime.

[Deferred calls](docs/adr/0028-defer-calls-until-function-exit.md) · [Managed scopes](docs/adr/0017-managed-scopes-with-use.md)

### 5. Nothing consequential should be hidden in plain sight.

**Make consequences visible, not syntax louder.**

Python says explicit is better than implicit. ZacScript asks whether you noticed your chocolates disappearing.

I asked you to count my chocolates. Who said you could have one?

```javascript
fun count(chocolates) {
    var total = len(chocolates);
    pop(chocolates);
    return total;
}

var box = ["milk", "dark", "white"];
print count(box); // 3
print count(box); // 2
```

Static mutation analysis can explain potential changes at call sites without executing the program. Unknown effects remain unknown; no detected mutation is not a guarantee of purity.

**Infer first. Enforce when asked.** A `mut` declaration requests permission to change an argument or receiver; the caller must grant it explicitly. Ordinary runs infer effects for unmarked parameters, while `-strict` treats them as read-only.

[Explaining mutation](docs/adr/0030-explain-mutation.md) · [Mutation permissions](docs/language-specification.md#mutation-permissions)

### 6. Why should a programming language be boring?

**Correctness is non-negotiable. Boredom is optional.**

Zac likes Star Wars. I thought the compiler could use a little personality.

A compiler can be serious about errors without being serious all the time. ZacScript expects `begin`, not `try`:

```text
There is no 'try'. Only 'begin'.

And, somewhat ironically, 'retry'.
```

The compiler points to the invalid keyword and suggests `begin`. Misspell a name and it may suggest a correction. Check & lint explains advisory warnings before delivering its verdict:

```text
1 warning.

I have a bad feeling about this.
```

A warning-free check ends with `May the Force be with you.` Checking never runs the program, and it does not prove runtime correctness.

**Helpful first. Humorous second.** Try the [four diagnostic lessons](https://tessjohn.github.io/zacscript/#diagnostics).

[Opinionated diagnostics](docs/adr/0016-opinionated-compiler-and-safe-refactoring.md)

Read the [longer examples and design rationale](docs/philosophy-examples.md), explore the [interactive lessons](https://tessjohn.github.io/zacscript/), or use `zacscript --philosophy` to read the manifesto.

## How ZacScript started

[TrumpScript](https://github.com/samshadwell/TrumpScript) gave me the idea of building a language around a person. I wondered what a language designed around Zac's principles would look like. Before I'd written a single class, I had my first rule: no inheritance. Just delegation.

I also wanted to learn how compilers work, so I started with Lox. I followed the `clox` bytecode interpreter in [*Crafting Interpreters*](https://craftinginterpreters.com/chunks-of-bytecode.html), writing my version in Go. The first program could print `OP_RETURN`. It couldn't return anything.

[The original learning checkpoint](docs/journey/chapter-14.md) is still here.

## Under the hood

ZacScript is dynamically typed, with optional type annotations and type inference.

- **Compiler and VM** — a bytecode compiler and stack-based virtual machine, written in Go.
- **Memory management** — automatic garbage collection.
- **Static analysis** — type inference, mutation analysis and source-aware diagnostics.
- **Verification** — optional function contracts, always-active assertions and documentation tests.
- **WebAssembly** — compile and execute code directly in the browser.
- **Ahead-of-time compilation** — experimental Go code generation for a subset of the language, translating bytecode into standalone, compilable Go programs.

**Project status:** Experimental, not production-ready. Built for curiosity, learning and exploring language design.

## Explore further

- [Playground](https://tessjohn.github.io/zacscript/) — learn through interactive examples.
- [Language reference](docs/language-specification.md) and [grammar](docs/grammar.md) — what the language supports today.
- [Architecture decisions](docs/adr/) — why it works the way it does.
- [Performance](docs/performance.md), [benchmarks](docs/benchmarking.md) and [production readiness](docs/production-review.md).
- [Experimental AOT backend](docs/aot.md) and [playground security](docs/playground-security.md).
- [Language comparisons](docs/reliability-features.md) and [interactive feature comparison](docs/feature-comparison.html).
- [Local development](docs/getting-started.md) and [contributor guide](CONTRIBUTING.md).

## License

ZacScript is [MIT-licensed](LICENSE). You can use, modify and redistribute it, including commercially, while keeping the copyright and license notices. Third-party credits and terms appear in [Third-party notices](THIRD_PARTY_NOTICES.md).

---

*ZacScript takes programming seriously, just not itself.*
