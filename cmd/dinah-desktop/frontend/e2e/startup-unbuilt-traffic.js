const { launch } = require('./lib/page');

async function run(stuck) {
  const ids = ['front-chat', 'covered-chat'];
  const keys = ids.map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/Fixture', id])).toString('base64url'));
  const query = new URLSearchParams({ open: keys.join(','), top: keys[0], min: keys[1], 'z.order': keys.join(',') });
  keys.forEach(key => query.set('p.' + key, 'maximized:0.1,0.1,0.8,0.8'));
  const t = await launch({ args: { ids, layout: '?' + query }, app: ({ ids, layout }) => {
    window.__trafficHistory = [{ role: 'agent', text: 'Earlier saved response.', messageComplete: true }];
    window.__trafficJournal = [];
    window.__trafficLogs = [];
    return ({
    Log: async (area, level, message) => { __trafficLogs.push([area, level, message]); },
    ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': layout } }),
    Sessions: async () => ids.map(sessionId => ({ sessionId, title: sessionId, cwd: 'C:/Fixture', provider: 'codex', open: true, working: sessionId === 'covered-chat', streamGen: 'traffic', streamHead: sessionId === 'covered-chat' ? __trafficJournal.length : 0 })),
    ResolveSessionContinuation: async id => id,
    SavedConversation: async id => {
      if (id === 'covered-chat' && window.__holdTrafficHistory) await new Promise(resolve => { window.__releaseTrafficHistory = resolve; });
      return { available: true, streamGen: 'traffic', streamThrough: 0, messages: structuredClone(__trafficHistory) };
    },
    ChatEvents: async (id, gen, after) => {
      if (id === 'covered-chat' && window.__holdTrafficJournal) await new Promise(resolve => { window.__releaseTrafficJournal = resolve; });
      return { gen: 'traffic', head: id === 'covered-chat' ? __trafficJournal.length : 0, events: id === 'covered-chat' ? __trafficJournal.filter(entry => entry.n > after) : [], truncated: false, reset: false };
    }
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
      // This unfinished response exists only in the live journal, beyond the
      // saved copy's streamThrough boundary. No turn-completion event follows.
      const update = { sessionUpdate: 'agent_message_chunk', turnId: 'covered-running-turn', itemId: 'covered-answer', contentMode: 'snapshot', content: { type: 'text', text: 'Still-running covered response.' } };
      __trafficJournal.push({ n: 1, name: 'agent:update', data: { update } });
      __emit('agent:update', { sessionId: 'covered-chat', gen: 'traffic', n: 1, update });
    });
    await p.evaluate(() => dinahRender.idle());
    t.ok('received traffic keeps the quiet hidden page unbuilt', await covered.locator('.chat-instance').count() === 0);
    await p.evaluate(key => {
      window.__holdTrafficHistory = true; window.__holdTrafficJournal = true; window.__trafficFrames = [];
      function sample() {
        const win = document.querySelector('[data-win="' + key + '"]');
        if (win.classList.contains('active')) {
          const rows = [...win.querySelectorAll('.activity-row')];
          if (rows.some(row => row.getClientRects().length)) __trafficFrames.push(rows.map(row => row.textContent));
        }
        window.__trafficFrame = requestAnimationFrame(sample);
      }
      sample();
    }, keys[1]);
    await p.evaluate(key => pudlWindows.raise(key), keys[1]);
    await p.waitForFunction(() => typeof window.__releaseTrafficHistory === 'function');
    await p.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    t.ok('exposure keeps transcript rows hidden while earlier history is pending', await p.evaluate(() => __trafficFrames.length === 0));
    t.ok('the shown chat retains its normal loading state', await covered.locator('.chat-loading-chip').isVisible());
    await p.evaluate(() => __releaseTrafficHistory());
    await p.waitForFunction(() => typeof window.__releaseTrafficJournal === 'function');
    if (stuck) {
      // Leave the journal promise unresolved for the rest of this instance.
      const started = Date.now();
      await covered.locator('.activity-row').filter({ hasText: 'Earlier saved response.' }).waitFor({ state: 'visible', timeout: 12000 });
      t.ok('a stuck journal reveals saved history within the ten-second safety limit', Date.now() - started <= 12000);
      t.ok('the stuck catch-up limit reaches the native log without chat content', await p.evaluate(() => __trafficLogs.some(entry => JSON.stringify(entry) === JSON.stringify(['ui', 'warn', 'Startup chat catch-up wait expired']))));
      t.ok('the unavailable unfinished response has not been invented', !(await covered.innerText()).includes('Still-running covered response.'));
      return;
    }
    await p.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    t.ok('saved rows stay hidden until unfinished live traffic is caught up', await p.evaluate(() => __trafficFrames.length === 0));
    await p.evaluate(() => { __holdTrafficJournal = false; __releaseTrafficJournal(); });
    await covered.locator('.activity-row').filter({ hasText: 'Earlier saved response.' }).waitFor({ state: 'attached' });
    await t.settled();
    await p.waitForFunction(() => __trafficFrames.length > 0);
    const first = await p.evaluate(() => { cancelAnimationFrame(__trafficFrame); return __trafficFrames[0]; });
    const expected = ['Earlier saved response.', 'First covered delivery.', 'Second covered delivery.', 'Still-running covered response.'];
    const firstText = first.join('\n');
    t.ok('the first transcript frame includes saved history and unfinished live traffic once in order', expected.every((text, index) => firstText.split(text).length === 2 && (!index || firstText.indexOf(expected[index - 1]) < firstText.indexOf(text))), JSON.stringify(first));
    const rows = await covered.locator('.activity-row').allTextContents();
    t.ok('exposure includes history saved before the new traffic', rows.some(text => text.includes('Earlier saved response.')), JSON.stringify(rows));
    const transcript = rows.join('\n'), deliveries = ['First covered delivery.', 'Second covered delivery.'];
    // Master groups consecutive user messages into one row.
    t.ok('exposure shows every received message once and in order', deliveries.every(text => transcript.split(text).length === 2) && transcript.indexOf(deliveries[0]) < transcript.indexOf(deliveries[1]), JSON.stringify(rows));
    t.ok('the unfinished response remains exactly once after exposure', rows.join('\n').split('Still-running covered response.').length === 2, JSON.stringify(rows));
  } finally { await t.page.evaluate(() => cancelAnimationFrame(window.__trafficFrame)).catch(() => {}); await t.close(); }
}
(async () => { await run(false); await run(true); })().catch(error => { console.error(error); process.exitCode = 1; });
