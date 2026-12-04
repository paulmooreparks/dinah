// All provider and bus values in this suite are invented. Live receiving uses
// the separate plan and an immutable integrated build.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1600, height: 1000 }, app: () => {
    const ws = 'C:/Fixture';
    const state = name => ({ life: 'open', window: true, exec: { state: name, why: name === 'working' ? 'Turn in progress' : name === 'waiting' ? 'Needs your answer or approval' : name === 'stuck' ? 'Last turn failed' : 'No work in progress' } });
    const info = (id, title) => ({ sessionId: id, title, provider: 'codex', cwd: ws, open: true, working: false, queued: [], background: [], stateGen: id + '-owner-1', stateEpoch: id === 'status-lead' ? '9007199254740992' : '9007199254740993', stateVer: 1, chatState: state('idle') });
    window.__statusInfos = { 'status-worker': info('status-worker', 'Status Worker'), 'status-lead': info('status-lead', 'Status Lead') };
    __statusInfos['status-saved'] = Object.assign(info('status-saved', 'Status Saved'), { open: false, chatState: { life: 'closed', exec: { state: 'idle' } } });
    const lead = { chat: 'status-lead', bus: 'bus-status-lead', title: 'Status Lead', group: 'status-team' };
    const member = () => Object.assign({ chat: 'status-worker', bus: 'bus-status-worker', title: 'Status Worker', workspace: 'Fixture', provider: 'codex', members: [] }, structuredClone(__statusInfos['status-worker'].chatState));
    window.__statusTeam = { lead, group: 'status-team', stateGen: 'status-team', stateVer: 1, members: [member()], counts: { top: 'idle', idle: 1 } };
    // This aggregate deliberately remains Idle while current direct snapshots
    // advance. The page must retain the direct host projection.
    const aggregate = { stateGen: 'status-aggregate', stateVer: 1, chats: Object.values(__statusInfos).map(i => Object.assign({ sessionId: i.sessionId, bus: 'bus-' + i.sessionId }, i.chatState)), groups: [] };
    window.__statusSet = (name, working, owner) => {
      const next = structuredClone(__statusInfos['status-worker']);
      next.chatState = state(name); next.working = working;
      next.background = [{ id: 'recorded-turn', type: 'turn', name: 'Recorded provider notification', state: 'running' }];
      if (owner) { next.stateGen = 'status-worker-owner-' + owner; next.stateEpoch = String(9007199254740993n + BigInt(owner)); next.stateVer = 1; }
      else next.stateVer++;
      __statusInfos['status-worker'] = next;
      __emit('agent:session', structuredClone(next));
      __statusTeam.stateVer++; __statusTeam.members = [member()];
      __emit('team:state', structuredClone(__statusTeam));
    };
    window.__holdStatusCatalog = false;
    return {
      Sessions: async () => structuredClone(Object.values(__statusInfos).filter(i => i.open)),
      ReadChatDirectory: async () => {
        const chats = structuredClone(Object.values(__statusInfos).filter(i => !window.__omitStatusSaved || i.sessionId !== 'status-saved'));
        if (__holdStatusCatalog) { __holdStatusCatalog = false; await new Promise(resolve => { window.__releaseStatusCatalog = resolve; }); }
        return { chats, after: '', hasMore: false };
      },
      OpenSessionAt: async (w, id) => structuredClone(__statusInfos[id]),
      ChatStates: async () => structuredClone(aggregate),
      ChatLead: async id => id === 'status-worker' ? lead : null,
      Team: async id => id === 'status-lead' ? structuredClone(__statusTeam) : { lead: { chat: id, bus: 'bus-' + id }, members: [], group: '', stateGen: 'empty-team', stateVer: 1 },
      AgentProviders: async () => [__provider('codex')],
    };
  } });
  const { page: p, ok } = t;
  try {
    await p.evaluate(() => dinahWorkbench.open('chat-browser'));
    const leadKey = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'status-lead' }));
    const workerKey = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'status-worker' }));
    const worker = p.locator('[data-win="' + workerKey + '"]');
    const lead = p.locator('[data-win="' + leadKey + '"]');
    await worker.locator('[data-view-id="prompt"]').waitFor();
    await lead.locator('.team-toggle').waitFor();
    await lead.locator('.team-toggle').evaluate(el => el.click());
    const sample = () => p.evaluate(([workerKey, leadKey]) => {
      const text = selector => document.querySelector(selector)?.textContent.trim();
      return {
        badge: text('[data-win="' + workerKey + '"] .chat-working-chip .chat-state:not(.chat-state-reserve)'),
        sidebar: text('#sessions [data-session-row="status-worker"] .session-badge .chat-state:not(.chat-state-reserve)'),
        team: text('[data-win="' + leadKey + '"] [data-team-member="bus-status-worker"] .team-state .chat-state:not(.chat-state-reserve)'),
        held: dinahStateOrder.held('agent:session', 'status-worker'),
      };
    }, [workerKey, leadKey]);
    const agree = async (label, word) => {
      const actual = await t.until(sample, value => [value.badge, value.sidebar, value.team].every(text => text === word));
      ok(label, [actual.badge, actual.sidebar, actual.team].every(text => text === word), JSON.stringify(actual));
    };
    await agree('the idle baseline agrees across badge, sidebar and Team', 'Idle');
    await p.locator('#sessions [data-session-row="status-saved"]').waitFor();
    await p.evaluate(() => {
      window.__statusRow = document.querySelector('#sessions [data-session-row="status-worker"]');
      window.__holdStatusCatalog = true;
      window.__catalogStatusPromise = dinahChats.refreshInventory();
    });
    await p.waitForFunction(() => typeof __releaseStatusCatalog === 'function');
    await p.evaluate(() => __statusSet('working', true));
    await agree('live status repaints existing rows while ReadChatDirectory is held', 'Working');
    ok('the outstanding directory request preserves the existing row identity', await p.evaluate(() => __statusRow === document.querySelector('#sessions [data-session-row="status-worker"]')));
    await t.shot('provider-prompt-directory-held');
    await p.evaluate(() => __releaseStatusCatalog());
    await p.evaluate(() => __catalogStatusPromise);
    await t.settled();
    await agree('the older same-owner directory response cannot restore Idle', 'Working');
    await t.shot('provider-prompt-working');
    await p.evaluate(() => __statusSet('idle', false));
    await agree('terminal response returns all rendered surfaces to Idle', 'Idle');
    const control = await worker.locator('[data-view-id="prompt"]').isDisabled();
    ok('a recorded turn notification alone does not disable the idle composer', !control);
    await p.evaluate(() => __statusSet('waiting', true));
    await agree('permission waiting remains visible separately from the outstanding prompt', 'Waiting');
    await p.evaluate(() => __statusSet('stuck', false));
    await agree('failure remains visible separately from prompt completion', 'Stuck');
    await p.evaluate(() => {
      window.__heldStatusEvent = structuredClone(__statusInfos['status-worker']);
      delete window.__releaseStatusCatalog;
      window.__holdStatusCatalog = true;
      window.__catalogStatusPromise = dinahChats.refreshInventory();
    });
    await p.waitForFunction(() => typeof __releaseStatusCatalog === 'function');
    await p.evaluate(() => { for (let n = 1; n <= 12; n++) __statusSet('working', true, n); });
    await agree('the twelfth replacement publishes the current prompt', 'Working');
    await p.evaluate(() => { __emit('agent:session', __heldStatusEvent); __releaseStatusCatalog(); });
    await p.evaluate(() => __catalogStatusPromise);
    await t.settled();
    await agree('held event and catalog responses cannot restore the old attachment owner', 'Working');
    const held = (await sample()).held;
    ok('the authoritative epoch survives more replacements than the supplementary cache', held.epoch === '9007199254741005', JSON.stringify(held));
    await p.evaluate(() => __statusSet('idle', false));
    await agree('the current owner terminal response still clears Working', 'Idle');
    await p.evaluate(async () => { window.__omitStatusSaved = true; await dinahChats.refreshInventory(); });
    await t.settled();
    ok('settled directory membership removes a previously retained closed row', await p.locator('#sessions [data-session-row="status-saved"]').count() === 0);
    await t.shot('provider-prompt-status');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
