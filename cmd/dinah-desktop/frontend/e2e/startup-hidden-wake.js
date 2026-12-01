const { launch } = require('./lib/page');

(async () => {
  const keys = ['front', 'worker'].map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/Fixture', id])).toString('base64url'));
  const query = new URLSearchParams({ open: keys.join(','), top: keys[0], min: keys[1], 'z.order': keys.join(',') });
  keys.forEach(key => query.set('p.' + key, 'maximized:0.1,0.1,0.8,0.8'));
  const failures = [];
  for (const mode of ['bus', 'queued', 'working']) {
    let t;
    try {
      t = await launch({ args: { mode, layout: '?' + query }, app: ({ mode, layout }) => ({
        ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': layout } }),
        Sessions: async () => ['front', 'worker'].map(sessionId => ({ sessionId, title: sessionId, cwd: 'C:/Fixture', provider: 'codex', open: false, queued: sessionId === 'worker' && mode === 'queued' ? ['Invented queued request.'] : [] })),
        ResolveSessionContinuation: async id => id,
        StartupChatWork: async ids => mode === 'bus' ? [] : ids.filter(id => id === 'worker'),
        SavedConversation: async () => ({ available: true, messages: [] }),
        OpenSessionAt: async (cwd, sessionId) => {
          if (sessionId === 'worker') {
            window.__workerTurn = true;
            __emit('agent:update', { sessionId, update: { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Invented background answer.' } } });
            __emit('agent:turn', { sessionId, stopReason: 'end_turn' });
          }
          return { sessionId, cwd, provider: 'codex', open: true, queued: [] };
        }
      }) });
      const p = t.page;
      t.ok(mode + ' worker starts behind the visible chat', await p.evaluate(key => pudlWindows.state().top !== key, keys[1]));
      if (mode === 'bus') await p.evaluate(() => __emit('chat:connect', { sessionId: 'worker', cwd: 'C:/Fixture', background: true }));
      await p.waitForFunction(() => window.__workerTurn === true, null, { timeout: 5000 });
      t.ok(mode + ' reconnect starts the background turn without exposure', await p.evaluate(key => pudlWindows.state().top !== key, keys[1]));
      await t.settled();
      // Queued/interrupted sessions may prepare their pages early. See
      // docs/design/json-startup-lazy-restore.md, active startup work limit.
      const built = await p.locator('[data-win="' + keys[1] + '"] .chat-instance').count();
      t.ok(mode + ' reconnect follows the startup page policy', mode === 'bus' ? built === 0 : built === 0 || built === 1, String(built));
      await p.evaluate(key => pudlWindows.raise(key), keys[1]);
      await p.locator('[data-win="' + keys[1] + '"] .activity-row').filter({ hasText: 'Invented background answer.' }).waitFor({ state: 'attached' });
      t.ok(mode + ' exposure renders the retained answer once', await p.locator('[data-win="' + keys[1] + '"] .activity-row').filter({ hasText: 'Invented background answer.' }).count() === 1);
    } catch (error) { failures.push(mode + ': ' + error); console.error(mode, error); }
    finally { if (t) await t.close().catch(error => failures.push(String(error))); }
  }
  if (failures.length) throw Error(failures.join('\n'));
})().catch(error => { console.error(error); process.exitCode = 1; });
