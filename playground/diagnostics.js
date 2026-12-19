const adr = '0016-opinionated-compiler-and-safe-refactoring.md';

export const diagnosticLessons = [
  {
    chapter: 'Why should a programming language be boring?',
    id: 'no-try', name: 'There is no try',
    guide: 'Zac likes Star Wars. I thought the compiler could use a little personality.',
    question: 'Press Check. Which word does the compiler highlight, and why?',
    expected: "Compile error\nUse 'begin' to start a rescue block.\n\nThere is no 'try'. Only 'begin'.\n\nAnd, somewhat ironically, 'retry'.",
    explanation: 'The parser recognizes try followed by a block and rejects it. The editor underlines the offending keyword, and the diagnostic reports its location and a valid replacement.',
    rationale: 'A useful compiler points to the mistake and explains the fix before delivering a joke. A compile error means the program never starts.',
    tryIt: 'Replace try with begin. Check again, then Run to see the program output.',
    adr, diagnosticControls: true,
    source: `try {
    print "Use the Force.";
} rescue (err) {
    print err;
}`,
  },
  {
    id: 'typos', name: 'Even Jedi make mistakes',
    guide: 'A lightsaber is a dangerous thing to misplace. Especially in a variable name.',
    question: 'Press Run. Can ZacScript tell you which name you probably meant?',
    expected: "NameError: Undefined variable 'lightsbaer'.\nDid you mean 'lightsaber'?",
    explanation: 'The missing variable is discovered at runtime. The VM reports the source location and suggests a nearby spelling. Check & lint can also warn about this undefined global without executing the program. Plain Check does not prove a global exists at runtime.',
    rationale: 'Suggestions are advisory and use names available in the relevant scope. They never silently rename your program or guess when candidates are ambiguous.',
    tryIt: 'Check & lint before Run, compare the highlighted source lines, then fix lightsbaer to lightsaber and try both again.',
    adr: '0029-suggest-misspelled-names.md', diagnosticControls: true,
    source: `var lightsaber = "Green";
print lightsbaer;`,
  },
  {
    id: 'bad-feeling', name: 'I have a bad feeling about this',
    guide: 'The reactor is offline. Apparently the recovery plan is to keep pressing the same button.',
    question: 'Press Check & lint. Does the compiler reject the program, or warn about the retry?',
    expected: 'Warning: EH003: Unconditional retry has no limit. Consider a bounded retry.\n\n1 warning.\n\nI have a bad feeling about this.',
    explanation: 'The linter finds the unlimited retry and reports a warning at the rescue handler’s source line. Checking succeeds because this is legal syntax, but the recovery strategy could run forever. The Check buttons do not execute the code.',
    rationale: 'Reject what can be proven invalid. Warn when a decision may be risky but could be intentional. Warnings are not automatically compile errors.',
    tryIt: 'Replace retry; with retry(2); and press Check & lint again. The warning disappears.',
    adr, diagnosticControls: true,
    source: `exception ReactorOffline;

fun restart() {
    begin {
        raise ReactorOffline("Reactor offline");
    } rescue ReactorOffline {
        retry;
    }
}`,
  },
  {
    id: 'may-the-force', name: 'May the Force be with you',
    guide: 'A warning-free check deserves a proper send-off.',
    question: 'Press Check & lint. Does the compiler print the greeting inside the program?',
    expected: 'May the Force be with you.',
    explanation: 'The compiler reports a successful check without executing the print statement. Run separately to see Ready for launch. A clean check is not a proof of runtime correctness.',
    rationale: 'Keep checking separate from execution. Report useful feedback first, and make the experience a little less boring.',
    tryIt: 'Change print to pritn and check again. The compiler highlights the misspelling and suggests print. Fix it and check once more.',
    adr, diagnosticControls: true,
    source: `print "Ready for launch.";`,
  },
];
