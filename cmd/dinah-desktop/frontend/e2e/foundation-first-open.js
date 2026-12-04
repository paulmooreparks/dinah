const assert = require('node:assert/strict');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ state: { showThinking: true }, app: () => {
    const opened = new Set(['neighbor']);
    const info = id => ({ sessionId: id, provider: 'claude', cwd: 'C:/Fixture', title: id, open: opened.has(id), working: false });
    window.__openStages = [];
    return {
      Sessions: async () => [info('reader'), info('neighbor')],
      FoundationChat: async id => { __openStages.push('metadata:' + id); return { ...info(id), workspace: 'C:/Fixture', activeSessionId: 'invented-attachment' }; },
      ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async id => {
        __openStages.push('read:' + id);
        if (id === 'reader' && !window.__readerReleased) await new Promise(resolve => { window.__releaseReader = () => { window.__readerReleased = true; resolve(); }; });
        return { available: true, complete: true, messages: Array.from({ length: id === 'reader' ? 64 : 1 }, (_, i) => ({ foundation: true, seq: String(i + 1), role: i % 2 ? 'thought' : 'agent', text: 'Invented saved message ' + i + '. ' + 'Readable saved paragraph. '.repeat(20), provider: 'claude', messageComplete: true })) };
      },
      OpenSessionAt: async (ws, id) => { __openStages.push('provider-open:' + id); opened.add(id); return info(id); },
      SessionOptions: async id => { __openStages.push('options:' + id); return []; }
    };
  }});
  const p = t.page;
  try {
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'neighbor' }));
    await t.settled();
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'reader' }));
    await p.waitForFunction(() => !!window.__releaseReader);
    await p.evaluate(() => {
      dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'neighbor' });
      __releaseReader();
    });
    try { await p.waitForFunction(() => __openStages.includes('provider-open:reader'), null, { timeout: 5000 }); }
    catch (error) {
      console.log(JSON.stringify(await p.evaluate(() => ({ stages: __openStages, queue: dinahRender.diagnostics() }))));
      await t.shot('foundation-first-open-blocked');
      throw error;
    }
    await t.settled();
    assert.ok(await p.evaluate(() => __openStages.includes('options:reader')), 'first-open must finish restoring options in a background window');
    assert.ok(await p.evaluate(() => document.querySelector('.win.active').textContent.includes('neighbor')), 'restoring history must preserve the foreground window');
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'reader' }));
    await p.waitForFunction(() => { const replay = document.querySelector('.win.active [data-view-id="replay"]'); return replay.hidden || !replay.textContent.includes('Reading the saved conversation'); });
    await t.settled();
    t.ok('invented closed first-open completes detached history, provider open and options while another window is foreground', true);
    await t.shot('foundation-first-open');
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
