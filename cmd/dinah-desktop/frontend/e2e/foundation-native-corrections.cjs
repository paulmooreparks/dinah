const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ state: { showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'native', provider: 'codex', cwd: 'C:/Fixture', title: 'Invented native items', open: true, working: false, queued: [] });
    const row = (seq, role, text, item, mode, attachment = 'attachment') => ({ foundation: true, seq: String(seq), role, text, provider: 'codex', providerSessionId: attachment, hostTurn: '1', turnId: JSON.stringify([attachment, 'native-turn']), itemId: item, contentMode: mode, messageComplete: true });
    return { Sessions: async () => [info()], FoundationChat: async () => ({ id: 'native', workspace: 'C:/Fixture', title: 'Invented native items', provider: 'codex', activeSessionId: 'attachment' }), ReadChatDisplayPrompts: async () => [], ReadChatDisplay: async () => ({ available: true, complete: true, messages: [
      row(1, 'thought', '**Setting up', 'thought', 'append'), row(2, 'agent', 'Interim reply.', 'reply', 'append'), row(3, 'thought', ' startup tests**', 'thought', 'append'), row(4, 'thought', '**Setting up startup tests** with completion-only text.', 'thought', 'snapshot'), row(5, 'agent', 'Interim reply. Final addition.', 'reply', 'snapshot'), row(6, 'thought', 'Other attachment.', 'thought', 'snapshot', 'other')
    ] }) };
  }});
  const p = t.page;
  const open = () => p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'native' }));
  async function verify() {
    const log = p.locator('.win.active [data-view-id="logs"]');
    await log.locator('.thought strong').waitFor(); await t.settled();
    assert.equal(await log.locator('.thought').count(), 2);
    assert.equal(await log.locator('.thought strong').textContent(), 'Setting up startup tests');
    assert.match(await log.locator('.thought').first().textContent(), /completion-only text/);
    assert.equal(await log.locator('.msg-text').filter({ hasText: 'Interim reply.' }).count(), 1);
    assert.match(await log.textContent(), /Final addition/);
  }
  try {
    await open(); await verify();
    const key = await p.locator('.win.active').getAttribute('data-win'); await p.evaluate(key => pudlWindows.close(key), key); await open(); await verify();
    await p.reload(); await t.waitReady(); await open(); await verify();
    t.ok('native snapshots replace identified delta text, retain completion additions and preserve attachment separation through reopen and reload', true);
    await t.shot('foundation-native-corrections');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
