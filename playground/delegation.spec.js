import { test, expect } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { delegationLessons } from './delegation.js';

test('the four lessons run in order, including both deliberate assignment errors', async ({ page }) => {
  const outcomes = [
    'Engineer: We discussed the problem for two hours.\nZac (Manager): Ship it by Friday.',
    'Intern broke production.\nIntern got fired.\nfalse\ntrue\ntrue',
    "Fixed the bug. Modified 86 files.\nTypeError: Field 'engineer' expects Engineer, but Duck has no method debug.",
    "Production restored.\nTypeError: Field 'owner' would make this Team forward to itself.",
  ];
  await page.goto('./#delegation');
  await expect(page.locator('#choices button:visible')).toHaveCount(4);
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
  await expect(page.locator('#lesson-notes')).toBeHidden();
});

test('the suggested edits work in each standalone lesson', async ({ page }) => {
  const edits = [
    ['zac.makeDecision();', 'zac.engineer.makeDecision();', 'Engineer: We discussed the problem for two hours.\nEngineer: We need more time.'],
    ['leader.fire(culprit);', 'print culprit == intern;\nleader.fire(culprit);', 'Intern broke production.\ntrue\nIntern got fired.\nfalse\ntrue\ntrue'],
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

test('the Intern comparison runs in Node and fits the narrow lesson view', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('./#delegation/component-state');
  await page.click('#lesson-comparison summary');
  const source = await page.locator('#comparison-source').textContent();
  const result = execFileSync(process.execPath, ['-e', source], {
    encoding: 'utf8', env: { ...process.env, FORCE_COLOR: '0' },
  });
  expect(result).toBe('Leader broke production.\nLeader got fired.\ntrue\ntrue\nfalse\n');
  await expect(page.locator('#comparison-output')).toHaveText(result.trim());
  expect(await page.evaluate(() => document.body.scrollWidth)).toBe(390);
  await page.locator('#lesson-index summary').press('Enter');
  await expect(page.locator('#choices')).toBeHidden();
  await page.click('#next');
  await expect(page.locator('#lesson-comparison')).toBeHidden();
  await expect(page.locator('#choices')).toBeVisible();
});

test('chapter links preserve drafts until reload', async ({ page }) => {
  await page.goto('./');
  await page.getByRole('link', { name: 'Learn delegation' }).click();
  await expect(page).toHaveURL(/#delegation\/select-methods$/);
  await page.goBack();
  await expect(page.locator('#lesson')).toHaveText('Hello, world!');
  await page.click('#principles');
  await page.getByRole('button', { name: 'Open Delegation' }).click();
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
