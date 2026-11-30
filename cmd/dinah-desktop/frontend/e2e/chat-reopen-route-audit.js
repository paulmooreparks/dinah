// This hidden fixture records the public route by which a closed chat reopens.
const { launch, OUT } = require('./lib/page');
const fs = require('node:fs'), path = require('node:path');
(async () => {
  const t = await launch({ app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  try {
    const key = await t.page.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:route-audit' }));
    await t.settled();
    await t.page.evaluate(back => { window.__backAudit = back; }, process.env.DINAH_REOPEN_ROUTE === 'back');
    await t.page.evaluate(key => {
      window.__routeAudit = { opens: [], events: [] };
      const open = dinahWorkbench.open;
      dinahWorkbench.open = function (...args) { __routeAudit.opens.push(args); return open.apply(this, args); };
      document.addEventListener('pudl:window-open', event => __routeAudit.events.push({ key: event.target.dataset.win }));
      const openedAddress = location.href;
      pudlWindows.close(key);
      if (window.__backAudit) {
        const closedAddress = location.href;
        // Construct two same-document address entries so Back restores the
        // known chat URL, independently of optional history coalescing.
        history.pushState({}, '', openedAddress);
        history.pushState({}, '', closedAddress);
      }
      const link = document.createElement('a'); link.id = 'fixture-address'; link.textContent = 'Invented address';
      link.href = location.pathname + '?open=' + encodeURIComponent(key) + '&top=' + encodeURIComponent(key);
      link.dataset.winOpen = key;
      document.body.appendChild(link);
    }, key);
    if (process.env.DINAH_REOPEN_ROUTE === 'back') await t.page.goBack();
    else await t.page.locator('#fixture-address').click();
    await t.page.waitForFunction(key => window.pudlWindows && pudlWindows.state().open.includes(key), key);
    await t.settled();
    const result = await t.page.evaluate(key => ({ ...__routeAudit, open: pudlWindows.state().open.includes(key), seen: pudlWindows.seen(key), address: location.search }), key);
    fs.mkdirSync(OUT, { recursive: true });
    fs.writeFileSync(path.join(OUT, 'reopen-route-audit-' + (process.env.DINAH_REOPEN_ROUTE || 'link') + '.json'), JSON.stringify(result, null, 2) + '\n');
    t.ok('the address route reopens the closed fixture chat', result.open && result.seen);
    t.ok('the audit captures the reopen call path', result.events.length > 0);
    console.log(JSON.stringify(result));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
