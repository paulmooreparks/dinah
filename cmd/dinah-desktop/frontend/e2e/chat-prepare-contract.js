// This is an isolated kept-model adapter for the PUDL contract intake.
// It does not claim that the product chat controller has been converted.
const path = require('node:path');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch();
  const p = t.page;
  try {
    await p.addScriptTag({ path: path.join(__dirname, '../chat-view-model.js') });
    await p.evaluate(async () => {
      window.__model = dinahChatViewModel.create();
      __model.apply({ sessionUpdate: 'tool_call', toolCallId: 'kept', title: 'Invented output', status: 'completed',
        content: [{ type: 'content', content: { type: 'text', text: 'kept output '.repeat(1500) } }] });
      __model.setDraft({ text: 'Unsent invented draft', attachments: [{ name: 'unsent.txt', data: 'aW52ZW50ZWQ=', size: 8 }] });
      window.__build = root => {
        root.replaceChildren();
        for (const row of __model.rows()) { const pre = document.createElement('pre'); pre.className = 'kept-tool'; pre.textContent = row.text; root.appendChild(pre); }
        const input = document.createElement('textarea'); input.value = __model.draft().text; root.appendChild(input);
        const name = document.createElement('span'); name.className = 'kept-attachment'; name.textContent = __model.draft().attachments[0].name; root.appendChild(name);
      };
      dinahWorkbench.register('kept-model-intake', { title: 'Kept model intake', glyph: 'comments',
        init: root => { if (!root.querySelector('.kept-tool')) __build(root); return { destroy() {} }; } });
      window.__keys = [];
      for (const path of ['first', 'second']) __keys.push(await dinahWorkbench.open({ kind: 'kept-model-intake', path }));
      window.__targetAddress = location.href;
      __keys.forEach(key => pudlWindows.close(key));
      window.__baselineKey = await dinahWorkbench.open({ kind: 'kept-model-intake', path: 'baseline' });
      window.__prepareCalls = [];
      pudlWindows.prepare = context => {
        if (!__keys.includes(context.key)) return;
        __prepareCalls.push({ key: context.key, reason: context.reason, detached: !context.window.isConnected });
        if (window.__throwPrepare && context.key === __keys[1]) throw new Error('Invented preparation refusal');
        __build(context.window.querySelector('.dinah-applet'));
      };
    });
    await t.settled();
    await p.evaluate(() => {
      window.__modelBefore = JSON.stringify([__model.rows(), __model.draft()]);
      window.__stateBefore = JSON.stringify(pudlWindows.state());
      window.__nodesBefore = [...document.querySelector('[data-win-layer]').children];
      window.__rectsBefore = __nodesBefore.map(node => JSON.stringify(node.getBoundingClientRect().toJSON()));
      const input = document.querySelector('[data-win="' + CSS.escape(__baselineKey) + '"] textarea');
      input.focus(); input.setSelectionRange(2, 7); window.__focusBefore = input;
      window.__failures = [];
      document.addEventListener('pudl:window-prepare-error', event => __failures.push({ key: event.detail.key }));
      window.__throwPrepare = true;
      const target = new URL(__targetAddress); target.searchParams.set('host-intake', 'retained');
      history.pushState({ hostIntake: 'retained' }, '', target);
      dispatchEvent(new PopStateEvent('popstate'));
    });
    await p.waitForFunction(() => __failures.length > 0);
    const failed = await p.evaluate(() => ({
      state: __stateBefore === JSON.stringify(pudlWindows.state()),
      nodes: __nodesBefore.length === document.querySelector('[data-win-layer]').children.length && __nodesBefore.every((node, i) => document.querySelector('[data-win-layer]').children[i] === node),
      rects: __nodesBefore.every((node, i) => JSON.stringify(node.getBoundingClientRect().toJSON()) === __rectsBefore[i]),
      focus: document.activeElement === __focusBefore && __focusBefore.selectionStart === 2 && __focusBefore.selectionEnd === 7,
      model: __modelBefore === JSON.stringify([__model.rows(), __model.draft()]),
      hostAddress: new URL(location.href).searchParams.get('host-intake') === 'retained' && history.state.hostIntake === 'retained',
      diagnostics: __failures.length, prepared: __prepareCalls
    }));
    t.ok('a thrown prepare preserves arrangement, node identities, rectangles and focus', failed.state && failed.nodes && failed.rects && failed.focus, JSON.stringify(failed));
    t.ok('a thrown prepare preserves the kept model and unsent attachment draft', failed.model, JSON.stringify(failed));
    t.ok('failed restoration preserves host address fields and reports once', failed.hostAddress && failed.diagnostics === 1, JSON.stringify(failed));

    for (const route of ['back', 'link']) {
      await p.evaluate(route => {
        window.__throwPrepare = false; window.__prepareCalls = []; window.__frames = []; window.__record = true;
        const record = () => {
          if (!__record) return;
          const win = [...document.querySelectorAll('[data-win-layer] > .win')].find(node => node.dataset.win === __keys[0]);
          if (win && !win.hidden) __frames.push({ text: win.querySelector('.kept-tool')?.textContent, draft: win.querySelector('textarea')?.value,
            attachment: win.querySelector('.kept-attachment')?.textContent });
          requestAnimationFrame(record);
        };
        requestAnimationFrame(record);
        if (route === 'back') {
          const prior = location.href;
          history.pushState({}, '', __targetAddress); history.pushState({}, '', prior);
        } else {
          const link = document.createElement('a'); link.id = 'kept-intake-link'; link.href = __targetAddress;
          link.dataset.winOpen = __keys[0]; link.textContent = 'Reopen invented chat'; document.body.appendChild(link);
        }
      }, route);
      if (route === 'back') await p.goBack(); else await p.locator('#kept-intake-link').click();
      await p.waitForFunction(() => __frames.length > 0);
      await t.settled();
      const result = await p.evaluate(() => { __record = false; return { calls: __prepareCalls, frames: __frames,
        expectedText: __model.rows()[0].text, expectedDraft: __model.draft().text }; });
      t.ok(route + ' prepares a detached kept-model target before its first visible frame', result.calls.length > 0 && result.calls.every(call => call.detached) &&
        result.frames.every(frame => frame.text === result.expectedText && frame.draft === result.expectedDraft && frame.attachment === 'unsent.txt'), JSON.stringify(result.calls));
      await p.evaluate(() => __keys.forEach(key => pudlWindows.close(key)));
    }
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
