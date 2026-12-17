import { test, expect } from '@playwright/test';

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
    'Nil & optionals': 'nil\nReady\nfalse', Variables: '120\n180', 'Block scope': '2\n1',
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
  await expect(choices).toHaveCount(Object.keys(answers).length);
  for (const [name, answer] of Object.entries(answers)) {
    await expect(page.locator('#lesson')).toHaveText(name);
    await expect(page.getByRole('button', { name, exact: true })).toBeVisible();
    await page.click('#run');
    await expect(page.locator('#status')).toHaveText('Finished successfully');
    expect(await page.locator('#output').textContent()).toBe(answer + '\n');
    if (await page.isEnabled('#next')) await page.click('#next');
  }
  await expect(page.locator('#next')).toBeDisabled();
});

test('diagnostics, interruption and fresh runs', async ({ page }) => {
  const output = page.locator('#output');
  const status = page.locator('#status');
  async function run(source) {
    await page.getByRole('textbox').focus();
    await page.keyboard.press('Control+a');
    await page.keyboard.insertText(source);
    await page.keyboard.press('Control+Enter');
  }
  await run('print ;');
  await expect(status).toHaveText('Compile error');
  await expect(output).toContainText('main.zac:1:');
  await run('var x = 42; print x; while (true) {}');
  await expect(output).toHaveText('42');
  await page.click('#stop');
  await expect(status).toHaveText('Stopped');
  await run('print x;');
  await expect(status).toHaveText('Runtime error');
  await expect(output).toContainText('main.zac:1:');
  await page.click('#clear');
  await expect(output).toBeEmpty();
  await run('while (true) print "0123456789";');
  await expect(status).toContainText('64 KiB');
  await run('print "café";');
  await expect(output).toHaveText('café');
});
