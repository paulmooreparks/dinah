const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch();
  try {
    const p = t.page;
    await p.evaluate(() => {
      window.__codeCopies = [];
      runtime.ClipboardSetText = async text => { __codeCopies.push(text); return true; };
      const m = dinahChatText.card({ label: 'Invented agent', text: '' });
      m.div.id = 'code-fixture'; m.div.style.width = '420px'; document.body.appendChild(m.div);
      window.__codeMessage = m;
      m.text = '```\n  first\n\nsecond\n\n```\n\n```js\n  partial\n'; dinahChatText.draw(m);
    });
    const blocks = p.locator('#code-fixture .msg-code-block');
    assert.equal(await blocks.count(), 2);
    const geometry = async () => blocks.evaluateAll(rows => rows.map(row => {
      const b = row.querySelector('.code-copy').getBoundingClientRect(), code = row.querySelector('code'), r = document.createRange(); r.selectNodeContents(code);
      const line = r.getClientRects()[0], box = row.getBoundingClientRect(); return { gap: line.top - b.bottom, left: line.left - box.left, top: line.top - box.top, width: b.width, height: b.height };
    }));
    const before = await geometry();
    assert.ok(before.every(g => g.gap >= 0 && g.width === 24 && g.height === 24));
    await t.shot('copy-code-before');
    for (let i = 0; i < 2; i++) {
      const button = blocks.nth(i).getByRole('button', { name: 'Copy code' });
      assert.equal(await button.count(), 1); assert.ok(await button.isVisible());
      if (i === 0) { await p.locator('#code-fixture .msg-copy').first().focus(); await p.keyboard.press('Tab'); assert.ok(await button.evaluate(b => b === document.activeElement)); await p.keyboard.press('Enter'); } else await button.click();
      await p.waitForFunction(count => __codeCopies.length === count, i + 1);
    }
    assert.deepEqual(await p.evaluate(() => __codeCopies), ['  first\n\nsecond\n', '  partial\n']);
    await p.evaluate(() => { __codeMessage.text += '\n  updated\n```'; dinahChatText.draw(__codeMessage); });
    assert.equal(await blocks.count(), 2);
    const after = await geometry(); assert.deepEqual(after, before);
    await blocks.nth(1).getByRole('button', { name: 'Copy code' }).click();
    await p.waitForFunction(() => __codeCopies.length === 3);
    assert.equal(await p.evaluate(() => __codeCopies[2]), '  partial\n\n  updated');
    await t.shot('copy-code'); t.ok('plain and tagged code retain source, clearance and keyboard copy during streaming', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
