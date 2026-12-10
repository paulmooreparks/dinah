// Instructions for Every Chat and Every Team Lead, on the Chat tab of
// Settings (docs/design/layered-instructions.md): each shows what is saved,
// says when a chat uses a change, and saves the trimmed text when the box is
// left, as Your Name does.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    app: () => {
      window.__saved = [];
      window.__savedLead = [];
      return {
        State: async () => ({
          workspace: 'C:/Fixture', recent: ['C:/Fixture'], defaultProvider: 'codex', catalog: [], defaults: {}, pinned: [],
          instructionsForEveryChat: 'Answer in British English.',
          instructionsForEveryTeamLead: 'Delegate before writing code.'
        }),
        SetInstructionsForEveryChat: async text => { window.__saved.push(text); },
        SetInstructionsForEveryTeamLead: async text => { window.__savedLead.push(text); }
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

    const leadBox = settings.getByRole('textbox', { name: 'Instructions for Every Team Lead', exact: true });
    await leadBox.waitFor();
    await p.waitForFunction(() => document.getElementById('set-every-team-lead-text').value !== '');
    ok('the lead box shows the saved instructions', await leadBox.inputValue() === 'Delegate before writing code.');
    ok('the lead box says a lead uses a change from its next start', await settings.getByText('Each chat that leads a team uses a change from its next start.', { exact: true }).count() === 1);
    ok('the lead heading uses the agreed name', await settings.getByRole('heading', { name: 'Instructions for Every Team Lead', exact: true }).count() === 1);
    ok('the lead box uses rows=5, maxlength=8000, placeholder=None', await p.evaluate(() => {
      const el = document.getElementById('set-every-team-lead-text');
      return el.getAttribute('rows') === '5' && el.getAttribute('maxlength') === '8000' && el.getAttribute('placeholder') === 'None';
    }));
    await leadBox.fill('  Delegate before writing code. Keep handoffs brief.  ');
    ok('typing in the lead box alone saves nothing', await p.evaluate(() => window.__savedLead.length === 0));
    await leadBox.press('Tab');
    await p.waitForFunction(() => window.__savedLead.length === 1);
    ok('leaving the lead box saves the trimmed text', await p.evaluate(() => window.__savedLead[0] === 'Delegate before writing code. Keep handoffs brief.'));
  } finally { await t.close(); }
})();
