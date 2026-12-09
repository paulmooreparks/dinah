// Instructions for Every Chat, on the Chat tab of Settings
// (docs/design/layered-instructions.md): it shows what is saved, says that a
// chat uses a change from its next start, and saves the trimmed text when the
// box is left, as Your Name does.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    app: () => {
      window.__saved = [];
      return {
        State: async () => ({ workspace: 'C:/Fixture', recent: ['C:/Fixture'], defaultProvider: 'codex', catalog: [], defaults: {}, pinned: [], instructionsForEveryChat: 'Answer in British English.' }),
        SetInstructionsForEveryChat: async text => { window.__saved.push(text); }
      };
    }
  });
  const { page: p, ok } = t;
  try {
    await p.evaluate(() => document.querySelector('[data-cmd="settings"]').click());
    const settings = p.locator('#settings');
    await settings.getByRole('tab', { name: 'Chat', exact: true }).click();
    const box = settings.getByRole('textbox', { name: 'Instructions for Every Chat', exact: true });
    await box.waitFor();
    await p.waitForFunction(() => document.getElementById('set-every-chat-text').value !== '');
    ok('the box shows the saved instructions', await box.inputValue() === 'Answer in British English.');
    ok('the box says a chat uses a change from its next start', await settings.getByText('Each chat uses a change from its next start.', { exact: true }).count() === 1);
    ok('the heading uses the agreed name', await settings.getByRole('heading', { name: 'Instructions for Every Chat', exact: true }).count() === 1);
    await box.fill('  Answer in British English. Keep replies short.  ');
    ok('typing alone saves nothing', await p.evaluate(() => window.__saved.length === 0));
    await box.press('Tab');
    await p.waitForFunction(() => window.__saved.length === 1);
    ok('leaving the box saves the trimmed text', await p.evaluate(() => window.__saved[0] === 'Answer in British English. Keep replies short.'));
  } finally { await t.close(); }
})();
