import { test, expect } from '@playwright/test';
import { deferLessons } from './defer.js';

async function replaceAndRun(page, source) {
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText(source);
  await page.click('#run');
}

test('both defer lessons run in WASM and retain their deep links', async ({ page }) => {
  await page.goto('./#defer');
  await expect(page.locator('#chapter-info h2')).toHaveText('If someone else can do it, delegate it. If it can wait, defer it. Either way, make sure it gets done.');
  await expect(page.locator('#choices .principle-group[open] button:visible')).toHaveCount(2);
  for (const [i, lesson] of deferLessons.entries()) {
    await expect(page.locator('#lesson')).toHaveText(lesson.name);
    await expect(page.locator('#progress')).toHaveText(`Lesson ${i + 1} of 2`);
    await expect(page.locator('#decision')).toHaveAttribute('href', new RegExp(lesson.adr));
    await page.click('#run');
    await expect(page.locator('#status')).toHaveText('Finished successfully');
    await expect(page.locator('#output')).toHaveText(lesson.expected + '\n');
    if (i === 0) await page.click('#next');
  }
  await page.reload();
  await expect(page.locator('#lesson')).toHaveText(deferLessons[1].name);
});

test('the deferred action runs before the postcondition, even with contracts disabled', async ({ page }) => {
  await page.goto('./#defer/postpone-execution');
  const source = deferLessons[0].source;
  for (const enabled of [true, false]) {
    await page.locator('#contracts').setChecked(enabled);
    await replaceAndRun(page, source);
    await expect(page.locator('#status')).toHaveText('Finished successfully');
    await expect(page.locator('#output')).toHaveText(deferLessons[0].expected + '\n');
    await replaceAndRun(page, source.replace('defer pop(path);', ''));
    await expect(page.locator('#status')).toHaveText(enabled ? 'Runtime error' : 'Finished successfully');
    if (enabled) await expect(page.locator('#output')).toContainText('ensure len(path) == old(len(path))');
    else await expect(page.locator('#output')).toHaveText('docs\n["home", "docs"]\n');
  }
});

test('use releases each scope, while defer accumulates until function exit', async ({ page }) => {
  await page.goto('./#defer/managed-lifetime');
  const source = deferLessons[1].source;
  const deferred = source.replace(/use File\(name\) \{\s*print "Processing " \+ name;\s*\}/, 'var file = File(name); file.acquire(); defer file.release(nil); print "Processing " + name;');
  await replaceAndRun(page, deferred);
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('Opened a.txt\nProcessing a.txt\nOpened b.txt\nProcessing b.txt\nClosed b.txt\nClosed a.txt\n');
  await replaceAndRun(page, source.replace('print "Processing " + name;', 'print "Processing " + name; return;'));
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('Opened a.txt\nProcessing a.txt\nClosed a.txt\n');
});
