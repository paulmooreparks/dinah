// Bus overview refreshes must preserve unchanged headings in other chats.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1600, height: 1000 }, app: () => {
    const ws = 'C:/Fixture';
    window.__senderNames = { a: 'Sender Alpha', b: 'Sender Beta' };
    const info = id => ({ sessionId: id, title: id, cwd: ws, provider: 'codex', open: true, working: false });
    const delivered = (id, sender, text) => ({ role: 'delivered', text, delivered: { id, from: 'Original sender', fromSession: 'bus-' + sender, time: '2026-10-30T01:00:00Z' } });
    const histories = { 'idle-one': [delivered(1, 'a', 'First card')], 'idle-two': [delivered(2, 'a', 'Second card'), delivered(3, 'b', 'Other sender card')] };
    return {
      State: async () => ({ workspace: ws, workspaces: [ws], recent: [ws] }),
      Sessions: async () => Object.keys(histories).map(id => ({ ...info(id), open: false })),
      SavedConversation: async id => ({ available: true, messages: histories[id] || [] }),
      OpenSessionAt: async (cwd, id) => {
        __emit('agent:updates', { sessionId: id, updates: histories[id].map(message => ({ sessionUpdate: 'dinah_delivered', message })) });
        return info(id);
      },
      BusOverview: async () => ({ rooms: [], inbox: [], unread: 0, links: [], workspaces: [{ name: 'fixture', label: 'Fixture', path: ws, chats: ['a', 'b'].map(id => ({ id: 'bus-' + id, title: __senderNames[id] })) }] }),
      ChatLead: async () => null,
      Team: async id => ({ lead: { chat: id }, group: '', members: [], stateGen: 'team', stateVer: 1 })
    };
  } });
  const { page, ok } = t;
  try {
    const keys = [];
    for (const id of ['idle-one', 'idle-two']) {
      keys.push(await page.evaluate(id => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }), id));
      await page.waitForFunction(([key, count]) => document.querySelectorAll(`[data-win="${key}"] .delivered-heading`).length === count, [keys.at(-1), id === 'idle-one' ? 1 : 2]);
    }
    await page.evaluate(async () => {
      await new Promise(resolve => {
        document.addEventListener('dinah:bus-chats', resolve, { once: true });
        __emit('bus:changed', { counter: 10, scoped: true, full: false, revision: 1, identity: 1, structure: 1, rooms: [] });
      });
    });
    await page.waitForFunction(keys => keys.every(key => document.querySelector(`[data-win="${key}"] .delivered-heading`)?.textContent.includes('Sender Alpha')), keys);
    const admitted = await page.evaluate(keys => {
      window.__headings = keys.flatMap(key => [...document.querySelectorAll(`[data-win="${key}"] .delivered-heading`)]);
      window.__tokens = __headings.map(el => el.firstChild);
      window.__words = __headings.map(el => el.textContent);
      window.__mutations = [];
      const observer = new MutationObserver(records => __mutations.push(...records.map(record => __headings.indexOf(record.target))));
      __headings.forEach(el => observer.observe(el, { childList: true, characterData: true, subtree: true }));
      return __words;
    }, keys);
    ok('two distinct chat windows have the expected delivered headings', admitted.length === 3 && admitted[0].includes('Sender Alpha') && admitted[1].includes('Sender Alpha') && admitted[2].includes('Sender Beta'), admitted);
    async function refresh(counter, rename) {
      return page.evaluate(async ({ counter, rename }) => {
        __mutations.length = 0;
        if (rename) __senderNames.a = rename;
        await new Promise(resolve => {
          document.addEventListener('dinah:bus-chats', resolve, { once: true });
          __emit('bus:changed', { counter, scoped: true, full: false, revision: rename ? 2 : 1, identity: rename ? 2 : 1, structure: 1, rooms: [] });
        });
        // The event handler runs synchronously before the await resumes; the
        // next frame also delivers the observer's records.
        await new Promise(requestAnimationFrame);
        return { same: __headings.map((el, i) => el.firstChild === __tokens[i]), connected: __headings.map(el => el.isConnected), words: __headings.map(el => el.textContent), mutations: [...__mutations] };
      }, { counter, rename });
    }
    let r = await refresh(11);
    ok('unchanged bus refresh preserves every text child and makes no heading mutation', r.same.every(Boolean) && r.connected.every(Boolean) && r.mutations.length === 0 && JSON.stringify(r.words) === JSON.stringify(admitted), r);
    r = await refresh(12, 'Renamed Alpha');
    ok('sender rename renders in both recipients, leaving the other sender untouched', r.connected.every(Boolean) && r.words[0].includes('Renamed Alpha') && r.words[1].includes('Renamed Alpha') && r.words[2] === admitted[2] && r.same[2] && !r.mutations.includes(2), r);
    await page.evaluate(() => { __tokens = __headings.map(el => el.firstChild); });
    const renamedWords = r.words;
    r = await refresh(13);
    ok('subsequent unchanged refresh preserves the renamed and unaffected headings', r.same.every(Boolean) && r.mutations.length === 0 && JSON.stringify(r.words) === JSON.stringify(renamedWords), r);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
