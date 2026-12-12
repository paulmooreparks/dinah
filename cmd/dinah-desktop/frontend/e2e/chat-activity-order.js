const { launch, OUT } = require('./lib/page');
const fs = require('fs');
const path = require('path');

// Use a real App capture and its directory/bridge payloads. Generate the
// receipt with go test ./cmd/dinah-desktop -run '^TestChatActivityBrowserFixture$' -count=1 -v.
(async () => {
  const line = fs.readFileSync(process.argv[4], 'utf8').split(/\r?\n/).find(line => line.startsWith('CHAT_ACTIVITY_FIXTURE '));
  const fixture = JSON.parse(line.slice('CHAT_ACTIVITY_FIXTURE '.length));
  const t = await launch({ args: fixture, app: fixture => {
    const cwd = 'C:/Alpha';
    let current = fixture.before;
    window.__applyActivity = index => {
      const change = fixture.changes[index];
      current = change.directory;
      for (const event of change.events) __emit(event.name, event.data);
    };
    window.__fixtureOpened = [];
    return {
      State: async () => ({ workspace: cwd, recent: [cwd, 'C:/Beta'], workspaces: [cwd, 'C:/Beta'] }),
      ReadChatDirectory: async ({ workspace, filter }) => filter ? workspace ? current : fixture.all : fixture.initial,
      Sessions: async () => [],
      SessionsAt: async () => [],
      ResolveSessionContinuation: async id => { __fixtureOpened.push(id); return id; },
      OpenSessionAt: async (_, id) => current.chats.find(row => row.sessionId === id),
    };
  } });
  const p = t.page;
  const rows = p.locator('#sessions [data-session-row]');
  const order = () => rows.evaluateAll(nodes => nodes.map(node => node.dataset.sessionRow));
  const evidence = {};
  try {
    await p.evaluate(() => dinahWorkbench.open('chat-browser'));
    await p.fill('#chat-filter', 'Project');
    await p.waitForFunction(() => document.querySelectorAll('#sessions [data-session-row]').length === 30);
    await p.mouse.move(1, 1);
    const initial = await order();
    evidence.initial = initial;
    t.ok('the workspace and title filter retain eligible open and closed chats', ['old','closed-new','waiting','working'].every(id => initial.includes(id)) &&
      !initial.includes('other-workspace') && !initial.includes('other-title'), initial);
    t.ok('the initial order interleaves statuses and retains equal-date ID ties', initial.slice(0, 6).join() === 'closed-new,waiting,working,tie-a,tie-b,old', initial.slice(0, 6));
    await p.selectOption('#chat-scope', 'all');
    await p.locator('#sessions [data-session-row="other-workspace"]').waitFor();
    t.ok('All Open Workspaces retains directory scope and still filters by title', (await order()).includes('other-workspace') &&
      !(await order()).includes('other-title'));
    await p.selectOption('#chat-scope', 'current');
    await p.locator('#sessions [data-session-row="other-workspace"]').waitFor({ state: 'detached' });
    await t.shot('chats-before-append');
    const close = async () => {
      await p.evaluate(() => pudlWindows.close('chat-browser'));
      await p.locator('#chat-filter').waitFor({ state: 'hidden' });
    };
    const reopen = async () => {
      await p.evaluate(() => dinahWorkbench.open('chat-browser'));
      await p.locator('#chat-filter').waitFor();
    };
    const firstIs = (id, timeout = 4000) => p.waitForFunction(id =>
      document.querySelector('#sessions [data-session-row]')?.dataset.sessionRow === id, id, { timeout });
    await close();
    await reopen();
    await p.evaluate(() => {
      const row = document.querySelector('#sessions [data-session-row="old"]');
      window.__oldActivityRow = row;
      let scroller = row.parentElement;
      while (scroller.scrollHeight <= scroller.clientHeight) scroller = scroller.parentElement;
      scroller.scrollTop = 70;
      window.__activityScroller = scroller;
      row.querySelector('a[data-session]').focus({ preventScroll: true });
      window.__beforeChatScroll = scroller.scrollTop;
      window.__chatFirstChanges = [];
      const host = document.querySelector('#sessions');
      let first = host.querySelector('[data-session-row]').dataset.sessionRow;
      const observer = new MutationObserver(() => {
        const next = host.querySelector('[data-session-row]')?.dataset.sessionRow;
        if (next !== first) __chatFirstChanges.push(first = next);
      });
      observer.observe(host, { childList: true });
    });
    await p.locator('#sessions [data-session-row="old"] a[data-session]').hover();
    const started = await p.evaluate(() => {
      __beforeChatScroll = __activityScroller.scrollTop;
      __applyActivity(0);
      return performance.now();
    });
    await p.waitForTimeout(150);
    await p.evaluate(() => __applyActivity(1));
    await p.waitForTimeout(150);
    await p.evaluate(() => __applyActivity(2));
    await p.waitForTimeout(350);
    evidence.duringBurst = await order();
    t.ok('a burst keeps the rendered positions until the refresh', evidence.duringBurst.join() === initial.join(), evidence.duringBurst.slice(0, 6));
    await firstIs('old').catch(() => {});
    evidence.refreshAfterMS = await p.evaluate(started => performance.now() - started, started);
    evidence.after = await order();
    const old = fixture.changes[2];
    evidence.canonical = old.canonical;
    evidence.live = old.directory.chats.find(row => row.sessionId === 'old').updatedAt;
    t.ok('the real append reaches the live directory row', evidence.live === evidence.canonical, JSON.stringify({ canonical: evidence.canonical, live: evidence.live }));
    evidence.burstFirstChanges = await p.evaluate(() => __chatFirstChanges.slice());
    t.ok('the open pane moves only the latest activity to first during hover', evidence.after[0] === 'old' &&
      evidence.burstFirstChanges.join() === 'old', JSON.stringify(evidence.burstFirstChanges));
    const continuity = await p.evaluate(() => {
      const row = document.querySelector('#sessions [data-session-row="old"]');
      return { same: row === window.__oldActivityRow, focus: row.contains(document.activeElement), before: __beforeChatScroll, after: __activityScroller.scrollTop };
    });
    evidence.continuity = continuity;
    t.ok('the row, its keyboard focus and nonzero scroll survive the reorder', continuity.same && continuity.focus && continuity.before > 0 && continuity.before === continuity.after, JSON.stringify(continuity));
    await p.evaluate(() => { __activityScroller.scrollTop = 0; });
    await t.shot('chats-after-append');

    const oldLink = p.locator('#sessions [data-session-row="old"] a[data-session]');
    const box = await oldLink.boundingBox();
    await p.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await p.evaluate(() => {
      window.__chatClick = [];
      document.querySelector('#sessions').addEventListener('click', event => {
        const anchor = event.target.closest('a[data-session]');
        if (anchor) __chatClick.push([anchor.dataset.session, document.querySelector('#sessions [data-session-row]').dataset.sessionRow]);
      }, true);
      document.querySelector('#sessions').addEventListener('pointerdown', event => { window.__chatPointerId = event.pointerId; }, true);
    });
    await p.mouse.down();
    await p.evaluate(() => __applyActivity(3));
    await p.waitForTimeout(2200);
    evidence.pressed = await order();
    t.ok('a press pins the original row beyond the due refresh', evidence.pressed[0] === 'old' && await oldLink.evaluate(link => link === __oldActivityRow.querySelector('a')), evidence.pressed.slice(0, 4));
    await p.mouse.up();
    await p.waitForFunction(() => pudlWindows.state().open.includes(
      dinahWorkbench.key({ kind: 'chat-session', workspace: 'C:/Alpha', path: 'old' })));
    evidence.clicked = await p.evaluate(() => ({ clicks: __chatClick.slice(), resolved: [...new Set(__fixtureOpened)] }));
    t.ok('the click opens the original row before the pending order applies', JSON.stringify(evidence.clicked.clicks) === '[["old","old"]]' &&
      evidence.clicked.resolved.join() === 'old', JSON.stringify(evidence.clicked));
    await firstIs('working').catch(() => {});
    t.ok('click dispatch releases the pending reorder', (await order())[0] === 'working');
    await p.evaluate(() => dinahWorkbench.open('chat-browser'));

    const workingLink = p.locator('#sessions [data-session-row="working"] a[data-session]');
    const workingBox = await workingLink.boundingBox();
    await p.mouse.move(workingBox.x + workingBox.width / 2, workingBox.y + workingBox.height / 2);
    await p.mouse.down();
    await p.evaluate(() => __applyActivity(4));
    await p.waitForTimeout(2200);
    t.ok('the next press also keeps the old first row at the refresh boundary', (await order())[0] === 'working');
    await p.evaluate(() => document.dispatchEvent(new PointerEvent('pointercancel', { pointerId: __chatPointerId, bubbles: true })));
    await p.mouse.move(1, 1);
    await p.mouse.up();
    await firstIs('waiting').catch(() => {});
    t.ok('pointer cancellation releases the reorder without opening a chat', (await order())[0] === 'waiting' &&
      await p.evaluate(() => __chatClick.length === 1 && __fixtureOpened.every(id => id === 'old')));

    await close();
    await p.evaluate(() => __applyActivity(5));
    await reopen();
    evidence.reopened = await order();
    t.ok('reopening immediately shows activity received while the pane was closed', evidence.reopened[0] === 'old', evidence.reopened.slice(0, 6));
    await t.shot('chats-after-reopen');
  } finally {
    fs.mkdirSync(OUT, { recursive: true });
    fs.writeFileSync(path.join(OUT, 'chats-activity.json'), JSON.stringify(evidence, null, 2));
    await t.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
