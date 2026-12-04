const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => {
    const info = () => ({ sessionId: 'steer', provider: 'codex', cwd: 'C:/Fixture', title: 'Invented steering', open: true, working: true, queued: [], chatState: { life: 'open', window: true, exec: { state: 'working', why: 'Turn in progress' } } });
    return {
      Sessions: async () => [info()], FoundationChat: async () => ({ id: 'steer', workspace: 'C:/Fixture', provider: 'codex', title: 'Invented steering', activeSessionId: 'attachment' }),
      ReadChatDisplayPrompts: async () => [], CanSteer: async () => true,
      ReadChatDisplay: async () => { window.__reads = (window.__reads || 0) + 1; return { available: true, complete: true, messages: [] }; },
      Steer: async () => new Promise((resolve, reject) => { window.__rejectSteer = reject; })
    };
  }});
  const p = t.page;
  const open = () => p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'steer' }));
  const row = () => p.locator('.win.active [data-steer-submission]');
  async function refresh() {
    const reads = await p.evaluate(() => __reads);
    await t.emit('agent:update', { sessionId: 'steer', update: { sessionUpdate: 'foundation_changed' } });
    await p.waitForFunction(reads => __reads > reads, reads); await t.settled();
  }
  try {
    await open();
    await p.locator('.win.active [data-view-id="prompt"]').fill('Invented recoverable steering');
    await p.locator('.win.active [data-view-id="steer-send"]').click();
    await p.waitForFunction(() => !!window.__rejectSteer);
    await refresh();
    assert.equal(await row().count(), 1);
    await t.emit('agent:steer', { sessionId: 'steer', steer: -17, state: 'pending' });
    await row().filter({ hasText: 'waiting for the agent' }).waitFor();
    t.ok('an unreported submission survives replacement and receives its first receipt', true);
    const key = await p.locator('.win.active').getAttribute('data-win');
    await p.evaluate(key => pudlWindows.close(key), key);
    await t.emit('agent:update', { sessionId: 'steer', update: { sessionUpdate: 'foundation_changed' } });
    await t.emit('agent:steer', { sessionId: 'steer', steer: -17, state: 'failed' });
    await p.evaluate(() => __rejectSteer(new Error('Invented uncertain delivery')));
    await t.settled();
    await open();
    await row().locator('.steer-recover').waitFor();
    assert.equal(await row().count(), 1);
    assert.match(await row().textContent(), /delivery unconfirmed/);
    await row().locator('.steer-recover').click();
    assert.equal(await p.locator('.win.active [data-view-id="prompt"]').inputValue(), 'Invented recoverable steering');
    t.ok('failed steering while the view is closed retains its receipt and recovery text', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
