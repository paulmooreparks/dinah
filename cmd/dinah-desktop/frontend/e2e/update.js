// Restart to Update: the tray's Update item appears when a newer build is
// installed, restarts once the running turns end or, after a question, at
// once, says how many chats are still working while it waits, can be
// cancelled, and the launcher's header offers the same (docs/design/menus.md,
// rule 15). On 7 December 2026 Paul could not find Pause Chats and Restart:
// the commands were registered for a Dinah menu the bar no longer draws.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    viewport: { width: 1440, height: 860 },
    state: { workspace: 'C:/Work/parser', workspaces: ['C:/Work/parser'], recent: ['C:/Work/parser'] },
    app: () => {
      window.__calls = [];
      window.__update = { ready: false, pending: false, working: 0 };
      return {
        ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': '?open=workspace' } }),
        UpdateState: async () => window.__update,
        RestartToUpdate: async now => { __calls.push(['restart', now]); window.__update = Object.assign({}, window.__update, { pending: true }); __emit('update:state', window.__update); },
        CancelRestart: async () => { __calls.push(['cancel']); window.__update = Object.assign({}, window.__update, { pending: false, pausing: false, overdue: false, blockers: [] }); __emit('update:state', window.__update); },
        PauseAndRestart: async () => { __calls.push(['pause']); window.__update = Object.assign({}, window.__update, { pending: true, pausing: true, working: 2, blockers: ['Fix the Parser', 'Write the Tests'] }); __emit('update:state', window.__update); },
      };
    },
    ready: () => document.querySelector('[data-win="workspace"]'),
  });
  const { page: p, ok } = t;
  try {
    await p.waitForTimeout(500);
    const item = p.locator('#status-update');
    ok('with no newer build, the tray shows no Update item', await item.isHidden());
    ok('the application menu always offers Pause Chats and Restart', await p.evaluate(() => dinahCommands.rows('launcher').some(r => r.label === 'Pause Chats and Restart')));
    const headerButtons = () => p.evaluate(() => Array.from(document.querySelectorAll('#dinah-launcher .start-header > button.btn')).map(b => b.textContent.trim()));
    ok('the launcher\'s header shows Pause Chats and Restart', (await headerButtons()).includes('Pause Chats and Restart'), JSON.stringify(await headerButtons()));
    await p.evaluate(() => { window.__update = { ready: false, pending: true, pausing: true, working: 1, overdue: true, blockers: ['Same build work'] }; __emit('update:state', window.__update); });
    await item.waitFor();
    ok('same-program restart is visible without claiming an update', (await item.innerText()).includes('Restarting') && !(await item.getAttribute('aria-label')).includes('update'));
    ok('same-program pause retains cancel and the overdue card', await p.evaluate(() => dinahCommands.rows('launcher').some(r => r.label === 'Cancel the Restart') && !!dinahHost.notices.get('dinah-pause-overdue')));
    await p.evaluate(() => dinahHost.notices.get('dinah-pause-overdue').actions[1].run());
    await item.waitFor({state:'hidden'});
    ok('cancelling a same-program restart restores the pause command', await p.evaluate(() => dinahCommands.rows('launcher').some(r => r.label === 'Pause Chats and Restart')));
    await p.evaluate(() => { window.__update = { ready: true, pending: false, working: 2 }; __emit('update:state', window.__update); });
    await item.waitFor();
    ok('a newer build shows Update in the tray', (await item.innerText()).includes('Update'));
    // A toast says so and leaves on the ordinary toast timer, and
    // Notifications keeps the lasting card, whose first step is Pause Chats
    // and Restart and whose second is Restart Now (Paul, 7 December 2026).
    const toast = p.locator('.toast').filter({ hasText: 'A newer build of' });
    await toast.waitFor();
    ok('the toast has no button that would keep it', await toast.locator('button.toast-action').count() === 0);
    const update = await p.evaluate(() => { const e = dinahHost.notices.get('dinah-update'); return e && { actions: e.actions.map(a => a.label + (a.primary ? '*' : '')), body: e.body }; });
    ok('the card offers Pause Chats and Restart first and Restart Now second', !!update && update.actions.join('|') === 'Pause Chats and Restart*|Restart Now…', JSON.stringify(update));
    ok('the card\'s words say what each does', !!update && /Pause Chats and Restart/.test(update.body) && /Restart Now/.test(update.body) && /carry on/.test(update.body), JSON.stringify(update));
    // The header is drawn again in a frame after the commands change, so the test
    // waits for the button rather than reading the header at once.
    const added = await p.waitForFunction(() => Array.from(document.querySelectorAll('#dinah-launcher .start-header > button.btn')).some(b => b.textContent.trim() === 'Restart When Chats Finish'), null, { timeout: 5000 }).then(() => true, () => false);
    ok('a newer build adds Restart When Chats Finish to the launcher\'s header', added, JSON.stringify(await headerButtons()));
    await p.waitForTimeout(7000);
    ok('the toast leaves by itself', !(await toast.isVisible()));
    // Restart Now's promise waits for the question to be answered, so it is
    // not returned to the test, which answers the question next.
    await p.evaluate(() => { dinahHost.notices.get('dinah-update').actions[1].run(); });
    await p.locator('#ask[open]').waitFor();
    ok('the card\'s Restart Now asks before restarting', (await p.locator('#ask-body').textContent()).includes('unfinished'));
    await p.locator('#ask-no').click();
    ok('declining the card\'s restart leaves the window as it was', !(await p.evaluate(() => __calls.some(c => c[0] === 'restart' && c[1] === true))));
    await item.click();
    await p.locator('#update-restart').click();
    await p.waitForFunction(() => __calls.some(c => c[0] === 'restart' && c[1] === false));
    await p.waitForFunction(() => document.querySelector('#status-update .status-words').textContent === 'Restarting');
    ok('Restart When Chats Finish waits for the running turns, and the tray says so', (await p.locator('#update-note').textContent()).includes('2 chats are still working'));
    await item.click();
    await p.locator('#update-cancel').click();
    await p.waitForFunction(() => __calls.some(c => c[0] === 'cancel'));
    await p.waitForFunction(() => document.querySelector('#status-update .status-words').textContent === 'Update');
    ok('the restart can be cancelled', true);
    await item.click();
    await p.locator('#update-now').click();
    await p.locator('#ask[open]').waitFor();
    ok('Restart Now asks first and says what ends unfinished', (await p.locator('#ask-body').textContent()).includes('unfinished'));
    await p.locator('#ask-no').click();
    ok('declining leaves the window as it was', !(await p.evaluate(() => __calls.some(c => c[0] === 'restart' && c[1] === true))));
    await item.click();
    await p.locator('#update-now').click();
    await p.locator('#ask-yes').click();
    await p.waitForFunction(() => __calls.some(c => c[0] === 'restart' && c[1] === true));
    ok('accepting restarts at once', true);
    await p.evaluate(() => __emit('update:state', { ready: true, pending: false, working: 0 }));
    await p.waitForFunction(() => dinahCommands.rows('launcher').some(r => r.label === 'Restart When Chats Finish'));
    ok('the Dinah menu offers Restart When Chats Finish', true);
    // The engine sends the count when the update arrives and while a restart waits, and not when
    // chats finish in between, so Restart Now reads the state before it asks.
    await p.evaluate(() => { window.__update = { ready: true, pending: false, working: 2 }; __emit('update:state', window.__update); });
    await p.waitForFunction(() => document.querySelector('#update-note').textContent.includes('newer build'));
    await p.evaluate(() => { window.__update = { ready: true, pending: false, working: 0 }; });
    await item.click();
    await p.locator('#update-now').click();
    await p.locator('#ask[open]').waitFor();
    const quiet = await p.locator('#ask-body').textContent();
    ok('Restart Now asks with the count it reads now, which fell to 0 since the update arrived', /No chat is working/.test(quiet) && !/unfinished/.test(quiet), quiet);
    await p.locator('#ask-no').click();
    // Pause Chats and Restart asks the working chats to stop, says which ones it still waits for,
    // and after two minutes keeps a card in Notifications that restarts anyway or cancels.
    await p.keyboard.press('Escape');
    await item.click();
    await p.locator('#update-pause').click();
    await p.waitForFunction(() => __calls.some(c => c[0] === 'pause'));
    await p.waitForFunction(() => /asked the working chats to pause/.test(document.querySelector('#update-note').textContent));
    const pausing = await p.locator('#update-note').textContent();
    ok('the note names the chats the restart still waits for', pausing.includes('Still working: Fix the Parser, Write the Tests.'), pausing);
    ok('while pausing, the menu offers Cancel the Restart and no second pause', await p.evaluate(() => !document.getElementById('update-cancel').hidden && document.getElementById('update-pause').hidden));
    ok('no card is kept before two minutes', await p.evaluate(() => !dinahHost.notices.get('dinah-pause-overdue')));
    await p.evaluate(() => { window.__update = Object.assign({}, window.__update, { overdue: true, blockers: ['Write the Tests'] }); __emit('update:state', window.__update); });
    await p.waitForFunction(() => !!dinahHost.notices.get('dinah-pause-overdue'));
    const card = await p.evaluate(() => { const e = dinahHost.notices.get('dinah-pause-overdue'); return { title: e.title, description: e.description, actions: e.actions.map(a => a.label) }; });
    ok('after two minutes a card says who has not paused, with Restart Now and Cancel the Restart', card.title.startsWith('1 chat has not paused') && card.description.includes('Write the Tests') && card.actions.join('|') === 'Restart Now…|Cancel the Restart', JSON.stringify(card));
    await p.evaluate(() => dinahHost.notices.get('dinah-pause-overdue').actions[1].run());
    await p.waitForFunction(() => __calls.some(c => c[0] === 'cancel') && !dinahHost.notices.get('dinah-pause-overdue'));
    ok('Cancel the Restart on the card cancels, and the card goes', await p.evaluate(() => !document.getElementById('update-pause').hidden));
    await p.evaluate(() => __emit('update:state', { ready: false, pending: false, working: 0 }));
    await p.waitForFunction(() => !dinahHost.notices.get('dinah-update'));
    ok('the Notifications card goes when no newer build is waiting', true);
  } catch (err) {
    t.errors.push(String(err && err.stack || err));
  } finally {
    await t.close();
  }
})();
