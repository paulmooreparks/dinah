const { launch } = require('./lib/page');

(async () => {
  const ids = ['covered-chat', 'left-chat', 'right-chat'];
  const keys = ids.map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/Fixture', id])).toString('base64url'));
  // A saved layout has the docks it was saved with, as Dinah writes it, so
  // the floating chats' fractions are of the space between those docks. A
  // dock opening after the windows keeps their size (PUDL 0.115.1), so a
  // layout without its docks would come back at other fractions.
  const query = new URLSearchParams({ open: ['workspace', 'bus'].concat(keys).join(','), top: keys[2], 'z.order': keys.join(',') });
  query.set('p.workspace', 'dock-left:0.06,0.05,0.55,0.75,0.25');
  query.set('p.bus', 'dock-right:0.06,0.05,0.55,0.75,0.25');
  query.set('p.' + keys[0], 'floating:0.30,0.20,0.20,0.30');
  query.set('p.' + keys[1], 'floating:0.05,0.08,0.60,0.70');
  query.set('p.' + keys[2], 'floating:0.25,0.12,0.68,0.82');
  const t = await launch({
    viewport: { width: 1600, height: 1000 },
    args: { ids, layout: '?' + query },
    app: ({ ids, layout }) => {
      window.__visibleSavedReads = [];
      const opened = new Set();
      return {
        ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': layout } }),
        Sessions: async () => ids.map(sessionId => ({ sessionId, title: sessionId, cwd: 'C:/Fixture', provider: 'codex', open: false, working: false, queued: [] })),
        StartupChatWork: async () => [],
        ResolveSessionContinuation: async id => id,
        SavedConversation: async id => {
          __visibleSavedReads.push(id);
          return { available: true, complete: true, streamGen: opened.has(id) ? 'visible-' + id : undefined, streamThrough: 0, messages: [{ role: 'you', text: 'Saved question for ' + id }, { role: 'agent', text: 'Saved answer for ' + id }] };
        },
        OpenSessionAt: async (cwd, sessionId) => {
          opened.add(sessionId);
          return { sessionId, cwd, provider: 'codex', open: true, resumed: true, streamGen: 'visible-' + sessionId, streamHead: 0 };
        },
        ChatEvents: async (id, gen) => ({ gen, head: 0, events: [], truncated: false, reset: false })
      };
    }
  });
  try {
    const p = t.page;
    t.ok('the covered chat has no potential content exposure', await p.evaluate(key => {
      const exposure = pudlWindows.visibility(key);
      return exposure.ready && !exposure.visible;
    }, keys[0]));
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
