const assert = require('node:assert/strict');
const { launch, OUT } = require('./lib/page');
const fs = require('node:fs');
const path = require('node:path');

(async () => {
  const t = await launch({ init: () => { let real; Object.defineProperty(window, 'dinahSessionLifecycle', { configurable: true, get: () => real, set: value => { real = { create: adapter => { window.__raceStore = adapter.store; return value.create(adapter); } }; } }); }, viewport: { width: 1600, height: 1000 }, state: { showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'race', provider: 'codex', cwd: 'C:/Fixture', title: 'Invented streaming chat', open: true, working: true });
    const row = (seq, role, text, item) => ({ foundation: true, seq: String(seq), role, text, provider: 'codex', providerSessionId: 'attachment', hostTurn: '1', turnId: 'turn', itemId: item, contentMode: 'snapshot', messageComplete: true });
    window.__phase = 0;
    window.__head = 0;
    return {
      Sessions: async () => [info(), { ...info(), sessionId: 'neighbor', title: 'Invented neighboring chat' }], FoundationChat: async id => ({ ...info(), sessionId: id, title: id === 'neighbor' ? 'Invented neighboring chat' : info().title, activeSessionId: 'attachment' }),
      ReadChatDisplayPrompts: async () => [],
      ChatEvents: async (id, gen, after) => ({ gen, head: window.__head, events: [] }),
      ReadChatDisplay: async id => {
        if (id === 'neighbor') return { available: true, complete: true, messages: [row(1, 'agent', 'Invented neighboring conversation remains in place.', 'neighbor')] };
        const phase = window.__phase, through = window.__head;
        const page = { available: true, complete: !window.__incomplete, backfilling: !!window.__incomplete, before: String(phase), streamGen: 'race-gen', streamThrough: through,
          work: { providerSessionId: 'attachment', hostTurn: '1', active: true }, messages: [
            ...Array.from({ length: 10 }, (_, i) => row(i + 1, 'agent', 'Invented prior reply ' + i + '\n\n' + 'Prior paragraph. '.repeat(30), 'prior-' + i)),
            row(11, 'thought', 'Invented reasoning.\n\n' + 'Reasoning paragraph. '.repeat(phase ? 80 : 4), 'thought'),
            row(12, 'agent', 'Invented interim reply.\n\n' + 'Output paragraph. '.repeat(phase ? 80 : 4), 'reply'),
            { ...row(13, 'tool', 'Invented tool output', 'tool'), toolOutput: true, toolCallId: 'call', toolTitle: 'Invented active work', toolStatus: 'in_progress' }
          ] };
        if (window.__delay) await new Promise(resolve => { window.__release = () => { window.__delay = false; resolve(); }; });
        return page;
      }
    };
  }});
  const p = t.page;
  try {
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'neighbor' }));
    await p.getByText('Invented neighboring conversation remains in place.', { exact: true }).waitFor();
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'race' }));
    await p.locator('.win.active .thought').waitFor(); await t.settled();
    assert.ok(await p.locator('.win.active .work-group').count() > 0, 'the recording-shaped fixture must include active tool work');
    await p.evaluate(() => {
      window.__samples = []; window.__sampling = true;
      const activity = document.querySelector('.win.active [data-view-id="activity"]');
      function sample() {
        if (!window.__sampling) return;
        const log = activity.querySelector('.run-log');
        window.__samples.push({ height: activity.scrollHeight, top: activity.scrollTop, distance: activity.scrollHeight - activity.clientHeight - activity.scrollTop,
          text: log ? log.textContent.length : 0 });
        requestAnimationFrame(sample);
      }
      requestAnimationFrame(sample);
      window.__delay = true;
      __emit('agent:update', { sessionId: 'race', update: { sessionUpdate: 'foundation_changed' } });
    });
    await p.waitForFunction(() => !!window.__release);
    await p.evaluate(() => {
      for (const [n, kind, item, text] of [[1, 'agent_thought_chunk', 'thought', 'Invented reasoning.\n\n' + 'Reasoning paragraph. '.repeat(80)], [2, 'agent_message_chunk', 'reply', 'Invented interim reply.\n\n' + 'Output paragraph. '.repeat(80)]]) {
        window.__head = n;
        __emit('agent:update', { sessionId: 'race', gen: 'race-gen', n, update: { sessionUpdate: kind, turnId: 'turn', itemId: item, contentMode: 'snapshot', content: { type: 'text', text } } });
      }
    });
    await t.settled(); await t.shot('race-live-before-refresh');
    const before = await p.locator('.win.active .run-log[aria-live]').textContent();
    await p.evaluate(() => { window.__mark = window.__samples.length; __release(); });
    await t.settled(); await t.shot('race-after-delayed-refresh');
    const delayed = await p.locator('.win.active .run-log[aria-live]').textContent();
    await p.evaluate(() => { __incomplete = true; __emit('agent:update', { sessionId: 'race', update: { sessionUpdate: 'foundation_changed' } }); });
    await t.settled(); await t.shot('race-after-incomplete-refresh');
    const incomplete = await p.locator('.win.active .run-log[aria-live]').textContent();
    fs.mkdirSync(OUT, { recursive: true });
    fs.writeFileSync(path.join(OUT, 'race-samples.json'), JSON.stringify({ before: before.length, delayed: delayed.length, incomplete: incomplete.length,
      samples: await p.evaluate(() => __samples.slice(__mark)) }, null, 2));
    assert.ok(delayed === before, 'a delayed projection erased newer visible output');
    assert.ok(incomplete === before, 'an incomplete projection erased newer visible output');
    // Repeated tool/projection notifications must not alternate the old copy
    // with the visible live rows while reconstruction remains behind.
    for (let i = 0; i < 8; i++) {
      await t.emit('agent:update', { sessionId: 'race', update: { sessionUpdate: 'foundation_changed' } });
      await t.settled();
      assert.ok(await p.locator('.win.active .run-log[aria-live]').textContent() === before, 'repeated refresh changed visible output');
    }
    await p.evaluate(() => { window.__previousLog = document.querySelector('.win.active .run-log[aria-live]'); __incomplete = false; __phase = 1; __emit('agent:update', { sessionId: 'race', update: { sessionUpdate: 'foundation_changed' } }); });
    await p.waitForFunction(() => __raceStore.get('race').boundedDisplay.before === '1' && !__raceStore.get('race').boundedRefresh);
    await t.settled();
    assert.ok(await p.locator('.win.active .run-log[aria-live]').textContent() === before, 'caught-up projection changed the live text');
    assert.ok(await p.evaluate(() => __previousLog === document.querySelector('.win.active .run-log[aria-live]')), 'a complete caught-up projection must retain the log');
    const samples = await p.evaluate(() => { __sampling = false; return __samples.slice(__mark); });
    fs.writeFileSync(path.join(OUT, 'race-samples.json'), JSON.stringify({ before: before.length, delayed: delayed.length, incomplete: incomplete.length, samples }, null, 2));
    assert.ok(samples.every(s => s.text >= before.length), 'a painted frame lost visible output');
    assert.ok(Math.max(...samples.map(s => s.height)) - Math.min(...samples.map(s => s.height)) <= 2, 'projection refresh changed the painted transcript extent');
    assert.ok(samples.every(s => s.distance <= 2), 'projection refresh moved the view away from the tail');
    await t.shot('race-caught-up-floating-windows');
    t.ok('delayed and incomplete projection refreshes preserve advancing live output in painted frames', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
