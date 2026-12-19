const adr = '0030-explain-mutation.md';

export const mutationLessons = [
  {
    chapter: 'Nothing consequential should be hidden in plain sight.',
    id: 'discover', name: 'A name is not a guarantee',
    guide: 'Python says explicit is better than implicit. ZacScript asks whether you noticed your chocolates disappearing.',
    question: 'Can you discover what count(box) changes without running it? Press Effects before Run.',
    expected: '3\n2',
    explanation: 'count saves the original length, then pop removes a chocolate before the function returns. The second count is smaller. Effects reports that count(box) may modify box and points to the pop in the function.',
    rationale: 'Being explicit in the implementation is not the same as being transparent to the caller. Static mutation analysis reports possible effects without executing the program. It does not infer intent from a name.',
    tryIt: 'Remove pop(chocolates); and press Effects again. The mutation disappears from the report, and both counts now print 3.',
    adr, mutationControls: true,
    pythonComparison: `# Explicit is better than implicit.
def count(chocolates):
    total = len(chocolates)
    chocolates.pop()
    return total

box = ["milk", "dark", "white"]
print(count(box))  # 3
print(count(box))  # 2`,
    source: `fun count(chocolates) {
    var total = len(chocolates);
    pop(chocolates);
    return total;
}

var box = ["milk", "dark", "white"];
print count(box);
print count(box);`,
  },
  {
    id: 'authorize', name: 'Ask before you change things',
    guide: 'An invitation to review a document is not permission to rewrite it.',
    question: 'What happens if you remove mut from the call, but leave it on the parameter?',
    expected: '[100, 80]',
    explanation: 'The function declares mut scores and the caller grants permission with revise(mut scores). Remove the grant and this known function call fails during compilation, even in normal mode.',
    rationale: 'A declaration requests a permission; a call grants it. The meaning of explicit mut does not change with the checking mode. Effects can show the requested and granted positions separately.',
    tryIt: 'Remove mut from revise(mut scores); and Run. Restore it, turn on strict mutation checks, and Run again.',
    adr, mutationControls: true,
    source: `fun revise(mut scores) {
    scores[0] = 100;
}

var scores = [50, 80];
revise(mut scores);
print scores;`,
  },
  {
    id: 'enforce', name: 'Infer first. Enforce when asked',
    guide: 'Not every conversation needs a signed agreement.',
    question: 'Does the same code work when strict mutation checks are turned on?',
    expected: '[100, 80]',
    explanation: 'Normal mode permits this unmarked write. Strict mode treats unmarked parameters as read-only and rejects it. Declare mut on the parameter and grant it at the call to satisfy both modes.',
    rationale: 'Gradual mutation checking keeps ordinary code concise without weakening explicit permissions. The Effects report describes ordinary-mode possibilities; Run with strict checks enforces the stricter rules.',
    tryIt: 'Turn on strict mutation checks and Run. Then change fun revise(scores) to fun revise(mut scores) and revise(scores) to revise(mut scores). Run again.',
    adr, mutationControls: true,
    source: `fun revise(scores) {
    scores[0] = 100;
}

var scores = [50, 80];
revise(scores);
print scores;`,
  },
  {
    id: 'alias', name: 'Permission is not ownership',
    guide: 'Giving someone a key to your house doesn’t make it their house.',
    question: 'If you grant permission through alias, does original change too?',
    expected: '[100, 80]',
    explanation: 'Both variables refer to the same list. revise changes that list through alias, and original sees the same change.',
    rationale: 'Mutation permissions apply to access paths, not exclusive ownership or deep immutability. Strict mode does not turn a shared object into a private copy.',
    tryIt: 'Turn on strict mutation checks and Run. Then change var alias = original; to var alias = [50, 80]; and Run again. The original is unchanged.',
    adr, mutationControls: true,
    source: `fun revise(mut scores) {
    scores[0] = 100;
}

var original = [50, 80];
var alias = original;
revise(mut alias);
print original;`,
  },
  {
    id: 'unknown', name: 'Don’t pretend to know what you don’t',
    guide: 'Management calls it impact analysis. The compiler sometimes calls it unknown.',
    question: 'Can the compiler determine every effect of a callable received as a parameter? Press Effects.',
    expected: '[100, 80]',
    explanation: 'process receives a callable. The report marks unresolved effects as unknown instead of claiming the call is harmless. At runtime this particular callable changes data.',
    rationale: 'Mutation analysis is intentionally limited. Dynamic dispatch, callbacks and unresolved aliases can prevent precise conclusions. No detected mutation is not proof of purity.',
    tryIt: 'Replace action(data); inside process with revise(data); and press Effects again. The compiler now has a direct call to analyze.',
    adr, mutationControls: true,
    source: `fun revise(data) {
    data[0] = 100;
}

fun process(action, data) {
    action(data);
}

var scores = [50, 80];
process(revise, scores);
print scores;`,
  },
];
