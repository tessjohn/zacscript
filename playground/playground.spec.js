import { test, expect } from '@playwright/test';
import { examples } from './examples.js';
import { verificationLessons } from './verification.js';

test.beforeEach(async ({ page }) => {
  // The preview portal may reject nested worker script requests.
  await page.context().route('**/wasm_exec.js', route => route.abort());
  await page.goto('./');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
});

test('the bundled interpreter runs every example', async ({ page }) => {
  const answers = {
    'Hello, world!': 'Hello, world!\nHello, Ada!\nHello, Linus!\nHello, Grace!',
    Numbers: '11\n12.5\n4.5', Strings: 'Hi, Zac!\nfalse', Booleans: 'true\nfalse\nfalse',
    'Nil & optionals': 'nil\nReady\nfalse', 'May the Type Be With You.': 'nil\nLuke', Variables: '120\n180', 'Block scope': '2\n1',
    'Why should a programming language be boring?': 'This meeting could have been a function.',
    'Nothing consequential should be hidden in plain sight.': '3\n2',
    Conditionals: 'Passed!', 'Logic & choice': 'true\nEnter', Switch: 'Go',
    While: '3\n2\n1\nLiftoff!', 'Counting for': '1\n4\n9\n16', 'For … in': 'red\nblue',
    'Skip with next': '1\n3', 'Nested loops': 'A1\nA2\nB1\nB2', 'Open-ended for': '16',
    Functions: '720', 'Typed functions': 'false\ntrue', Callables: '9\n3\ntrue',
    Closures: 'true\nfalse\n[75, 90]', Lists: '16', 'Editing lists': 'cat\ndog\nfish',
    'List callbacks': '[18, 8, 28]\n54\n[5, 20, 10, 30]',
    'Search & group': 'fig\ntrue\nfalse\n["fig", "pea", "pear", "plum", "apple"]\n["fig", "pea"]',
    HashMaps: '10\ntrue\ntrue\n1', 'HashMap callbacks': '10\n17\n8',
    Classes: '1\n2', 'Fields & methods': 'Meow\ntrue\ntrue', Delegation: 'Running',
    'Error handling': 'No score yet', 'Raise & rescue': 'No tickets left',
    Retry: 'Looking up answer\nLooking up answer\n42', 'Managed scopes': 'Connected\nClosed',
    Assertions: 'Passed', Contracts: '12',
    Fibonacci: '0\n1\n1\n2\n3\n5\n8\n13\n21\n34',
    'Bubble sort': '[5, 2, -1, 8, 2]\n[-1, 2, 2, 5, 8]',
    'Insertion sort': '[5, 2, -1, 8, 2]\n[-1, 2, 2, 5, 8]',
    'Linear search': '1\n-1', 'Reverse a list': '[5, 4, 3, 2, 1]', 'Word counts': '2\n1',
  };
  const choices = page.locator('#choices button');
  await expect(choices).toHaveCount(Object.keys(answers).length + 4 + 5 + 7 + 2 + 1);
  for (const [name, answer] of Object.entries(answers)) {
    const index = examples.findIndex(example => example.name === name);
    const chapter = examples.slice(0, index + 1).findLast(example => example.chapter).chapter;
    await page.selectOption('#chapter', chapter === 'Principles' ? 'Principles' : 'Tutorials');
    const button = page.locator(`#choices [data-index="${index}"]`);
    const group = button.locator('..');
    if (await group.evaluate(element => element.tagName === 'DETAILS' && !element.open)) {
      await group.locator('summary').click();
    }
    await expect(button).toBeVisible();
    await button.click();
    await expect(page.locator('#lesson')).toHaveText(name);
    await page.click('#run');
    await expect(page.locator('#status')).toHaveText('Finished successfully');
    expect(await page.locator('#output').textContent()).toBe(answer + '\n');
  }
  await expect(page.locator('#next')).toBeDisabled();
});

test('six principles stay distinct from the type tutorial', async ({ page }) => {
  await expect(page.locator('#principles')).toContainText('six principles');
  await expect(page.locator('#choices > .principle-group:visible > summary, #choices > button:visible')).toHaveText([
    'Delegation',
    'Trust but verify',
    'It is what it is.',
    'It’s not procrastination. It’s defer.',
    'Nothing consequential should be hidden in plain sight.',
    'Why should a programming language be boring?',
  ]);
  await page.selectOption('#chapter', 'Tutorials');
  const typeLesson = page.getByRole('button', { name: 'May the Type Be With You.', exact: true });
  await expect(typeLesson).toBeVisible();
  await typeLesson.click();
  await page.click('#run');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('nil\nLuke\n');
});

