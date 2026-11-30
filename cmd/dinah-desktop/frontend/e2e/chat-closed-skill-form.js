const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false, app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  const p = t.page;
  try {
    await t.context.route('**/chat-applet.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../chat-applet.js'), 'utf8') +
      '\n{ const create = dinahChat.create; dinahChat.create = function(adapter) { return window.__formChats = create(adapter); }; }' }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    const key = await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:closed-form' }));
    await p.waitForFunction(() => __formChats.current());
    await p.evaluate(() => __formChats.current().restoreDraftState({ text: 'Complete unsent words', attachments: [], mentions: [],
      skillForm: { skill: { name: 'invented', description: 'An invented parameterized skill', hint: '<title> [--loud] [red|blue] <the change, in your words>' },
        fields: [{ value: 'Unsent title', start: 2, end: 5, direction: 'backward' }, { value: 'on', checked: true }, { value: 'blue' }] } }));
    await t.settled();
    await p.evaluate(key => {
      window.__readRetainedForm = () => {
        const win = document.querySelector('[data-win-layer] > [data-win="' + CSS.escape(key) + '"]');
        if (!win || win.hidden) return null;
        const form = win.querySelector('[data-view-id="skill-form"]');
        return { hidden: form.hidden, fields: [...form.querySelectorAll('input,select')].map(el => ({ value: el.value, checked: !!el.checked })),
          preview: win.querySelector('[data-view-id="skill-form-preview"]').textContent, prompt: win.querySelector('textarea').value };
      };
      window.__retainedFormBefore = __readRetainedForm(); pudlWindows.close(key);
      window.__formFrames = []; window.__recordForm = true;
      function frame() { if (!__recordForm) return; const value = __readRetainedForm(); if (value) __formFrames.push(value); requestAnimationFrame(frame); }
      requestAnimationFrame(frame);
    }, key);
    await p.evaluate(() => dinahOpenChat('codex:closed-form'));
    await p.waitForFunction(() => __formFrames.length > 0); await t.settled();
    const result = await p.evaluate(() => { __recordForm = false; return { before: __retainedFormBefore, frames: __formFrames }; });
    t.ok('the first and every reopened frame retain filled skill fields and unsent words', result.frames.every(frame => JSON.stringify(frame) === JSON.stringify(result.before)), JSON.stringify(result));
    await p.locator('.win.active [data-view-id="skill-form-fields"] input:not([type="checkbox"])').fill('Edited after reopen');
    t.ok('the rebuilt skill form still updates its command preview', (await p.locator('.win.active [data-view-id="skill-form-preview"]').textContent()).includes('Edited after reopen'));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
