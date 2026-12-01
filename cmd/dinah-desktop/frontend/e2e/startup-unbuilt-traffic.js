const { launch } = require('./lib/page');

(async () => {
  const ids = ['front-chat', 'covered-chat'];
  const keys = ids.map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/Fixture', id])).toString('base64url'));
  const query = new URLSearchParams({ open: keys.join(','), top: keys[0], 'z.order': keys.join(',') });
  keys.forEach(key => query.set('p.' + key, 'maximized:0.1,0.1,0.8,0.8'));
  const t = await launch({ args: { ids, layout: '?' + query }, app: ({ ids, layout }) => {
    window.__trafficHistory = [{ role: 'agent', text: 'Earlier saved response.', messageComplete: true }];
    return ({
    ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': layout } }),
    Sessions: async () => ids.map(sessionId => ({ sessionId, title: sessionId, cwd: 'C:/Fixture', provider: 'codex', open: true, streamGen: 'traffic', streamHead: 0 })),
    ResolveSessionContinuation: async id => id,
    SavedConversation: async () => ({ available: true, streamGen: 'traffic', streamThrough: 0, messages: structuredClone(__trafficHistory) }),
    ChatEvents: async () => ({ gen: 'traffic', head: 0, events: [] })
  }); } });
  try {
    const p = t.page, covered = p.locator('[data-win="' + keys[1] + '"]');
    t.ok('the covered restored chat starts without a built view', await covered.locator('.chat-instance').count() === 0);
    await p.evaluate(() => {
      __emit('agent:titles', { 'covered-chat': 'Updated covered title' });
      __emit('notifications:added', { id: 'covered-notice', kind: 'mention', severity: 'info', title: 'Covered chat mentioned you', body: 'Invented notification', sessionId: 'covered-chat', sessionTitle: 'Updated covered title', message: 101, created: '2026-12-01T00:00:00Z' });
    });
    await p.waitForFunction(key => document.querySelector('[data-win="' + key + '"]').dataset.winAttention === '1', keys[1]);
    t.ok('the unbuilt chat updates its attention badge', true);
    await p.waitForFunction(key => document.querySelector('[data-win="' + key + '"] .win-title').textContent.includes('Updated covered title'), keys[1], { timeout: 5000 });
    t.ok('the unbuilt chat updates its title', (await covered.locator('.win-title').textContent()).includes('Updated covered title'));
    t.ok('the unbuilt chat raises its notification', await p.evaluate(() => dinahHost.notices.list(e => e.id === 'covered-notice').length === 1));
    await p.evaluate(() => {
      for (const text of ['First covered delivery.', 'Second covered delivery.']) {
        __trafficHistory.push({ role: 'you', text });
        __emit('agent:sent', { sessionId: 'covered-chat', kind: 'asked', text });
      }
    });
    await p.evaluate(() => dinahRender.idle());
    t.ok('received traffic keeps the quiet hidden page unbuilt', await covered.locator('.chat-instance').count() === 0);
    await p.evaluate(key => pudlWindows.raise(key), keys[1]);
    await covered.locator('.activity-row').filter({ hasText: 'Second covered delivery.' }).waitFor({ state: 'attached' });
    const rows = await covered.locator('.activity-row').allTextContents();
    t.ok('exposure includes history saved before the new traffic', rows.some(text => text.includes('Earlier saved response.')), JSON.stringify(rows));
    const deliveries = rows.filter(text => /covered delivery/.test(text));
    t.ok('exposure shows every received message once and in order', deliveries.length === 2 && deliveries[0].includes('First covered delivery.') && deliveries[1].includes('Second covered delivery.'), JSON.stringify(rows));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
