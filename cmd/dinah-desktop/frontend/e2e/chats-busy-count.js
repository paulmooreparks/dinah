// The Chats window's busy count (docs/design/notifications.md). The window
// gets data-win-count with the number of open chats, in every workspace, that
// have a turn in progress or any background task or subagent still running,
// and data-win-count-label="busy" for PUDL's accessible text. No busy chat
// removes data-win-count. A chat under Needs You with a task still running
// counts, an idle chat does not, a chat in a workspace the list does not show
// counts, a chat running in another window does not, and the value follows
// the engine's states as a turn ends. The attribute is written only when its
// value changes.
const { launch, PAGE } = require('./lib/page');
const path = require('node:path');
(async () => {
  const t = await launch({ goto: false, viewport: { width: 1440, height: 950 }, app: () => {
    const alpha = 'C:/Alpha', beta = 'C:/Beta';
    const chat = (id, cwd) => ({ sessionId: id, title: id, cwd, provider: 'codex', open: true, updatedAt: '2026-11-26T00:00:00Z' });
    const lists = { [alpha]: [chat('turn', alpha), chat('task', alpha), chat('asks', alpha), chat('quiet', alpha)], [beta]: [chat('far-turn', beta), chat('far-quiet', beta)] };
    const idle = () => ({ state: 'idle', why: 'No work in progress' });
    window.__execs = { turn: idle(), task: idle(), asks: idle(), quiet: idle(), 'far-turn': idle(), 'far-quiet': idle() };
    let version = 1;
    const snapshot = () => ({ stateGen: 'busy', stateVer: version,
      chats: Object.keys(__execs).map(id => ({ sessionId: id, bus: 'bus-' + id, life: 'open', window: false, exec: structuredClone(__execs[id]) }))
        .concat([{ sessionId: '', bus: 'bus-elsewhere', life: 'open', window: false, elsewhere: 'Running in another Dinah window' }]),
      groups: [] });
    // Sets some chats' execution states and sends the engine's next snapshot.
    window.__busy = changes => { Object.assign(__execs, changes); version++; __emit('agent:chatstate', snapshot()); };
    return { State: async () => ({ workspace: alpha, recent: [alpha, beta], workspaces: [alpha, beta] }),
      SavedChats: async () => ({ generation: 'busy-fixture', chats: Object.values(lists).flat() }),
      Sessions: async () => lists[alpha], SessionsAt: async ws => lists[ws] || [],
      OpenSessionAt: async (_, id) => Object.values(lists).flat().find(c => c.sessionId === id),
      ListChatCleanup: async () => ({rows:["wake", "unloaded", "unseen"].map(id => ({sessionId:id,title:"Restored " + id,workspace:alpha,provider:"codex"}))}),
      ChatStates: async () => snapshot() };
  } });
  const { page: p, ok } = t;
  const settle = async () => {
    await t.settled();
    await t.deadline('PUDL layout to settle', p.evaluate(() => pudlSettled()));
    await t.settled();
  };
  const read = () => p.evaluate(() => {
    const w = dinahHelpers.windowOf('chat-browser');
    return { has: w.hasAttribute('data-win-count'), count: w.getAttribute('data-win-count'), label: w.getAttribute('data-win-count-label'),
      rows: [...document.querySelectorAll('#sessions [data-session-row]')].map(r => r.dataset.sessionRow),
      stateOf: Object.fromEntries([...document.querySelectorAll('#sessions [data-session-row]')].map(r => [r.dataset.sessionRow, r.querySelector('.session-badge > :first-child').textContent])) };
  });
  // What PUDL draws for the count on the Chats window's tab, and where the
  // tab, its neighbours, its strip and the window's panel are, so that the
  // badge can be checked to widen the tab and move nothing else.
  const drawn = () => p.evaluate(() => {
    const tab = document.querySelector('[data-dock-key="chat-browser"], .win-bar [data-win-tab="chat-browser"]');
    const box = n => { const r = n.getBoundingClientRect(); return { x: r.x, y: r.y, w: r.width, h: r.height }; };
    const badge = tab && tab.querySelector('.win-item-count');
    const strip = tab && tab.parentElement;
    const panel = document.getElementById(tab && tab.getAttribute('aria-controls'));
    return { found: !!tab,
      badge: badge ? { hidden: badge.hidden, shown: badge.getClientRects().length > 0, text: badge.textContent,
        tone: ['warn', 'danger', 'positive', 'accent'].filter(c => badge.classList.contains(c)), w: box(badge).w } : null,
      label: tab ? tab.getAttribute('aria-label') : '', title: tab ? tab.getAttribute('title') : '',
      tab: tab ? box(tab) : null, strip: strip ? box(strip) : null, panel: panel ? box(panel) : null,
      before: tab ? [...strip.children].slice(0, [...strip.children].indexOf(tab)).map(box) : [],
      after: tab ? [...strip.children].slice([...strip.children].indexOf(tab) + 1).map(box) : [],
      bar: (() => { const b = document.querySelector('.win-bar'); return b ? box(b) : null; })() };
  });
  const same = (a, b) => Math.abs(a - b) < 0.5;
  const exec = (state, more) => Object.assign({ state, why: state }, more || {});
  const step = async (changes, want) => {
    await p.evaluate(c => __busy(c), changes);
    await p.waitForFunction(n => { const w = dinahHelpers.windowOf('chat-browser'); return n ? w.getAttribute('data-win-count') === n : !w.hasAttribute('data-win-count'); }, want, { timeout: 30000 }).catch(() => {});
    await settle();
    return read();
  };
  try {
    await t.context.addInitScript({ path: path.resolve(__dirname, '../pudl/pudl-settle.js') });
    await p.goto(PAGE); await t.waitReady();
    // A chat busy before the window opens is counted as it opens.
    await p.evaluate(() => { if (dinahHelpers.windowOf('chat-browser')) pudlWindows.close('chat-browser'); });
    await p.evaluate(() => __busy({ turn: { state: 'working', why: 'working' } }));
    await settle();
    const closedFirst = await p.evaluate(() => !dinahHelpers.windowOf('chat-browser'));
    await p.evaluate(() => dinahWorkbench.open('chat-browser'));
    await p.waitForFunction(() => dinahHelpers.windowOf('chat-browser') && dinahHelpers.windowOf('chat-browser').getAttribute('data-win-count') === '1', null, { timeout: 30000 }).catch(() => {});
    ok('a chat busy before the window opens is counted when it opens', closedFirst && await p.evaluate(() => dinahHelpers.windowOf('chat-browser').getAttribute('data-win-count')) === '1', JSON.stringify({ closedFirst }));
    await p.evaluate(() => __busy({ turn: { state: 'idle', why: 'No work in progress' } }));
    await p.selectOption('#chat-scope', 'current');
    await p.waitForFunction(() => document.querySelectorAll('#sessions [data-session-row]').length === 4);
    // Counts every write of the attribute from here on.
    await p.evaluate(() => {
      window.__countWrites = [];
      new MutationObserver(records => records.forEach(r => __countWrites.push(r.target.getAttribute('data-win-count'))))
        .observe(dinahHelpers.windowOf('chat-browser'), { attributes: true, attributeFilter: ['data-win-count'] });
    });
    let s = await step({}, null);
    ok('no busy chat: the window has no count, and the label says busy', !s.has && s.label === 'busy', JSON.stringify(s));
    const idleTab = await drawn();
    // Compare the final idle width with the same dock selection. Keep the
    // original Chats-selected baseline for the badge and motion checks.
    await p.evaluate(() => dinahWorkbench.open('needs-you'));
    await settle();
    const notificationsIdleTab = await drawn();
    const selection = await p.evaluate(() => {
      const selected = document.querySelector('[data-dock-key="needs-you"]');
      const tabs = [...selected.closest('.win-dock-tablist').querySelectorAll('[role="tab"]')];
      return tabs.map(tab => ({ key: tab.dataset.dockKey, selected: tab.getAttribute('aria-selected') === 'true',
        folded: tab.hasAttribute('data-dock-label-folded'), titleShown: getComputedStyle(tab.querySelector('.win-item-title')).display !== 'none' }));
    });
    ok('opening Notifications keeps its selected label full and folds the unselected labels',
      selection.some(tab => tab.key === 'needs-you' && tab.selected && !tab.folded && tab.titleShown)
      && selection.filter(tab => tab.key !== 'needs-you').every(tab => !tab.selected && tab.folded && !tab.titleShown), JSON.stringify(selection));
    await p.evaluate(() => dinahWorkbench.open('chat-browser'));
    await settle();
    ok('no busy chat: the Chats tab draws no badge and its name says nothing busy',
      idleTab.found && (!idleTab.badge || (idleTab.badge.hidden && !idleTab.badge.shown && idleTab.badge.text === '')) && !/busy/.test(idleTab.label), JSON.stringify(idleTab));

    s = await step({ turn: exec('working') }, '1');
    ok('a chat in a turn counts', s.count === '1', JSON.stringify(s));
    const busyTab = await drawn();
    ok('a busy chat: the Chats tab draws a neutral badge with the count',
      busyTab.badge && !busyTab.badge.hidden && busyTab.badge.shown && busyTab.badge.text === '1' && busyTab.badge.tone.length === 0, JSON.stringify(busyTab.badge));
    ok('a busy chat: the tab\'s name and tooltip say 1 busy', /, 1 busy\b/.test(busyTab.label) && /1 busy\b/.test(busyTab.title), JSON.stringify({ label: busyTab.label, title: busyTab.title }));
    const grew = busyTab.tab.w - idleTab.tab.w;
    ok('the badge widens the tab and changes nothing else in the tab\'s place', grew > 0 && same(busyTab.tab.x, idleTab.tab.x) && same(busyTab.tab.y, idleTab.tab.y) && same(busyTab.tab.h, idleTab.tab.h),
      JSON.stringify({ idle: idleTab.tab, busy: busyTab.tab }));
    ok('the strip, the tabs before it and the Chats panel do not move', same(busyTab.strip.y, idleTab.strip.y) && same(busyTab.strip.h, idleTab.strip.h)
      && busyTab.before.length === idleTab.before.length && busyTab.before.every((b, i) => same(b.x, idleTab.before[i].x) && same(b.y, idleTab.before[i].y) && same(b.w, idleTab.before[i].w) && same(b.h, idleTab.before[i].h))
      && busyTab.panel && idleTab.panel && ['x', 'y', 'w', 'h'].every(k => same(busyTab.panel[k], idleTab.panel[k])),
      JSON.stringify({ idle: { strip: idleTab.strip, panel: idleTab.panel }, busy: { strip: busyTab.strip, panel: busyTab.panel } }));
    ok('the tabs after it move along by the widening alone', busyTab.after.length === idleTab.after.length
      && busyTab.after.every((b, i) => same(b.y, idleTab.after[i].y) && same(b.w, idleTab.after[i].w) && same(b.h, idleTab.after[i].h) && (same(b.x - idleTab.after[i].x, grew) || same(b.x, idleTab.after[i].x))),
      JSON.stringify({ grew, idle: idleTab.after, busy: busyTab.after }));
    ok('the taskbar does not move or change height', (!busyTab.bar && !idleTab.bar) || ['x', 'y', 'w', 'h'].every(k => same(busyTab.bar[k], idleTab.bar[k])), JSON.stringify({ idle: idleTab.bar, busy: busyTab.bar }));

    s = await step({ task: exec('background', { tasks: 1 }) }, '2');
    ok('a chat with only a background task counts', s.count === '2', JSON.stringify(s));

    s = await step({ asks: exec('waiting', { subagents: 1 }) }, '3');
    ok('a Needs You chat with a subagent still running counts', s.count === '3' && s.stateOf.asks === 'Waiting', JSON.stringify(s));
    s = await step({ asks: exec('waiting', { tasks: 1 }) }, '3');
    ok('a Needs You chat with a background task counts', s.count === '3' && s.stateOf.asks === 'Waiting', JSON.stringify(s));
    s = await step({ asks: exec('waiting') }, '2');
    ok('a Needs You chat with nothing running does not count', s.count === '2', JSON.stringify(s));
    s = await step({ asks: exec('stuck', { tasks: 2 }) }, '3');
    ok('a stuck chat with tasks still running counts once', s.count === '3', JSON.stringify(s));

    s = await step({ quiet: exec('idle') }, '3');
    ok('an idle chat does not count', s.count === '3' && s.stateOf.quiet === 'Idle', JSON.stringify(s));

    s = await step({ 'far-turn': exec('working', { tasks: 1 }) }, '4');
    ok('a chat in another workspace counts while the list shows one workspace', s.count === '4' && !s.rows.includes('far-turn'), JSON.stringify(s));
    ok('a chat running in another window is not counted', s.count === '4', JSON.stringify(s));

    s = await step({ turn: exec('idle') }, '3');
    ok('the count drops when a turn ends', s.count === '3', JSON.stringify(s));
    s = await step({ 'far-turn': exec('background', { tasks: 1 }) }, '3');
    ok('a turn ending with a task still running leaves the chat counted', s.count === '3', JSON.stringify(s));

    await p.selectOption('#chat-scope', 'all');
    await p.waitForFunction(() => document.querySelectorAll('#sessions [data-session-row]').length === 6);
    s = await read();
    ok('changing the list to every workspace leaves the count as it was', s.count === '3', JSON.stringify(s));

    const before = await p.evaluate(() => __countWrites.length);
    await step({ quiet: exec('idle'), 'far-quiet': exec('idle') }, '3');
    await p.evaluate(() => dinahWorkbench.open('needs-you'));
    await settle();
    const after = await p.evaluate(() => __countWrites.length);
    ok('a snapshot or window change that leaves the count alone writes nothing', after === before, JSON.stringify({ before, after }));

    s = await step({ task: exec('idle'), asks: exec('idle'), 'far-turn': exec('idle') }, null);
    ok('the last busy chat going idle removes the count', !s.has && s.label === 'busy', JSON.stringify(s));
    const quietTab = await drawn();
    ok('with the count removed the badge is gone and the tab is its old width', quietTab.badge && quietTab.badge.hidden && !quietTab.badge.shown && !/busy/.test(quietTab.label) && same(quietTab.tab.w, notificationsIdleTab.tab.w),
      JSON.stringify({ badge: quietTab.badge, w: quietTab.tab.w, was: notificationsIdleTab.tab.w }));
    const writes = await p.evaluate(() => __countWrites);
    ok('each write changed the value', writes.every((v, i) => i === 0 || v !== writes[i - 1]), JSON.stringify(writes));
    await t.shot('chats-busy-count');
    // The host publishes fresh per-session information before the coalesced
    // global snapshot. Both surfaces must use the current session projection.
    await p.evaluate(() => dinahWorkbench.open('chat-browser'));
    await p.mouse.move(1, 1);
    await settle();
    const ids = ['turn', 'task', 'asks', 'far-turn'];
    await step(Object.fromEntries(ids.map(id => [id, exec('working')])), '4');
    await p.waitForFunction(() => document.querySelectorAll('#sessions [data-session-row] .session-badge > :first-child[data-state="working"]').length === 4);
    const observe = async name => {
      const state = await read(), tab = await drawn();
      const working = Object.entries(state.stateOf).filter(([, group]) => ['Working','Background'].includes(group)).map(([id]) => id).sort();
      const result = { name, count: state.count, badge: tab.badge && !tab.badge.hidden ? tab.badge.text : null, working, states: state.stateOf };
      console.log('OBSERVATION', JSON.stringify(result));
      await t.shot(name);
      return result;
    };
    let observed = await observe('all-four-working');
    ok('four working chats are shown and counted', observed.badge === '4' && observed.working.length === 4);
    const sessionState = async (id, version, state, badge, more = {}, extra = {}) => {
      await p.evaluate(({ id, version, state, more, extra }) => {
        __emit('agent:session', { sessionId: id, stateGen: 'session-observation-' + id, stateEpoch: '1', stateVer: version,
          open: true, working: state === 'working', chatState: { life: 'open', window: true, exec: { state, why: state, ...more } }, ...extra });
      }, { id, version, state, more, extra });
      await p.waitForFunction(({ id, badge }) => { const row = document.querySelector('#sessions [data-session-row="' + id + '"]'); return badge ? row?.querySelector('.session-badge > :first-child')?.textContent === badge : !row; }, { id, badge });
      await settle();
    };
    // Sample each animation frame, without waiting for either surface to settle.
    const frames = await p.evaluate(async () => {
      const sample = () => {
        const tab = document.querySelector('[data-dock-key="chat-browser"], .win-bar [data-win-tab="chat-browser"]');
        const badge = tab && tab.querySelector('.win-item-count');
        return { count: badge && !badge.hidden ? Number(badge.textContent) : 0,
          rows: document.querySelectorAll('#sessions [data-session-row] .session-badge > :first-child[data-state="working"]').length };
      };
      const result = [sample()];
      await new Promise(resolve => {
        function frame() { result.push(sample()); if (result.length < 8) requestAnimationFrame(frame); else resolve(); }
        requestAnimationFrame(frame);
        __emit('agent:session', {sessionId:'turn',stateGen:'session-observation-turn',stateEpoch:'1',stateVer:1,open:true,working:false,chatState:{life:'open',window:true,exec:{state:'idle',why:'idle'}}});
      });
      return result;
    });
    console.log('FRAME OBSERVATIONS', JSON.stringify(frames));
    ok('each rendered finish frame agrees between badge and all-scope Working rows', frames.every(f => f.count === f.rows) && frames[0].count === 4 && frames.at(-1).count === 3, JSON.stringify(frames));
    await sessionState('turn', 1, 'idle', 'Idle');
    observed = await observe('session-end-before-aggregate');
    ok('a finished session drops the global badge before the delayed aggregate', observed.badge === '3' && observed.working.length === 3, JSON.stringify(observed));
    await p.evaluate(() => pudlWindows.close('chat-browser'));
    await p.evaluate(() => __emit('agent:session', {sessionId:'turn',stateGen:'session-observation-turn',stateEpoch:'1',stateVer:2,open:true,working:true,chatState:{life:'open',window:true,exec:{state:'working',why:'working'}}}));
    await settle();
    await p.evaluate(() => dinahWorkbench.open('chat-browser'));
    await settle();
    observed = await observe('hidden-start-revealed');
    ok('a hidden pane reveals the current rows and badge together', observed.badge === '4' && observed.working.length === 4, JSON.stringify(observed));
    await sessionState('turn', 3, 'idle', 'Idle');
    // A newer aggregate publication number is not a newer session observation.
    await p.evaluate(() => __busy({turn:{state:'working',why:'working'}}));
    await settle();
    observed = await observe('late-global-working');
    ok('a delayed aggregate cannot resurrect the finished session', observed.badge === '3' && observed.working.length === 3, JSON.stringify(observed));
    await step({turn:exec('idle')}, '3');
    observed = await observe('aggregate-caught-up');
    ok('the matching aggregate leaves the count and rows unchanged', observed.badge === '3' && observed.working.length === 3, JSON.stringify(observed));
    await sessionState('turn', 4, 'working', 'Working');
    observed = await observe('session-start-before-aggregate');
    ok('a newly working session counts before aggregate publication', observed.badge === '4' && observed.working.length === 4, JSON.stringify(observed));
    await step({turn:exec('working')}, '4');
    await sessionState('turn', 5, 'waiting', 'Waiting', { tasks: 1 });
    observed = await observe('waiting-with-background');
    ok('waiting with a background task remains globally busy while its row says Waiting', observed.badge === '4' && observed.working.length === 3 && observed.states.turn === 'Waiting', JSON.stringify(observed));
    await sessionState('turn', 6, 'waiting', 'Waiting');
    observed = await observe('waiting-without-background');
    ok('waiting without running work drops the count independently of aggregate', observed.badge === '3' && observed.working.length === 3, JSON.stringify(observed));
    await p.locator('#chat-filter').fill('far-turn');
    await p.mouse.move(1, 1);
    await settle();
    observed = await observe('filtered-working');
    ok('search filters rows but leaves the global count', observed.badge === '3' && observed.working.length === 1 && observed.working[0] === 'far-turn', JSON.stringify(observed));
    await p.locator('#chat-filter').fill('');
    await p.mouse.move(1, 1);
    await settle();
    await sessionState('wake', 1, 'working', 'Working', {}, { cwd: 'C:/Alpha', title: 'Wake fixture', provider: 'codex' });
    observed = await observe('wake-before-aggregate');
    ok('a newly opened local chat counts before its first aggregate entry', observed.badge === '4' && observed.working.includes('wake'), JSON.stringify(observed));
    await step({wake:exec('working')}, '4');
    observed = await observe('wake-deduplicated');
    ok('a matching aggregate entry does not count the new chat twice', observed.badge === '4' && observed.working.length === 4, JSON.stringify(observed));
    await sessionState('wake', 2, 'idle', null, {}, {open: false, chatState: {life:'closed'}});
    observed = await observe('closed-before-aggregate');
    ok('an explicit close removes the chat from busy count immediately', observed.badge === '3' && !observed.working.includes('wake'), JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'wake',stateGen:'session-observation-wake',stateEpoch:'1',stateVer:1,open:true,working:true,chatState:{life:'open',window:true,exec:{state:'working',why:'working'}}}));
    await settle();
    observed = await observe('stale-session-after-close');
    ok('a rejected older session observation cannot resurrect busy state', observed.badge === '3' && !observed.working.includes('wake'), JSON.stringify(observed));
    await p.evaluate(() => __emit('chat:removed', {sessionId:'wake',retiredThroughEpoch:'1'}));
    await settle();
    observed = await observe('removed-before-aggregate');
    ok('deleting the closed chat cannot resurrect its stale aggregate busy entry', observed.badge === '3' && !Object.hasOwn(observed.states,'wake'), JSON.stringify(observed));
    await p.evaluate(() => __busy({wake:{state:'working',why:'working'}}));
    await settle();
    observed = await observe('removed-stale-aggregate');
    ok('a delayed aggregate containing a removed chat remains suppressed', observed.badge === '3', JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'wake',stateGen:'session-observation-wake',stateEpoch:'1',stateVer:1,open:true,working:true,chatState:{life:'open',window:true,exec:{state:'working',why:'working'}}}));
    await settle();
    ok('a late session event cannot recreate a deleted chat record', await p.evaluate(() => dinahChats.ref('wake') === null));
    await p.evaluate(() => { delete __execs.wake; __busy({}); });
    await settle();
    observed = await observe('removed-aggregate-caught-up');
    ok('aggregate omission of removed chat retains the correct count', observed.badge === '3', JSON.stringify(observed));
    await p.evaluate(() => __emit('chat:restored', {sessionId:'wake',retiredThroughEpoch:'1'}));
    await p.waitForFunction(() => dinahChats.ref('wake') && document.querySelector('#sessions [data-session-row="wake"]'));
    await settle();
    observed = await observe('explicit-restore');
    ok('explicit restoration returns the chat closed without changing unrelated busy chats', observed.badge === '3' && observed.states.wake === 'Closed', JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'wake',stateGen:'session-observation-wake',stateEpoch:'1',stateVer:1,open:true,working:true,chatState:{life:'open',window:true,exec:{state:'working',why:'working'}}}));
    await settle();
    observed = await observe('restore-rejects-old-owner');
    ok('restored chat rejects the old owner', observed.badge === '3' && observed.states.wake === 'Closed', JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'wake',stateGen:'session-observation-wake',stateEpoch:'1',stateVer:3,open:true,working:true,chatState:{life:'open',window:true,exec:{state:'working',why:'working'}}}));
    await settle();
    observed = await observe('restore-rejects-unseen-old-version');
    ok('restored chat rejects an unseen higher version from its removed owner', observed.badge === '3' && observed.states.wake === 'Closed', JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'wake',stateGen:'new-wake',stateEpoch:'2',stateVer:1,open:true,working:true,chatState:{life:'open',window:true,exec:{state:'working',why:'working'}}}));
    await settle();
    observed = await observe('restored-new-owner');
    ok('a new owner can work after restore', observed.badge === '4' && observed.working.includes('wake'), JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'wake',stateGen:'session-observation-wake',stateEpoch:'1',stateVer:4,open:false,working:false,chatState:{life:'closed'}}));
    await settle();
    observed = await observe('new-owner-rejects-unseen-old-version');
    ok('reopened chat rejects a higher version from the removed owner', observed.badge === '4' && observed.working.includes('wake'), JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'wake',stateGen:'new-wake',stateEpoch:'2',stateVer:2,open:false,working:false,chatState:{life:'closed'}}));
    await settle();
    await p.evaluate(() => __busy({unloaded:{state:'working',why:'working'}}));
    await settle();
    observed = await observe('aggregate-only-local');
    ok('an aggregate-only local busy chat counts before its directory row is loaded', observed.badge === '4' && !Object.hasOwn(observed.states,'unloaded'), JSON.stringify(observed));
    await p.evaluate(() => {
      __busy({unseen:{state:'working',why:'working'}});
      __emit('chat:removed', {sessionId:'unloaded',retiredThroughEpoch:'9007199254740993'});
      __emit('chat:removed', {sessionId:'unseen',retiredThroughEpoch:'9007199254740993'});
      __emit('agent:session', {sessionId:'unloaded',stateGen:'old-unloaded',stateEpoch:'9007199254740992',stateVer:2,open:true,working:true,chatState:{life:'open',exec:{state:'working'}}});
      delete __execs.unloaded; delete __execs.unseen; __busy({});
    });
    await settle();
    ok('aggregate-only removals leave no session records even after a delayed update', await p.evaluate(() => dinahChats.ref('unloaded') === null && dinahChats.ref('unseen') === null));
    await p.evaluate(() => {
      // An unstamped direct response may not lift the removal fence.
      dinahChats.restore({sessionId:'unseen',title:'Unseen',workspace:'C:/Alpha',provider:'codex'});
      __emit('chat:restored',{sessionId:'unloaded',retiredThroughEpoch:'9007199254740993'});
      __emit('chat:restored',{sessionId:'unseen',retiredThroughEpoch:'9007199254740993'});
    });
    await p.waitForFunction(() => ['unloaded','unseen'].every(id => document.querySelector('#sessions [data-session-row="'+id+'"]')));
    await settle();
    await p.evaluate(() => {
      __emit('agent:session',{sessionId:'unloaded',stateGen:'old-unloaded',stateEpoch:'9007199254740992',stateVer:3,open:true,working:true,chatState:{life:'open',exec:{state:'working'}}});
      __emit('agent:session',{sessionId:'unseen',stateGen:'old-unseen',stateEpoch:'9007199254740993',stateVer:1,open:true,working:true,chatState:{life:'open',exec:{state:'working'}}});
    });
    await settle();
    observed = await observe('aggregate-only-restore-old-owners');
    ok('aggregate-only restored chats reject owner epochs below and equal to the host cutoff even if first seen after restore', observed.badge === '3' && observed.states.unloaded === 'Closed' && observed.states.unseen === 'Closed', JSON.stringify(observed));
    await p.evaluate(() => {
      __emit('agent:session',{sessionId:'unseen',stateGen:'new-unseen',stateEpoch:'9007199254740994',stateVer:1,open:true,working:true,chatState:{life:'open',exec:{state:'working'}}});
      __emit('chat:removed',{sessionId:'unseen',retiredThroughEpoch:'9007199254740993'});
      __emit('chat:restored',{sessionId:'unseen',retiredThroughEpoch:'9007199254740993'});
    });
    await settle();
    observed = await observe('aggregate-only-restore-new-owner');
    ok('owner above the cutoff works and duplicate lifecycle callbacks preserve it', observed.badge === '4' && observed.working.includes('unseen'), JSON.stringify(observed));
    await p.evaluate(() => {
      __emit('agent:session',{sessionId:'unseen',stateGen:'old-unseen',stateEpoch:'9007199254740993',stateVer:999,open:false,working:false,chatState:{life:'closed'}});
    });
    await settle();
    ok('late old owner cannot close the new owner', (await read()).stateOf.unseen === 'Working');
    await p.evaluate(() => __emit('agent:session',{sessionId:'unseen',stateGen:'new-unseen',stateEpoch:'9007199254740994',stateVer:2,open:false,working:false,chatState:{life:'closed'}}));
    await settle();
    await sessionState('task', 1, 'background', 'Background', { subagents: 1 });
    observed = await observe('session-background-after-turn');
    ok('background work remains in Working and in the global count without a turn', observed.badge === '3' && observed.working.includes('task'), JSON.stringify(observed));
    await sessionState('task', 2, 'idle', 'Idle');
    observed = await observe('background-finished-before-aggregate');
    ok('the last background task finishing drops its busy count immediately', observed.badge === '2' && !observed.working.includes('task'), JSON.stringify(observed));
    await sessionState('far-turn', 1, 'idle', 'Retired', {}, {open: false, chatState: {life:'retired'}});
    observed = await observe('retired-before-aggregate');
    ok('an explicit retired state is not counted even when the aggregate is old', observed.badge === '1' && !observed.working.includes('far-turn'), JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'far-turn',stateGen:'replacement-far-turn',stateEpoch:'2',stateVer:1,open:true,working:true,chatState:{life:'open',window:true,exec:{state:'working',why:'working'}}}));
    await p.waitForFunction(() => document.querySelector('#sessions [data-session-row="far-turn"]').querySelector('.session-badge > :first-child').textContent === 'Working');
    await settle();
    observed = await observe('replacement-epoch-working');
    ok('a replacement session epoch counts its current work', observed.badge === '2' && observed.working.includes('far-turn'), JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'far-turn',stateGen:'session-observation-far-turn',stateEpoch:'1',stateVer:2,open:false,working:false,chatState:{life:'retired'}}));
    await settle();
    observed = await observe('replacement-rejects-old-epoch');
    ok('a late old session epoch cannot retire the new owner', observed.badge === '2' && observed.working.includes('far-turn'), JSON.stringify(observed));
    await p.evaluate(() => __emit('agent:session', {sessionId:'task',stateGen:'session-observation-task',stateEpoch:'1',stateVer:3,open:true,working:false}));
    await p.waitForFunction(() => document.querySelector('#sessions [data-session-row="task"]').querySelector('.session-badge > :first-child').textContent === 'Working');
    await settle();
    observed = await observe('session-without-projection');
    ok('a session with no explicit projection uses the same aggregate fallback as its row', observed.badge === '3' && observed.working.includes('task'), JSON.stringify(observed));



  } finally { await t.close(); }
})().catch(e => { console.error(e); process.exitCode = 1; });
