const assert = require('node:assert/strict');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ ready: 'workbench', app: () => {
    const state = { life: 'open', exec: { state: 'working', why: 'Turn in progress' } };
    const rows = [
      { chatId: 'ready-chat', sessionId: 'ready-chat', title: 'Invented ready chat', cwd: 'C:/Fixture', provider: 'codex', resolution: 'ready', chatState: state },
      { chatId: 'repair-chat', sessionId: 'repair-chat', title: 'Invented repair chat', cwd: 'C:/Fixture', provider: 'codex', resolution: 'repair', reason: 'Invented repair requirement', chatState: { life: 'closed' } }
    ];
    return {
      SavedChats: async () => ({ generation: 'ready-fixture', chats: rows }),
      OrgChart: async () => ({ generation: 'ready-fixture', chats: [], teams: [], groups: [] }),
      OpenSessionAt: async (cwd, id) => ({ sessionId: id, cwd, title: 'Invented ready chat', provider: 'codex', open: true, queued: [] }),
      OrgChartActions: async chatId => ({ chatId, title: 'Chat', actions: [], unavailable: [{ kind: 'delete_chat', reason: 'Delete Chat is unavailable until the Recycle Bin is restored.' }] })
    };
  } });
  const p = t.page;
  try {
    await p.evaluate(() => dinahWorkbench.open('org-chart'));
    const ready = p.locator('[data-org-chat="ready-chat"]');
    const repair = p.locator('[data-org-chat="repair-chat"]');
    await ready.waitFor();
    assert.equal(await ready.locator('.org-chart-state').innerText(), 'Working');
    assert.equal(await ready.locator('a.oc-chat-title[href]').count(), 1);
    assert.equal(await ready.locator('.org-chart-actions-button').count(), 1);
    assert.equal(await repair.locator('a, button').count(), 0);
    assert.match(await repair.locator('.org-chart-state').innerText(), /Needs attention/);
    await ready.locator('.org-chart-actions-button').click();
    const menu = p.locator('.context-menu:popover-open, .menu-panel:popover-open').last();
    await menu.waitFor();
    const actions = await menu.innerText();
    assert.match(actions, /Open Chat/);
    assert.equal(await menu.locator('.menu-action').filter({ hasText: 'Delete Chat' }).isDisabled(), true);
    await p.keyboard.press('Escape');
    await ready.click({ button: 'right' });
    await menu.waitFor();
    assert.equal(await menu.innerText(), actions);
    await p.keyboard.press('Escape');
    await ready.locator('a.oc-chat-title').click();
    await p.waitForFunction(() => __bridgeCalls.some(call => call[0] === 'OpenSessionAt' && call[2] === 'ready-chat'));
    await p.locator('.win.active textarea[data-view-id="prompt"]').waitFor();
    t.ok('ready inventory rows retain real status, opening links and actions while repair rows remain guarded', true);
    await p.evaluate(() => dinahWorkbench.open('org-chart'));
    await t.shot('foundation-org-chart');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
