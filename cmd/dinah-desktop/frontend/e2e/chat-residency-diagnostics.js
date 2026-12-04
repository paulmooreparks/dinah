const { launch } = require('./lib/page');

(async () => {
  const ids = ['front-chat', 'covered-chat'];
  const keys = ids.map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/PRIVATE', id])).toString('base64url'));
  const query = new URLSearchParams({ open: keys.join(','), top: keys[0], min: keys[1], 'z.order': keys.join(',') });
  keys.forEach(key => query.set('p.' + key, 'maximized:0.1,0.1,0.8,0.8'));
  const t = await launch({ args: { ids, layout: '?' + query }, app: ({ ids, layout }) => {
    window.__diagnosticAnswers = {}; window.__diagnosticSavedReads = 0;
    return {
      AnswerPage: async (id, result, error) => { __diagnosticAnswers[id] = { result: result ? JSON.parse(result) : null, error }; },
      ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': layout } }),
      Sessions: async () => ids.map(sessionId => ({ sessionId, title: 'PRIVATE TITLE', cwd: 'C:/PRIVATE', provider: 'codex', open: true, streamGen: 'diagnostics', streamHead: 0 })),
      ResolveSessionContinuation: async id => id,
      SavedConversation: async () => { __diagnosticSavedReads++; return { available: true, streamGen: 'diagnostics', streamThrough: 0, messages: [{ role: 'agent', text: 'PRIVATE TRANSCRIPT', messageComplete: true }] }; },
      ChatEvents: async () => ({ gen: 'diagnostics', head: 0, events: [], truncated: false, reset: false }),
      StartupChatWork: async () => [],
      OpenSessionAt: async (cwd, sessionId) => ({ sessionId, cwd, provider: 'codex', open: true })
    };
  } });
  const ask = args => t.page.evaluate(async args => {
    const id = 'residency-' + Math.random();
    __emit('page:ask', { id, op: 'diagnostics', args: { operation: 'chat-residency', maxChats: 256, expiresAt: Date.now() + 200, ...args } });
    for (let i = 0; i < 100 && !__diagnosticAnswers[id]; i++) await new Promise(resolve => setTimeout(resolve, 5));
    return __diagnosticAnswers[id];
  }, args || {});
  try {
    const p = t.page;
    await p.locator('[data-win="' + keys[0] + '"] .activity-row').waitFor();
    const reads = await p.evaluate(() => __diagnosticSavedReads);
    const unavailable = await p.evaluate(() => {
      const prior = pudlWindows.visibility; delete pudlWindows.visibility;
      try { return dinahAgentDiagnostics.request({ operation: 'chat-residency', maxChats: 256, expiresAt: Date.now() + 200 }); }
      finally { if (prior) pudlWindows.visibility = prior; }
    });
    t.ok('unknown visibility is null rather than hidden', unavailable.state === 'partial' && unavailable.chats.every(chat => chat.currentlyVisible === null));
    await p.evaluate(front => { pudlWindows.visibility = key => ({ ready: true, visible: key === front, revision: 1 }); }, keys[0]);
    const reply = await ask();
    const front = reply.result.chats.find(chat => chat.sessionId === ids[0]);
    const covered = reply.result.chats.find(chat => chat.sessionId === ids[1]);
    t.ok('existing built and unbuilt chats are reported without construction', front.built && !covered.built && covered.connectedRows === 0 && covered.elements === 0);
    t.ok('documented ready visibility is used', front.currentlyVisible === true && covered.currentlyVisible === false);
    t.ok('build attribution records a scalar timestamp and known or unknown reason', front.builtAtUTC.length > 0 && ['initial-visible', 'user-exposure', 'startup-work', 'bus-wake', 'unknown'].includes(front.buildReason));
    const expected = await p.locator('[data-win="' + keys[0] + '"] .chat-instance').evaluate(root => ({ rows: root.querySelectorAll('.activity-row').length, tools: root.querySelectorAll('.tool-row').length, elements: root.querySelectorAll('*').length + 1 }));
    t.ok('connected counters match existing nodes', front.connectedRows === expected.rows && front.connectedToolRows === expected.tools && front.elements === expected.elements);
    t.ok('only opaque IDs and scalar metadata leave the page', !/PRIVATE|C:\//.test(JSON.stringify(reply.result)) && Object.keys(front).sort().join(',') === 'buildReason,built,builtAtUTC,connectedRows,connectedToolRows,currentlyVisible,elements,sessionId');
    t.ok('diagnostics performs no additional saved-history read', await p.evaluate(() => __diagnosticSavedReads) === reads);
    t.ok('the hidden page remains unbuilt after diagnostics', await p.locator('[data-win="' + keys[1] + '"] .chat-instance').count() === 0);
    const limited = (await ask({ maxChats: 1 })).result;
    t.ok('chat output is bounded with truncation explicit', limited.chats.length === 1 && limited.truncated);
    t.ok('invalid chat limits are refused', !!(await ask({ maxChats: 257 })).error);
    t.ok('expired requests are refused', !!(await ask({ expiresAt: Date.now() - 1 })).error);
    await p.locator('[data-win="' + keys[0] + '"] .chat-instance').evaluate(root => {
      const fragment = document.createDocumentFragment();
      for (let i = 0; i < 12000; i++) fragment.appendChild(document.createElement('span'));
      root.appendChild(fragment);
    });
    const bounded = (await ask()).result.chats.find(chat => chat.sessionId === ids[0]);
    t.ok('inspection overflow returns unknown counts instead of an unbounded walk', bounded.connectedRows === null && bounded.connectedToolRows === null && bounded.elements === null);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
