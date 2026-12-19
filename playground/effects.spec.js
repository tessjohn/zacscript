import { test, expect } from '@playwright/test';

async function edit(page, source) {
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText(source);
}

test('Effects uses compiler facts without executing code or calling AI', async ({ page }) => {
  await page.addInitScript(() => {
    window.modelAccesses = 0;
    Object.defineProperty(window, 'LanguageModel', { get() { window.modelAccesses++; throw new Error('AI must not be used'); } });
  });
  await page.goto('./#playground');
  const source = [
    'fun count(chocolates) {',
    '  var alias = chocolates;',
    '  pop(alias);',
    '  return len(chocolates);',
    '}',
    'fun mystery(f, xs) { f(xs); }',
    'var box = ["milk", "dark"];',
    'while (true) {}',
    'count(box);',
  ].join('\n');
  await edit(page, source);
  await page.keyboard.press('Control+End');
  await page.click('#effects');
  const report = page.locator('#effects-report');
  await expect(report).toContainText('9:1  count(box)\n  May modify box (origin 3:3)');
  await expect(report).toContainText('Unknown effects: unresolved call');
  await expect(report).toContainText('No mutation detected.');
  await page.selectOption('#effects-scope', 'line');
  await expect(report).toHaveText('9:1  count(box)\n  May modify box (origin 3:3)');
  await expect(page.locator('#effects-dialog .caution')).toContainText('do not prove');
  await page.click('#effects-close');
  expect(await page.evaluate(() => modelAccesses)).toBe(0);
  await expect(page.locator('#output')).toBeEmpty();
  await expect(page.locator('#status')).toHaveText('Ready');
  await edit(page, source.replace('pop(alias);', 'len(alias);'));
  await page.click('#effects');
  await expect(report).toContainText('9:1  count(box)\n  No mutation detected.');
  await expect(report).not.toContainText('May modify box');
});

test('Effects handles invalid and oversized drafts, and closes independently of Run', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('./#playground');
  await edit(page, 'var total = ;');
  await page.click('#effects');
  await expect(page.locator('#effects-report')).toContainText('Fix compiler errors');
  await page.keyboard.press('Escape');
  await expect(page.locator('#effects-dialog')).not.toBeVisible();
  await edit(page, '//' + 'a'.repeat(65536));
  await page.click('#effects');
  await expect(page.locator('#effects-report')).toHaveText('Source exceeds 64 KiB.');
  await page.click('#effects-close');
  await edit(page, 'print 42;');
  await page.click('#effects');
  await expect(page.locator('#effects-report')).toHaveText('No calls or functions in this scope.');
  expect(await page.evaluate(() => document.body.scrollWidth)).toBe(390);
  await page.click('#effects-close');
  await page.click('#run');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('42\n');
});