for (const width of [1280, 390]) {
  test(`three sections separate principles, tutorials and a free editor at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await expect(page.locator('#chapter option')).toHaveText(['Principles', 'Tutorials', 'Playground']);
    await expect(page.locator('#chapter')).toHaveValue('Principles');
    await expect(page.locator('#principle-heading')).toHaveText('Key language decisions');
    await expect(page.locator('#choices summary').filter({ hasText: 'Star Wars' })).toHaveCount(0);
    await expect(page.locator('#previous')).toBeDisabled();
    await page.selectOption('#chapter', 'Tutorials');
    await expect(page.locator('#lesson')).toHaveText('Hello, world!');
    await expect(page.locator('#previous')).toBeDisabled();
    await page.locator('#choices summary').filter({ hasText: /^Loops$/ }).click();
    await page.getByRole('button', { name: 'While', exact: true }).click();
    await page.click('#run');
    await expect(page.locator('#output')).toHaveText('3\n2\n1\nLiftoff!\n');
    await page.click('#next');
    await expect(page.locator('#lesson')).toHaveText('Counting for');
    await expect(page.locator('#chapter')).toHaveValue('Tutorials');
    await page.selectOption('#chapter', 'Playground');
    await expect(page.getByRole('textbox')).toBeEmpty();
    await expect(page.locator('#lesson-index')).toBeHidden();
    await expect(page.locator('#next')).toBeHidden();
    await expect(page.locator('#lesson-notes')).toBeHidden();
    await run(page, 'print 6 * 7;');
    await expect(page.locator('#output')).toHaveText('42');
    await expect(page.locator('#status')).toHaveText('Finished successfully');
    await page.selectOption('#chapter', 'Principles');
    await expect(page.locator('#lesson')).toHaveText('Forward only the methods you choose');
    await page.selectOption('#chapter', 'Playground');
    await expect(page.getByRole('textbox')).toHaveText('print 6 * 7;');
    expect(await page.evaluate(() => document.body.scrollWidth)).toBe(width);
    await page.reload();
    await expect(page.locator('#chapter')).toHaveValue('Playground');
    await expect(page.getByRole('textbox')).toBeEmpty();
  });
}

async function run(page, source) {
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText(source);
  await page.keyboard.press('Control+Enter');
}

test('contract verification compares the same draft and resets safely', async ({ page }) => {
  await page.click('#principles');
  await page.locator('.principle-group > summary').filter({ hasText: 'Trust but verify' }).click();
  await page.getByRole('button', { name: /Trust goes both ways/ }).click();
  const contracts = page.getByRole('checkbox', { name: /^Verify contracts/ });
  await expect(contracts).toBeChecked();
  const source = verificationLessons[0].source;
  await run(page, source + '\npool.allocate(30);\nprint pool.available;');
  await expect(page.locator('#status')).toHaveText('Runtime error');
  await expect(page.locator('#output')).toContainText('require size <= this.available');
  const draft = await page.getByRole('textbox').innerText();
  await contracts.uncheck();
  await expect(page.getByRole('textbox')).toHaveText(draft, { useInnerText: true });
  await expect(page.locator('#output')).toBeEmpty();
  await expect(page.locator('#status')).toHaveText('Ready');
  await page.click('#run');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('40\n100\n20\n-10\n');
  await page.click('#next');
  await expect(contracts).toBeChecked();
  await page.click('#previous');
  await expect(contracts).toBeChecked();
  await page.click('#reset');
  await page.click('#run');
  await expect(page.locator('#output')).toHaveText('40\n100\n20\n');
  await run(page, 'print 1; while (true) {}');
  await expect(page.locator('#output')).toHaveText('1');
  await contracts.focus();
  await page.keyboard.press('Space');
  await expect(contracts).not.toBeChecked();
  await expect(page.locator('#status')).toHaveText('Ready');
  await expect(page.locator('#output')).toBeEmpty();
  await run(page, 'print 2;');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('2');
});

test('disabling contracts skips promises but keeps mandatory checks and clause validation', async ({ page }) => {
  await page.selectOption('#chapter', 'Tutorials');
  await page.locator('#choices summary').filter({ hasText: 'Errors & checks' }).click();
  await page.getByRole('button', { name: 'Contracts', exact: true }).click();
  const contracts = page.getByRole('checkbox', { name: /^Verify contracts/ });
  for (const enabled of [true, false]) {
    await contracts.setChecked(enabled);
    await run(page, 'fun double(n: num): num { ensure result == n * 2; return n * 2 + 1; } print double(6);');
    await expect(page.locator('#status')).toHaveText(enabled ? 'Runtime error' : 'Finished successfully');
    if (enabled) await expect(page.locator('#output')).toContainText('ensure result == n * 2');
    else await expect(page.locator('#output')).toHaveText('13');
    for (const [source, status, message] of [
      ['assert false, "Still checked";', 'Runtime error', 'Assertion failed: Still checked.'],
      ['var data = HashMap(); data["count"] = "wrong"; var count: num = data["count"];', 'Runtime error', 'count is num, so it cannot hold str.'],
      ['var xs = [1, 2, 3]; print xs[3];', 'Runtime error', 'List index 3 is out of range'],
      ['fun take(xs) { ensure pop(xs) != nil; return 1; } print take([1]);', 'Compile error', 'Contracts can read only parameters, this, constants and built-in queries.'],
    ]) {
      await run(page, source);
      await expect(page.locator('#status')).toHaveText(status);
      await expect(page.locator('#output')).toContainText(message);
    }
  }
});

test('diagnostics, interruption and fresh runs', async ({ page }) => {
  const output = page.locator('#output');
  const status = page.locator('#status');
  await run(page, 'print ;');
  await expect(status).toHaveText('Compile error');
  await expect(output).toContainText('main.zac:1:');
  await run(page, 'var customerName = "Zac"; print custmerName;');
  await expect(status).toHaveText('Runtime error');
  await expect(output).toContainText("Did you mean 'customerName'?");
  await run(page, 'var x = 42; print x; while (true) {}');
  await expect(output).toHaveText('42');
  await page.click('#stop');
  await expect(status).toHaveText('Stopped');
  await run(page, 'print x;');
  await expect(status).toHaveText('Runtime error');
  await expect(output).toContainText('main.zac:1:');
  await page.click('#clear');
  await expect(output).toBeEmpty();
  await run(page, 'while (true) print "0123456789";');
  await expect(status).toContainText('64 KiB');
  await run(page, 'print "café";');
  await expect(output).toHaveText('café');
});

test('a silent loop times out, keeps prior output and releases Run', async ({ page }) => {
  await run(page, 'print 42; while (true) {}');
  await expect(page.locator('#status')).toHaveText('Timed out after 5 seconds.', { timeout: 10000 });
  await expect(page.locator('#output')).toHaveText('42');
  await run(page, 'print 7;');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  await expect(page.locator('#output')).toHaveText('7');
});

test('switching lessons cancels the old deadline', async ({ page }) => {
  await page.clock.install();
  await run(page, 'while (true) {}');
  await page.clock.fastForward(3000);
  await page.click('#next');
  await run(page, 'print 8; while (true) {}');
  await expect(page.locator('#output')).toHaveText('8');
  await page.clock.fastForward(2500);
  await expect(page.locator('#status')).toHaveText('Running…');
  await page.click('#stop');
  await page.clock.fastForward(5000);
  await expect(page.locator('#status')).toHaveText('Stopped');
});

test('source and memory limits leave the editor usable', async ({ page }) => {
  const status = page.locator('#status');
  const prefix = 'print 1; // ';
  const source = prefix + 'é'.repeat((64 * 1024 - prefix.length) / 2);
  await run(page, source + 'x');
  await expect(status).toHaveText('Source exceeds 64 KiB.');
  await run(page, source);
  await expect(page.locator('#output')).toHaveText('1');
  await expect(status).toHaveText('Finished successfully');
  await run(page, 'var s = "a"; while (true) s = s + s;');
  await expect(status).toHaveText('WASM memory exceeded 64 MiB.');
  await run(page, 'print 9;');
  await expect(page.locator('#output')).toHaveText('9');
});

test('drafts stay local and disappear on reload', async ({ page }) => {
  const requests = [];
  page.context().on('request', request => requests.push(request));
  await page.getByRole('textbox').focus();
  await page.keyboard.press('Control+a');
  await page.keyboard.insertText('print "private-draft-72692"; print ;');
  await expect(page.locator('.cm-lintRange-error')).toHaveText(';');
  await run(page, 'print "private-draft-72692";');
  await expect(page.locator('#output')).toHaveText('private-draft-72692');
  await expect(page.locator('#status')).toHaveText('Finished successfully');
  const workers = ['worker.js', 'analysis-worker.js'].map(path => new URL(path, page.url()).href);
  for (const request of requests) {
    expect(workers).toContain(request.url());
    expect(request.method()).toBe('GET');
    expect(request.postData()).toBeNull();
    expect(JSON.stringify(request.headers())).not.toContain('private-draft-72692');
  }
  await page.reload();
  await expect(page.locator('#status')).toHaveText('Ready');
  await expect(page.getByRole('textbox')).not.toContainText('private-draft-72692');
});
