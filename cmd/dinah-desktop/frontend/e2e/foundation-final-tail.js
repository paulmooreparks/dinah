const assert = require('node:assert/strict');
const { launch, OUT } = require('./lib/page');
const fs = require('node:fs'), path = require('node:path');
(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const t = await launch({
    init: () => {
      window.__tailTrace = [];
      let real;
      Object.defineProperty(window, 'dinahSessionLifecycle', { configurable: true, get: () => real, set: value => {
        real = { create: adapter => {
          window.__tailAdapter = adapter;
          const position = adapter.logPosition;
          adapter.logPosition = id => { const result = position(id); __tailTrace.push({ stage: 'admission-position', result }); return result; };
          return value.create(adapter);
        } };
      } });
    },
    app: () => {
      window.__tailHead = 0;
      window.__tailFinal = false;
      window.__tailFull = Array.from({ length: 20 }, (_, i) => 'Invented paragraph ' + i + '. ' + 'Complete response sentence. '.repeat(6)).join('\n\n') + '\n\nINVENTED_FINAL_MARKER';
      window.__tailPrefix = __tailFull.slice(0, __tailFull.length - 120);
      const info = () => ({ sessionId: 'tail', provider: 'claude', cwd: 'C:/Fixture', title: 'Invented final tail', open: true, working: true });
      return {
        AgentProviders: async () => [{ id: 'claude', name: 'Claude', installed: true, available: true }],
        Sessions: async () => [info()],
        FoundationChat: async () => ({ ...info(), workspace: 'C:/Fixture', activeSessionId: 'invented-attachment' }),
        ReadChatDisplayPrompts: async () => [],
        ChatEvents: async (id, gen) => ({ gen, head: __tailHead, events: [] }),
        ReadChatDisplay: async () => {
          const through = __tailHead, text = __tailFinal ? __tailFull : __tailPrefix;
          __tailTrace.push({ stage: 'display-read', through, final: __tailFinal, textLength: text.length });
          const page = { available: true, complete: true, streamGen: 'tail-gen', streamThrough: through, messages: [
            { foundation: true, seq: '2', role: 'agent', text, provider: 'claude', providerSessionId: 'invented-attachment', hostTurn: '1', turnId: 'invented-turn', itemId: 'reply', contentMode: 'snapshot', messageComplete: true }
          ] };
          if (window.__tailHold) { __tailHold = false; await new Promise(resolve => { window.__tailRelease = resolve; }); }
          return page;
        }
      };
    }
  });
  try {
    const p = t.page;
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'tail' }));
    await p.locator('.win.active .msg-text').waitFor(); await t.settled();
    await p.evaluate(async () => {
      const s = __tailAdapter.store.get('tail'); if (s.restorePromise) await s.restorePromise;
      __tailFinal = true; __tailHold = true; __tailHead = 1;
      __tailTrace.push({ stage: 'last-display-notification', n: 1 });
      __emit('agent:update', { sessionId: 'tail', gen: 'tail-gen', n: 1, update: { sessionUpdate: 'foundation_changed' } });
    });
    await p.waitForFunction(() => !!window.__tailRelease);
    await p.evaluate(() => {
      __tailHead = 2; __tailTrace.push({ stage: 'terminal-event', n: 2 });
      __emit('agent:turn', { sessionId: 'tail', gen: 'tail-gen', n: 2, providerSessionId: 'invented-attachment', hostTurn: '1', stopReason: 'end_turn', seconds: 34 });
    });
    await p.getByText('Claude finished its turn.', { exact: true }).waitFor();
    await p.evaluate(async () => { __tailRelease(); const s = __tailAdapter.store.get('tail'); if (s.boundedRefresh) await s.boundedRefresh; });
    await t.settled();
    const result = await p.evaluate(() => ({ trace: __tailTrace, expected: __tailFull, visible: document.querySelector('.win.active .msg-text').textContent,
      model: document.querySelector('.win.active .msg-text').closest('.msg-row')._msg.text,
      refreshing: !!__tailAdapter.store.get('tail').boundedRefresh, queued: !!__tailAdapter.store.get('tail').refreshAgain }));
    fs.writeFileSync(path.join(OUT, 'final-tail.json'), JSON.stringify(result, null, 2));
    await t.shot('final-tail');
    assert.equal(result.model, result.expected, 'the finished turn must retain the complete stored reply after its last display notification');
    assert.equal(result.visible.replace(/\s/g, ''), result.expected.replace(/\s/g, ''), 'all stored reply text must be painted after Markdown whitespace normalization');
    assert.equal(result.trace.filter(e => e.stage === 'display-read').length, 3, 'terminal reconciliation must coalesce one fresh read');
    assert.equal(result.refreshing, false); assert.equal(result.queued, false);
    await p.evaluate(() => {
      __tailHead = 3;
      __emit('agent:turn', { sessionId: 'tail', gen: 'tail-gen', n: 3, providerSessionId: 'obsolete-attachment', hostTurn: '1', stopReason: 'end_turn' });
    });
    await t.settled();
    assert.equal(await p.evaluate(() => __tailTrace.filter(e => e.stage === 'display-read').length), 3, 'an obsolete provider attachment cannot drive final reconciliation');
    t.ok('terminal events during a final display read cannot strand the complete reply', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
