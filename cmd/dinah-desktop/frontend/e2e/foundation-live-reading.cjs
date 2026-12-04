const assert = require('node:assert/strict');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ state: { showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'reader', provider: 'codex', cwd: 'C:/Fixture', open: true, working: true });
    const row = (seq, role, text, extra) => Object.assign({ foundation: true, seq: String(seq), role, text, provider: 'codex', providerSessionId: 'attachment', hostTurn: '1', messageComplete: true }, extra);
    return {
      Sessions: async () => [info()], FoundationChat: async () => ({ ...info(), activeSessionId: 'attachment' }),
      ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => {
        if (window.__delay) await new Promise(resolve => { window.__release = resolve; });
        return { available: true, complete: true, before: '1', hasBefore: true, messages: [
          ...Array.from({ length: 24 }, (_, i) => row(i + 1, 'agent', 'Invented earlier reply ' + i + '\n\n' + 'Readable text. '.repeat(20))),
          row(25, 'thought', 'Invented visible reasoning summary.'),
          row(26, 'tool', 'Invented call\nStatus: in_progress\n\nOutput ' + (window.__phase || 0), { toolCallId: 'one', toolTitle: 'Invented call', toolStatus: 'in_progress' }),
          row(27, 'agent', 'Interim reply ' + (window.__phase || 0))
        ] };
      },
      ReadChatDisplayBefore: async () => ({ available: true, complete: true, before: '0', hasBefore: false, messages: [row(0, 'you', 'Invented oldest prompt')] })
    };
  } });
  const p = t.page;
  const win = p.locator('.win[data-chat-current]');
  try {
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'reader' }));
    await win.getByText('Interim reply 0', { exact: true }).waitFor();
    await win.locator('[data-win-action="maximize"]').click();
    const group = win.locator('.work-group > .card > .card-head > .card-toggle');
    await group.click();
    await win.locator('.tool-detail > summary').click();
    assert.equal(await group.getAttribute('aria-expanded'), 'true');
    for (let i = 1; i <= 3; i++) {
      await p.evaluate(i => { __phase = i; __emit('agent:update', { sessionId: 'reader', update: { sessionUpdate: 'foundation_changed' } }); }, i);
      await win.getByText('Interim reply ' + i, { exact: true }).waitFor();
      assert.equal(await group.getAttribute('aria-expanded'), 'true', 'incoming update collapsed the work disclosure');
      assert.equal(await win.locator('.tool-detail').evaluate(el => el.open), true, 'incoming update collapsed the tool result');
      await win.getByText('Invented visible reasoning summary.', { exact: true }).waitFor();
    }
    await t.shot('foundation-live-reading-expanded');
    await p.evaluate(() => {
      window.__oldLog = document.querySelector('.win[data-chat-current] .run-log');
      __delay = true;
      __emit('agent:update', { sessionId: 'reader', update: { sessionUpdate: 'foundation_changed' } });
    });
    await p.waitForFunction(() => !!window.__release);
    // Scroll while the bridge request is outstanding, before the next page is admitted.
    const viewport = win.locator('[data-view-id="activity"]');
    assert.ok(await viewport.evaluate(el => el.scrollHeight > el.clientHeight + 200), 'the fixture must have scrollback');
    await viewport.hover();
    await p.mouse.wheel(0, -600);
    await p.waitForFunction(() => document.querySelector('.win[data-chat-current] [data-view-id="activity"]').dataset.following === 'false');
    await t.settled();
    const top = await win.locator('[data-view-id="activity"]').evaluate(el => el.scrollTop);
    await p.evaluate(() => { __release(); __release = null; });
    await t.settled();
    assert.ok(await p.evaluate(() => __oldLog === document.querySelector('.win[data-chat-current] .run-log')), 'a delayed refresh replaced the log during readback');
    assert.equal(await win.locator('[data-view-id="activity"]').evaluate(el => el.scrollTop), top, 'a delayed refresh moved the reader');
    await win.locator('[data-view-id="activity"]').evaluate(el => { el.scrollTop = 0; el.dispatchEvent(new Event('scroll')); });
    await win.getByText('Invented oldest prompt', { exact: true }).waitFor();
    assert.deepEqual(t.errors, []);
    t.ok('work disclosure and visible summaries survive updates; delayed refresh preserves scrollback and earlier-page cursor', true);
    await t.shot('foundation-live-reading');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
