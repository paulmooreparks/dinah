const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }),
    RenderD2: async () => '<svg xmlns="http://www.w3.org/2000/svg" width="160" height="80" viewBox="0 0 160 80"><rect width="160" height="80" fill="#bd4553"/><text x="10" y="40">Invented diagram</text></svg>' }) });
  const p = t.page;
  try {
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:rich-closed' }));
    await p.evaluate(() => {
      const picture = document.createElement('canvas'); picture.width = 32; picture.height = 24;
      const drawing = picture.getContext('2d'); drawing.fillStyle = '#277da8'; drawing.fillRect(0, 0, 32, 24);
      const data = picture.toDataURL('image/png').split(',')[1];
      __emit('agent:updates', { sessionId: 'codex:rich-closed', updates: [
      { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Invented diagram.\n\n```d2\na -> b\n```\n' } },
      { sessionUpdate: 'user_message_chunk', content: { type: 'text', text: 'Invented attached picture.' } },
      { sessionUpdate: 'user_message_chunk', content: { type: 'image', name: 'invented.png', mimeType: 'image/png', data } },
      { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Beginning of the long message. ' + 'Invented long content. '.repeat(2000) } },
      { sessionUpdate: 'tool_call', toolCallId: 'rich-command', title: 'Invented command', kind: 'execute', status: 'completed', content: [{ type: 'content', content: { type: 'text', text: 'Invented tool output. '.repeat(1800) } }] }
      ] });
    });
    await p.locator('.win.active .sent-images img').evaluate(image => { image.loading = 'eager'; });
    try {
      await p.waitForFunction(() => document.querySelector('.win.active .msg-diagram svg') && document.querySelector('.win.active .sent-images img')?.naturalWidth && document.querySelector('.win.active .bounded-text-controls'));
    } catch (error) {
      const state = await p.evaluate(() => ({ diagram: !!document.querySelector('.win.active .msg-diagram svg'),
        diagramError: document.querySelector('.win.active .msg-diagram-error')?.textContent,
        image: [...document.querySelectorAll('.win.active img')].map(image => ({ complete: image.complete, width: image.naturalWidth, cls: image.parentElement.className })),
        paged: !!document.querySelector('.win.active .bounded-text-controls'),
        calls: __bridgeCalls.filter(call => call[0] === 'RenderD2'),
        rows: [...document.querySelectorAll('.win.active .activity-row')].map(row => ({ cls: row.className, length: row.textContent.length })) }));
      throw new Error('Rich-content setup did not finish: ' + JSON.stringify(state), { cause: error });
    }
    await p.locator('.win.active .bounded-text-controls button').first().click(); await t.settled();
    await p.evaluate(() => {
      document.querySelector('.win.active .tool-detail').open = true;
      document.querySelector('.win.active .msg-diagram details').open = true;
      pudlDisclose.set(document.querySelector('.win.active .work-group .card'), true);
    });
    await t.settled();
    await p.evaluate(key => {
      window.__richRead = () => {
        const win = document.querySelector('[data-win-layer] > [data-win="' + CSS.escape(key) + '"]');
        if (!win || win.hidden) return null;
        const log = win.querySelector('[data-view-id="logs"]'), copy = log.cloneNode(true); copy.querySelectorAll('time').forEach(time => time.remove());
        const image = win.querySelector('.sent-images img'), diagram = win.querySelector('.msg-diagram svg'), cover = image?.parentElement.querySelector('.retained-image-cover');
        const retainedPixels = cover && [...cover.getContext('2d').getImageData(0, 0, 1, 1).data].join(',') === '39,125,168,255';
        return { text: copy.textContent, image: !!retainedPixels || !!image?.complete && image.naturalWidth > 0,
          imageRect: image && [image.getBoundingClientRect().width, image.getBoundingClientRect().height],
          diagram: !!diagram, diagramRect: diagram && [diagram.getBoundingClientRect().width, diagram.getBoundingClientRect().height],
          toolOpen: win.querySelector('.tool-detail')?.open, sourceOpen: win.querySelector('.msg-diagram details')?.open,
          page: win.querySelector('.bounded-text-controls')?.textContent };
      };
      window.__richBefore = __richRead();
      const decode = HTMLImageElement.prototype.decode; window.__finishRichDecodes = [];
      HTMLImageElement.prototype.decode = function () { return new Promise((resolve, reject) => __finishRichDecodes.push(() => decode.call(this).then(resolve, reject))); };
      pudlWindows.close(key);
      window.__richFrames = []; window.__recordRich = true;
      function frame() { if (!__recordRich) return; const read = __richRead(); if (read) __richFrames.push(read); requestAnimationFrame(frame); } requestAnimationFrame(frame);
    }, key);
    await p.evaluate(() => dinahOpenChat('codex:rich-closed'));
    await p.waitForFunction(() => __richFrames.length > 0); await t.settled();
    const result = await p.evaluate(() => { __recordRich = false; return { before: __richBefore, frames: __richFrames }; });
    t.ok('the first and every reopened frame preserve the diagram, decoded image, long-message page and disclosures', result.frames.every(frame => JSON.stringify(frame) === JSON.stringify(result.before)), JSON.stringify({ before: { ...result.before, text: result.before.text.length }, frames: result.frames.map(frame => ({ ...frame, text: frame.text.length })) }));
    t.ok('retained pixels cover the picture while replacement decoding is held', await p.locator('.win.active .sent-images .retained-image-cover').count() === 1);
    await p.evaluate(() => __finishRichDecodes.forEach(finish => finish()));
    await p.locator('.win.active .tool-copy').click();
    t.ok('reconstructed tool Copy retains its complete visible output', await p.evaluate(() => __runtime.some(call => call[0] === 'ClipboardSetText' && call[1].length > 32768)));
    const pageBefore = await p.locator('.win.active .bounded-text-controls').textContent();
    await p.locator('.win.active .bounded-text-controls').getByRole('button', { name: 'Next', exact: true }).click(); await t.settled();
    t.ok('reconstructed long-message paging still works', await p.locator('.win.active .bounded-text-controls').textContent() !== pageBefore);
    await p.locator('.win.active .msg-diagram .media-expand').click();
    t.ok('the reconstructed diagram expansion button opens the diagram', await p.locator('#media-viewer').evaluate(dialog => dialog.open && !!dialog.querySelector('svg')));
    await p.locator('#media-viewer [data-media-close]').click();
    await p.locator('.win.active .media-image-frame .media-expand').click();
    t.ok('the reconstructed picture expansion button opens the picture', await p.locator('#media-viewer').evaluate(dialog => dialog.open && !!dialog.querySelector('img')));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
