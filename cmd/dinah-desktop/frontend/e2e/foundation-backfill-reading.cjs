const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => {
    const info = () => ({ sessionId: 'backfill', provider: 'codex', cwd: 'C:/Fixture', open: true, working: false });
    const row = (seq, text) => ({ foundation: true, seq: String(seq), role: 'agent', text, messageComplete: true });
    return {
      Sessions: async () => [info()], FoundationChat: async () => ({ id: 'backfill', activeSessionId: 'attachment' }), ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: false, backfilling: true, before: '1', hasBefore: true, messages: Array.from({ length: 24 }, (_, i) => row(i + 1, 'Invented visible reply ' + i + '\n\n' + 'Readable text. '.repeat(20))) }),
      ReadChatDisplayBefore: async () => {
        window.__beforeReads = (window.__beforeReads || 0) + 1;
        const ready = !!window.__ready;
        if (window.__hold) { window.__hold = false; await new Promise(resolve => { window.__release = resolve; }); }
        return ready ? { available: true, complete: true, before: '0', hasBefore: false, messages: [row(0, 'Invented oldest reply')] }
          : { available: true, complete: false, backfilling: true, warning: 'Earlier messages are being prepared.', before: '1', hasBefore: true, messages: [] };
      }
    };
  }});
  const p = t.page;
  try {
    for (const raced of [false, true]) {
      if (raced) { await p.reload(); await t.waitReady(); }
      await p.evaluate(raced => { window.__hold = raced; dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'backfill' }); }, raced);
      const win = p.locator('.win.active');
      await win.locator('.msg-text').first().waitFor();
      await win.locator('[data-win-action="maximize"]').click();
      const viewport = win.locator('[data-view-id="activity"]');
      await p.evaluate(() => { window.__originalLog = document.querySelector('.win.active .run-log'); });
      await viewport.hover(); await p.mouse.wheel(0, -100000);
      await p.waitForFunction(() => window.__beforeReads === 1);
      if (raced) {
        await p.waitForFunction(() => !!window.__release);
        await p.evaluate(() => { __ready = true; __emit('agent:update', { sessionId: 'backfill', update: { sessionUpdate: 'foundation_changed' } }); __release(); });
      } else {
        await win.locator('[data-view-id="chat-history-status"]').filter({ hasText: 'Earlier messages are being prepared.' }).waitFor();
        await viewport.evaluate(el => el.dispatchEvent(new Event('scroll'))); await t.settled();
        assert.equal(await p.evaluate(() => __beforeReads), 1, 'pending backfill caused repeated reads');
        await t.shot('foundation-backfill-waiting');
        await p.evaluate(() => { __ready = true; __emit('agent:update', { sessionId: 'backfill', update: { sessionUpdate: 'foundation_changed' } }); });
      }
      await win.getByText('Invented oldest reply', { exact: true }).waitFor({ state: 'attached' });
      assert.equal(await p.evaluate(() => __beforeReads), 2);
      assert.equal(await p.evaluate(() => __originalLog === document.querySelector('.win.active .run-log')), true);
      assert.equal(await p.locator('.toast').filter({ hasText: 'could not be read' }).count(), 0);
    }
    t.ok('pending backfill waits without failure or repeated reads and resumes through either notification order', true);
    await t.shot('foundation-backfill-resumed');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
