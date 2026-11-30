const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1280, height: 800 }, app: () => ({
    OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true })
  }) });
  const p = t.page;
  try {
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:closed-scroll' }));
    await p.evaluate(() => __emit('agent:updates', { sessionId: 'codex:closed-scroll', updates: Array.from({ length: 160 }, (_, i) => ({
      sessionUpdate: 'dinah_status', text: 'Invented reading row ' + i + '. ' + 'Readable invented content. '.repeat(5)
    })) }));
    await p.waitForFunction(() => document.querySelectorAll('.win.active .status-row').length === 160); await t.settled();
    await p.locator('.win.active [data-view-id="activity"]').focus(); await p.keyboard.press('Control+Home');
    await p.waitForFunction(() => document.querySelector('.win.active [data-view-id="activity"]').dataset.following === 'false');
    await p.evaluate(() => {
      const log = document.querySelector('.win.active [data-view-id="activity"]'), row = document.querySelectorAll('.win.active .status-row')[70];
      log.scrollTop += row.getBoundingClientRect().top - log.getBoundingClientRect().top - 100;
    });
    await t.settled();
    await p.evaluate(key => {
      const read = () => {
        const win = document.querySelector('[data-win-layer] > [data-win="' + CSS.escape(key) + '"]');
        if (!win || win.hidden) return null;
        const log = win.querySelector('[data-view-id="activity"]'), row = win.querySelectorAll('.status-row')[70];
        return row && { top: row.getBoundingClientRect().top - log.getBoundingClientRect().top, height: log.clientHeight, following: log.dataset.following };
      };
      window.__readClosedScroll = read; window.__beforeClosedScroll = read();
      pudlWindows.close(key); window.__closedScrollFrames = []; window.__recordClosedScroll = true;
      function frame() { if (!__recordClosedScroll) return; const sample = read(); if (sample) __closedScrollFrames.push(sample); requestAnimationFrame(frame); }
      requestAnimationFrame(frame);
    }, key);
    await p.evaluate(() => dinahOpenChat('codex:closed-scroll'));
    await p.waitForFunction(() => __closedScrollFrames.length > 0); await t.settled();
    const result = await p.evaluate(() => { __recordClosedScroll = false; return { before: __beforeClosedScroll, frames: __closedScrollFrames }; });
    t.ok('the reading target is visible before close', result.before.top >= 0 && result.before.top < result.before.height, JSON.stringify(result.before));
    t.ok('the first and every reopened frame preserve the reading position', result.frames.every(frame => frame.following === 'false' && Math.abs(frame.top - result.before.top) < 12), JSON.stringify(result));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
