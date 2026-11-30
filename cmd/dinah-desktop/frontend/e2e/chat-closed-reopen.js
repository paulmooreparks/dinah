const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false, app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  const p = t.page;
  try {
    await t.context.route('**/session-store.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../session-store.js'), 'utf8') +
      '\n{ const create = dinahSessionStore.create; dinahSessionStore.create = function(adapter) { return window.__keptStore = create(adapter); }; }' }));
    await t.context.route('**/chat-applet.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../chat-applet.js'), 'utf8') +
      '\n{ const create = dinahChat.create; dinahChat.create = function(adapter) { return window.__keptChats = create(adapter); }; }' }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:lossless-closed' }));
    await p.evaluate(() => __emit('agent:updates', { sessionId: 'codex:lossless-closed', updates: [
      { sessionUpdate: 'agent_message_chunk', turnId: 'turn', itemId: 'answer', contentMode: 'append', content: { type: 'text', text: 'Before closing.' } },
      { sessionUpdate: 'tool_call', toolCallId: 'kept', title: 'Kept command', status: 'in_progress', content: [{ type: 'content', content: { type: 'text', text: 'Complete output '.repeat(1000) } }] }
    ] }));
    await p.waitForFunction(() => document.querySelector('.win.active .tool-output')?.textContent.length > 4096);
    await p.locator('.win.active textarea').first().fill('Unsent draft with a file');
    await p.locator('.win.active input[type="file"]').setInputFiles({ name: 'unsent.txt', mimeType: 'text/plain', buffer: Buffer.from('Complete invented attachment') });
    await p.waitForFunction(() => __keptChats.current()?.draftState().attachments.length === 1);
    await t.settled();
    for (const route of ['own', 'link', 'back']) {
      const closed = await p.evaluate(key => {
        const box = document.querySelector('.win.active textarea'); box.setSelectionRange(2, 8, 'backward');
        window.__keptAddress = location.href;
        window.__keptBefore = __keptChats.current().draftState();
        pudlWindows.close(key);
        const s = __keptStore.get('codex:lossless-closed');
        const plain = value => value == null || typeof value !== 'object' ? typeof value !== 'function' : !(value instanceof Node) && Object.values(value).every(plain);
        return { closed: !s.view && !s.log, plain: plain(s.closedView.model.snapshot()),
          rows: document.querySelectorAll('#applet-storage .activity-row').length,
          textLength: s.closedView.model.rows().find(row => row.type === 'tool').text.length };
      }, key);
      t.ok(route + ' close releases the controller and DOM while retaining complete tool text as data', closed.closed && closed.plain && closed.rows === 0 && closed.textLength > 4096, JSON.stringify(closed));
      await p.evaluate(route => {
        __emit('agent:update', { sessionId: 'codex:lossless-closed', update: { sessionUpdate: 'tool_call_update', toolCallId: 'kept', status: 'completed',
          content: [{ type: 'content', content: { type: 'text', text: 'Closed update ' + route } }] } });
      }, route);
      await t.settled();
      await p.evaluate(key => {
        window.__keptExpected = __keptStore.get('codex:lossless-closed').closedView.model.rows().find(row => row.type === 'tool').text;
        window.__keptFrames = []; window.__recordKept = true;
        const read = () => {
          if (!__recordKept) return;
          const win = document.querySelector('[data-win-layer] > [data-win="' + CSS.escape(key) + '"]');
          if (win && !win.hidden) __keptFrames.push({ text: win.querySelector('.tool-output')?.textContent,
            draft: win.querySelector('textarea')?.value, attachment: win.querySelector('.attachment-name')?.textContent });
          requestAnimationFrame(read);
        }; requestAnimationFrame(read);
      }, key);
      const beforeReads = (await t.calls('SavedConversation')).length;
      if (route === 'own') await p.evaluate(() => dinahOpenChat('codex:lossless-closed'));
      else if (route === 'link') {
        await p.evaluate(key => { const a = document.createElement('a'); a.id = 'closed-reopen-link'; a.dataset.winOpen = key; a.href = __keptAddress; a.textContent = 'Reopen'; document.body.appendChild(a); }, key);
        await p.locator('#closed-reopen-link').click();
      } else {
        await p.evaluate(() => { const closed = location.href; history.pushState({}, '', __keptAddress); history.pushState({}, '', closed); });
        await p.goBack();
      }
      await p.waitForFunction(() => __keptFrames.length > 0 && __keptChats.current()); await t.settled();
      const shown = await p.evaluate(() => { __recordKept = false; return { frames: __keptFrames, expected: __keptExpected,
        draft: __keptChats.current().draftState(), before: __keptBefore }; });
      t.ok(route + ' first visible frame contains the closed updates and complete draft', shown.frames.every(frame => frame.text === shown.expected && frame.draft === shown.before.text && frame.attachment === 'unsent.txt'), JSON.stringify(shown.frames.map(frame => ({ textLength: frame.text?.length, expectedLength: shown.expected.length, draft: frame.draft, attachment: frame.attachment }))));
      t.ok(route + ' reopen retains file bytes and directional selection', shown.draft.attachments[0].data === Buffer.from('Complete invented attachment').toString('base64') && shown.draft.selectionStart === 2 && shown.draft.selectionEnd === 8 && shown.draft.selectionDirection === 'backward');
      t.ok(route + ' reopen does not read the saved projection', (await t.calls('SavedConversation')).length === beforeReads);
    }
    const second = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:atomic-closed' }));
    await p.waitForFunction(() => { const s = __keptStore.get('codex:atomic-closed'); return s.view && s.info.open && !s.loading; });
    const atomic = await p.evaluate(async ({ key, second }) => {
      __keptChats.current().restoreDraftState({ text: 'Second retained draft', attachments: [], mentions: [] });
      const address = location.href;
      pudlWindows.close(key); pudlWindows.close(second);
      const retained = () => JSON.stringify(['codex:lossless-closed', 'codex:atomic-closed'].map(id => __keptStore.get(id).closedView.model.snapshot()));
      const before = retained(), state = JSON.stringify(pudlWindows.state());
      const layer = document.querySelector('[data-win-layer]'), nodes = [...layer.children], rects = nodes.map(node => JSON.stringify(node.getBoundingClientRect().toJSON()));
      const original = pudlWindows.prepare;
      let count = 0, failures = 0;
      function failed() { failures++; }
      document.addEventListener('pudl:window-prepare-error', failed);
      pudlWindows.prepare = context => { original(context); if (++count === 2) throw new Error('Invented second-target preparation refusal'); };
      history.pushState({}, '', address); dispatchEvent(new PopStateEvent('popstate'));
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      pudlWindows.prepare = original; document.removeEventListener('pudl:window-prepare-error', failed);
      return { count, failures, model: retained() === before, state: JSON.stringify(pudlWindows.state()) === state,
        nodes: nodes.length === layer.children.length && nodes.every((node, i) => node === layer.children[i]),
        rects: nodes.every((node, i) => JSON.stringify(node.getBoundingClientRect().toJSON()) === rects[i]),
        closed: ['codex:lossless-closed', 'codex:atomic-closed'].every(id => !__keptStore.get(id).view) };
    }, { key, second });
    t.ok('a second-target preparation failure preserves both retained models, drafts and prior arrangement', atomic.count >= 2 && atomic.failures === 1 && atomic.model && atomic.state && atomic.nodes && atomic.rects && atomic.closed, JSON.stringify(atomic));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
