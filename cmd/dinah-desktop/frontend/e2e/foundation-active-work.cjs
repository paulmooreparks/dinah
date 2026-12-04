const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => {
    const info = () => ({ sessionId: 'work', provider: 'codex', cwd: 'C:/Fixture', title: 'Invented work', open: true, working: true, queued: [], chatState: { life: 'open', window: true, exec: { state: 'working', why: 'Turn in progress' } } });
    return {
      Sessions: async () => [info()], FoundationChat: async () => ({ id: 'work', workspace: 'C:/Fixture', provider: 'codex', title: 'Invented work', activeSessionId: 'attachment' }), ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => { window.__reads = (window.__reads || 0) + 1; const turn = window.__turn || '1'; return { available: true, complete: true, work: { providerSessionId: 'attachment', hostTurn: turn, active: true }, messages: [{ foundation: true, seq: '1', role: 'tool', provider: 'codex', providerSessionId: 'attachment', hostTurn: turn, toolCallId: 'invented', toolTitle: 'Invented task', toolStatus: 'in_progress', text: 'Invented task\nStatus: in_progress', messageComplete: true }] }; }
    };
  }});
  const p = t.page;
  const open = () => p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'work' }));
  const live = () => p.locator('.win.active [data-view-id="live-work"] .work-group');
  async function active() { await live().waitFor(); assert.equal(await live().locator('.work-title').textContent(), 'Working...'); }
  async function refresh() { const reads = await p.evaluate(() => __reads); await t.emit('agent:update', { sessionId: 'work', update: { sessionUpdate: 'foundation_changed' } }); await p.waitForFunction(reads => __reads > reads, reads); await t.settled(); }
  try {
    await open(); await active(); await refresh(); await active();
    const key = await p.locator('.win.active').getAttribute('data-win'); await p.evaluate(key => pudlWindows.close(key), key); await open(); await active();
    await p.reload(); await t.waitReady(); await open(); await active();
    t.ok('authoritative active turn restores live work through refresh, view reopen and reload without inventing elapsed time', true);
    await t.emit('agent:turn', { sessionId: 'work', providerSessionId: 'attachment', hostTurn: '1', seconds: 0, stopReason: 'end_turn' });
    await refresh(); assert.equal(await live().count(), 0);
    t.ok('a stale active read cannot revive a completed turn', true);
    await p.evaluate(() => { window.__turn = '2'; }); await refresh(); await active();
    await t.emit('agent:turn', { sessionId: 'work', providerSessionId: 'attachment', hostTurn: '1', seconds: 4, stopReason: 'end_turn' });
    await t.settled();
    await active(); t.ok('a delayed terminal for the prior turn cannot complete current work', true);
    await t.shot('foundation-active-work');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
