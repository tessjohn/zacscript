export const memoryPool = `class MemoryPool {
    init(capacity) {
        this.capacity = capacity;
        this.available = capacity;
    }

    allocate(size: num) {
        require size > 0;
        require size <= this.available;

        ensure this.available == old(this.available) - size;

        this.available = this.available - size;
    }

    release(size: num) {
        require size > 0;
        require size <= this.capacity - this.available;

        ensure this.available == old(this.available) + size;

        this.available = this.available + size;
    }
}

var pool = MemoryPool(100);`;

export const verificationLessons = [
  {
    chapter: 'Trust but verify', id: 'obligations', name: 'Design by contract',
    guide: 'Trust goes both ways. Make promises explicit. Verify them as early as possible. Never let verification become a substitute for correctness.',
    question: 'What does the caller owe the pool? What does the pool owe the caller?',
    expected: '40\n100\n20',
    explanation: 'require checks that the caller requests a positive amount the pool can supply. ensure checks that the implementation changes available by exactly that amount. old(this.available) saves the value before the body runs.',
    rationale: 'Eiffel-inspired contracts separate caller obligations from implementation guarantees. They diagnose a broken agreement; they don’t undo a change or make an invalid request safe. A replacement’s required methods are checked separately, as shown under Delegation.',
    tryIt: 'Append pool.allocate(30); and print pool.available;. With contracts on, require rejects the request. Turn them off and run again: -10. If refusing requests is normal behaviour, put that decision in an if statement.',
    adr: '0014-add-function-contracts.md', contractControls: true,
    source: `${memoryPool}

pool.allocate(60);
print pool.available; // 40

pool.release(60);
print pool.available; // 100

pool.allocate(80);
print pool.available; // 20`,
  },
  {
    id: 'behaviour', name: 'The right type can still be the wrong answer',
    guide: '13 is a number. It still isn’t double 6. With Verify contracts on, Run fails the ensure check. With it off, Run prints 13.',
    question: 'This function returns a number. Does it return the number it promised?',
    expected: 'Contract violation: ensure result == n * 2. Condition was false.',
    explanation: 'The return type accepts 13. The postcondition rejects it: double(6) promised 12. Turn contracts off and the faulty body still returns 13.',
    rationale: 'Types describe which values can cross a boundary. Contracts describe relationships between those values. Checking the work shouldn’t change the work: contract expressions reject assignments, mutations and arbitrary calls even when verification is off.',
    tryIt: 'Change n * 2 + 1 to n * 2: both modes print 12. Then try ensure pop([1]) != nil; instead of the existing ensure. Both modes reject the side effect. Keep required work in the body.',
    adr: '0014-add-function-contracts.md', contractControls: true,
    source: `fun double(n: num): num {
  ensure result == n * 2;
  return n * 2 + 1;
}

print double(6);`,
  },
  {
    id: 'types', name: 'A type is a promise, not a hint',
    guide: 'I didn’t declare a type. That doesn’t mean I didn’t have one.',
    question: 'Which mistake can the compiler see? Which one needs a runtime check?',
    expected: '2\n30',
    explanation: 'meetings gets num from its initializer. The HashMap lookup needs a runtime check before its value enters minutes: num. Both checks remain active with contracts off.',
    rationale: 'Plain Ruby allows meetings = 2 followed by meetings = "all day". Assigning a string is legal; a later numeric operation may fail. Zacscript fixes meetings as num from its first value, so it rejects that assignment before execution. A HashMap lookup has an unknown type, so minutes: num checks the value when it runs. TypeScript inspires the annotations and inference; Sorbet, Ruby’s optional type checker and runtime library, inspires the runtime checks. These checks remain active with contracts off.',
    tryIt: 'Append meetings = "all day";: compilation fails before anything prints. Reset, then change calendar["minutes"] = 30 to calendar["minutes"] = "all day". It prints 2, then fails at the runtime type check.',
    adr: '0011-add-optional-types.md', contractControls: true,
    source: `var meetings = 2;
print meetings;

var calendar = HashMap();
calendar["minutes"] = 30;
var minutes: num = calendar["minutes"];
print minutes;`,
  },
  {
    id: 'assertions', name: 'Verify what matters',
    guide: 'Some assumptions are too important to switch off.',
    question: 'Does turning off contracts turn off this assertion or the decision to decline a request?',
    expected: '40\nRequest declined.\n40',
    explanation: 'Allocating 60 leaves 40. The assertion checks that result whenever execution reaches it. The if declines a request for 50 without calling allocate or changing the pool.',
    rationale: 'Like Rust’s assert!, an explicit assertion stays active in every mode. Verification is optional. Obligations aren’t. Use ordinary conditionals for expected alternatives, such as a request the program should politely decline.',
    tryIt: 'Change assert pool.available == 40; to assert pool.available == 41;. Run with contracts on, then off. Both runs stop at the assertion before the request is considered.',
    adr: '0010-add-assertions.md', contractControls: true,
    source: `${memoryPool}

pool.allocate(60);
print pool.available;
assert pool.available == 40;

var requested = 50;
if (requested > pool.available) {
  print "Request declined.";
} else {
  pool.allocate(requested);
}
print pool.available;`,
  },
  {
    id: 'documentation', name: 'Documentation tests (doctests)',
    guide: 'Even comments must tell the truth. The examples in /// comments are tests. Press Test to run their assertions and check that the documentation matches the code.',
    question: 'Will both documentation tests pass? Replace pop(tasks) with remove(tasks, 0), then press Test again.',
    expected: '2 passed.',
    explanation: 'Each /// line containing assert is a test. Test runs both and reports 2 passed. Each test starts with fresh declarations and builds its own tasks. The ordinary top-level print is skipped. Returning the oldest task instead makes both tests fail.',
    rationale: 'Rust calls these documentation tests, or doctests: examples in documentation that run as tests. Zacscript borrows that idea with /// assertion lines beside the function. Each test starts fresh; normal execution ignores these comments. On the CLI, save this as tasks.zac and use go run . -test tasks.zac.',
    tryIt: 'Replace pop(tasks) with remove(tasks, 0). Test fails: it removed the oldest task. Restore pop, then remove the second test’s var tasks = ["meeting", "lunch"];. That test fails because the first test’s tasks don’t leak into it.',
    adr: '0012-add-tests-in-comments.md', testOnly: true, contractControls: true,
    source: `/// Returns and removes the most recently added task.
/// var tasks = ["meeting", "lunch"]; assert takeLast(tasks) == "lunch"; assert tasks == ["meeting"];
/// var tasks = ["meeting", "lunch"]; assert len(tasks) == 2; assert takeLast(tasks) == "lunch";
fun takeLast(tasks: [str]): str {
  return pop(tasks);
}

print "Normal execution. No tests were run.";`,
  },
];
