import { test, expect } from '@playwright/test';

test('live errors track the current lesson and never run the draft', async ({ page }) => {
  await page.goto('./');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await page.click('#clear');
  const error = page.locator('.cm-lintRange-error');
  const editor = page.getByRole('textbox');
  async function edit(source) {
    await editor.focus();
    await page.keyboard.press('Control+a');
    await page.keyboard.insertText(source);
  }
  await edit('print "🪴"; var total = ;');
  await expect(error).toHaveText(';');
  await error.hover();
  await expect(page.locator('.cm-diagnostic')).toHaveText('Expect expression.');
  await page.click('#next');
  await expect(error).toHaveCount(0);
  await page.click('#previous');
  await expect(error).toHaveText(';');
  const analysis = page.workers().find(worker => worker.url().endsWith('/analysis-worker.js'));
  expect(await analysis.evaluate(() => self.analyzeDraft('print "🪴"; prnit "hi";'))).toEqual([
    { from: 12, to: 17, severity: 'error', message: "Expect ';' after expression. Did you mean 'print'?" },
  ]);
  expect(await analysis.evaluate(() => self.analyzeDraft('print 42; while (true) {}'))).toEqual([]);
  await edit('print 42; while (true) {}');
  await expect(error).toHaveCount(0);
  await edit('print ;');
  await expect(error).toHaveText(';');
  await edit('print 42;');
  await expect(error).toHaveCount(0);
  await expect(page.locator('#output')).toBeEmpty();
  await expect(page.locator('#status')).toHaveText('Ready');
});

test('the editor completes keywords and built-ins', async ({ page }) => {
  await page.goto('./');
  const editor = page.getByRole('textbox');
  await editor.focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.type('pri');
  await page.getByRole('option', { name: 'print', exact: true }).click();
  await page.keyboard.type(' Hash');
  await page.getByRole('option', { name: 'HashMap', exact: true }).click();
  await expect(editor).toHaveText('print HashMap');
});
