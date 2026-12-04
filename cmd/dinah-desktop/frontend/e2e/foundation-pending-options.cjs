const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
const { choose, press, openMenu } = require('./lib/commands');
(async () => {
  const t = await launch({ viewport: { width: 1600, height: 1000 }, state: { defaultProvider: 'codex', pinned: ['initial', 'other', 'third'] }, app: () => {
    const info = () => ({ sessionId: 'pending', provider: 'codex', cwd: 'C:/Fixture', title: 'Invented pending choices', open: true, working: true, queued: [], chatState: { life: 'open', window: true, exec: { state: 'working', why: 'Turn in progress' } } });
    const options = () => [
      { id: 'model', category: 'model', type: 'select', currentValue: 'initial', options: [{ value: 'initial', name: 'Initial Model' }, { value: 'other', name: 'Other Model' }, { value: 'third', name: 'Third Model' }] },
      { id: 'mode', category: 'mode', type: 'select', currentValue: 'ask', options: [{ value: 'ask', name: 'Ask' }, { value: 'agent', name: 'Agent' }] },
      { id: 'effort', category: 'thought_level', type: 'select', currentValue: 'low', options: [{ value: 'low', name: 'Low' }, { value: 'high', name: 'High' }] }
    ];
    const snapshot = () => ({ sessionId: 'pending', options: options(), pending: JSON.parse(sessionStorage.getItem('pending-options') || '{}'), stateGen: 'options-owner', stateVer: Number(sessionStorage.getItem('option-version') || '1') });
    window.__setPending = (pending, error) => { sessionStorage.setItem('pending-options', JSON.stringify(pending)); sessionStorage.setItem('option-version', String(snapshot().stateVer + 1)); __emit('agent:options', { ...snapshot(), error }); };
    return {
      Sessions: async () => [info()], FoundationChat: async () => ({ id: 'pending', workspace: 'C:/Fixture', provider: 'codex', title: 'Invented pending choices', activeSessionId: 'attachment' }), ReadChatDisplay: async () => ({ available: true, complete: true, messages: [] }), ReadChatDisplayPrompts: async () => [],
      SessionOptions: async () => { throw Error('Atomic option getter must be used'); }, SessionOptionState: async () => { const result = snapshot(); if (window.__holdOptions) await new Promise(resolve => { window.__releaseOptions = resolve; }); return result; }, SessionOptionNeedsReopen: async () => false,
      SetSessionOption: async (id, option, value) => { const next = snapshot().pending; if (options().find(o => o.id === option).currentValue === value) delete next[option]; else next[option] = value; window.__setPending(next); return options(); }
    };
  }});
  const p = t.page, win = p.locator('.win.active');
  const open = () => p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'pending' }));
  const model = () => win.locator('[data-command="model"] .toolbar-words');
  try {
    await open(); await win.locator('[data-win-action="maximize"]').click(); await choose(p, win, 'model', 'Other Model'); await model().filter({ hasText: 'Other Model (next turn)' }).waitFor({ state: 'attached' });
    await choose(p, win, 'model', 'Third Model'); await model().filter({ hasText: 'Third Model (next turn)' }).waitFor({ state: 'attached' });
    await choose(p, win, 'model', 'Initial Model'); await model().filter({ hasText: 'Initial Model' }).waitFor({ state: 'attached' }); assert.doesNotMatch(await model().textContent(), /next turn/);
    await choose(p, win, 'mode', 'Agent'); await win.locator('[data-command="mode"] .toolbar-words').filter({ hasText: 'Agent (next turn)' }).waitFor({ state: 'attached' });
    await press(p, win, 'effort'); await p.locator('.effort-panel [data-level="high"]').click(); await t.settled();
    assert.match(await win.locator('[data-command="effort"]').getAttribute('title'), /next turn/);
    await choose(p, win, 'model', 'Other Model');
    await p.reload(); await t.waitReady(); await open(); await model().filter({ hasText: 'Other Model (next turn)' }).waitFor({ state: 'attached' });
    await p.evaluate(() => { window.__holdOptions = true; window.__resync(); }); await p.waitForFunction(() => !!window.__releaseOptions);
    await p.evaluate(() => { window.__setPending({ model: 'third', mode: 'agent', effort: 'high' }); window.__holdOptions = false; window.__releaseOptions(); });
    await model().filter({ hasText: 'Third Model (next turn)' }).waitFor({ state: 'attached' }); await t.settled(); assert.match(await model().textContent(), /Third Model/);
    await p.evaluate(() => window.__setPending({})); await model().filter({ hasText: 'Initial Model' }).waitFor({ state: 'attached' }); assert.doesNotMatch(await model().textContent(), /next turn/);
    t.ok('pending choices replace, cancel, restore atomically and reject stale reads without changing confirmed values', true);
    await p.evaluate(() => window.__setPending({ model: 'other', mode: 'agent', effort: 'high' }));
    await model().filter({ hasText: 'Other Model (next turn)' }).waitFor({ state: 'attached' });
    await openMenu(p, win, 'model');
    await t.shot('foundation-pending-options');
    await p.keyboard.press('Escape');
    await p.evaluate(() => { window.__setPending({}, 'Invented apply-time refusal'); window.__setPending({}); });
    const refusal=p.locator('.toast').filter({hasText:'Invented apply-time refusal'});
    await refusal.waitFor(); await refusal.hover(); await t.settled();
    assert.equal(await refusal.count(),1);
    assert.equal((await t.calls('Log')).filter(call=>call[2]==='error'&&call[3]==='Invented apply-time refusal').length,1);
    assert.doesNotMatch(await model().textContent(),/next turn/);
    t.ok('an apply-time refusal remains visible once after the trailing authoritative options snapshot',true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
