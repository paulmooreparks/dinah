const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false, app: () => ({ OpenSessionAt: (cwd, sessionId) => new Promise(resolve => {
    window.__finishKeptOpen = () => resolve({ cwd, sessionId, provider: 'codex', open: true });
  }) }) });
  const p = t.page;
  try {
    await t.context.route('**/session-store.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../session-store.js'), 'utf8') +
      '\n{ const create = dinahSessionStore.create; dinahSessionStore.create = function(adapter) { return window.__loadingStore = create(adapter); }; }' }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:close-loading' }));
    await p.waitForFunction(() => window.__finishKeptOpen && __loadingStore.get('codex:close-loading').loading);
    await p.evaluate(() => __emit('agent:update', { sessionId: 'codex:close-loading', update: { sessionUpdate: 'tool_call', toolCallId: 'loading-tool', title: 'Loading command', status: 'completed',
      content: [{ type: 'content', content: { type: 'text', text: 'Retained loading output '.repeat(500) } }] } }));
    await p.waitForFunction(() => __loadingStore.get('codex:close-loading').rows['loading-tool']?.text.length > 4096);
    await p.evaluate(key => { pudlWindows.close(key); __finishKeptOpen(); }, key);
    await p.waitForFunction(() => !__loadingStore.get('codex:close-loading').loading); await t.settled();
    const closed = await p.evaluate(() => { const s = __loadingStore.get('codex:close-loading'); return { view: !!s.view, rows: document.querySelectorAll('#applet-storage .activity-row').length,
      text: s.closedView?.model.rows().find(row => row.toolCallId === 'loading-tool')?.text || '' }; });
    t.ok('a history operation finishing after close does not revive DOM or lose its full tool text', !closed.view && closed.rows === 0 && closed.text.length > 4096, JSON.stringify({ ...closed, text: closed.text.length }));
    await p.evaluate(() => dinahOpenChat('codex:close-loading')); await t.settled();
    t.ok('reopening after an in-flight load shows the retained output', (await p.locator('.win.active .tool-output').textContent()).length > 4096);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
