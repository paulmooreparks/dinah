const assert = require('node:assert/strict');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ state: { workspace: 'C:/Fixture', recent: ['C:/Fixture'], defaultProvider: 'codex', showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'display-chat', provider: 'codex', cwd: 'C:/Fixture', title: 'Display fixture', open: true, working: false, queued: [] });
    const response = '**Whole response**\n\n' + 'Invented text. '.repeat(1200);
    const ordinary = response.slice(0, 16384);
    window.__ordinary = ordinary;
    const row = (seq, role, text, extra) => Object.assign({ foundation: true, seq: String(seq), role, text, provider: 'codex', sessionId: 'display-chat', messageComplete: true, time: '2026-12-03T01:00:00Z' }, extra);
    return {
      FoundationChat: async () => info(),
      AgentProviders: async () => [{ id: 'codex', name: 'Codex', installed: true, available: true }],
      Sessions: async () => [info()],
      OpenSessionAt: async () => info(),
      ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => {
        const phase = Number(sessionStorage.getItem('display-phase') || 0);
        window.__displayReads = (window.__displayReads || 0) + 1;
        const rows = [row(1, 'you', 'Invented question.')];
        if (phase) rows.push(row(2, 'thought', 'First thought. '), row(3, 'thought', 'Second fragment.'), row(4, 'agent', ordinary), row(5, 'status', 'Turn ended: end_turn'));
        if (phase > 1) rows.push(row(6, 'agent', '**Large response**', { textSource: { token: '6', offset: '18', bytes: '16385' } }));
        return { available: true, complete: true, local: true, messages: rows };
      },
      ReadChatDisplayText: async () => { throw Error('Rendering must not eagerly read large message pages.'); }
    };
  }});
  const p = t.page;
  const open = () => p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'display-chat' }));
  const log = () => p.locator('.win.active [data-view-id="logs"]');
  async function verify() {
    await log().locator('.msg-text strong', { hasText: 'Whole response' }).waitFor();
    assert.equal(await log().locator('.thought-row').count(), 1);
    assert.equal(await log().locator('.thought').textContent(), 'First thought. Second fragment.');
    assert.equal(await log().getByText('Thinking', { exact: true }).count(), 1);
    assert.equal(await log().getByText('Codex', { exact: true }).count(), 1);
    assert.equal(await log().getByText(/Turn ended:|end_turn/).count(), 0);
    assert.equal(await log().locator('.msg-row').last().evaluate(el => el._msg.text.length), 16384);
    assert.equal(await log().locator('.msg-row').last().getByRole('button', { name: 'Quote in the prompt', exact: true }).count() > 0, true);
    assert.equal(await log().locator('.msg-row').last().getByRole('button', { name: 'Copy the message', exact: true }).count() > 0, true);
    assert.equal(await log().locator('.msg-row').last().locator('time').count(), 1);
  }
  try {
    await open(); await log().getByText('Invented question.', { exact: true }).waitFor();
    await p.evaluate(() => { sessionStorage.setItem('display-phase', '1'); __emit('agent:update', { sessionId: 'display-chat', update: { sessionUpdate: 'foundation_changed' } }); });
    await verify();
    t.ok('live foundation refresh renders whole Markdown, joined Thinking and provider controls without stop cards', true);
    await t.shot('foundation-display-live');
    const key = await p.locator('.win.active').getAttribute('data-win');
    await p.evaluate(key => pudlWindows.close(key), key); await open(); await verify();
    t.ok('closed-view reconstruction preserves presentation', true);
    await p.reload(); await t.waitReady(); await open(); await verify();
    t.ok('page reload preserves presentation', true);
    await p.evaluate(() => { sessionStorage.setItem('display-phase', '2'); __emit('agent:update', { sessionId: 'display-chat', update: { sessionUpdate: 'foundation_changed' } }); });
    await log().locator('.bounded-text-controls').waitFor();
    assert.equal(await log().locator('.msg-row').last().locator('strong').count(), 0);
    t.ok('messages over the old threshold keep bounded plain-text paging without eager reads', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
