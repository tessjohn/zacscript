import { test, expect } from '@playwright/test';
import { mutationLessons } from './mutation.js';

async function replaceSource(page, source) {
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText(source);
}

async function run(page) {
  await page.click('#run');
}

test('the five mutation lessons run in WASM and have stable deep links', async ({ page }) => {
  await page.goto('./#mutation');
  await expect(page.locator('#chapter-info h2')).toHaveText('Make consequences visible, not syntax louder.');
  await expect(page.locator('#choices .principle-group[open] button:visible')).toHaveCount(5);
  for (const [i, lesson] of mutationLessons.entries()) {
    await expect(page.locator('#lesson')).toHaveText(lesson.name);
    await expect(page.locator('#progress')).toHaveText(`Lesson ${i + 1} of 5`);
    await expect(page.locator('#decision')).toHaveAttribute('href', new RegExp(lesson.adr));
    await run(page);
    await expect(page.locator('#status')).toHaveText('Finished successfully');
    await expect(page.locator('#output')).toHaveText(lesson.expected + '\n');
    if (i < mutationLessons.length - 1) await page.click('#next');
  }
  await page.reload();
  await expect(page.locator('#lesson')).toHaveText(mutationLessons.at(-1).name);
});

test('Effects reports possible mutations without executing the draft or using AI', async ({ page }) => {
  await page.goto('./#mutation/discover');
  await page.locator('#python-comparison summary').click();
  await expect(page.locator('#python-source')).toContainText('chocolates.pop()');
  await replaceSource(page, mutationLessons[0].source + '\nprint "execution sentinel";');
  await page.click('#effects');
  await expect(page.locator('#status')).toHaveText('Effects analyzed (not executed)');
  await expect(page.locator('#output')).toContainText('May modify box');
  await expect(page.locator('#output')).not.toContainText('execution sentinel');
  await replaceSource(page, mutationLessons[0].source.replace('pop(chocolates);', ''));
  await page.click('#effects');
  await expect(page.locator('#status')).toHaveText('Effects analyzed (not executed)');
  await expect(page.locator('#output')).not.toContainText('May modify box');
  await run(page);
  await expect(page.locator('#output')).toHaveText('3\n3\n');
  await replaceSource(page, 'var x = ;');
  await page.click('#effects');
  await expect(page.locator('#status')).toHaveText('Compile error');
});

test('explicit permission is required in both modes; strict mode rejects unmarked writes', async ({ page }) => {
  await page.goto('./#mutation/authorize');
  for (const strict of [false, true]) {
    await page.locator('#strict').setChecked(strict);
    await replaceSource(page, mutationLessons[1].source.replace('revise(mut scores);', 'revise(scores);'));
    await run(page);
    await expect(page.locator('#status')).toHaveText('Compile error');
    await expect(page.locator('#output')).toContainText("requires 'mut'");
    await replaceSource(page, mutationLessons[1].source);
    await run(page);
    await expect(page.locator('#status')).toHaveText('Finished successfully');
  }
  await page.goto('./#mutation/enforce');
  await run(page);
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await page.locator('#strict').check();
  await run(page);
  await expect(page.locator('#status')).toHaveText('Compile error');
  await expect(page.locator('#output')).toContainText("Declare 'mut scores'");
  await replaceSource(page, mutationLessons[1].source);
  await run(page);
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await page.click('#reset');
  await expect(page.locator('#strict')).not.toBeChecked();
});

test('strict permissions do not imply ownership; dynamic effects stay unknown', async ({ page }) => {
  await page.goto('./#mutation/alias');
  await page.locator('#strict').check();
  await run(page);
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('[100, 80]\n');
  await page.goto('./#mutation/unknown');
  await page.click('#effects');
  await expect(page.locator('#status')).toHaveText('Effects analyzed (not executed)');
  await expect(page.locator('#output')).toContainText('Unknown effects:');
});
