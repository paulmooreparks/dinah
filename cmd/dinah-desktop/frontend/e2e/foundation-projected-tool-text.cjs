const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ state: { showThinking: true }, app: () => {
    const info = () => ({ sessionId: 'projected', provider: 'codex', cwd: 'C:/Fixture', title: 'Invented projection', open: true, working: false, queued: [] });
    return { Sessions: async () => [info()], FoundationChat: async () => ({ id: 'projected', workspace: 'C:/Fixture', title: 'Invented projection', provider: 'codex', activeSessionId: 'attachment' }), ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: true, messages: [
        { foundation: true, seq: 'original-item', role: 'tool', text: 'First output.', toolOutput: true, toolCallId: 'call', toolTitle: 'Invented tool', toolStatus: 'completed', providerSessionId: 'attachment', hostTurn: '1', textSource: { token: 'invented-source', offset: '13', bytes: '27' }, messageComplete: true },
        ...['bad-one', 'bad-two'].map(seq => ({ foundation: true, seq, role: 'tool', text: 'Distinct unattributed output.', toolOutput: true, isolatedItem: true, toolCallId: 'same-untrusted-call', toolTitle: 'Standalone tool', toolStatus: 'completed', providerSessionId: 'attachment', hostTurn: '1', messageComplete: true })),
        ...['thought-one', 'thought-two'].map(seq => ({ foundation: true, seq, role: 'thought', text: 'Same standalone summary.', isolatedItem: true, providerSessionId: 'attachment', hostTurn: '1', messageComplete: true })),
        { foundation: true, seq: 'reply', role: 'agent', text: 'Readable interim reply.', providerSessionId: 'attachment', hostTurn: '1', messageComplete: true }
      ] }),
      ReadChatDisplayText: async q => { window.__textReads = (window.__textReads || 0) + 1; if (q.source !== 'invented-source') throw new Error('Unexpected source'); return { text: q.offset === '0' ? 'First output.' : 'Second output.', next: '27', done: true }; }
    };
  }});
  const p = t.page;
  try {
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'projected' }));
    const win = p.locator('.win.active');
    const first = win.locator('.tool-row').first();
    await first.waitFor({ state: 'attached' }); await t.settled();
    assert.equal(await p.evaluate(() => window.__textReads || 0), 0);
    await win.locator('.card-toggle').click();
    await first.locator('.tool-detail > summary').click();
    assert.match(await first.locator('.tool-output').textContent(), /First output/);
    await first.locator('.tool-output').getByRole('button', { name: 'Next', exact: true }).click();
    await p.waitForFunction(() => window.__textReads === 1);
    assert.match(await first.locator('.tool-output').textContent(), /Second output/);
    assert.equal(await win.locator('.tool-row').count(), 3);
    assert.equal(await win.locator('.thought').count(), 2);
    assert.match(await win.locator('.msg-row .msg-text').textContent(), /Readable interim reply/);
    const key = await win.getAttribute('data-win');
    await p.evaluate(key => pudlWindows.close(key), key);
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'projected' }));
    await p.locator('.win.active .tool-row').first().waitFor({ state: 'attached' }); await t.settled();
    assert.equal(await p.locator('.win.active .tool-output .bounded-text-controls').count(), 1);
    assert.equal(await p.locator('.win.active .thought').count(), 2);
    t.ok('projected tool output remains lazy and addressable through reopen', true);
    await t.shot('foundation-projected-tool-text');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
