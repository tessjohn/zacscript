import { delegationLessons } from './delegation.js';

const countdown = `var pilotName = "Luke";
for (var i = 3; i > 0; i = i - 1) {
  print i;
}
print "Ready, " + pilotName + "?";`;

export const examples = [
  {
    chapter: 'Getting started', name: 'Hello, world!', icon: 'hand',
    guide: 'Use print to display a value. End statements with a semicolon. Two slashes start a comment.',
    source: `// Welcome to Zacscript!
fun greet(name) {
  print "Hello, " + name + "!";
}

greet("world");

// Try adding your name to the list
var friends = ["Ada", "Linus", "Grace"];
for (var friend in friends) {
  greet(friend);
}`,
  },
  {
    name: 'Numbers', icon: 'variable',
    guide: 'Use num for whole numbers and decimals. Multiplication comes before addition. Try moving the parentheses.',
    source: `var cost: num = 2.5;
print cost * 4 + 1;
print cost * (4 + 1);
print 9 / 2;`,
  },
  {
    name: 'Strings', icon: 'file-code',
    guide: 'Put text in double quotes. Join two strings with +. Change the name to a word in your language.',
    source: `var name: str = "Zac";
var greeting = "Hi, " + name + "!";
print greeting;
print name == "zac";`,
  },
  {
    name: 'Booleans', icon: 'git-branch',
    guide: 'Comparisons produce true or false. Use ! to reverse a boolean. Try changing the temperature to exactly 20.',
    source: `var temperature = 18;
var cold: bool = temperature < 20;
print cold;
print !cold;
print temperature == 20;`,
  },
  {
    name: 'Nil & optionals', icon: 'variable',
    guide: 'An uninitialized variable starts as nil. A question mark after a type allows nil as well as a value of that type.',
    source: `var note: str?;
print note;
note = "Ready";
print note;
print nil == false;`,
  },
  {
    name: 'Variables', icon: 'variable',
    guide: 'Declare a variable with var. Use const for a value that can be computed at compile time and never reassigned.',
    source: `const MINUTE = 60;
var minutes = 2;
print minutes * MINUTE;

minutes = minutes + 1;
print minutes * MINUTE;`,
  },
  {
    name: 'Block scope', icon: 'braces',
    guide: 'A name inside braces can hide an outer name. Remove the inner var to change the outer variable instead.',
    source: `var level = 1;
{
  var level = 2;
  print level;
}
print level;`,
  },
  {
    chapter: 'Principles', name: 'No inheritance. Just delegation.', icon: 'layers',
    guide: 'Zac is very good at delegation. So is my car. I ask the car for another 10 km/h. The car asks the engine. Run it and you’ll see 50 twice. The second time, I asked the engine directly.',
    relatedChapter: 'Delegation',
    source: `class Engine {
  init(speed) { this.speed = speed; }
  accelerate(by) {
    this.speed = this.speed + by;
    return this.speed;
  }
}
class Car {
  delegate engine: Engine (accelerate);
  init(engine) { this.engine = engine; }
}

var engine = Engine(40);
var car = Car(engine);
print car.accelerate(10);
print engine.speed;`,
  },
  {
    name: 'Trust but verify.', icon: 'shield-check',
    guide: 'I delegated the checking to Zacscript. I owe the engine a positive number. It owes me two things: the extra 10 km/h and an honest answer. Run prints 50. Add 5 instead of by and the first ensure fails. Put by back but return 45 and the second one fails.',
    source: `class Engine {
  init(speed) { this.speed = speed; }
  accelerate(by: num): num {
    require by > 0;
    ensure this.speed == old(this.speed) + by;
    ensure result == this.speed;

    this.speed = this.speed + by;
    return this.speed;
  }
}

print Engine(40).accelerate(10);`,
  },
  {
    name: 'It is what it is.', icon: 'repeat',
    guide: 'Please don’t charge me for three coffees. Only the printer gets a retry. You’ll see one payment, three attempts and still no receipt. Before I can say “It is what it is,” I have to say what it is. Here, it’s PrinterOffline.',
    source: `exception PrinterOffline;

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
}`,
  },
  {
    name: 'May the Type Be With You.', icon: 'variable',
    guide: 'Zac likes Star Wars. I like Rust. I’d like the compiler to insist I check for nil. That’s still on my wish list. For now, str? says a string might be nil. Run it and you’ll see nil, then “Luke”. The assertion stays quiet unless I put the wrong pilot in the cockpit.',
    source: `var pilot: str?;
print pilot;

pilot = "Luke";
assert pilot == "Luke", "Wrong pilot!";
print pilot;`,
  },
  {
    name: 'Why should a programming language be boring?', icon: 'braces',
    guide: 'Run counts down from 3 and asks “Ready, Luke?” Now open Star Wars and press Check in “May the Force”. Same code. No countdown. The compiler wishes you luck. Try “There is no try” to see what it thinks of try.',
    source: countdown,
    relatedChapter: 'Star Wars',
  },
  {
    name: 'Nothing consequential should be hidden in plain sight.', icon: 'list',
    guide: 'I asked you to count my chocolates. Who said you could have one? Run it and you’ll see 3, then 2. The name says count. The pop quietly takes a chocolate out of my box. Delete that line and count again.',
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
    name: 'It’s not procrastination. It’s defer.', icon: 'repeat',
    guide: 'If someone else can do it, delegate it. If it can wait, defer it. I borrowed a path and added “docs”. Now I owe the caller a pop. You’ll see “docs”, then ["home", "zac"]. Even on an early return, defer pays my debt before the caller gets the path back.',
    source: `fun visit(path, name) {
  push(path, name);
  defer pop(path);

  print path[len(path) - 1];
  if (name == "docs") return;
  print "Still looking";
}

var path = ["home", "zac"];
visit(path, "docs");
print path;`,
  },
  {
    chapter: 'Control flow', name: 'Conditionals', icon: 'git-branch',
    guide: 'Put the condition in parentheses. Only false and nil count as false. Use else for the alternative.',
    source: `var score = 82;
if (score >= 70) {
  print "Passed!";
} else {
  print "Try again";
}`,
  },
  {
    name: 'Logic & choice', icon: 'git-branch',
    guide: 'The operators “and” and “or” skip unnecessary work. Use a condition followed by ? and : to choose a value.',
    source: `var age = 17;
var hasPass = true;
var allowed = age >= 18 or hasPass;
print allowed and age > 0;
print allowed ? "Enter" : "Wait";`,
  },
  {
    name: 'Switch', icon: 'git-branch',
    guide: 'Only the first matching case runs. Try a color that has no case to see the default branch.',
    source: `var light = "green";
switch (light) {
  case "red": print "Stop";
  case "green": print "Go";
  default: print "Wait";
}`,
  },
  {
    chapter: 'Loops', name: 'While', icon: 'repeat',
    guide: 'A while loop checks its condition before each pass. Try starting at zero to skip the body entirely.',
    source: `var count = 3;
while (count > 0) {
  print count;
  count = count - 1;
}
print "Liftoff!";`,
  },
  {
    name: 'Counting for', icon: 'repeat',
    guide: 'The initializer runs once. Each pass checks the condition, runs the body, then updates the counter. Try counting by twos.',
    source: `for (var i = 1; i <= 4; i = i + 1) {
  print i * i;
}`,
  },
  {
    name: 'For … in', icon: 'list',
    guide: 'Visit each list item in order without managing an index. Try an empty list to see how many times the body runs.',
    source: `var colors = ["red", "blue"];
for (var color in colors) {
  print color;
}`,
  },
  {
    name: 'Skip with next', icon: 'repeat',
    guide: 'Use next to skip the rest of one iteration. The for loop still updates its counter. Which two numbers will print?',
    source: `for (var i = 1; i <= 3; i = i + 1) {
  if (i == 2) next;
  print i;
}`,
  },
  {
    name: 'Nested loops', icon: 'repeat',
    guide: 'The inner loop starts again for every outer item. Add another row and predict the order of the seat labels.',
    source: `for (var row in ["A", "B"]) {
  for (var seat in ["1", "2"]) {
    print row + seat;
  }
}`,
  },
  {
    name: 'Open-ended for', icon: 'repeat',
    guide: 'Omit the condition to loop indefinitely. Here return ends the whole function. If you remove it, use Stop to interrupt the program.',
    source: `fun firstAbove(limit) {
  var n = 1;
  for (;;) {
    if (n > limit) return n;
    n = n * 2;
  }
}
print firstAbove(10);`,
  },
  {
    chapter: 'Functions & data', name: 'Functions', icon: 'braces',
    guide: 'Declare a function with fun. Use return to send a value to the caller. Functions can call themselves.',
    source: `// Compute a factorial recursively
fun factorial(n) {
  if (n <= 1) return 1;
  return n * factorial(n - 1);
}

print factorial(6);`,
  },
  {
    name: 'Typed functions', icon: 'braces',
    guide: 'A colon introduces a type. This function accepts a number and returns a boolean. Try passing a string to see the compiler check it.',
    source: `fun positive(n: num): bool {
  return n > 0;
}
print positive(-5);
print positive(7);`,
  },
  {
    name: 'Callables', icon: 'braces',
    guide: 'A function is a value. Pass a user-defined function or a built-in to the same parameter of type fun.',
    source: `fun first(xs) { return xs[0]; }
fun apply(f: fun, xs: list) {
  return f(xs);
}
var items = [9, 4, 7];
print apply(first, items);
print apply(len, items);
print clock() >= 0;`,
  },
  {
    name: 'Closures', icon: 'braces',
    guide: 'Each returned function remembers its own minimum. Change 70 to 80 and see which scores pass. A captured local cannot be reassigned.',
    source: `fun atLeast(minimum) {
  return score => score >= minimum;
}

var passes = atLeast(70);
var excellent = atLeast(90);
print passes(75);
print excellent(75);
print filter([62, 75, 90], passes);`,
  },
  {
    name: 'Lists', icon: 'list',
    guide: 'Create a list with square brackets. Index from zero or visit each element in order with for … in.',
    source: `var prices = [5, 8, 3];
var total = 0;
for (var price in prices) {
  total = total + price;
}
print total;`,
  },
  {
    name: 'Editing lists', icon: 'list',
    guide: 'Use [str] for a list of strings. Insert and remove use zero-based indexes. Push and pop work at the end.',
    source: `var pets: [str] = ["cat"];
push(pets, "dog");
insert(pets, 1, "fish");
print remove(pets, 0);
print pop(pets);
print pets[0];`,
  },
  {
    name: 'List callbacks', icon: 'list',
    guide: 'Filter keeps matching prices. Map applies a discount to each one. Reduce starts at zero and adds each discounted price to the total.',
    source: `var prices = [5, 20, 10, 30];
var eligible = filter(prices, p => p >= 10);
var sale = map(eligible, p => p - 2);
print sale;
print reduce(sale, 0, (sum, p) => sum + p);
print prices;`,
  },
  {
    name: 'Search & group', icon: 'list',
    guide: 'Find stops at the first match. Any and all answer yes or no. Sort by length, then look up the group of three-letter words.',
    source: `var words = ["pear", "fig", "apple", "plum", "pea"];
print find(words, w => len(w) == 3);
print any(words, w => len(w) > 4);
print all(words, w => len(w) > 4);
print sortBy(words, len);
var groups = groupBy(words, len);
print groups[3];`,
  },
  {
    name: 'HashMaps', icon: 'layers',
    guide: 'Store a value under a key with brackets. Use has to distinguish a missing key from one holding nil.',
    source: `var scores: map = HashMap();
scores["Ada"] = 10;
scores["Zac"] = nil;
print scores["Ada"];
print has(scores, "Zac");
print delete(scores, "Ada");
print len(scores);`,
  },
  {
    name: 'HashMap callbacks', icon: 'layers',
    guide: 'A HashMap callback receives both key and value. Award bonus points, rename the keys, then total the scores. The original scores stay unchanged.',
    source: `var scores = HashMap();
scores["Ada"] = 8;
scores["Zac"] = 5;

var bonus = mapValues(scores, (k, v) => v + 2);
var labels = mapKeys(bonus, (k, v) => "@" + k);
print labels["@Ada"];
print reduce(bonus, 0, (sum, k, v) => sum + v);
print scores["Ada"];`,
  },
  {
    chapter: 'Objects',
    name: 'Classes', icon: 'box',
    guide: 'Call a class to create an instance. Its init method sets up fields. Use this to access them in a method.',
    source: `class Counter {
  init() { this.value = 0; }
  tick() {
    this.value = this.value + 1;
    print this.value;
  }
}

var timer = Counter();
timer.tick();
timer.tick();`,
  },
  {
    name: 'Fields & methods', icon: 'box',
    guide: 'A saved method remembers its instance. Change the field after saving the method and watch it read the new value.',
    source: `class Pet {
  speak() { print this.sound; }
}
var makePet = Pet;
var cat: Pet = makePet();
var speak = cat.speak;
cat["sound"] = "Meow";
speak();
print hasField(cat, "sound");
print delete(cat, "sound");`,
  },
  {
    name: 'Delegation', icon: 'layers',
    guide: 'A delegate forwards method calls to a named part. The car can start because its engine implements start.',
    source: `class Engine {
  start() { print "Running"; }
}
class Car {
  delegate engine: Engine;
  init() { this.engine = Engine(); }
}
Car().start();`,
  },
  {
    chapter: 'Errors & checks',
    name: 'Error handling', icon: 'shield-check',
    guide: 'Wrap an operation in begin and name the failure you can handle after rescue. Other errors still propagate.',
    source: `var scores = HashMap();
scores["Ada"] = 10;

begin {
  print scores["Grace"];
} rescue KeyError (err) {
  print "No score yet";
}`,
  },
  {
    name: 'Raise & rescue', icon: 'shield-check',
    guide: 'Give an exception a name and raise it with a message. A family lets one handler catch several related errors.',
    source: `exception SoldOut;
exception family OrderError {
  SoldOut, KeyError
}
begin {
  raise SoldOut("No tickets left");
} rescue OrderError (err) {
  print err.message;
}`,
  },
  {
    name: 'Retry', icon: 'repeat',
    guide: 'Retry restarts the protected body and keeps your changes. Use retry(1) to allow just one more attempt.',
    source: `var data = HashMap();
begin {
  print "Looking up answer";
  print data["answer"];
} rescue KeyError (err) {
  data["answer"] = 42;
  retry(1);
}`,
  },
  {
    name: 'Managed scopes', icon: 'box',
    guide: 'A use block calls acquire on entry and release on exit. Cleanup still runs when a function returns early.',
    source: `class Session {
  acquire() { return "Connected"; }
  release(error) { print "Closed"; }
}
use Session() as state {
  print state;
}`,
  },
  {
    name: 'Assertions', icon: 'shield-check',
    guide: 'An assertion only reports a failure. Change the expected answer to 5 to see the message and its source location.',
    source: `var answer = 2 + 2;
assert answer == 4, "Check the sum";
print "Passed";`,
  },
  {
    name: 'Contracts', icon: 'shield-check',
    guide: 'The playground checks contracts like the CLI with -contracts. Use require for inputs and ensure for results. Try passing zero.',
    source: `fun double(n: num): num {
  require n > 0;
  ensure result == n * 2;
  return n + n;
}
print double(6);`,
  },
  {
    chapter: 'Classic examples', name: 'Fibonacci', icon: 'repeat',
    guide: 'Start with 0 and 1. Each new term is the sum of the previous two. Change count to print a longer sequence.',
    source: `var count = 10;
var a = 0;
var b = 1;

for (var i = 0; i < count; i = i + 1) {
  print a;
  var sum = a + b;
  a = b;
  b = sum;
}`,
  },
  {
    name: 'Bubble sort', icon: 'list',
    guide: 'Swap neighbors that are out of order. Each pass moves the largest remaining number to the right. Reverse the comparison to sort from largest to smallest.',
    source: `var xs = [5, 2, -1, 8, 2];
print xs;
for (var end = len(xs) - 1; end > 0; end = end - 1) {
  for (var j = 0; j < end; j = j + 1) {
    if (xs[j] > xs[j + 1]) {
      var temp = xs[j];
      xs[j] = xs[j + 1];
      xs[j + 1] = temp;
    }
  }
}
print xs;`,
  },
  {
    name: 'Insertion sort', icon: 'list',
    guide: 'Think of sorting cards in your hand. Shift larger numbers right to make room for the next one. Print xs after each insertion to compare it with bubble sort.',
    source: `var xs = [5, 2, -1, 8, 2];
print xs;
for (var i = 1; i < len(xs); i = i + 1) {
  var item = xs[i];
  var j = i;
  while (j > 0 and xs[j - 1] > item) {
    xs[j] = xs[j - 1];
    j = j - 1;
  }
  xs[j] = item;
}
print xs;`,
  },
  {
    name: 'Linear search', icon: 'braces',
    guide: 'Return the first matching index, starting at zero. A missing value gives -1. Try searching for the last item.',
    source: `fun find(items, target) {
  for (var i = 0; i < len(items); i = i + 1) {
    if (items[i] == target) return i;
  }
  return -1;
}

var numbers = [7, 4, 4, 9];
print find(numbers, 4);
print find(numbers, 5);`,
  },
  {
    name: 'Reverse a list', icon: 'repeat',
    guide: 'Swap the first and last items, then move both indexes inward. Try a list with an even number of items.',
    source: `var xs = [1, 2, 3, 4, 5];
var left = 0;
var right = len(xs) - 1;
while (left < right) {
  var temp = xs[left];
  xs[left] = xs[right];
  xs[right] = temp;
  left = left + 1;
  right = right - 1;
}
print xs;`,
  },
  {
    name: 'Word counts', icon: 'layers',
    guide: 'Use each word as a map key. Start its count at zero on the first visit, then add one every time it appears.',
    source: `var words = ["tea", "milk", "tea"];
var counts = HashMap();
for (var word in words) {
  if (!has(counts, word)) counts[word] = 0;
  counts[word] = counts[word] + 1;
}

print counts["tea"];
print counts["milk"];`,
  },
  ...delegationLessons,
  {
    chapter: 'Star Wars', name: 'There is no try', icon: 'braces', checkOnly: true,
    guide: 'Yoda had a point. Press Check, then replace try with begin and check again. These lessons compile your code without running it.',
    source: `try {
  print "Lift the X-wing";
} rescue KeyError {
  retry(1);
}`,
  },
  {
    name: 'A bad feeling', icon: 'repeat', checkOnly: true,
    guide: 'Press Check to see three warnings. Fix the typo, use retry(1) for one more attempt, and add IndexError after the last rescue.',
    source: `var pilotName = "Han";

fun launch() {
  begin {
    print pilotNme;
  } rescue KeyError {
    retry;
  } rescue {
    return false;
  }
}`,
  },
  {
    name: 'May the Force', icon: 'shield-check', checkOnly: true,
    guide: 'Press Check for a clean send-off. The compiler never runs the countdown. Misspell pilotName on the last line to see what changes.',
    source: countdown,
  },
];
