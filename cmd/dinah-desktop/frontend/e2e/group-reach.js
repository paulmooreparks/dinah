// Stage-3 group composer reach wording and inert settings removal:
// unaddressed group posts stay passive notices ("Notice only, wakes nobody. Use @ to ask."),
// explicit mentions request action ("Requests action from <names>" or "everyone in the group"),
// and inert engaged-reach settings are removed from Settings -> Chat.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    viewport: { width: 1280, height: 900 },
    app: () => {
      const docs = { id: 'window-d1', chat: 'chat-docs', title: 'Docs Pass', workspace: 'docs', address: 'Docs Pass (docs)', life: 'open', window: true, exec: { state: 'idle', why: 'No work in progress' } };
      const review = { id: 'window-r1', chat: 'chat-review', title: 'Review', workspace: 'docs', address: 'Review (docs)', life: 'open', window: true, exec: { state: 'idle', why: 'No work in progress' } };
      const person = { id: 'paul', chat: '', title: 'Paul', workspace: '', address: '', state: 'person' };
      const byId = { 'window-d1': docs, 'window-r1': review };
      window.__asked = [];
      return {
        State: async () => ({ workspace: 'C:/Work/docs', workspaces: ['C:/Work/docs'], recent: ['C:/Work/docs'] }),
        ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': '?open=workspace' } }), SaveUIState: async () => {},
        BusOverview: async () => ({ inbox: [], unread: 0, rooms: [{ name: 'release-review', title: 'Release Review', lastAt: '', unread: 0, members: [docs, review, person], counts: { top: 'idle', idle: 2, working: 0, waiting: 0, stuck: 0, closed: 0, unknown: 0 } }], workspaces: [], links: [], defaultHops: 10, defaultMax: 3, noHopLimit: -1 }),
        BusGroupMessages: async () => window.__messages || [], BusMarkGroupRead: async () => {},
        BusSendToGroup: async (key, text, mentions) => {
          const m = { id: 500 + (window.__messages || []).length, from: 'Paul', fromPerson: true, kind: 'text', text, mentions: [], attachments: [], createdAt: new Date().toISOString(), room: key, roomTitle: 'Release Review', reach: window.__sendReach };
          window.__messages = (window.__messages || []).concat([m]);
          return m;
        },
        BusGroupReach: async (group, ids) => {
          window.__asked.push(ids.slice());
          const all = [docs, review].map(m => ({ id: m.id, title: m.title }));
          const base = { group, version: window.__version || 1, engaged: [], settings: { limit: 3, minutes: 30 } };
          if (ids.indexOf('everyone') >= 0) return Object.assign(base, { reach: all, everyone: true, reason: 'explicit', expires: '' });
          if (ids.length) return Object.assign(base, { reach: ids.map(id => ({ id, title: byId[id].title })), everyone: false, reason: 'explicit', expires: '' });
          return Object.assign(base, { reach: [], everyone: false, reason: 'passive', expires: '' });
        }
      };
    },
  });
  const { page: p, ok } = t;
  try {
    await p.locator('[data-win="workspace"]').waitFor({ state: 'attached' });
    await p.evaluate(() => dinahBus.openGroup('release-review'));
    const room = p.locator('.win[data-win-kind="bus-room"]');
    const box = room.locator('.group-composer textarea'), line = room.locator('.group-reach');
    await box.waitFor();
    const lineIs = words => p.waitForFunction(w => { const l = document.querySelector('.win[data-win-kind="bus-room"] .group-reach'); return l && l.textContent === w; }, words);

    await lineIs('Notice only, wakes nobody. Use @ to ask.');
    ok('unaddressed placeholder explains passive notice and @ action', await box.getAttribute('placeholder') === 'Write a group notice. Type @ to ask a member to act.', await box.getAttribute('placeholder'));
    ok('unaddressed line says passive notice', await line.textContent() === 'Notice only, wakes nobody. Use @ to ask.');
    const before = await room.locator('.group-composer').evaluate(el => { const r = el.getBoundingClientRect(); return [Math.round(r.top), Math.round(r.height)]; });

    await p.waitForTimeout(900);
    const spoken = await p.evaluate(() => { const r = document.querySelector('.win[data-win-kind="bus-room"] .group-composer [aria-live]'); window.__said = []; new MutationObserver(() => __said.push(r.textContent)).observe(r, { childList: true, characterData: true, subtree: true }); return !!r; });
    ok('the reach has a polite live region of its own', spoken);

    // Single recipient
    await box.pressSequentially('@Review please look at this', { delay: 20 });
    await lineIs('Requests action from Review');
    ok('a typed mention requests action from that member', JSON.stringify(await p.evaluate(() => __asked[__asked.length - 1])) === JSON.stringify(['window-r1']));
    await p.waitForTimeout(900);
    const said = await p.evaluate(() => __said.slice());
    ok('the live region speaks once for the new reach, not on every key', said.length === 1 && said[0] === 'Requests action from Review', JSON.stringify(said));

    // Multiple recipients
    await box.fill('');
    await box.pressSequentially('@Docs Pass @Review please check both');
    await lineIs('Requests action from Docs Pass and Review');
    ok('multiple recipients list both names', true);

    // Everyone
    await box.fill('');
    await box.pressSequentially('@everyone hello');
    await lineIs('Requests action from everyone in the group');
    ok('a mentioned @everyone requests action from everyone in the group', true);

    // Recipient toggle back to passive notice
    await box.fill('Status update only.');
    await lineIs('Notice only, wakes nobody. Use @ to ask.');
    ok('removing mentions returns cleanly to passive notice', true);

    await box.fill('');
    await lineIs('Notice only, wakes nobody. Use @ to ask.');
    const after = await room.locator('.group-composer').evaluate(el => { const r = el.getBoundingClientRect(); return [Math.round(r.top), Math.round(r.height)]; });
    ok('the composer does not move or change size as the line changes', JSON.stringify(before) === JSON.stringify(after), JSON.stringify({ before, after }));
    await t.shot('group-reach');

    // Inert engaged-reach settings are removed from Settings -> Chat.
    await p.evaluate(() => dinahWorkbench.open('settings'));
    const settings = p.locator('#settings');
    await settings.getByRole('tab', { name: 'Chat', exact: true }).click();
    ok('inert engaged-reach settings card is removed from Settings -> Chat',
      await settings.locator('#set-group-attention').count() === 0 &&
      await settings.locator('#set-attention-limit').count() === 0 &&
      await settings.locator('#set-attention-minutes').count() === 0);
  } finally { await t.close(); }
})().catch(e => { console.error(e); process.exitCode = 1; });
