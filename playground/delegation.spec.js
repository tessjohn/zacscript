import { test, expect } from '@playwright/test';
import { delegationLessons } from './delegation.js';

test('the four lessons run in order, including both deliberate assignment errors', async ({ page }) => {
  const outcomes = [
    'Engineer: We discussed the problem for two hours.\nZac (Manager): Ship it by Friday.',
    'false',
    "Fixed the bug. Modified 86 files.\nTypeError: Field 'engineer' expects Engineer, but Duck has no method debug.",
    "Production restored.\nTypeError: Field 'owner' would make this Team forward to itself.",
  ];
  await page.goto('./#delegation');
  await expect(page.locator('#choices .principle-group[open] button:visible')).toHaveCount(4);
  for (const [i, answer] of outcomes.entries()) {
    await expect(page.locator('#progress')).toHaveText(`Lesson ${i + 1} of 4`);
    await expect(page.locator('#lesson-result')).not.toHaveAttribute('open');
    await page.click('#run');
    await expect(page.locator('#status')).toHaveText(i < 2 ? 'Finished successfully' : 'Runtime error');
    expect(await page.locator('#output').textContent()).toContain(answer);
    await page.click('#lesson-result summary');
    await expect(page.locator('#expected')).toHaveText(answer);
    await expect(page.locator('#decision')).toHaveAttribute('href', /0009-add-delegation\.md#/);
    await page.click('#next');
  }
  await expect(page.locator('#chapter')).toHaveValue('Principles');
  await expect(page.locator('#lesson')).toHaveText('Trust goes both ways');
});

test('the suggested edits work in each standalone lesson', async ({ page }) => {
  const edits = [
    ['zac.makeDecision();', 'zac.engineer.makeDecision();', 'Engineer: We discussed the problem for two hours.\nEngineer: We need more time.'],
    ['this.limit = 100;', 'this.limit = 5000;', 'true'],
    ['quack()', 'debug()', 'Fixed the bug. Modified 86 files.\nQuack.', '\ndebug();'],
    ['sre.owner = product;', 'sre.owner = Engineer();', 'Production restored.\nProduction restored.', '\nproduct.resolveIncident();'],
  ];
  await page.goto('./#delegation');
  for (const [i, [from, to, answer, suffix = '']] of edits.entries()) {
    await page.getByRole('textbox').focus();
    await page.keyboard.press('Control+a');
    await page.keyboard.insertText(delegationLessons[i].source.replace(from, to) + suffix);
    await page.click('#run');
    await expect(page.locator('#status')).toHaveText('Finished successfully');
    expect(await page.locator('#output').textContent()).toBe(answer + '\n');
    await page.click('#next');
  }
});

test('the JavaScript comparison runs separately from WASM and fits the narrow lesson view', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('./#delegation/component-state');
  await page.click('#run');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('false\n');
  await page.click('#lesson-comparison summary');
  await expect(page.locator('#comparison-output')).toHaveText('Not run yet.');
  const source = await page.getByRole('textbox').innerText();
  for (let i = 0; i < 2; i++) {
    await page.getByRole('button', { name: 'Run JavaScript', exact: true }).click();
    await expect(page.locator('#comparison-output')).toHaveText('true\n');
    await expect(page.getByRole('button', { name: 'Run JavaScript', exact: true })).toBeEnabled();
  }
  await expect(page.locator('#output')).toHaveText('false\n');
  await expect(page.getByRole('textbox')).toHaveText(source, { useInnerText: true });
  expect(await page.evaluate(() => document.body.scrollWidth)).toBe(390);
  await page.click('#reset');
  await page.click('#lesson-comparison summary');
  await expect(page.locator('#comparison-output')).toHaveText('Not run yet.');
  await page.getByRole('button', { name: 'Run JavaScript', exact: true }).press('Enter');
  await expect(page.locator('#comparison-output')).toHaveText('true\n');
  await page.locator('#lesson-index > summary').press('Enter');
  await expect(page.locator('#choices')).toBeHidden();
  await page.click('#next');
  await expect(page.locator('#lesson-comparison')).toBeHidden();
  await expect(page.locator('#choices')).toBeVisible();
});

test('chapter links preserve drafts until reload', async ({ page }) => {
  await page.goto('./');
  await expect(page.locator('#lesson')).toHaveText('Forward only the methods you choose');
  await expect(page.getByRole('button', { name: /Overview/ })).toHaveCount(0);
  await page.selectOption('#chapter', 'Tutorials');
  await page.getByRole('link', { name: 'Learn delegation' }).click();
  await expect(page).toHaveURL(/#delegation\/select-methods$/);
  await page.goBack();
  await expect(page.locator('#lesson')).toHaveText('Forward only the methods you choose');
  await page.click('#principles');
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText('print "My experiment";');
  await page.click('#next');
  await page.click('#previous');
  await expect(page.getByRole('textbox')).toHaveText('print "My experiment";');
  await page.reload();
  await expect(page.locator('#lesson')).toHaveText('Forward only the methods you choose');
  await expect(page.getByRole('textbox')).toContainText('class Engineer');
});
