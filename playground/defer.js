export const deferLessons = [
  {
    chapter: 'It’s not procrastination. It’s defer.', id: 'postpone-execution', name: 'Postpone execution, not responsibility',
    guide: 'Temporary changes have a remarkable tendency to become permanent.',
    question: 'Does the caller get its original path back before the postcondition is checked?',
    expected: 'docs\n["home"]',
    explanation: 'The return expression saves "docs". The deferred pop restores the list before ensure checks its length and the function delivers the saved return value.',
    rationale: 'Inspired by Go, defer registers the callable and arguments now and runs the call at function exit, including early returns and escaping exceptions. Multiple registrations run newest first. Zacscript runs cleanup before normal postconditions, so contracts can check the state left behind. A deferred call promises an attempt, not success.',
    tryIt: 'Remove defer pop(path); and run with contracts on: ensure rejects the changed length. Turn verification off and run again: the borrowed path still contains "docs". Restore the defer and both modes leave it unchanged.',
    adr: '0028-defer-calls-until-function-exit.md', contractControls: true,
    source: `fun visit(path: [str], name: str): str {
    ensure len(path) == old(len(path));

    push(path, name);
    defer pop(path);

    return path[len(path) - 1];
}

var path = ["home"];

print visit(path, "docs");
print path;`,
  },
  {
    id: 'managed-lifetime', name: 'Know when later ends',
    guide: 'The application finished processing its files. The operating system would appreciate having its file handles back.',
    question: 'Does each file close before the next file opens, or only after processFiles returns?',
    expected: 'Opened a.txt\nProcessing a.txt\nClosed a.txt\nOpened b.txt\nProcessing b.txt\nClosed b.txt',
    explanation: 'The use block acquires a resource and releases it when the block ends, before the next iteration opens a file. Its manager defines both operations. This example simulates file handling with print statements.',
    rationale: 'Go-style defer runs at function exit and registrations can accumulate in loops. Python-inspired use manages a shorter lifetime instead: release(error) runs once per successful acquisition, even on early returns and exceptions. An escaping operation error stays primary if cleanup also fails. The caller chooses the scope; the component defines its cleanup.',
    tryIt: 'Replace the use block with var file = File(name); file.acquire(); defer file.release(nil); print "Processing " + name;. Both files now stay open until processFiles exits and close in reverse order. With use, try adding return; inside the block: the first file still closes.',
    adr: '0017-managed-scopes-with-use.md',
    source: `class File {
    init(name) {
        this.name = name;
    }

    acquire() {
        print "Opened " + this.name;
    }

    release(error) {
        print "Closed " + this.name;
    }
}

fun processFiles() {
    for (var name in ["a.txt", "b.txt"]) {
        use File(name) {
            print "Processing " + name;
        }
    }
}

processFiles();`,
  },
];
