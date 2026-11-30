const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false, app: () => {
    let opens = 0;
    return {
      SavedConversation: async () => {
        if (window.__retainedBackendClosed) throw new Error('Reopening must not reread the shorter saved projection.');
        return { available: false, messages: [] };
      },
      OpenSessionAt: (cwd, sessionId) => ++opens === 1 ? Promise.resolve({ cwd, sessionId, provider: 'codex', open: true }) : new Promise(resolve => {
        window.__finishBackendReconnect = () => resolve({ cwd, sessionId, provider: 'codex', open: true });
      })
    };
  } });
  const p = t.page;
  try {
    await t.context.route('**/session-store.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../session-store.js'), 'utf8') +
      '\n{ const create = dinahSessionStore.create; dinahSessionStore.create = function(adapter) { return window.__backendStore = create(adapter); }; }' }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:backend-closed' }));
    await p.waitForFunction(() => __backendStore.get('codex:backend-closed').info.open && !__backendStore.get('codex:backend-closed').loading);
    await p.evaluate(() => __emit('agent:update', { sessionId: 'codex:backend-closed', update: { sessionUpdate: 'tool_call', toolCallId: 'backend-tool', title: 'Retained backend output', status: 'completed', content: [{ type: 'content', content: { type: 'text', text: 'Complete retained output '.repeat(500) } }] } }));
    await p.waitForFunction(() => document.querySelector('.win.active .tool-output')?.textContent.length > 4096); await t.settled();
    const reads = (await t.calls('SavedConversation')).length;
    await p.evaluate(key => { pudlWindows.close(key); __backendStore.get('codex:backend-closed').info.open = false; window.__retainedBackendClosed = true; }, key);
    await p.evaluate(() => { void dinahOpenChat('codex:backend-closed'); });
    await p.waitForFunction(() => window.__finishBackendReconnect);
    t.ok('a disconnected backend reconnects behind the full retained output', (await p.locator('.win.active .tool-output').textContent()).length > 4096);
    t.ok('backend reconnect after reopen never reads the saved projection', (await t.calls('SavedConversation')).length === reads);
    await p.evaluate(() => {
      __emit('agent:update', { sessionId: 'codex:backend-closed', update: { sessionUpdate: 'tool_call', toolCallId: 'backend-tool', title: 'Retained backend output', status: 'completed', content: [{ type: 'content', content: { type: 'text', text: 'Complete retained output '.repeat(500) } }] } });
      __finishBackendReconnect();
    });
    await p.waitForFunction(() => !__backendStore.get('codex:backend-closed').loading); await t.settled();
    t.ok('the completed provider replay leaves the same full output visible', (await p.locator('.win.active .tool-output').textContent()).length > 4096);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
