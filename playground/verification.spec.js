import { test, expect } from '@playwright/test';
import { verificationLessons } from './verification.js';

async function replaceAndRun(page, source) {
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText(source);
  await page.click('#run');
}

test('Trust lessons run in real WASM with verification on and off', async ({ page }) => {
  const answers = [
    ['Finished successfully', '40\n100\n20\n'],
    ['Runtime error', 'ensure result == n * 2'],
    ['Finished successfully', '2\n30\n'],
    ['Finished successfully', '40\nRequest declined.\n40\n'],
    ['Tests passed', '2 passed.\n'],
  ];
  await page.goto('./#trust-but-verify');
  await expect(page.locator('#principle-heading')).toHaveText('Key language decisions');
  await expect(page.locator('.principle-group > summary:visible')).toHaveText([
    'Delegation',
    'Trust but verify',
    'It is what it is.',
    'It’s not procrastination. It’s defer.',
    'Nothing consequential should be hidden in plain sight.',
    'Why should a programming language be boring?',
  ]);
  await expect(page.getByRole('button', { name: /Overview/ })).toHaveCount(0);
  await expect(page.getByRole('button', { name: /Don’t hide mistakes/ })).toHaveCount(0);
  for (const [i, lesson] of verificationLessons.entries()) {
    await expect(page.locator('#lesson')).toHaveText(lesson.name);
    await expect(page.locator('#decision')).toHaveAttribute('href', new RegExp(lesson.adr));
    for (const enabled of [true, false]) {
      await page.locator('#contracts').setChecked(enabled);
      await page.click('#run');
      const [status, output] = i === 1 && !enabled ? ['Finished successfully', '13\n'] : answers[i];
      await expect(page.locator('#status')).toHaveText(status);
      await expect(page.locator('#output')).toContainText(output);
      if (enabled) await expect(page.locator('#output')).toContainText(lesson.expected);
    }
    if (i < verificationLessons.length - 1) await page.click('#next');
  }
});

test('suggested mistakes and repairs teach distinct obligations', async ({ page }) => {
  await page.goto('./#trust-but-verify');
  const cases = [
    [0, source => source + '\npool.allocate(30); print pool.available;', 'Runtime error', 'require size <= this.available', 'Finished successfully', '-10'],
    [1, source => source.replace('n * 2 + 1', 'n * 2'), 'Finished successfully', '12'],
    [1, source => source.replace('ensure result == n * 2;', 'ensure pop([1]) != nil;'), 'Compile error', 'Contracts can read only'],
    [2, source => source + '\nmeetings = "all day";', 'Compile error', 'num'],
    [2, source => source.replace('= 30;', '= "all day";'), 'Runtime error', 'minutes is num, so it cannot hold str.'],
    [3, source => source.replace('assert pool.available == 40;', 'assert pool.available == 41;'), 'Runtime error', 'Assertion failed: pool.available == 41.'],
    [4, source => source.replace('pop(tasks)', 'remove(tasks, 0)'), 'Tests failed', '0 passed, 2 failed.'],
    [4, source => source.replace('/// var tasks = ["meeting", "lunch"]; assert len', '/// assert len'), 'Tests failed', "Undefined variable 'tasks'."],
  ];
  for (const [i, edit, status, message, offStatus = status, offMessage = message] of cases) {
    await page.goto(`./#trust-but-verify/${verificationLessons[i].id}`);
    for (const enabled of [true, false]) {
      await page.locator('#contracts').setChecked(enabled);
      await replaceAndRun(page, edit(verificationLessons[i].source));
      await expect(page.locator('#status')).toHaveText(enabled ? status : offStatus);
      await expect(page.locator('#output')).toContainText(enabled ? message : offMessage);
    }
  }
});

test('normal runs ignore documentation and tests skip top-level work', async ({ page }) => {
  const source = verificationLessons[4].source;
  await page.goto('./#trust-but-verify/documentation');
  await expect(page.locator('#lesson')).toHaveText('Even comments must tell the truth');
  await expect(page.locator('#hint')).toContainText('The examples in /// comments are tests. Press Test');
  await expect(page.locator('#run')).toContainText('Test');
  await page.click('#run');
  await expect(page.locator('#output')).toHaveText('2 passed.\n');
  await page.selectOption('#chapter', 'Tutorials');
  await replaceAndRun(page, source.replace('pop(tasks)', 'remove(tasks, 0)'));
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('Normal execution. No tests were run.\n');
});

test('principles nest their lessons and preserve deep links on narrow screens', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('./#delegation');
  await page.locator('.principle-group > summary').filter({ hasText: 'Trust but verify' }).click();
  await page.getByRole('button', { name: /Even comments must tell the truth/ }).click();
  await expect(page).toHaveURL(/#trust-but-verify\/documentation$/);
  await expect(page.locator('#chapter-info h2')).toHaveText('Trust but verify.');
  await page.reload();
  await expect(page.locator('#lesson')).toHaveText('Even comments must tell the truth');
  const active = await page.locator('#choices [aria-pressed=true]').boundingBox();
  const choices = await page.locator('#choices').boundingBox();
  expect(active.y).toBeGreaterThanOrEqual(choices.y);
  expect(active.y + active.height).toBeLessThanOrEqual(choices.y + choices.height);
  expect(await page.evaluate(() => document.body.scrollWidth)).toBe(390);
});
