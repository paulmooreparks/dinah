// A notification the window raises about one chat says which chat and opens it.
// The restart's review card of 7 December 2026 carried its chat, but the page drew
// only its title and body, so two identical cards could not be told apart or acted
// on.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    state: { workspace: 'C:/Fixture', recent: ['C:/Fixture'] },
    app: () => {
      window.__calls = [];
      const card = (id, chat, title) => ({ id, kind: 'app', severity: 'warning', title: 'A paused chat needs review', body: 'The chat was not resumed.',
        chats: [{ id: chat, cwd: 'C:/Fixture', title }], created: '2026-12-07T00:09:36Z' });
      return {
        Notifications: async () => [card('restart-review-a', 'window-method', 'Parser Method'), card('restart-review-b', 'window-integrator', 'Integrator')],
        DismissNotification: async id => { __calls.push(['dismiss', id]); },
        OpenSessionAt: async (cwd, id) => { __calls.push(['open', cwd, id]); return { sessionId: id, cwd, title: id, open: true, provider: 'codex' }; },
        SavedConversation: async () => ({ available: true, complete: true, messages: [] }),
        SessionContinuation: async () => ({ history: [] }),
      };
    },
    ready: () => document.querySelector('[data-notification-id="restart-review-a"]'),
  });
  const { page, ok } = t;
  try {
    await page.evaluate(() => dinahWorkbench.open('needs-you'));
    const first = page.locator('[data-notification-id="restart-review-a"]'), second = page.locator('[data-notification-id="restart-review-b"]');
    await second.waitFor();
    ok('each card says which chat it is about', (await first.textContent()).includes('Parser Method') && (await second.textContent()).includes('Integrator'),
      JSON.stringify([await first.textContent(), await second.textContent()]));
    const open = first.getByRole('button', { name: 'Open Chat', exact: true });
    ok('the card offers Open Chat', await open.count() === 1, JSON.stringify(await first.locator('.notice-actions button').allInnerTexts()));
    if (await open.count() === 1) {
      await open.click();
      await page.waitForFunction(() => __calls.some(c => c[0] === 'open'));
      ok('Open Chat opens the card\'s chat', await page.evaluate(() => JSON.stringify(__calls.find(c => c[0] === 'open')) === JSON.stringify(['open', 'C:/Fixture', 'window-method'])),
        await page.evaluate(() => JSON.stringify(__calls)));
    }
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
