const assert = require('node:assert/strict');
const { launch, OUT } = require('./lib/page');
const fs = require('node:fs'), path = require('node:path');
async function run(mode) {
  const t = await launch({ viewport: { width: 1600, height: 1000 }, args: mode,
    init: mode => {
      window.__hiddenMode = mode; window.__restoreTrace = []; window.__ordinaryReady = 0; window.__restoreLogs = []; window.__restoreWindowReopened = false; window.__closedOrdinaryReady = 0;
      let real;
      Object.defineProperty(window, 'dinahSessionLifecycle', { configurable: true, get: () => real, set: value => {
        real = { create: adapter => { window.__restoreAdapter = adapter; return value.create(adapter); } };
      } });
    },
    app: () => {
      const opened = new Set(['neighbor', 'parked']);
      const info = id => ({ sessionId: id, provider: 'claude', cwd: 'C:/Fixture', title: id, open: opened.has(id), working: false });
      window.__restoreStages = [];
      return {
        AgentProviders: async () => [{ id: 'claude', name: 'Claude', available: true, installed: true }],
        Sessions: async () => ['neighbor', 'parked', 'target'].map(info),
        FoundationChat: async id => ({ ...info(id), workspace: 'C:/Fixture', activeSessionId: 'invented-' + id }),
        ReadChatDisplayPrompts: async () => [],
        ReadChatDisplay: async id => {
          if (id === 'target') { __restoreStages.push('read'); await new Promise(resolve => { window.__releaseHistory = resolve; }); }
          return { available: true, complete: true, streamGen: 'invented-' + id, streamThrough: 0, messages: Array.from({ length: id === 'target' ? 64 : 1 }, (_, i) => ({
            foundation: true, seq: String(i + 1), role: 'agent', provider: 'claude', text: 'Invented ' + id + ' row ' + i + '. ' + 'Complete saved paragraph. '.repeat(id === 'target' ? 100 : 1), messageComplete: true
          })) };
        },
        OpenSessionAt: async (ws, id) => { __restoreStages.push('provider-open:' + id); opened.add(id); return info(id); },
        SessionOptions: async id => { __restoreStages.push('options:' + id); return []; },
        ChatEvents: async (id, gen) => { __restoreStages.push('journal:' + id); return { gen, head: 0, events: [] }; },
        Log: async (...args) => { __restoreLogs.push(args); }
      };
    }
  });
  try {
    const p = t.page;
    for (const id of ['neighbor', 'parked']) {
      await p.evaluate(id => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }), id);
      await p.getByText('Invented ' + id + ' row 0. Complete saved paragraph.', { exact: true }).waitFor();
    }
    await t.settled();
    await p.evaluate(() => {
      const s = __restoreAdapter.store.get('parked');
      s.view.diagnosticRoot().closest('.win').style.display = 'none';
      s.view.drawAll(s, () => { __ordinaryReady++; });
      const enqueue = dinahRender.enqueue, ids = new WeakMap(), lastRoots = new Map(); let serial = 0;
      function id(value) { if (!value) return 0; if (!ids.has(value)) ids.set(value, ++serial); return ids.get(value); }
      window.__restoreInject = !__hiddenMode.includes('fault') && __hiddenMode !== 'close-ready';
      dinahRender.enqueue = function (key, root, draw, after, label) {
        const keyId = id(key), prior = lastRoots.get(keyId); lastRoots.set(keyId, id(root));
        if (__restoreTrace.length < 4000) __restoreTrace.push({ stage: 'enqueue', key: keyId, root: id(root), prior,
          connected: root ? root.isConnected : null, rects: root ? root.getClientRects().length : null, label,
          stack: new Error().stack.split('\n').slice(2, 5) });
        return enqueue(key, root, deadline => {
          // Force a cooperative yield after one entry, independent of machine speed.
          const more = draw(label === 'chat output' ? Math.min(deadline, performance.now()) : deadline);
          if (__restoreTrace.length < 4000) __restoreTrace.push({ stage: 'draw-step', key: keyId, root: id(root), label, more });
          if (label === 'chat output' && root === null && more && __restoreInject) {
            __restoreInject = false;
            queueMicrotask(() => {
              __restoreTrace.push({ stage: 'ordinary-invalidation', key: keyId });
              const s = __restoreAdapter.store.get('target'); s.view.drawAll(s);
            });
          }
          return more;
        }, after, label);
      };
    });
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'target' }));
    await p.waitForFunction(() => !!window.__releaseHistory);
    await p.evaluate(() => {
      const view = __restoreAdapter.store.get('target').view, drawAll = view.drawAll; let callback = 0;
      if (__hiddenMode.includes('fault-batch')) {
        const restore = view.restoreFoundationMessage;
        view.restoreFoundationMessage = (s, saved) => { if (saved.seq === '17') throw new Error('PRIVATE_FAULT_CANARY'); return restore(s, saved); };
      }
      if (__hiddenMode.includes('fault-flush')) {
        const draw = dinahChatText.draw;
        dinahChatText.draw = entry => { if (entry.li.dataset.foundationSeq === '17') throw new Error('PRIVATE_FAULT_CANARY'); return draw(entry); };
      }
      view.drawAll = function (s, ready, detached) {
        const token = ready ? ++callback : null;
        __restoreTrace.push({ stage: 'ready-enrolled', callback: token, copy: !!s.displayOwner, detached: detached === true });
        const result = drawAll(s, ready ? () => { __restoreTrace.push({ stage: 'ready-completed', callback: token }); ready(); } : ready, detached);
        if (__hiddenMode === 'close-ready' && ready && s.displayOwner && !window.__restoreClosedPending) {
          window.__restoreClosedPending = true;
          queueMicrotask(() => {
            __restoreTrace.push({ stage: 'close-pending-ready', callback: token, copyRows: s.log.childElementCount });
            view.drawAll(s.displayOwner, () => { __closedOrdinaryReady++; });
            pudlWindows.close(window.__restoreWindowKey);
            __restoreTrace.push({ stage: 'closed-model-retained', model: !!s.closedModel, render: dinahRender.diagnostics() });
            dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'target' }).then(() => { __restoreWindowReopened = true; });
          });
        }
        return result;
      };
    });
    if (mode.startsWith('hidden')) await p.evaluate(key => { document.querySelector('[data-win="' + key + '"]').style.display = 'none'; }, key);
    if (mode === 'covered') {
      await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'neighbor' }));
      await p.evaluate(key => {
        const neighbor = dinahWorkbench.key({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'neighbor' });
        const query = new URLSearchParams(location.search); query.set('p.' + key, 'floating:0.3,0.1,0.4,0.6'); query.set('p.' + neighbor, 'floating:0.28,0.07,0.44,0.66');
        history.replaceState(history.state, '', location.pathname + '?' + query); window.dispatchEvent(new PopStateEvent('popstate'));
      }, key);
      await p.waitForFunction(key => document.querySelector('[data-win="' + key + '"]').hasAttribute('data-dinah-covered'), key);
    }
    await p.evaluate(key => { window.__restoreWindowKey = key; __releaseHistory(); }, key);
    if (mode === 'close-ready') await p.waitForFunction(() => __restoreWindowReopened);
    await t.settled();
    if (mode.startsWith('hidden')) {
      await p.evaluate(() => { window.__postRestoreOrdinary = 0; const s = __restoreAdapter.store.get('target'); s.view.drawAll(s, () => { __postRestoreOrdinary++; }); });
      await t.settled();
    }
    if (mode.startsWith('fault')) {
      await p.locator('.win.active [data-view-id="activity"]').hover(); await p.mouse.wheel(0, -200);
      await p.locator('.saved-render-error > .activity-muted').scrollIntoViewIfNeeded();
    }
    const result = await p.evaluate(() => {
      const s = __restoreAdapter.store.get('target'), root = s.view.diagnosticRoot();
      return { mode: __hiddenMode, stages: __restoreStages, trace: __restoreTrace, ordinaryReady: __ordinaryReady,
        rootConnected: root.isConnected, rootRects: root.getClientRects().length, covered: root.closest('.win').hasAttribute('data-dinah-covered'), closedOrdinaryReady: __closedOrdinaryReady,
        restoring: !!s.restoring, open: s.info.open, progress: dinahRestoreProgress.snapshot('target'), queue: dinahRender.diagnostics(),
        sourceRows: s.log.querySelectorAll('.msg-row').length, fallbacks: Array.from(s.log.querySelectorAll('.saved-render-error')).map(row => ({ seq: row.dataset.foundationSeq, text: row.textContent })),
        retained: Array.from(s.log.querySelectorAll('.msg-row')).map(row => ({ seq: row.dataset.foundationSeq, text: row._msg && row._msg.text })), postRestoreOrdinary: window.__postRestoreOrdinary,
        fallbackLayout: __hiddenMode.startsWith('fault') ? Array.from(s.log.querySelectorAll('.saved-render-error')).map(row => {
          const label = row.querySelector('.activity-muted').getBoundingClientRect(), text = row.querySelector('.saved-row-fallback').getBoundingClientRect();
          return { labelWidth: label.width, labelBottom: label.bottom, textTop: text.top, textWidth: text.width };
        }) : [], logs: __restoreLogs, foreground: document.querySelector('.win.active')?.textContent.slice(0, 50) };
    });
    fs.mkdirSync(OUT, { recursive: true }); fs.writeFileSync(path.join(OUT, 'hidden-restore-' + mode + '.json'), JSON.stringify(result, null, 2));
    await t.shot('hidden-restore-' + mode);
    assert.equal(result.ordinaryReady, 0, 'ordinary hidden rendering must remain blocked');
    if (mode.startsWith('hidden')) assert.equal(result.rootRects, 0, 'the restore root must actually be invisible to the scheduler');
    if (mode === 'covered') assert.equal(result.covered, true, 'the real window covering logic must still cover the restore');
    assert.equal(result.restoring, false, 'the saved restore must finish after its requested draw or retained-model completion');
    assert.equal(result.open, true); assert.ok(result.stages.includes('options:target'));
    assert.equal(result.sourceRows, 64); assert.equal(result.progress.entries.length, 0);
    assert.ok(result.stages.includes('journal:target'));
    if (mode === 'close-ready') { assert.equal(result.closedOrdinaryReady, 0); assert.equal(result.stages.filter(stage => stage === 'provider-open:target').length, 1); assert.equal(result.stages.filter(stage => stage === 'options:target').length, 1); }
    for (let i = 0; i < 64; i++) assert.deepEqual(result.retained[i], { seq: String(i + 1), text: 'Invented target row ' + i + '. ' + 'Complete saved paragraph. '.repeat(100) });
    if (mode.startsWith('hidden')) assert.equal(result.postRestoreOrdinary, 0, 'ordinary rendering must park again after detached completion drains');
    if (mode.includes('fault')) {
      assert.equal(result.fallbacks.length, 1); assert.equal(result.fallbacks[0].seq, '17');
      assert.ok(result.fallbacks[0].text.includes('Invented target row 16.'));
      assert.equal(result.logs.filter(row => String(row[2]).includes('plain fallback retained')).length, 1);
      assert.ok(!JSON.stringify(result.logs).includes('PRIVATE_FAULT_CANARY')); assert.ok(!result.fallbacks[0].text.includes('PRIVATE_FAULT_CANARY'));
      if (mode.startsWith('fault')) assert.ok(result.fallbackLayout.every(row => row.labelWidth > 200 && row.textWidth > 200 && row.textTop >= row.labelBottom), 'the visible error label and plain text must occupy separate full-width rows');
    }
    t.ok(mode + ' restore and options complete while unrelated hidden rendering stays parked', true);
  } finally { await t.close(); }
}
(async () => { for (const mode of (process.argv[4] ? [process.argv[4]] : ['hidden', 'covered', 'foreground', 'fault-batch', 'fault-flush', 'hidden-fault-batch', 'hidden-fault-flush', 'close-ready'])) await run(mode); })().catch(error => { console.error(error); process.exitCode = 1; });
