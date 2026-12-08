const { launch } = require('./lib/page');

(async () => {
  const ids = ['fully-covered', 'partly-covered', 'minimized-chat', 'front-chat', 'closed-chat'];
  const keys = ids.map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/Fixture', id])).toString('base64url'));
  // A saved layout has the docks it was saved with, as Dinah writes it, so
  // the floating chats' fractions are of the space between those docks. A
  // dock opening after the windows keeps their size (PUDL 0.115.1), so a
  // layout without its docks would come back at other fractions.
  const query = new URLSearchParams({ open: ['workspace', 'bus'].concat(keys.slice(0, 4)).join(','), min: keys[2], top: keys[3], 'z.order': keys.slice(0, 4).join(',') });
  query.set('p.workspace', 'dock-left:0.06,0.05,0.55,0.75,0.25');
  query.set('p.bus', 'dock-right:0.06,0.05,0.55,0.75,0.25');
  query.set('p.' + keys[0], 'floating:0.30,0.20,0.20,0.30');
  query.set('p.' + keys[1], 'floating:0.05,0.08,0.60,0.70');
  query.set('p.' + keys[2], 'floating:0.05,0.05,0.40,0.40');
  query.set('p.' + keys[3], 'floating:0.25,0.12,0.68,0.82');
  const t = await launch({ viewport: { width: 1600, height: 1000 }, args: { ids, layout: '?' + query }, app: ({ ids, layout }) => {
    window.__paintHistoryReads = [];
    return {
      ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': layout } }),
      Sessions: async () => ids.map(sessionId => ({ sessionId, title: sessionId, cwd: 'C:/Fixture', provider: 'codex', open: true, streamGen: 'paint', streamHead: 0 })),
      StartupChatWork: async () => [],
      ResolveSessionContinuation: async id => id,
      SavedConversation: async id => {
        __paintHistoryReads.push(id);
        return { available: true, streamGen: 'paint', streamThrough: 0, messages: [{ role: 'agent', text: 'Saved response for ' + id, messageComplete: true }] };
      },
      ChatEvents: async () => ({ gen: 'paint', head: 0, events: [], truncated: false, reset: false })
    };
  } });
  try {
    const p = t.page;
    const geometry = await p.evaluate(keys => {
      const rect = key => document.querySelector('[data-win="' + key + '"]').getBoundingClientRect();
      const front = rect(keys[3]), full = rect(keys[0]), partial = rect(keys[1]);
      return {
        fullyCovered: front.left <= full.left && front.top <= full.top && front.right >= full.right && front.bottom >= full.bottom,
        partlyCovered: partial.left < front.left && partial.right > front.left && Math.min(partial.bottom, front.bottom) > Math.max(partial.top, front.top),
        partialSeen: pudlWindows.seen(keys[1]),
        top: pudlWindows.state().top
      };
    }, keys);
    t.ok('the fixture has both partly and fully covered floating chats', geometry.fullyCovered && geometry.partlyCovered);
    t.ok('the partly covered chat is outside the old seen policy', geometry.partialSeen === false && geometry.top === keys[3]);
    for (const index of [1, 3]) {
      await p.locator('[data-win="' + keys[index] + '"] .activity-row').filter({ hasText: 'Saved response for ' + ids[index] }).waitFor({ state: 'attached' });
      t.ok(ids[index] + ' builds its saved history without being raised', await p.locator('[data-win="' + keys[index] + '"] .chat-instance').count() === 1);
    }
    t.ok('fully covered chat remains unbuilt and unread', await p.evaluate(key => {
      const exposure = pudlWindows.visibility(key);
      return exposure.ready && !exposure.visible && !pudlApplets.started(key) && !__paintHistoryReads.includes('fully-covered');
    }, keys[0]));
    const partial = p.locator('[data-win="' + keys[1] + '"] .activity-row');
    t.ok('partly covered transcript is painted after the startup cover lifts', await partial.isVisible() && await partial.evaluate(row => !row.closest('.run-log').hidden));
    t.ok('minimized chat remains unbuilt', await p.locator('[data-win="' + keys[2] + '"] .chat-instance').count() === 0);
    t.ok('closed chat has no window or constructed page', await p.locator('[data-win="' + keys[4] + '"]').count() === 0);
    t.ok('minimized and closed saved histories are not read', await p.evaluate(() => !__paintHistoryReads.includes('minimized-chat') && !__paintHistoryReads.includes('closed-chat')));
    t.ok('startup did not change the front window', await p.evaluate(key => pudlWindows.state().top === key, keys[3]));
    await p.evaluate(key => pudlWindows.raise(key), keys[0]);
    await p.locator('[data-win="' + keys[0] + '"] .activity-row').filter({ hasText: 'Saved response for fully-covered' }).waitFor({ state: 'visible' });
    t.ok('exposing the fully covered chat builds and paints its saved history', await p.locator('[data-win="' + keys[0] + '"] .chat-instance').count() === 1);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
