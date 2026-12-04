const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ state: { workspace: 'C:/Fixture', recent: ['C:/Fixture'], defaultProvider: 'codex', showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'tools-chat', provider: 'codex', cwd: 'C:/Fixture', title: 'Tool display fixture', open: true, working: false, queued: [] });
    const row = (seq, role, text, extra) => Object.assign({ foundation: true, seq: String(seq), role, text, provider: 'codex', providerSessionId: 'attachment-a', hostTurn: '1', sessionId: 'tools-chat', messageComplete: true }, extra);
    const tool = (seq, id, title, status, output, extra) => row(seq, 'tool', title + '\nStatus: ' + status + '\n\n' + output, Object.assign({ toolCallId: id, toolTitle: title, toolStatus: status }, extra));
    return {
      FoundationChat: async () => Object.assign(info(), { activeSessionId: window.__attachment || 'attachment-b' }), AgentProviders: async () => [{ id: 'codex', name: 'Codex', installed: true, available: true }], Sessions: async () => [info()], OpenSessionAt: async () => info(), ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: true, local: true, messages: window.__hideTools ? [] : [
        row(1, 'you', 'Invented tool question.'), row(2, 'thought', 'Joined '), row(3, 'thought', 'thought.'),
        tool(4, 'applet-call', 'Read handoff', 'in_progress', ''), tool(5, 'applet-call', '', 'completed', 'Applet result α😀'),
        tool(6, 'bus-call', '', 'completed', 'Bus result from first visible update'),
        tool(7, 'failed-call', 'Locate invented file', 'failed', 'Invented failure'),
        row(8, 'agent', '**Finished** with the tool results.'), row(9, 'status', 'Turn ended: end_turn'),
        row(10, 'you', 'Second turn.', { hostTurn: '2' }), tool(11, 'applet-call', 'Second call', 'completed', 'Second result', { hostTurn: '2' }),
        tool(12, 'applet-call', 'Other attachment call', 'completed', 'Third result', { providerSessionId: 'attachment-b', hostTurn: '2' }),
        row(13, 'delivered', 'Invented incoming bus message.', { delivered: { id: 91, from: 'Invented sender' } }),
        row(14, 'sent', 'Invented outgoing bus message.', { delivered: { id: 92, roomTitle: 'Invented group' } })
      ] })
    };
  }});
  const p = t.page;
  const open = () => p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'tools-chat' }));
  const log = () => p.locator('.win.active [data-view-id="logs"]');
  async function verify() {
    await log().locator('.tool-row').last().waitFor({ state: 'attached' }); await t.settled();
    assert.equal(await log().locator('.tool-row').count(), 5);
    assert.equal(await log().locator('.work-group').count(), 3);
    assert.deepEqual(await log().locator('.tool-group-words').allTextContents(), ['3 tool calls', '1 tool call', '1 tool call']);
    const calls = await log().locator('.tool-row').evaluateAll(rows => rows.map(row => ({ name: row.querySelector('.tool-title').textContent, badge: row.querySelector('.badge').textContent, output: row.querySelector('.tool-output').textContent })));
    assert.equal(calls[0].name, 'Read handoff'); assert.equal(calls[0].badge, 'finished'); assert.equal(calls[0].output, 'Applet result α😀');
    assert.equal(calls[1].output, 'Bus result from first visible update'); assert.equal(calls[2].badge, 'error');
    assert.equal(await log().locator('.thought').textContent(), 'Joined thought.');
    assert.equal(await log().getByText(/unknown|Turn ended:|end_turn/i).count(), 0);
    assert.equal(await log().locator('.delivered-row').count(), 2);
  }
  try {
    await open(); await verify();
    assert.deepEqual(await log().locator('.work-title').allTextContents(), ['Worked', 'Worked', 'Worked']);
    t.ok('bounded page joins call updates, fences turn and attachment identities and counts generic calls', true);
    await p.evaluate(() => __emit('agent:turn', { sessionId: 'tools-chat', providerSessionId: 'attachment-b', hostTurn: '2', stopReason: 'end_turn', seconds: 3 }));
    await t.settled(); assert.match((await log().locator('.work-title').allTextContents())[2], /Worked for/);
    await p.evaluate(() => __emit('agent:update', { sessionId: 'tools-chat', update: { sessionUpdate: 'foundation_changed' } }));
    await verify(); assert.match((await log().locator('.work-title').allTextContents())[2], /Worked for/);
    t.ok('known live duration survives a stored display refresh without estimating historical durations', true);
    await p.locator('.win.active [data-win-action="maximize"]').click();
    await log().locator('.work-group').first().locator('.card-toggle').click();
    await p.locator('.win.active [data-view-id="activity"]').hover();
    await p.mouse.wheel(0, -10000); await t.settled();
    await t.shot('foundation-tool-display');
    const key = await p.locator('.win.active').getAttribute('data-win'); await p.evaluate(key => pudlWindows.close(key), key); await open(); await verify();
    t.ok('tool, thought and bus presenters survive close and reopen', true);
    await p.reload(); await t.waitReady(); await open(); await verify();
    t.ok('reload reconstructs tool and bus presentation from bounded rows', true);
    const latest = p.locator('.win.active [data-view-id="jump-end"]');
    if (await latest.isVisible()) await latest.click();
    await p.evaluate(() => { window.__hideTools = true; __emit('agent:update', { sessionId: 'tools-chat', update: { sessionUpdate: 'foundation_changed' } }); });
    await log().locator('.tool-row').first().waitFor({ state: 'detached' });
    await p.evaluate(() => {
      __emit('agent:turn', { sessionId: 'tools-chat', providerSessionId: 'attachment-b', hostTurn: '2', stopReason: 'end_turn', seconds: 7 });
      window.__hideTools = false;
      __emit('agent:update', { sessionId: 'tools-chat', update: { sessionUpdate: 'foundation_changed' } });
    });
    await verify(); assert.match((await log().locator('.work-title').allTextContents())[2], /Worked for 7/);
    t.ok('an identified terminal arriving before its display retains the recorded duration', true);
    await p.evaluate(() => {
      __emit('agent:turn', { sessionId: 'tools-chat', providerSessionId: 'attachment-a', hostTurn: '1', stopReason: 'end_turn', seconds: 99 });
      __emit('agent:turn', { sessionId: 'tools-chat', stopReason: 'end_turn', seconds: 55 });
      __emit('agent:turn', { sessionId: 'tools-chat', providerSessionId: 'attachment-b', hostTurn: '2', stopReason: 'end_turn', seconds: 0 });
      __emit('agent:update', { sessionId: 'tools-chat', update: { sessionUpdate: 'foundation_changed' } });
    });
    await verify();
    assert.deepEqual(await log().locator('.work-title').allTextContents(), ['Worked', 'Worked', 'Worked for 0 s']);
    t.ok('zero seconds is preserved while stale and unidentified terminals cannot time groups', true);
    const closedKey = await p.locator('.win.active').getAttribute('data-win');
    await p.evaluate(key => { window.__attachment = 'attachment-c'; pudlWindows.close(key); }, closedKey);
    await open();
    await p.evaluate(() => {
      __emit('agent:turn', { sessionId: 'tools-chat', providerSessionId: 'attachment-b', hostTurn: '2', stopReason: 'end_turn', seconds: 88 });
      __emit('agent:update', { sessionId: 'tools-chat', update: { sessionUpdate: 'foundation_changed' } });
    });
    await verify(); assert.deepEqual(await log().locator('.work-title').allTextContents(), ['Worked', 'Worked', 'Worked']);
    t.ok('view close and attachment replacement clear cached duration and reject the retired attachment', true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
