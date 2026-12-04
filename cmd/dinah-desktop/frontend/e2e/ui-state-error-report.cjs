const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ ready: 'workbench', init: () => { window.__stateNotices = []; }, app: () => ({
    Notifications: async () => [],
    SaveNotification: async notice => { __stateNotices.push(notice); return notice; }
  }) });
  try {
    await t.page.evaluate(async () => {
      await dinahWorkbench.open('settings');
      document.dispatchEvent(new CustomEvent('dinah:ui-state-error', { detail: 'remove C:/Invented/ui-state.json.pending: sharing violation' }));
    });
    await t.page.waitForFunction(() => __stateNotices.length >= 1);
    await t.settled();
    const notices = await t.page.evaluate(() => __stateNotices);
    assert.equal(notices.length, 1);
    assert.match(JSON.stringify(notices), /Your window layout could not be saved or restored/);
    assert.doesNotMatch(JSON.stringify(notices), /Invented|pending|sharing violation/);
    assert.equal((await t.calls('Log')).some(call => JSON.stringify(call).includes('C:/Invented/ui-state.json.pending')), true);
    t.ok('one genuine UI-state failure creates one plain notification and retains diagnostic details in the log', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
