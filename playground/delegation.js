export const delegationLessons = [
  {
    chapter: 'Delegation', id: 'select-methods', name: 'Forward only the methods you choose',
    guide: 'Zac delegates the meetings, not the decisions.',
    question: 'Both classes define makeDecision(). Whose answer does zac.makeDecision() print?',
    expected: 'Engineer: We discussed the problem for two hours.\nZac (Manager): Ship it by Friday.',
    explanation: 'Zac delegates only attendMeeting() to the Engineer. When you call zac.makeDecision(), Zac’s own method sets the deadline.',
    rationale: 'Reusing a component should not expose every operation it supports. Zac forwards attendMeeting() and implements makeDecision() himself. An explicit forwarding list keeps Zac’s public API stable when Engineer gains new methods. You choose which of the component’s methods become part of Zac’s API. Ruby’s def_delegators and Scala 3’s export lists inspired this approach.',
    tryIt: 'Change zac.makeDecision() to zac.engineer.makeDecision() to hear the Engineer’s verdict.',
    adr: 'method-lists',
    source: `class Engineer {
  attendMeeting() {
    print "Engineer: We discussed the problem for two hours.";
  }

  makeDecision() {
    print "Engineer: We need more time.";
  }
}

class Zac {
  delegate engineer: Engineer (attendMeeting);

  init(engineer) {
    this.engineer = engineer;
  }

  makeDecision() {
    print "Zac (Manager): Ship it by Friday.";
  }
}

var zac = Zac(Engineer());
zac.attendMeeting();
zac.makeDecision();`,
  },
  {
    id: 'component-state', name: 'Keep the state with the component',
    guide: 'Delegating responsibility doesn’t come with a promotion. Zac has a bigger limit, but he delegated to the Intern.',
    question: 'Zac’s limit is 10,000. The Intern’s is 100. Can zac.approve(5000) succeed?',
    expected: 'false',
    explanation: 'zac.approve(5000) forwards to the Intern. Inside approve, this is the Intern, so this.limit is 100, not Zac’s 10,000. Neither object’s limit changes.',
    rationale: 'A component should use its own state. Forwarding the job doesn’t lend the Intern Zac’s larger limit. The same method behaves the same way whether called through zac.approve(5000) or zac.intern.approve(5000).',
    tryIt: 'Change only the Intern’s limit from 100 to 5000. Run again: true. Zac’s limit stays 10,000.',
    adr: 'this-is-forwarding',
    source: `class Intern {
  init() {
    this.limit = 100;
  }

  approve(amount) {
    return amount <= this.limit;
  }
}

class Zac {
  delegate intern: Intern (approve);

  init(intern) {
    this.intern = intern;
    this.limit = 10000;
  }
}

var zac = Zac(Intern());

print zac.approve(5000); // false`,
    comparison: {
      source: `const intern = {
  limit: 100,

  approve(amount) {
    return amount <= this.limit;
  }
};

const zac = Object.create(intern);
zac.limit = 10000;

console.log(zac.approve(5000)); // true`,
    },
  },
  {
    id: 'replace-component', name: 'Replace the component, not the promise',
    guide: 'Management discovers duck typing and decides to replace an engineer with an actual duck. Apparently, duck typing has its limits.',
    question: 'debug was saved before Zac hired AIAgent. Who handles debug() now? Can Duck take over next?',
    expected: "Fixed the bug. Modified 86 files.\nTypeError: Field 'engineer' expects Engineer, but Duck has no method debug.",
    explanation: 'var debug = zac.debug saves a call through Zac, not a call to the original Engineer. After zac.engineer = AIAgent(), debug() reaches AIAgent and prints its message. The next assignment, zac.engineer = Duck(), fails immediately because Duck has no debug method. Execution stops there.',
    rationale: 'Replacing a component should preserve the methods the outer object promises to expose. AIAgent can fill the role without inheriting from Engineer because it provides debug(). Zacscript checks the required method names before accepting a replacement, and saved calls follow the current component. This check does not prove correct behaviour or matching argument counts; argument counts are checked when the method is called.',
    tryIt: 'In class Duck, rename quack() to debug(). Then append debug(); after zac.engineer = Duck();. Run again: the first call prints AIAgent’s message, the assignment succeeds, and the second call prints “Quack.” Providing a method with the right name does not prove it does the right work.',
    adr: 'the-delegate-field-is-always-a-valid-object',
    source: `class Engineer {
  debug() { print "Found the bug."; }
}

class AIAgent {
  debug() { print "Fixed the bug. Modified 86 files."; }
}

class Duck {
  quack() { print "Quack."; }
}

class Zac {
  delegate engineer: Engineer (debug);
  init(engineer) { this.engineer = engineer; }
}

var zac = Zac(Engineer());
var debug = zac.debug;

zac.engineer = AIAgent();
debug();

zac.engineer = Duck();`,
  },
  {
    id: 'prevent-cycles', name: 'Delegation must end',
    guide: 'Zacscript supports flat organizations, not circular accountability. Production is down. Product delegates to Infrastructure, Infrastructure to SRE, and SRE back to Product.',
    question: 'Every team has resolveIncident(). Why does the last assignment fail?',
    expected: "Production restored.\nTypeError: Field 'owner' would make this Team forward to itself.",
    explanation: 'The first incident reaches the Engineer. On the next one, assigning Product to SRE would create a loop: Product → Infrastructure → SRE → Product. Zacscript rejects the assignment before a call gets stuck.',
    rationale: 'You can delegate the work. You can even delegate the delegation. But eventually, somebody has to do the work.',
    tryIt: 'Replace sre.owner = product; with sre.owner = Engineer(); and call product.resolveIncident() again. Both incidents reach an Engineer.',
    adr: 'no-forwarding-loops',
    source: `class Engineer {
  resolveIncident() {
    print "Production restored.";
  }
}

class Team {
  delegate owner: Engineer (resolveIncident);

  init(owner) {
    this.owner = owner;
  }
}

var sre = Team(Engineer());
var infrastructure = Team(sre);
var product = Team(infrastructure);

product.resolveIncident();

// The next incident.
sre.owner = product;`,
  },
];
