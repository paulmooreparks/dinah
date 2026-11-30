const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false, app: () => {
    let reads = 0;
    return {
      SavedConversation: async () => ++reads === 1 ? { available: false, messages: [] } : {
        available: true, complete: true, messages: Array.from({ length: 450 }, (_, i) => ({ role: 'agent', text: 'Invented partial-render row ' + i }))
      },
      OpenSessionAt: (cwd, sessionId) => new Promise(resolve => { window.__finishSavedRenderOpen = () => resolve({ cwd, sessionId, provider: 'codex', open: true }); })
    };
  } });
  const p = t.page;
  try {
    await t.context.route('**/session-store.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../session-store.js'), 'utf8') +
      '\n{ const create = dinahSessionStore.create; dinahSessionStore.create = function(adapter) { return window.__partialStore = create(adapter); }; }' }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    await p.evaluate(() => {
      const enqueue = dinahRender.enqueue;
      dinahRender.enqueue = function (key, root, run, ready, label) {
        return enqueue(key, root, function (deadline) {
          const more = run(deadline), s = __partialStore.records['codex:saved-render'];
          const partial = s && [...(s.displayCopies || [])].find(copy => copy.log && copy.log.children.length > 1 && copy.log.children.length < 400);
          if (partial && !window.__closedDuringSavedRender) {
            window.__closedDuringSavedRender = { rows: partial.log.children.length };
            pudlWindows.close(dinahWorkbench.key({ kind: 'chat-session', workspace: 'C:/Fixture', path: s.id }));
          }
          return more;
        }, ready, label);
      };
    });
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:saved-render' }));
    await p.waitForFunction(() => window.__closedDuringSavedRender && __partialStore.get('codex:saved-render').closedView?.keptModel?.rows().some(row => row.text === 'Invented partial-render row 449'));
    const closed = await p.evaluate(() => ({ partial: __closedDuringSavedRender.rows, nodes: document.querySelectorAll('#applet-storage .activity-row').length,
      view: !!__partialStore.get('codex:saved-render').view }));
    t.ok('closing partway through saved-copy rendering finishes as data without reviving the page', closed.partial > 1 && closed.partial < 400 && closed.nodes === 0 && !closed.view, JSON.stringify(closed));
    await p.evaluate(() => { void dinahOpenChat('codex:saved-render'); }); await t.settled();
    t.ok('reopening during that provider operation shows the entire completed saved window',
      (await p.locator('.win.active [data-view-id="logs"]').textContent()).includes('Invented partial-render row 449'));
    await p.evaluate(() => __finishSavedRenderOpen());
    await p.waitForFunction(() => !__partialStore.get('codex:saved-render').loading);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
