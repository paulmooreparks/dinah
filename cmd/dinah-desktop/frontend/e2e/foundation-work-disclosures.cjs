const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1600, height: 1000 }, app: () => {
    const info = () => ({ sessionId: 'groups', provider: 'codex', cwd: 'C:/Fixture', title: 'Invented groups', open: true, working: true, queued: [], chatState: { life: 'open', window: true, exec: { state: 'working', why: 'Turn in progress' } } });
    const row = (seq, role, text, extra) => Object.assign({ foundation: true, seq: String(seq), role, text, provider: 'codex', providerSessionId: 'attachment', hostTurn: '1', messageComplete: true }, extra);
    const tool = (seq, status) => row(seq, 'tool', 'Invented call ' + seq + '\nStatus: ' + status, { toolCallId: String(seq), toolTitle: 'Invented call ' + seq, toolStatus: status });
    return { Sessions: async () => [info()], FoundationChat: async () => ({ id: 'groups', workspace: 'C:/Fixture', title: 'Invented groups', provider: 'codex', activeSessionId: 'attachment' }), ReadChatDisplayPrompts: async () => [], ReadChatDisplay: async () => {
      window.__reads = (window.__reads || 0) + 1;
      return { available: true, complete: true, work: { providerSessionId: 'attachment', hostTurn: '1', active: true }, messages: [tool(1, 'completed'), row(2, 'agent', 'First interim reply.'), tool(3, 'completed'), row(4, 'agent', 'Second interim reply.'), tool(5, 'in_progress'), ...(window.__trailingReply?[row(6,'agent','Later interim reply closes the group.')]:[])] };
    } };
  }});
  const p = t.page, win = p.locator('.win.active');
  try {
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'groups' }));
    await win.locator('[data-win-action="maximize"]').click();
    const groups = win.locator('.work-group'); await groups.last().waitFor(); await t.settled();
    assert.equal(await groups.count(), 3);
    assert.deepEqual(await groups.locator('.work-title').allTextContents(), ['Worked', 'Worked', 'Working...']);
    await groups.nth(0).locator('.card-toggle').click();
    await groups.nth(0).locator('.tool-detail > summary').click();
    await groups.nth(2).locator('.card-toggle').click();
    const reads = await p.evaluate(() => __reads); await t.emit('agent:update', { sessionId: 'groups', update: { sessionUpdate: 'foundation_changed' } }); await p.waitForFunction(reads => __reads > reads, reads); await t.settled();
    assert.deepEqual(await groups.locator('.card-toggle').evaluateAll(items => items.map(item => item.getAttribute('aria-expanded'))), ['true', 'false', 'true']);
    assert.deepEqual(await groups.locator('.tool-detail').evaluateAll(items => items.map(item => item.open)), [true, false, false]);
    assert.deepEqual(await groups.locator('.work-title').allTextContents(), ['Worked', 'Worked', 'Working...']);
    t.ok('same-turn groups retain separate disclosure and nested-detail state; only latest group is Working', true);
    await t.shot('foundation-work-disclosures');
    const nextReads=await p.evaluate(()=>__reads);
    await p.evaluate(()=>{window.__trailingReply=true;__emit('agent:update',{sessionId:'groups',update:{sessionUpdate:'foundation_changed'}});});
    await p.waitForFunction(reads=>__reads>reads,nextReads);await t.settled();
    assert.equal(await win.locator('[data-view-id="live-work"] .work-group').count(),0,'a later interim reply must keep the earlier group closed');
    assert.deepEqual(await groups.locator('.work-title').allTextContents(),['Worked','Worked','Worked']);
    t.ok('a trailing interim reply prevents reactivation of the last closed group',true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
