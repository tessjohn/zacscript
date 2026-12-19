import { test, expect } from '@playwright/test';
import { diagnosticLessons } from './diagnostics.js';

async function edit(page, source) {
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText(source);
}

test('the diagnostics chapter has four lessons, source-aware errors and deep links', async ({ page }) => {
  await page.goto('./#diagnostics');
  await expect(page.locator('#choices .principle-group[open] button:visible')).toHaveCount(4);
  await expect(page.locator('#chapter-info h2')).toHaveText('Correctness is non-negotiable. Boredom is optional.');
  await expect(page.locator('#lesson')).toHaveText(diagnosticLessons[0].name);
  await expect(page.locator('.cm-lintRange-error')).toHaveText('try');
  await page.click('#check');
  await expect(page.locator('#status')).toHaveText('Compile error');
  await expect(page.locator('#output')).toContainText("There is no 'try'. Only 'begin'.");
  await expect(page.locator('#output')).toContainText('main.zac:1:1');
  await expect(page.locator('.cm-result-error')).toContainText('try {');
  await edit(page, diagnosticLessons[0].source.replace('try {', 'begin {'));
  await expect(page.locator('.cm-result-error')).toHaveCount(0);
  await page.click('#check');
  await expect(page.locator('#status')).toHaveText('Checked successfully (not executed)');
  await expect(page.locator('#output')).toHaveText('May the Force be with you.');
  await page.click('#run');
  await expect(page.locator('#output')).toHaveText('Use the Force.\n');
  await page.click('#next');
  await expect(page.locator('#lesson')).toHaveText(diagnosticLessons[1].name);
  await page.reload();
  await expect(page.locator('#lesson')).toHaveText(diagnosticLessons[1].name);
  await page.click('#run');
  await expect(page.locator('#status')).toHaveText('Runtime error');
  await expect(page.locator('#output')).toContainText("Did you mean 'lightsaber'?");
  await expect(page.locator('.cm-result-error')).toContainText('print lightsbaer;');
  await page.click('#check-lint');
  await expect(page.locator('#status')).toHaveText('Checked with warnings (not executed)');
  await expect(page.locator('.cm-result-warning')).toContainText('print lightsbaer;');
});

test('lint reports unlimited retry without executing, then signs off on a clean check', async ({ page }) => {
  await page.goto('./#diagnostics/bad-feeling');
  await page.click('#check-lint');
  await expect(page.locator('#status')).toHaveText('Checked with warnings (not executed)');
  await expect(page.locator('#output')).toContainText('EH003');
  await expect(page.locator('#output')).toContainText('I have a bad feeling about this.');
  await expect(page.locator('.cm-result-warning')).toContainText('rescue ReactorOffline {');
  await edit(page, diagnosticLessons[2].source.replace('retry;', 'retry(2);'));
  await page.click('#check-lint');
  await expect(page.locator('#status')).toHaveText('Checked successfully (not executed)');
  await expect(page.locator('#output')).toHaveText('May the Force be with you.');
  await expect(page.locator('.cm-result-warning')).toHaveCount(0);
  await page.click('#next');
  await expect(page.locator('#lesson')).toHaveText(diagnosticLessons[3].name);
  await page.click('#check-lint');
  await expect(page.locator('#output')).toHaveText('May the Force be with you.');
  await page.click('#run');
  await expect(page.locator('#output')).toHaveText('Ready for launch.\n');
});

test('program stdout that resembles a diagnostic does not mark source lines', async ({ page }) => {
  await page.goto('./#diagnostics/may-the-force');
  await edit(page, 'print "[line 1] Error at fake";');
  await page.click('#run');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('.cm-result-error')).toHaveCount(0);
});
