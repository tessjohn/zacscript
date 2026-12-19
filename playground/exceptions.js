export const exceptionLessons = [
  {
    chapter: 'It is what it is.', id: 'normal-outcomes', name: 'Not everything is a crisis',
    guide: 'Zac’s AI counts people. Zero people in the room is a perfectly good result. Zero cameras responding is not.',
    question: 'Can the program distinguish an empty room from an unavailable camera?',
    expected: '0\nCameraOffline: No video feed',
    explanation: 'The first call successfully observes zero people. The second cannot make an observation, so it raises CameraOffline instead of returning zero.',
    rationale: 'Knowing nothing is there is not the same as knowing nothing. Ordinary outcomes belong in return values; an operation that cannot complete can raise a named exception. OpenCV makes a similar distinction between an image and whether a frame was captured.',
    tryIt: 'Change the first detected count to 5. The second call still fails. This is a simulated camera, not an actual vision system.',
    adr: '0015-add-structured-exceptions.md',
    source: `exception CameraOffline;

fun countPeople(detected, cameraOnline) {
  if (!cameraOnline) {
    raise CameraOffline("No video feed");
  }
  return detected;
}

print countPeople(0, true);
print countPeople(0, false);`,
  },
  {
    id: 'selective-recovery', name: 'Know what you are dealing with',
    guide: 'Restarting the AI model might be reasonable. Unless someone unplugged the camera.',
    question: 'Will a handler for ModelUnavailable catch CameraOffline?',
    expected: 'CameraOffline: No video feed',
    explanation: 'Only ModelUnavailable matches the rescue. CameraOffline propagates to the caller unchanged.',
    rationale: 'Name exceptions for the decisions a caller can make. Different failures may need different responses. Zacscript matches exact exception classes, not their methods or inheritance.',
    tryIt: 'Change the raised exception to ModelUnavailable. The handler now prints “Restarting AI model.”',
    adr: '0015-add-structured-exceptions.md',
    source: `exception ModelUnavailable;
exception CameraOffline;

begin {
  raise CameraOffline("No video feed");
} rescue ModelUnavailable {
  print "Restarting AI model.";
}`,
  },
  {
    id: 'explicit-ignore', name: 'Silence is a decision',
    guide: 'The monitoring dashboard reports 100% availability. Somewhere, an empty catch block is doing a lot of heavy lifting.',
    question: 'Will the dashboard ever get to print “All systems operational”?',
    expected: 'EH001: Empty rescue.',
    explanation: 'Compilation stops before the program runs. An empty rescue could make a failed operation look successful. For a known acceptable failure, use a named rescue with ignore; as its only statement.',
    rationale: 'Zacscript permits deliberate suppression, not accidental suppression. An empty rescue and a catch-all ignore are compile errors. The compiler does not claim to prove that every nonempty handler is useful.',
    tryIt: 'For an optional thumbnail cleanup, replace DatabaseUnavailable with ThumbnailNotFound, change the message to “Already removed”, and use rescue ThumbnailNotFound { ignore; }. Replace the final print with “Cleanup complete.” Run, then remove the exception name from rescue: EH005.',
    adr: '0015-add-structured-exceptions.md',
    source: `exception DatabaseUnavailable;

begin {
  raise DatabaseUnavailable("Connection lost");
} rescue {
}

print "All systems operational.";`,
  },
  {
    id: 'exception-families', name: 'Group failures by recovery, not ancestry',
    guide: 'The USB camera disconnected. The network camera disconnected. Different technologies, same unhappy engineer.',
    question: 'Does a family hide the original exception class?',
    expected: 'NetworkCameraDisconnected\nVideo feed unavailable.',
    explanation: 'VideoFeedUnavailable catches either listed exception. The original class, message and trace are retained.',
    rationale: 'Failures do not need common ancestors to share a response. Explicit families group concrete exceptions without inheritance. Suppression still requires concrete names, so a later family member cannot silently become ignored.',
    tryIt: 'Raise USBCameraDisconnected instead. The recovery stays the same; err.kind changes. Replace the handler body with ignore; to see why family-wide suppression is rejected.',
    adr: '0018-classify-errors-with-exception-families.md',
    source: `exception USBCameraDisconnected;
exception NetworkCameraDisconnected;

exception family VideoFeedUnavailable {
  USBCameraDisconnected,
  NetworkCameraDisconnected
}

begin {
  raise NetworkCameraDisconnected("Connection lost");
} rescue VideoFeedUnavailable (err) {
  print err.kind;
  print "Video feed unavailable.";
}`,
  },
  {
    id: 'bounded-retry', name: 'Retry is not time travel',
    guide: 'Zac’s salary was deposited. The payslip failed to send. Payroll retried everything. Zac has requested that nobody fix this bug.',
    question: 'How many deposits will retry(3) make?',
    expected: '1000\n2000\n3000\n4000\nPayslipFailed: Email unavailable',
    explanation: 'There is one original attempt and three additional attempts. Retry restarts the protected body, preserving changes to salaryPaid. The last error propagates after the budget is exhausted.',
    rationale: 'Retry is not rollback. Keep successful side effects outside the retry boundary when they must not repeat. A bounded retry gives up; it does not guarantee that an operation is safe to repeat.',
    tryIt: 'Move the salary increment and print above begin. Run again: one payment, then PayslipFailed. Add print "Trying payslip"; inside begin to count the four delivery attempts.',
    adr: '0015-add-structured-exceptions.md',
    source: `exception PayslipFailed;

var salaryPaid = 0;

begin {
  salaryPaid = salaryPaid + 1000;
  print salaryPaid;
  raise PayslipFailed("Email unavailable");
} rescue PayslipFailed {
  retry(3);
}`,
  },
  {
    id: 'redundant-rethrow', name: 'Don’t catch what you cannot handle',
    guide: 'The exception went through three layers of management and emerged exactly as it was.',
    question: 'What does this rescue add to the program?',
    expected: 'EH004:',
    explanation: 'Nothing. The same exception already propagates to the same destination with its trace intact. The compiler rejects the redundant group.',
    rationale: 'Passing a problem along does not require a meeting. Reject only a provably unnecessary rethrow; one that records context or shields an exception from a later catch-all is meaningful.',
    tryIt: 'Add print "Reporting incident."; before raise;. The handler now performs work and compiles, then propagates the original exception.',
    adr: '0016-opinionated-compiler-and-safe-refactoring.md',
    source: `exception ProductionDown;

begin {
  raise ProductionDown("Service unavailable");
} rescue ProductionDown {
  raise;
}`,
  },
  {
    id: 'preserve-cause', name: 'Don’t lose the evidence',
    guide: 'The camera went offline. The monitoring system tried to report it. The monitoring system went offline too.',
    question: 'Which failure gets raised, and can we still find the original?',
    expected: 'MonitoringUnavailable\nCameraOffline',
    explanation: 'The reporting failure propagates with the original CameraOffline attached as its cause. Both retain their own diagnostic information.',
    rationale: 'The second failure should not erase the first. Zacscript preserves the original cause automatically when a new exception arises while handling another, unless an explicit cause was supplied.',
    tryIt: 'Print err.cause.message and err.cause.frames[0].line to investigate the original failure.',
    adr: '0019-preserve-failures-during-recovery-and-cleanup.md',
    source: `exception CameraOffline;
exception MonitoringUnavailable;

begin {
  begin {
    raise CameraOffline("No video feed");
  } rescue CameraOffline {
    raise MonitoringUnavailable("Cannot report incident");
  }
} rescue MonitoringUnavailable (err) {
  print err.kind;
  print err.cause.kind;
}`,
  },
];
