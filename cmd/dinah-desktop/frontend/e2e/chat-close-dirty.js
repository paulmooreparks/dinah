const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  const p = t.page;
  try {
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:dirty-close' }));
    await p.evaluate(() => __emit('agent:update', { sessionId: 'codex:dirty-close', update: { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Already rendered.' } } }));
    await p.waitForFunction(() => document.querySelector('.win.active .msg-text')?.textContent === 'Already rendered.'); await t.settled();
    await p.evaluate(key => {
      __emit('agent:update', { sessionId: 'codex:dirty-close', update: { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: ' Not rendered until reopen.' } } });
      pudlWindows.close(key);
    }, key);
    await p.evaluate(() => dinahOpenChat('codex:dirty-close')); await t.settled();
    t.ok('closing before the queued render retains the latest semantic text',
      (await p.locator('.win.active .msg-text').textContent()) === 'Already rendered. Not rendered until reopen.');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
