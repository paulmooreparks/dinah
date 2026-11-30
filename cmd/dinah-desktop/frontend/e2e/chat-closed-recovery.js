const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => { let dismissed = false; return {
    OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }),
    RecoverSteering: async () => dismissed ? [] : [{ id: 42, state: 'pending', payload: JSON.stringify({ text: 'Retained recovery input', attachments: [{ kind: 'file', name: 'recovered.txt', mimeType: 'text/plain', data: 'YWJj' }] }) }],
    DismissSteering: () => new Promise(resolve => { window.__finishDismiss = () => { dismissed = true; resolve(); }; })
  }; } });
  const p = t.page;
  try {
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:closed-recovery' }));
    await p.locator('.win.active [data-steering-recovery="42"]').waitFor(); await t.settled();
    await p.evaluate(key => pudlWindows.close(key), key);
    await p.evaluate(() => dinahOpenChat('codex:closed-recovery')); await t.settled();
    await p.locator('.win.active [data-steering-recovery="42"]').getByRole('button', { name: 'Copy to Draft', exact: true }).click();
    t.ok('reconstructed recovery still copies its text and complete attachment to the draft',
      await p.locator('.win.active textarea').first().inputValue() === 'Retained recovery input' && await p.locator('.win.active .attachment-name').textContent() === 'recovered.txt');
    await p.locator('.win.active [data-steering-recovery="42"]').getByRole('button', { name: 'Dismiss', exact: true }).click();
    await p.waitForFunction(() => window.__finishDismiss);
    await p.evaluate(key => { pudlWindows.close(key); __finishDismiss(); }, key); await t.settled();
    await p.evaluate(() => dinahOpenChat('codex:closed-recovery')); await t.settled();
    t.ok('a dismissal completed after close removes the retained recovery row', await p.locator('.win.active [data-steering-recovery="42"]').count() === 0);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
