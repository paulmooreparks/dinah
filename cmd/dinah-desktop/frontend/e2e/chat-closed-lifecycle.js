// Closed windows release their view even while their backend chat stays open.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1440, height: 950 }, timeout: 120000,
    app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ sessionId, cwd, provider: 'codex', open: true, working: false }) }) });
  const p = t.page;
  const read = () => p.evaluate(() => ({ elements: document.getElementsByTagName('*').length,
    storedRows: document.querySelectorAll('#applet-storage .activity-row').length,
    storedTools: document.querySelectorAll('#applet-storage .tool-row').length,
    storedChats: document.querySelectorAll('#applet-storage .chat-instance').length,
    rows: document.querySelectorAll('.activity-row').length }));
  try {
    for (let i = 0; i < 16; i++) {
      const id = 'codex:closed-view-' + i;
      await p.evaluate(id => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }), id);
      await p.evaluate(id => {
        const updates = Array.from({ length: 620 }, (_, n) => ({ sessionUpdate: 'tool_call', toolCallId: 'tool-' + n,
          title: 'Fixture operation ' + n, kind: 'execute', status: 'completed',
          content: [{ type: 'content', content: { type: 'text', text: 'Invented diagnostic output. '.repeat(50) } }] }));
        __emit('agent:updates', { sessionId: id, updates });
      }, id);
      await p.waitForFunction(() => [...document.querySelectorAll('.win.active .tool-row')].some(row => row._tool?.name === 'Fixture operation 619'));
      await t.settled();
    }
    const before = await read();
    // Each chat keeps between 160 and 200 rows (chat-applet.js, CHAT_KEEP_ROWS and
    // CHAT_MAX_ROWS, the bounded memory work of 30 November 2026).
    t.ok('the fixture has sixteen populated bounded transcripts', before.rows >= 16 * 160 && before.rows <= 16 * 200, JSON.stringify(before));
    await p.evaluate(() => [...document.querySelectorAll('.win[data-win-kind="chat-session"]')].slice(0, 8).forEach(win => pudlWindows.close(win.dataset.win)));
    await t.settled();
    const closed = await read();
    t.ok('closing eight windows leaves no transcript or tool rows in storage', closed.storedRows === 0 && closed.storedTools === 0, JSON.stringify(closed));
    t.ok('closing eight windows releases their rendered transcript rows', closed.rows <= before.rows / 2, JSON.stringify({ before, closed }));
    await p.evaluate(() => {
      const updates = Array.from({ length: 250 }, (_, i) => ({ sessionUpdate: 'tool_call', toolCallId: 'closed-tool-' + i, title: 'Closed operation ' + i, status: 'completed' }));
      __emit('agent:updates', { sessionId: 'codex:closed-view-0', updates });
    });
    await t.settled();
    const updated = await read();
    t.ok('250 closed-chat events add no DOM elements', updated.elements === closed.elements && updated.storedRows === 0 && updated.storedTools === 0, JSON.stringify({ closed, updated }));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
