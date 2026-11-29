const { launch, PAGE, OUT } = require('./lib/page');
const fs = require('node:fs'), path = require('node:path');
(async () => {
  const t = await launch({ goto: false, viewport: { width: 1800, height: 1000 }, nativeScrollbars: true });
  const p = t.page, results = [];
  const settled = async () => {
    await t.settled();
    await t.deadline('PUDL dock layout to settle', p.evaluate(() => pudlSettled()));
    await t.settled();
  };
  try {
    await t.context.addInitScript({ path: path.resolve(__dirname, '../pudl/pudl-settle.js') });
    await p.goto(PAGE); await t.waitReady();
    await p.evaluate(async () => {
      pudlSetTheme('dark'); pudlMenubar.ribbon(false);
      for (const key of pudlWindows.state().open) if (!['workspace', 'chat-browser'].includes(key)) pudlWindows.close(key);
      await dinahWorkbench.open('skills-browser'); await dinahWorkbench.open('bus');
      pudlWindows.dock('workspace', 'left'); pudlWindows.dock('skills-browser', 'left');
      pudlWindows.dock('chat-browser', 'right'); pudlWindows.dock('bus', 'right');
      pudlWindows.dockMode('left', 'open'); pudlWindows.dockMode('right', 'open');
      // The saved resize measurements used idle tabs. Persistent busy badges
      // have their own fixture in chats-busy-count.
      document.querySelector('[data-win="chat-browser"]').removeAttribute('data-win-count');
      window.__dockMeasure = () => [...document.querySelectorAll('.win-dock-group')]
        .filter(group => group.getClientRects().length && !group.hasAttribute('data-dock-rail')).map(group => {
          const list = group.querySelector('.win-dock-tablist'), rect = group.getBoundingClientRect();
          return { edge: group.dataset.dockEdge, geometry: [rect.x, rect.y, rect.width, rect.height], client: list.clientWidth, scroll: list.scrollWidth,
            tabs: [...list.querySelectorAll('[role="tab"]')].map(tab => ({ key: tab.dataset.dockKey, folded: tab.hasAttribute('data-dock-label-folded'),
              label: tab.getAttribute('aria-label'), selected: tab.getAttribute('aria-selected'), titleDisplay: getComputedStyle(tab.querySelector('.win-item-title')).display })) };
        });
    });
    await settled();
    for (const width of [1800, 1440, 1100, 1000, 900, 800]) {
      // These samples preserve the known resize flash independently of the
      // completion check. Their frame count does not decide when layout is ready.
      await p.evaluate(width => {
        window.__dockResizeFrames = [];
        if (innerWidth === width) return;
        window.addEventListener('resize', () => {
          function sample() {
            __dockResizeFrames.push(__dockMeasure());
            if (__dockResizeFrames.length < 3) requestAnimationFrame(sample);
          }
          requestAnimationFrame(sample);
        }, { once: true });
      }, width);
      await p.setViewportSize({ width, height: 1000 }); await settled();
      const before = await p.evaluate(() => __dockMeasure());
      await settled();
      const after = await p.evaluate(() => __dockMeasure());
      const frames = await p.evaluate(() => __dockResizeFrames);
      const transientOverflow = after.every(group => group.scroll <= group.client)
        && frames.some(frame => frame.some(group => group.scroll > group.client));
      results.push({ width, before, after, frames, transientOverflow });
      t.ok('folded strips stay stable after PUDL settles at ' + width, JSON.stringify(before) === JSON.stringify(after));
      t.ok('settled two-tab strips have no overflow at ' + width, after.length === 2 && after.every(group => group.scroll <= group.client), JSON.stringify(after));
      if (transientOverflow) console.log('KNOWN resize-only label flash at ' + width + '; settled overflow remains a failure');
      await t.shot('dock-fold-' + width);
    }
    t.ok('narrow strips exercise glyph folding', results.some(result => result.after.some(group => group.tabs.some(tab => tab.folded && tab.titleDisplay === 'none'))));
  } finally {
    fs.mkdirSync(OUT, { recursive: true });
    fs.writeFileSync(path.join(OUT, 'dock-folding-results.json'), JSON.stringify(results, null, 2));
    await t.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
