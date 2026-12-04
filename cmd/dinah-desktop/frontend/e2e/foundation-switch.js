const { launch, PAGE } = require('./lib/page');
const { choose } = require('./lib/commands');
(async () => {
  const t = await launch({ goto: false, state: { workspace: 'C:/Alpha', recent: ['C:/Alpha'], defaultProvider: 'codex' }, app: () => {
    window.__switchCalls = [];
    window.__providerNow = 'codex';
    const info = () => ({ sessionId: 'stable-chat', provider: window.__providerNow, cwd: 'C:/Alpha', title: 'Invented stable chat', open: true, working: false, queued: [] });
    return {
      FoundationChat: async () => info(),
      ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: true, local: true, messages: [{ foundation: true, seq: '1', role: 'you', text: 'Invented captured row', provider: 'codex', sessionId: 'stable-chat', messageComplete: true }] }),
      AgentProviders: async () => ['codex','claude'].map(id => ({ id, name: id === 'codex' ? 'Codex' : 'Claude', installed: true, available: true })),
      Sessions: async () => [info()],
      OpenSessionAt: async () => info(),
      PreviewSessionContinuation: async (id, provider) => ({ sourceSessionId: id, provider, revision: 'review-1', facts: { kind: 'provider', from: { provider: 'codex', providerName: 'Codex' }, to: { provider: 'claude', providerName: 'Claude', model: 'Target model' }, notCarried: [{ id: 'mode', name: 'Mode', value: 'Default' }], running: {} } }),
      ContinueSessionWithProvider: async (id, provider, revision) => { window.__switchCalls.push([id,provider,revision]); window.__providerNow = provider; return { session: info() }; },
    };
  }});
  try {
    const p = t.page;
    await p.goto(PAGE); await t.waitReady();
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Alpha', path: 'stable-chat' }));
    const win = p.locator('.win[data-win-kind="chat-session"]');
    const draft = win.locator('[data-view-id="prompt"]');
    await draft.waitFor(); await draft.fill('Retained invented draft');
    const key = await win.getAttribute('data-win');
    const log = await win.locator('[data-view-id="logs"]').evaluate(el => { window.__originalSwitchLog = el; return true; });
    await choose(p,win,'provider','Claude');
    const dialog = p.locator('dialog.switch-confirm[open]'); await dialog.waitFor();
    await dialog.getByText('This chat continues with Claude (Target model). Its saved history, window and identity stay in place.', { exact: true }).waitFor();
    t.ok('approved file handoff paragraph renders', await dialog.getByText('Claude receives a file containing this chat’s captured history, plus a short brief.', { exact: true }).count() === 1);
    await t.shot('foundation-switch-confirm');
    await dialog.getByRole('button',{name:'Cancel',exact:true}).click();
    t.ok('Cancel preserves draft and sends nothing', await draft.inputValue() === 'Retained invented draft' && await p.evaluate(() => window.__switchCalls.length === 0));
    await choose(p,win,'provider','Claude'); await dialog.waitFor();
    await dialog.getByRole('button',{name:'Continue',exact:true}).click();
    await win.getByText('Switched from Codex to Claude.',{exact:true}).waitFor();
    t.ok('Continue preserves the same window and draft', await win.getAttribute('data-win') === key && await draft.inputValue() === 'Retained invented draft');
    t.ok('Continue preserves transcript DOM ownership', log && await win.locator('[data-view-id="logs"]').evaluate(el => el === window.__originalSwitchLog));
    t.ok('one reviewed switch keeps the stable identity', await p.evaluate(() => JSON.stringify(window.__switchCalls) === JSON.stringify([['stable-chat','claude','review-1']])));
    t.ok('fixture exposes every invoked history API', await p.getByText(/ReadChatDisplayPrompts.*not a function/).count() === 0);
    await t.shot('foundation-switch-after');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
