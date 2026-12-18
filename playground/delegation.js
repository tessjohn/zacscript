export const delegationLessons = [
  {
    chapter: 'Delegation', id: 'select-methods', name: 'Forward only the methods you choose',
    guide: 'Zac is the manager. He sends the Engineer to the meeting and makes the final decision himself.',
    question: 'Both classes define makeDecision(). Whose answer does zac.makeDecision() print?',
    expected: 'Engineer: We discussed the problem for two hours.\nZac (Manager): Ship it by Friday.',
    explanation: 'Zac delegates only attendMeeting() to the Engineer. When you call zac.makeDecision(), Zac’s own method sets the deadline.',
    rationale: 'Adding resign() to Engineer tomorrow shouldn’t make zac.resign() work. The list keeps Zac’s responsibilities stable as Engineer changes. Ruby’s def_delegators and Scala 3’s export lists inspired this approach.',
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
    guide: 'The Leader delegates to Zac. Zac delegates to the Intern. The Intern breaks production.',
    question: 'Who gets fired when the Leader calls leader.fixBug()?',
    expected: 'Intern broke production.\nIntern got fired.\nfalse\ntrue\ntrue',
    explanation: 'Inside Intern.fixBug(), this refers to the Intern. Returning this identifies the Intern as the culprit. The last three lines show who remains employed: the Intern, Zac and the Leader, in that order.',
    rationale: 'Each component owns its state. Forwarding preserves the object the method returns, so firing the Intern leaves Zac’s and the Leader’s employment unchanged.',
    tryIt: 'Insert print culprit == intern; before the call to fire. You’ll see true.',
    adr: 'this-is-forwarding',
    source: `class Intern {
  init() {
    this.name = "Intern";
    this.employed = true;
  }

  fixBug() {
    print this.name + " broke production.";
    return this;
  }
}

class Zac {
  delegate intern: Intern (fixBug);

  init(intern) {
    this.intern = intern;
    this.name = "Zac";
    this.employed = true;
  }
}

class Leader {
  delegate zac: Zac (fixBug);

  init(zac) {
    this.zac = zac;
    this.name = "Leader";
    this.employed = true;
  }

  fire(employee) {
    employee.employed = false;
    print employee.name + " got fired.";
  }
}

var intern = Intern();
var zac = Zac(intern);
var leader = Leader(zac);

var culprit = leader.fixBug();
leader.fire(culprit);

print intern.employed;
print zac.employed;
print leader.employed;`,
    comparison: {
      source: `const intern = {
  name: "Intern",
  employed: true,

  fixBug() {
    console.log(this.name + " broke production.");
    return this;
  }
};

const zac = Object.create(intern);
zac.name = "Zac";
zac.employed = true;

const leader = Object.create(zac);
leader.name = "Leader";
leader.employed = true;

leader.fire = function(employee) {
  employee.employed = false;
  console.log(employee.name + " got fired.");
};

const culprit = leader.fixBug();
leader.fire(culprit);

console.log(intern.employed);
console.log(zac.employed);
console.log(leader.employed);`,
      expected: 'Leader broke production.\nLeader got fired.\ntrue\ntrue\nfalse',
    },
  },
  {
    id: 'replace-component', name: 'Replace the component, not the promise',
    guide: 'Management discovers duck typing and decides to replace an engineer with an actual duck.',
    question: 'Who handles the saved debug call? Which assignment raises an error?',
    expected: "Fixed the bug. Modified 86 files.\nTypeError: Field 'engineer' expects Engineer, but Duck has no method debug.",
    explanation: 'The saved method follows Zac’s current engineer, so AIAgent handles the call. Zacscript rejects Duck at assignment because it lacks debug. Apparently, duck typing has its limits.',
    rationale: 'Unrelated classes can fill the same role. Zacscript checks the required method names before replacing the component. It checks argument counts when you call the method.',
    tryIt: 'Rename quack() to debug() and add debug(); at the end. The same saved call now prints “Quack.”',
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
    guide: 'Production is down. Product delegates to Infrastructure. Infrastructure delegates to SRE. SRE tries to send it back to Product.',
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
