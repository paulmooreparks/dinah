const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1600, height: 1000 }, state: { showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'position', provider: 'claude', cwd: 'C:/Fixture', title: 'Refresh position', open: true, working: true, queued: [] });
    return { Sessions: async () => [info()], FoundationChat: async () => Object.assign(info(), { activeSessionId: 'attachment' }), ReadChatDisplayPrompts: async () => [], ReadChatDisplay: async () => {
      window.__reads = (window.__reads || 0) + 1;
      return { available: true, complete: true, work: { providerSessionId: 'attachment', hostTurn: '1', active: true }, messages: Array.from({ length: 30 }, (_, i) => ({ foundation: true, seq: String(i + 1), role: i % 3 === 0 ? 'you' : 'agent', text: 'Invented message ' + i + '\n\n' + ('A paragraph with enough words to wrap in the conversation.\n\n').repeat(8), provider: 'claude', messageComplete: true })).concat([{ foundation: true, seq: '31', role: 'tool', provider: 'claude', providerSessionId: 'attachment', hostTurn: '1', toolCallId: 'call', toolTitle: 'Invented work', toolStatus: 'in_progress', text: 'Invented work', messageComplete: true }]) };
    } };
  }});
  try {
    const p = t.page;
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'position' }));
    await p.locator('.win.active .msg-text').last().waitFor(); await t.settled();
    await p.evaluate(() => {
      const viewport = document.querySelector('.win.active [data-view-id="activity"]');
      window.__samples = []; window.__sampling = true;
      function sample() { if (!window.__sampling) return; window.__samples.push({ top: viewport.scrollTop, height: viewport.scrollHeight, distance: viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop }); requestAnimationFrame(sample); }
      requestAnimationFrame(sample);
    });
    for (let i = 0; i < 8; i++) { await t.emit('agent:update', { sessionId: 'position', update: { sessionUpdate: 'foundation_changed' } }); await t.settled(); }
    const samples = await p.evaluate(() => { window.__sampling = false; return window.__samples; });
    console.log(JSON.stringify({ samples: samples.length, distance: Math.max(...samples.map(x => x.distance)), heightRange: Math.max(...samples.map(x => x.height)) - Math.min(...samples.map(x => x.height)) }));
    assert.ok(samples.length > 8);
    assert.ok(Math.max(...samples.map(x => x.distance)) <= 2, 'unchanged refresh must keep the visible tail in every frame');
    assert.ok(Math.max(...samples.map(x => x.height)) - Math.min(...samples.map(x => x.height)) <= 2, 'unchanged refresh must preserve transcript extent');
    t.ok('unchanged refresh preserves the visible tail and transcript extent', true);
    await t.shot('foundation-refresh-position');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
