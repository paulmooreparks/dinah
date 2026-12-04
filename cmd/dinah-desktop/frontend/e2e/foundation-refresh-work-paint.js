const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path');
const { launch, OUT } = require('./lib/page');

(async () => {
  const t = await launch({ init: () => { let real; Object.defineProperty(window, 'dinahSessionLifecycle', { configurable: true, get: () => real, set: value => { real = { create: adapter => { window.__paintStore = adapter.store; return value.create(adapter); } }; } }); }, state: { showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'paint', provider: 'claude', cwd: 'C:/Fixture', title: 'Invented work refresh', open: true, working: true,
      chatState: { life: 'open', window: true, exec: { state: 'working', why: 'Turn in progress' } } });
    const row = (seq, role) => ({ foundation: true, seq: String(seq), role, text: 'Invented saved paragraph ' + seq + '. ' + 'A readable paragraph. '.repeat(12), provider: 'claude', providerSessionId: 'attachment', hostTurn: '1', messageComplete: true });
    return {
      Sessions: async () => [info()], FoundationChat: async () => ({ ...info(), workspace: 'C:/Fixture', activeSessionId: 'attachment' }),
      ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: true, work: { providerSessionId: 'attachment', hostTurn: '1', active: true }, messages: [
        ...Array.from({ length: 63 }, (_, i) => row(i + 1, i % 6 === 0 ? 'you' : 'agent')),
        { ...row(64, 'tool'), toolCallId: 'call', toolTitle: 'Invented running tool', toolStatus: 'in_progress' }
      ] })
    };
  }});
  const p = t.page;
  try {
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'paint' }));
    await p.locator('.win.active [data-view-id="live-work"] .work-group').waitFor(); await t.settled();
    await p.evaluate(() => {
      window.__paint = { frames: [], swaps: 0, active: true };
      const win = document.querySelector('.win.active'), dock = win.querySelector('[data-view-id="live-work"]'), activity = win.querySelector('[data-view-id="activity"]');
      let log = win.querySelector('.run-log');
      function sample() {
        if (!__paint.active) return;
        const next = win.querySelector('.run-log'); if (next !== log) { log = next; __paint.swaps++; }
        __paint.frames.push({ hidden: dock.hidden, dockHeight: dock.getBoundingClientRect().height, client: activity.clientHeight, top: activity.scrollTop, height: activity.scrollHeight });
        requestAnimationFrame(sample);
      }
      requestAnimationFrame(sample);
    });
    for (let i = 1; i <= 4; i++) {
      await t.emit('agent:update', { sessionId: 'paint', update: { sessionUpdate: 'foundation_changed' } });
      await p.evaluate(async () => { const s = __paintStore.get('paint'); while (s.boundedRefresh) await s.boundedRefresh; }); await t.settled();
    }
    const frames = await p.evaluate(() => { __paint.active = false; return __paint.frames; });
    fs.mkdirSync(OUT, { recursive: true }); fs.writeFileSync(path.join(OUT, 'work-paint.json'), JSON.stringify(frames, null, 2));
    await t.shot('foundation-refresh-work-paint');
    assert.ok(frames.every(f => !f.hidden), 'detached history rendering hid the visible live work dock');
    assert.ok(Math.max(...frames.map(f => f.client)) - Math.min(...frames.map(f => f.client)) <= 2, 'detached history rendering changed the visible viewport height');
    t.ok('detached history refresh preserves the visible work dock and viewport on every sampled frame', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
