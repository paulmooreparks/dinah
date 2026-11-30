const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false, app: () => ({
    SavedConversation: () => new Promise(resolve => {
      window.__releaseSavedCopy = () => resolve({ available: true, complete: true,
        messages: Array.from({ length: 450 }, (_, i) => ({ role: 'agent', text: 'Invented saved row ' + i })) });
    }),
    OpenSessionAt: (cwd, sessionId) => new Promise(resolve => {
      window.__finishSavedOpen = () => resolve({ cwd, sessionId, provider: 'codex', open: true });
    })
  }) });
  const p = t.page;
  try {
    await t.context.route('**/session-store.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../session-store.js'), 'utf8') +
      '\n{ const create = dinahSessionStore.create; dinahSessionStore.create = function(adapter) { return window.__savedStore = create(adapter); }; }' }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:saved-copy-closed' }));
    await p.waitForFunction(() => window.__releaseSavedCopy);
    await p.locator('.win.active textarea').first().fill('Draft during the saved read');
    await p.evaluate(key => { pudlWindows.close(key); __releaseSavedCopy(); }, key);
    await p.waitForFunction(() => window.__finishSavedOpen);
    await p.waitForFunction(() => __savedStore.get('codex:saved-copy-closed').closedView?.keptModel?.rows().some(row => row.text === 'Invented saved row 449'));
    const closed = await p.evaluate(() => { const s = __savedStore.get('codex:saved-copy-closed'); return {
      view: !!s.view, log: !!s.log, nodes: document.querySelectorAll('#applet-storage .activity-row').length,
      draft: s.closedView.draft.text, count: s.closedView.keptModel.rows().length }; });
    t.ok('a saved read completing while closed retains data and the draft without rebuilding DOM',
      !closed.view && !closed.log && closed.nodes === 0 && closed.count === 400 && closed.draft === 'Draft during the saved read', JSON.stringify(closed));
    await p.evaluate(() => { void dinahOpenChat('codex:saved-copy-closed'); });
    await p.waitForFunction(() => document.querySelector('.win.active [data-view-id="logs"]')?.textContent.includes('Invented saved row 449'));
    t.ok('reopening during reconnect shows the completed saved copy and preserved draft',
      (await p.locator('.win.active textarea').first().inputValue()) === 'Draft during the saved read');
    await p.evaluate(() => {
      __emit('agent:updates', { sessionId: 'codex:saved-copy-closed', updates: Array.from({ length: 450 }, (_, i) => ({
        sessionUpdate: 'agent_message_chunk', turnId: 'invented-replay', itemId: String(i), contentMode: 'snapshot',
        content: { type: 'text', text: 'Invented saved row ' + i }
      })) });
      __finishSavedOpen();
    });
    await p.waitForFunction(() => !__savedStore.get('codex:saved-copy-closed').loading); await t.settled();
    t.ok('finishing reconnect leaves one current controller and no duplicate saved tree', await p.evaluate(() => {
      const s = __savedStore.get('codex:saved-copy-closed');
      return !!s.view && !s.closedView && document.querySelectorAll('.win.active .chat-instance').length === 1 &&
        document.querySelector('.win.active [data-view-id="logs"]').textContent.includes('Invented saved row 449');
    }));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
