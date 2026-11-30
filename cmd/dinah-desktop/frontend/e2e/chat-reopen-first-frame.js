// Product parity remains separate from the isolated preparation adapter.
const fs = require('node:fs'), path = require('node:path');
const { launch, OUT } = require('./lib/page');

(async () => {
  const t = await launch({ app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  const p = t.page;
  try {
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:first-frame' }));
    await p.evaluate(() => __emit('agent:update', { sessionId: 'codex:first-frame', update: {
      sessionUpdate: 'tool_call', toolCallId: 'large-kept', title: 'Kept output', status: 'completed',
      content: [{ type: 'content', content: { type: 'text', text: 'Invented tool output '.repeat(1000) } }]
    } }));
    await p.waitForFunction(() => [...document.querySelectorAll('.win.active .tool-row')].some(row => row._tool?.text.length > 4096));
    await p.locator('.win.active textarea').first().fill('Unsent retained draft');
    await p.locator('.win.active input[type="file"]').setInputFiles({ name: 'unsent.txt', mimeType: 'text/plain', buffer: Buffer.from('Invented unsent attachment') });
    await p.waitForFunction(() => [...document.querySelectorAll('.win.active .attachment')].some(node => node.textContent.includes('unsent.txt')));
    await t.settled();
    await p.evaluate(route => { window.__parityRoute = route; }, process.env.DINAH_REOPEN_ROUTE || 'link');
    await p.evaluate(key => {
      window.__parityRead = () => {
        const win = [...document.querySelectorAll('[data-win-layer] > .win')].find(node => node.dataset.win === key);
        return win && !win.hidden ? { tools: [...win.querySelectorAll('.tool-row')].map(row => row._tool?.text || ''),
          draft: win.querySelector('textarea')?.value || '', attachment: [...win.querySelectorAll('.attachment')].map(node => node.textContent) } : null;
      };
      window.__parityBefore = __parityRead();
      const openAddress = location.href;
      pudlWindows.close(key);
      const closedAddress = location.href;
      if (window.__parityRoute === 'back') { history.pushState({}, '', openAddress); history.pushState({}, '', closedAddress); }
      const link = document.createElement('a'); link.id = 'parity-reopen'; link.href = openAddress; link.dataset.winOpen = key; link.textContent = 'Reopen'; document.body.appendChild(link);
      window.__parityFrames = []; window.__parityRecording = true;
      function frame() { if (!__parityRecording) return; const value = __parityRead(); if (value) __parityFrames.push(value); requestAnimationFrame(frame); }
      requestAnimationFrame(frame);
    }, key);
    if (process.env.DINAH_REOPEN_ROUTE === 'back') await p.goBack(); else await p.locator('#parity-reopen').click();
    await p.waitForFunction(() => __parityFrames.length > 0);
    await t.settled();
    const result = await p.evaluate(() => { __parityRecording = false; return { before: __parityBefore, frames: __parityFrames }; });
    fs.mkdirSync(OUT, { recursive: true });
    fs.writeFileSync(path.join(OUT, 'pudl-1dfaacaf-product-parity-' + (process.env.DINAH_REOPEN_ROUTE || 'link') + '.json'), JSON.stringify(result, null, 2));
    t.ok('the first and every exposed product frame retain tool text and the complete draft', result.frames.every(value => JSON.stringify(value) === JSON.stringify(result.before)));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
