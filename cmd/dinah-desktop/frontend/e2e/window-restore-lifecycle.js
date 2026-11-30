// Run only on the nominated preparation candidate and the published adoption.
// This fixture exercises restore through the public address route.
const { launch } = require('./lib/page');

(async () => {
  const t = await launch();
  const p = t.page;
  try {
    await p.evaluate(async () => {
      dinahWorkbench.register('restore-lifecycle-fixture', {
        title: 'Restore lifecycle fixture', glyph: 'comments',
        applet: { id: 'restore-lifecycle-fixture', title: 'Fixture', workspace: false },
        init: root => { root.textContent = 'Invented retained content'; return { destroy() {} }; }
      });
      window.__restoreKeys = [];
      for (const path of ['close', 'minimize', 'keep']) {
        __restoreKeys.push(await dinahWorkbench.open({ kind: 'restore-lifecycle-fixture', path }));
      }
      window.__restoreAddress = location.href;
    });
    await t.settled();
    await p.evaluate(() => {
      __restoreKeys.forEach(key => pudlWindows.close(key));
      window.__restoreEvents = [];
      document.addEventListener('pudl:window-open', event => {
        const key = event.target.dataset.win;
        if (!__restoreKeys.includes(key)) return;
        __restoreEvents.push({ key, allAttached: __restoreKeys.every(id =>
          [...document.querySelectorAll('[data-win-layer] > .win')].some(win => win.dataset.win === id)) });
        if (key === __restoreKeys[0]) pudlWindows.close(key);
        if (key === __restoreKeys[1]) pudlWindows.minimize(key);
      });
      history.pushState(null, '', __restoreAddress);
      dispatchEvent(new PopStateEvent('popstate'));
    });
    await p.waitForFunction(() => __restoreEvents.length >= 3);
    await t.settled();
    const result = await p.evaluate(() => {
      const state = pudlWindows.state();
      const find = key => [...document.querySelectorAll('[data-win-layer] > .win')].find(win => win.dataset.win === key);
      const minimized = find(__restoreKeys[1]);
      const kept = find(__restoreKeys[2]);
      const announced = dinahHelpers.windowState();
      return { events: __restoreEvents, closeStayedClosed: !state.open.includes(__restoreKeys[0]),
        announcedMatches: JSON.stringify([announced.open, announced.top, announced.min]) === JSON.stringify([state.open, state.top, state.min]),
        minimized: !!minimized && !!state.min[__restoreKeys[1]],
        kept: !!kept, grouped: !!kept?.dataset.winGroup,
        fixtureOpen: state.open.filter(key => __restoreKeys.includes(key)) };
    });
    t.ok('the entire restore is attached before its first window-open notification', result.events[0]?.allAttached, JSON.stringify(result));
    t.ok('a close during window-open persists without re-adoption', result.closeStayedClosed && result.events.filter(event => event.key === result.events[0].key).length === 1, JSON.stringify(result));
    t.ok('a minimize during window-open persists', result.minimized, JSON.stringify(result));
    t.ok('Dinah groups the surviving restored window', result.kept && result.grouped, JSON.stringify(result));
    t.ok('Dinah caches the final announcement after listener-driven changes', result.announcedMatches, JSON.stringify(result));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
