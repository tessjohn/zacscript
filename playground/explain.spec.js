import { test, expect } from '@playwright/test';

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'userAgentData', { value: { brands: [{ brand: 'Google Chrome', version: '148' }] } });
    window.calls = [];
    window.model = {
      availability: () => 'available',
      create({ initialPrompts, signal }) {
        calls.push(initialPrompts[0].content);
        signal.onabort = () => calls.push('aborted');
        return {
          prompt(text) {
            calls.push(text);
            return '<b>print 99;</b>';
          },
          destroy() { calls.push('destroyed'); },
        };
      },
    };
    Object.defineProperty(window, 'LanguageModel', { get() { calls.push('access'); return window.model; } });
  });
  await page.goto('./');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await page.click('#clear');
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText('print "private";\nvar total = ;\nprint 42;');
  await expect(page.locator('.cm-lintRange-error')).toHaveText(';');
  await page.keyboard.press('Shift+Home');
});

test('each explanation needs consent and uses just the chosen text and guide', async ({ page }) => {
  const requests = [];
  page.on('request', request => requests.push(request.url()));
  await page.click('#explain');
  await expect(page.locator('#excerpt')).toHaveText('print 42;');
  await expect(page.locator('#consent')).toContainText('download');
  await page.click('#dismiss');
  await page.click('#explain');
  expect(await page.evaluate(() => calls)).toEqual([]);
  await page.click('#allow');
  await expect(page.locator('#answer')).toHaveText('<b>print 99;</b>');
  await expect(page.locator('#answer b')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await page.click('#explain');
  await page.selectOption('#topic', { index: 1 });
  await expect(page.locator('#excerpt')).toHaveText('Expect expression.\nAt: ;');
  const first = await page.evaluate(() => calls);
  expect(first).toEqual(['access', expect.stringContaining('semicolon'), 'Selected code:\nprint 42;', 'destroyed']);
  await page.click('#allow');
  await expect(page.locator('#dismiss')).toHaveText('Close');
  const second = await page.evaluate(() => calls.slice(4));
  expect(second).toEqual(['access', expect.stringContaining('expression'), 'Compiler error at 2:13:\nExpect expression.\nAt: ;', 'destroyed']);
  expect([...first, ...second].join(' ')).not.toMatch(/private|total|Hello, Ada/);
  expect(requests).toEqual([]);
  await page.click('#dismiss');
  await expect(page.getByRole('textbox')).toHaveText('print "private";var total = ;print 42;');
  await expect(page.locator('#output')).toBeEmpty();
  await expect(page.locator('#status')).toHaveText('Ready');
});

test('try hint comes from the compiler before optional Explain', async ({ page }) => {
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText('fun demo() { try { print "private"; } rescue (err) { print err; } }');
  await expect(page.locator('.cm-lintRange-error')).toHaveText('try');
  await page.click('#explain');
  const excerpt = await page.locator('#excerpt').textContent();
  expect(excerpt).toContain("There is no 'try'. Only 'begin'.");
  expect(excerpt).toContain("And, somewhat ironically, 'retry'.\nAt: try");
  expect(excerpt).not.toContain('private');
  expect(await page.evaluate(() => calls)).toEqual([]);
  await page.click('#allow');
  await expect(page.locator('#dismiss')).toHaveText('Close');
  expect(await page.evaluate(() => calls)).toEqual([
    'access', expect.stringContaining('rescue'), `Compiler error at 1:14:\n${excerpt}`, 'destroyed',
  ]);
});

for (const phase of ['availability', 'create', 'prompt']) {
  test(`cancelling during ${phase} discards late results`, async ({ page }) => {
    await page.evaluate(phase => {
      const wait = () => new Promise(resolve => { window.resume = resolve; });
      const create = model.create;
      model.availability = phase === 'availability' ? wait : () => 'downloadable';
      model.create = async options => {
        const session = create(options);
        if (phase === 'create') await wait();
        session.prompt = wait;
        return session;
      };
    }, phase);
    await page.click('#explain');
    await page.click('#allow');
    await page.waitForFunction(() => window.resume);
    await page.keyboard.press('Escape');
    await page.click('#explain');
    await page.evaluate(() => resume('available'));
    await expect(page.locator('#answer')).toBeEmpty();
    await expect(page.locator('#allow')).toBeVisible();
    const calls = await page.evaluate(() => window.calls);
    if (phase === 'availability') expect(calls).toEqual(['access']);
    else expect(calls.slice(-2)).toEqual(['aborted', 'destroyed']);
  });
}

test('an oversized selection needs a smaller choice, not silent truncation', async ({ page }) => {
  for (const length of [4001, 4000]) {
    await page.getByRole('textbox').focus();
    await page.keyboard.press('Control+a');
    await page.keyboard.insertText('//' + 'a'.repeat(length - 2));
    await page.keyboard.press('Control+a');
    await page.click('#explain');
    await expect(page.locator('#allow')).toBeVisible({ visible: length === 4000 });
    await page.click('#dismiss');
  }
  expect(await page.evaluate(() => calls)).toEqual([]);
});

test('missing or unavailable models and failures leave compiler errors intact', async ({ page }) => {
  for (const state of ['missing', 'unavailable', 'failed']) {
    await page.evaluate(state => {
      window.model = { availability: () => 'unavailable' };
      if (state === 'missing') window.model = undefined;
      if (state === 'failed') model.availability = () => Promise.reject(new Error());
    }, state);
    await page.click('#explain');
    await page.click('#allow');
    await expect(page.locator('#answer')).toContainText(state === 'failed' ? 'could not finish' : 'unavailable');
    await page.click('#dismiss');
  }
  await page.click('#run');
  await expect(page.locator('#status')).toHaveText('Compile error');
  await expect(page.locator('#output')).toContainText('Expect expression.');
});
