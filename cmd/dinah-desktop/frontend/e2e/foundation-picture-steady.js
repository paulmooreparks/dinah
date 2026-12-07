// A picture the person sent keeps its element and its source while the chat
// works. On 7 December 2026 a sent screenshot flickered in a working chat:
// every refresh of the saved history rebuilt a message that had a picture,
// because only a message without pictures kept its row, and the picture's
// address carries the history's fence, which moves on as the chat adds rows.
const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ init: () => {
    let real;
    Object.defineProperty(window, 'dinahSessionLifecycle', { configurable: true, get: () => real, set: value => {
      real = { create: adapter => { window.__steadyStore = adapter.store; return value.create(adapter); } };
    } });
  }, app: () => {
    window.__steadyFence = 1;
    const info = () => ({ sessionId: 'steady', provider: 'claude', cwd: 'C:/Fixture', title: 'Invented picture chat', open: true, working: true });
    const row = (seq, role, text) => ({ foundation: true, seq: String(seq), role, text, provider: 'claude', providerSessionId: 'attachment', hostTurn: '1', messageComplete: true });
    const picture = () => ({ url: '/foundation/picture?chat=steady&source=steady&seq=1&fence=' + __steadyFence + '&hash=invented', key: 'steady:1:invented', mimeType: 'image/png', width: 10, height: 10 });
    return { Sessions: async () => [info()], FoundationChat: async () => ({ ...info(), activeSessionId: 'attachment', workspace: 'C:/Fixture' }), ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: true, messages: [{ ...row(1, 'you', 'Here is the screenshot.'), images: [picture()] },
        ...Array.from({ length: __steadyFence }, (_, i) => row(2 + i, 'agent', 'Step ' + (i + 1) + '.'))] }) };
  }});
  try {
    const p = t.page;
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'steady' }));
    await p.getByText('Step 1.', { exact: true }).waitFor(); await t.settled();
    const before = await p.evaluate(() => {
      const s = __steadyStore.get('steady'), img = s.log.querySelector('[data-foundation-seq="1"] .sent-images img');
      window.__steadyPicture = img; window.__steadyRow = s.log.querySelector('[data-foundation-seq="1"]');
      return img ? img.getAttribute('src') : null;
    });
    assert.ok(before, 'the sent picture is drawn');
    for (let step = 2; step <= 4; step++) {
      await p.evaluate(fence => { __steadyFence = fence; __emit('agent:update', { sessionId: 'steady', update: { sessionUpdate: 'foundation_changed' } }); }, step);
      await p.getByText('Step ' + step + '.', { exact: true }).waitFor(); await t.settled();
    }
    const after = await p.evaluate(() => {
      const s = __steadyStore.get('steady'), row = s.log.querySelector('[data-foundation-seq="1"]'), img = row && row.querySelector('.sent-images img');
      return { sameRow: row === __steadyRow, samePicture: img === __steadyPicture, src: img && img.getAttribute('src'), pictures: row ? row.querySelectorAll('.sent-images img').length : 0 };
    });
    t.ok('the sent message keeps its row through refreshes', after.sameRow, JSON.stringify(after));
    t.ok('the sent picture keeps its element', after.samePicture, JSON.stringify(after));
    t.ok('the sent picture keeps its source', after.src === before, JSON.stringify({ before, after: after.src }));
    t.ok('the message still has one picture', after.pictures === 1, JSON.stringify(after));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
