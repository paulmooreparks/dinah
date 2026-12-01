const { launch } = require('./lib/page');

(async () => {
  const ids = ['covered-chat', 'left-chat', 'right-chat'];
  const keys = ids.map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/Fixture', id])).toString('base64url'));
  const query = new URLSearchParams({ open: keys.join(','), top: keys[2], 'z.order': keys.join(',') });
  query.set('p.' + keys[0], 'floating:0.12,0.18,0.24,0.42');
  query.set('p.' + keys[1], 'floating:0.04,0.06,0.44,0.84');
  query.set('p.' + keys[2], 'floating:0.52,0.06,0.44,0.84');
  const t = await launch({
    viewport: { width: 1600, height: 1000 },
    args: { ids, layout: '?' + query },
    app: ({ ids, layout }) => {
      window.__visibleSavedReads = [];
      return {
        ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': layout } }),
        Sessions: async () => ids.map(sessionId => ({ sessionId, title: sessionId, cwd: 'C:/Fixture', provider: 'codex', open: false, working: false, queued: [] })),
        StartupChatWork: async () => [],
        ResolveSessionContinuation: async id => id,
        SavedConversation: async id => {
          __visibleSavedReads.push(id);
          return { available: true, complete: true, messages: [{ role: 'you', text: 'Saved question for ' + id }, { role: 'agent', text: 'Saved answer for ' + id }] };
        },
        OpenSessionAt: async (cwd, sessionId) => ({ sessionId, cwd, provider: 'codex', open: true })
      };
    }
  });
  try {
    const p = t.page;
    for (const index of [1, 2]) {
      const win = p.locator('[data-win="' + keys[index] + '"]');
      await win.locator('.activity-row').filter({ hasText: 'Saved answer for ' + ids[index] }).waitFor({ state: 'visible' });
      t.ok(ids[index] + ' paints its saved history without a click', true);
    }
    t.ok('the left chat did not need to become the front window', await p.evaluate(key => pudlWindows.state().top !== key, keys[1]));
    t.ok('the fully covered chat has no constructed page', await p.locator('[data-win="' + keys[0] + '"] .chat-instance').count() === 0);
    t.ok('the fully covered history was not read', await p.evaluate(() => !__visibleSavedReads.includes('covered-chat')));
    await p.evaluate(key => pudlWindows.raise(key), keys[0]);
    await p.locator('[data-win="' + keys[0] + '"] .activity-row').filter({ hasText: 'Saved answer for covered-chat' }).waitFor({ state: 'visible' });
    t.ok('raising the covered chat builds and paints its saved history', true);
    await t.shot('startup-visible-floating-chats');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
