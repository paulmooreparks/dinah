const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false, app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  const p = t.page;
  try {
    await t.context.route('**/helpers.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../helpers.js'), 'utf8').replace('const handlers = new Map();',
        'const handlers = new Map(); window.__retainedListenerCounts = () => Object.fromEntries([...handlers].filter(([, list]) => list.length).map(([name, list]) => [name, list.length]));') }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    const initialStored = await p.locator('#applet-storage .chat-instance').count();
    let baseline;
    for (let i = 0; i < 12; i++) {
      const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:repeat-closed' }));
      await p.evaluate(i => __emit('agent:update', { sessionId: 'codex:repeat-closed', update: { sessionUpdate: 'agent_message_chunk', turnId: 'repeat', itemId: String(i), contentMode: 'snapshot', content: { type: 'text', text: 'Invented repeated row ' + i } } }), i);
      await p.waitForFunction(i => document.querySelector('.win.active [data-view-id="logs"]')?.textContent.includes('Invented repeated row ' + i), i); await t.settled();
      await p.evaluate(key => pudlWindows.close(key), key); await t.settled();
      const closed = await p.evaluate(() => ({ counts: __retainedListenerCounts(), stored: document.querySelectorAll('#applet-storage .chat-instance').length, closedRows: [...document.querySelectorAll('#applet-storage .chat-instance')].filter(root => root.textContent.includes('Invented repeated row')).length }));
      if (!baseline) baseline = closed.counts;
      t.ok('close cycle ' + (i + 1) + ' releases its page and returns host listeners to the closed baseline',
        closed.stored === initialStored && closed.closedRows === 0 && JSON.stringify(closed.counts) === JSON.stringify(baseline), JSON.stringify(closed));
    }
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
