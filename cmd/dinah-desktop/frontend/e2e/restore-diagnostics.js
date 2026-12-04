const { launch, OUT } = require('./lib/page');
const fs = require('fs'), path = require('path');
(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const t = await launch({
    init: () => { window.__answers = {}; },
    app: () => ({ AnswerPage: async (id, result, error) => { __answers[id] = { result: result ? JSON.parse(result) : null, error }; } })
  });
  try {
    const p = t.page;
    await p.addScriptTag({ path: path.resolve(__dirname, '../session-lifecycle.js') });
    await p.evaluate(() => {
      const log = () => ({ querySelectorAll: () => [] });
      const s = { id: 'invented-held-restore', log: log(), info: { open: false, cwd: 'C:/Invented' } };
      window.__restoreCalls = [];
      const wait = phase => { __restoreCalls.push(phase); return new Promise(resolve => { window.__releaseRestore = resolve; }); };
      const api = { FoundationChat: async () => { await wait('metadata-read'); return { activeSessionId: 'invented-attachment', workspace: 'C:/Invented' }; } };
      window.dinahChatHistoryPages = { read: async () => { await wait('display-read'); return { available: true, messages: [], streamGen: 'invented-stream', streamThrough: 0 }; } };
      window.__originalChatOpen = dinahHelpers.chatOpen;
      dinahHelpers.chatOpen = async method => { await wait(method); return { open: true }; };
      const life = dinahSessionLifecycle.create({
        store: { records: { [s.id]: s }, get: () => s, applyInfo: (s, info) => Object.assign(s.info, info) },
        app: () => api, workspace: () => 'C:/Invented', fail: error => { throw error; },
        drawSavedCopy: async () => { await wait('draw'); return { log: log(), rows: {} }; }, presentHistory() {},
        startLog: () => true, catchUpLog: () => wait('catch-up'), drainAgentEvents: () => wait('event-drain'),
        refreshOptions: () => wait('option-refresh')
      });
      // This isolated adapter never opens a native provider.
      window.__restorePending = life.restoreChat(s);
    });
    const ask = () => p.evaluate(async () => {
      const id = 'restore-snapshot-' + Math.random();
      __emit('page:ask', { id, op: 'diagnostics', args: { operation: 'snapshot', chatId: 'invented-held-restore', expiresAt: Date.now() + 3000 } });
      for (let i = 0; i < 100 && !__answers[id]; i++) await new Promise(resolve => setTimeout(resolve, 10));
      return __answers[id];
    });
    const phases = ['metadata-read', 'display-read', 'draw', 'catch-up', 'OpenSessionAt', 'event-drain', 'metadata-read', 'option-refresh'];
    for (let index = 0; index < phases.length; index++) {
      const phase = phases[index];
      await p.waitForFunction(count => __restoreCalls.length === count, index + 1);
      const before = await ask(), calls = await p.evaluate(() => __restoreCalls.slice());
      const after = await ask();
      t.ok('page diagnostic path reads unresolved ' + phase, !before.error && before.result.restoreProgress.entries[0].phase === phase);
      t.ok('snapshot leaves attempt and phase entry unchanged for ' + phase, JSON.stringify(before.result.restoreProgress) === JSON.stringify(after.result.restoreProgress));
      t.ok('snapshot does not advance ' + phase, JSON.stringify(calls) === JSON.stringify(await p.evaluate(() => __restoreCalls)));
      fs.writeFileSync(path.join(OUT, 'restore-' + index + '-' + phase + '.json'), JSON.stringify(before.result, null, 2));
      await p.evaluate(() => __releaseRestore());
    }
    await p.evaluate(() => __restorePending);
    t.ok('completed attempt disappears through the diagnostic path', (await ask()).result.restoreProgress.entries.length === 0);
    await p.evaluate(() => { dinahHelpers.chatOpen = __originalChatOpen; });
  } finally { await t.close(); }
})();
