import { test, expect } from '@playwright/test';
import { exceptionLessons } from './exceptions.js';

test('exception lessons teach expected failures and selective recovery in WASM', async ({ page }) => {
  const statuses = ['Runtime error', 'Runtime error', 'Compile error', 'Finished successfully', 'Runtime error', 'Compile error', 'Finished successfully'];
  await page.goto('./#it-is-what-it-is');
  await expect(page.locator('#chapter-info h2')).toHaveText('Failure is inevitable. Recovery is a decision.');
  await expect(page.locator('#choices .principle-group[open] button:visible')).toHaveCount(7);
  for (const [i, lesson] of exceptionLessons.entries()) {
    await expect(page.locator('#lesson')).toHaveText(lesson.name);
    await expect(page.locator('#progress')).toHaveText(`Lesson ${i + 1} of 7`);
    await expect(page.locator('#decision')).toHaveAttribute('href', new RegExp(lesson.adr));
    await page.click('#run');
    await expect(page.locator('#status')).toHaveText(statuses[i]);
    await expect(page.locator('#output')).toContainText(lesson.expected);
    if (i < exceptionLessons.length - 1) await page.click('#next');
  }
  await page.reload();
  await expect(page.locator('#lesson')).toHaveText(exceptionLessons.at(-1).name);
});

async function replaceAndRun(page, source) {
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText(source);
  await page.click('#run');
}

test('suggested edits distinguish deliberate suppression, retry and useful rethrow', async ({ page }) => {
  const cases = [
    [0, source => source.replace('countPeople(0, true)', 'countPeople(5, true)'), 'Runtime error', '5\nCameraOffline: No video feed'],
    [1, source => source.replace('raise CameraOffline', 'raise ModelUnavailable'), 'Finished successfully', 'Restarting AI model.'],
    [2, () => 'exception ThumbnailNotFound; begin { raise ThumbnailNotFound("Already removed"); } rescue ThumbnailNotFound { ignore; } print "Cleanup complete.";', 'Finished successfully', 'Cleanup complete.'],
    [2, source => source.replace('rescue {', 'rescue { ignore;'), 'Compile error', 'EH005:'],
    [3, source => source.replace('raise NetworkCameraDisconnected', 'raise USBCameraDisconnected'), 'Finished successfully', 'USBCameraDisconnected\nVideo feed unavailable.'],
    [3, source => source.replace('print err.kind;\n  print "Video feed unavailable.";', 'ignore;'), 'Compile error', 'EH005:'],
    [4, source => source.replace('begin {\n  salaryPaid = salaryPaid + 1000;\n  print salaryPaid;', 'salaryPaid = salaryPaid + 1000;\nprint salaryPaid;\nbegin {'), 'Runtime error', '1000\nPayslipFailed: Email unavailable'],
    [5, source => source.replace('raise;', 'print "Reporting incident."; raise;'), 'Runtime error', 'Reporting incident.\nProductionDown: Service unavailable'],
    [6, source => source.replace('print err.cause.kind;', 'print err.cause.message;'), 'Finished successfully', 'MonitoringUnavailable\nNo video feed'],
  ];
  for (const [i, edit, status, output] of cases) {
    const lesson = exceptionLessons[i];
    await page.goto(`./#it-is-what-it-is/${lesson.id}`);
    await replaceAndRun(page, edit(lesson.source));
    await expect(page.locator('#status')).toHaveText(status);
    await expect(page.locator('#output')).toContainText(output);
  }
});
