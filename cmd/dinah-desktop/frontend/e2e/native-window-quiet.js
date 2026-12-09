// The window reads its native full-screen state once a second. The title
// bar's controls are drawn again only when that state changes: drawing them
// rewrote their attributes every second even when nothing had changed, and
// the page restyled itself for it, which showed as chat transcripts blanking
// for a frame once a second (Paul, 9 December 2026).
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    viewport: { width: 1280, height: 800 },
    app: () => ({ NativeWindowState: async () => ({ available: true, fullscreen: !!window.__fullScreen }) })
  });
  const { page: p, ok } = t;
  try {
    // The first read makes the controls available; the reads after it find nothing new.
    await p.waitForTimeout(1500);
    const writes = await p.evaluate(() => new Promise(resolve => {
      const seen = [];
      const top = document.querySelector('.topbar');
      const mo = new MutationObserver(records => records.forEach(r => { if (r.target.closest('.native-window-controls, .native-window-menu')) seen.push(r.attributeName); }));
      mo.observe(top, { attributes: true, subtree: true });
      setTimeout(() => { mo.disconnect(); resolve(seen); }, 3200);
    }));
    ok('three seconds of unchanged full-screen state rewrite nothing in the title bar', writes.length === 0, JSON.stringify(writes));
    await p.evaluate(() => { window.__fullScreen = true; });
    await p.waitForFunction(() => document.querySelector('.topbar').classList.contains('native-chrome'), null, { timeout: 3000 });
    ok('a change to full screen still draws the title bar’s controls', true);
  } finally { await t.close(); }
})();
