const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ state: { defaultProvider: 'codex', showThinking: true }, app: () => {
    const info = id => ({ sessionId: id, provider: id, cwd: 'C:/Fixture', title: id, open: true, working: false, queued: [] });
    return {
      Sessions: async () => ['codex', 'claude'].map(info),
      FoundationChat: async id => ({ id, workspace: 'C:/Fixture', title: id, provider: id, activeSessionId: id + '-attachment' }),
      ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async id => ({ available: true, complete: true, messages: [{ foundation: true, seq: '1', role: 'thought', provider: id, providerSessionId: id + '-attachment', hostTurn: '1', text: '**Invented heading**\n\nChecking `fixture` safely.', messageComplete: true }] })
    };
  }});
  try {
    for (const id of ['codex', 'claude']) {
      const open = () => t.page.evaluate(id => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }), id);
      const verify = async () => {
        const thought = t.page.locator('.win.active .thought');
        await thought.locator('strong').waitFor();
        assert.equal(await thought.locator('strong').textContent(), 'Invented heading');
        assert.equal(await thought.locator('code').textContent(), 'fixture');
        assert.equal(await thought.count(), 1);
      };
      await open(); await verify();
      const key = await t.page.locator('.win.active').getAttribute('data-win');
      await t.page.evaluate(key => pudlWindows.close(key), key);
      await open(); await verify();
      await t.page.reload(); await t.waitReady(); await open(); await verify();
      t.ok(id + ' Thinking renders Markdown after restore, view reopen and reload', true);
    }
    await t.shot('foundation-thinking-markdown');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
