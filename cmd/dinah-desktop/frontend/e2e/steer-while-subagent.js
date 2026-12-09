// While a subagent runs, a steer waits until the subagent finishes (the
// agent's hooks hand nothing over meanwhile), so Steer says so, and Stop and
// Send, in the bar's Turn group beside the Subagents button, offers to stop
// the turn and send the message as the next prompt. The box, Queue, Steer
// and Stop do not move when a subagent starts or ends. Against a stub of the
// Go side.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    viewport: { width: 1200, height: 800 },
    app: () => {
      window.__calls = [];
      window.__session = working => ({ sessionId: 'claude:composer', cwd: 'C:/Fixture', provider: 'claude', title: 'Composer', open: true, working,
        queued: [], chatState: { life: 'open', window: true, exec: { state: working ? 'working' : 'idle', why: working ? 'Turn in progress' : 'No work in progress' } } });
      return {
        OpenSessionAt: async () => __session(false),
        Cancel: async () => {}, CanSteer: async () => window.__carries !== false, LogQueueDefault: async () => {},
        StopAndSteer: async (id, text) => { __calls.push(['StopAndSteer', id, text]); },
        Steer: async (id, text) => { __calls.push(['Steer', id, text]); },
        SkillsForProviderAt: async () => [], SkillsAt: async () => []
      };
    },
    ready: () => window.dinahWorkbench
  });
  const { page, ok } = t;
  try {
    const key = await page.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'claude:composer' }));
    const win = page.locator('[data-win="' + key + '"]'), box = win.locator('[data-view-id=prompt]');
    const stopSend = win.locator('.composer-toolbar [data-command=stop-and-send]'), steer = win.locator('[data-view-id=steer-send]');
    await box.waitFor();
    await page.evaluate(k => pudlWindows.snap(k, 'maximized'), key);
    await page.evaluate(() => __emit('agent:session', __session(true)));
    await box.fill('Use the second parser, not the first.');
    const places = () => page.evaluate(k => ['[data-view-id=prompt]', '[data-view-id=send]', '[data-view-id=steer-send]', '.composer-stop']
      .map(sel => { const r = document.querySelector('[data-win="' + k + '"] ' + sel).getBoundingClientRect(); return [r.x, r.y, r.width, r.height].map(Math.round).join(','); }).join(' '), key);
    const offered = async () => await stopSend.isVisible() && await stopSend.isEnabled();
    await page.waitForFunction(k => document.querySelector('[data-win="' + k + '"] .composer-stop').getBoundingClientRect().width > 0, key);
    const before = await places();
    ok('without a subagent, Stop and Send is not offered', !(await offered()) && await win.getByRole('button', { name: 'Stop and Send', exact: true }).count() === 0);
    ok('without a subagent, Steer gives the message now', /now, while it keeps working/.test(await steer.getAttribute('title')));
    const subagent = state => page.evaluate(state => __emit('agent:subagent', { sessionId: 'claude:composer', subagent: { id: 'sub-a', parentId: 'claude:composer', rootId: 'claude:composer', thisRun: true, name: 'Explore', task: 'Find the parser', state, canCancel: false, started: new Date().toISOString() } }), state);
    await subagent('running');
    await stopSend.waitFor({ state: 'visible' });
    ok('with a subagent running, Stop and Send is offered in the bar', await offered() && await win.getByRole('button', { name: 'Stop and Send', exact: true }).count() === 1);
    const look = await stopSend.evaluate(el => ({ title: el.title, glyph: (el.querySelector('.glyph') || {}).getAttribute ? el.querySelector('.glyph').getAttribute('style') : '' }));
    ok('Stop and Send has its own glyph and says its name when folded', /stop-send/.test(look.glyph) && look.title === 'Stop and Send', JSON.stringify(look));
    ok('with a subagent running, Steer says the message waits for it', /when its subagent finishes\. It waits until then/.test(await steer.getAttribute('title')));
    ok('nothing moves when a subagent starts', await places() === before, before + ' / ' + await places());
    await subagent('completed');
    await stopSend.waitFor({ state: 'hidden' });
    ok('when the subagent ends, Stop and Send goes and Steer gives the message now again', !(await offered()) && /now, while it keeps working/.test(await steer.getAttribute('title')));
    ok('nothing moves when a subagent ends', await places() === before, before + ' / ' + await places());
    await subagent('running');
    await stopSend.waitFor({ state: 'visible' });
    await box.fill('');
    await page.waitForFunction(k => document.querySelector('[data-win="' + k + '"] .composer-toolbar [data-command=stop-and-send]').disabled, key);
    ok('Stop and Send is off while the box is empty', true);
    await box.fill('Stop and use the second parser.');
    await stopSend.click();
    await page.waitForFunction(() => __calls.length > 0);
    ok('Stop and Send stops the turn and sends the message', JSON.stringify(await page.evaluate(() => __calls)) === JSON.stringify([['StopAndSteer', 'claude:composer', 'Stop and use the second parser.']]));
    await box.fill('Use the second parser.');
    await steer.click();
    await page.waitForFunction(() => __calls.length > 1);
    ok('Steer still steers, and its row says it waits for the subagent', (await page.evaluate(() => __calls[1][0])) === 'Steer' &&
      await win.getByText('You, steering (waiting for the subagent to finish)', { exact: true }).count() === 1);

    // A steer that cannot carry the message waits for the turn to end, and
    // says so; Stop and Send is offered then too, with no subagent running.
    await subagent('completed');
    await stopSend.waitFor({ state: 'hidden' });
    await page.evaluate(() => { window.__carries = false; });
    await box.fill('A message steering cannot carry.');
    await stopSend.waitFor({ state: 'visible' });
    ok('when a steer cannot carry the message, Stop and Send is offered', await offered());
    ok('and Steer says the message waits for the turn to end', /waits for the turn to end/.test(await steer.getAttribute('title')));
    await steer.click();
    await page.waitForFunction(() => __calls.length > 2);
    ok('a steer that cannot be carried is not silent: its row says it waits for the turn',
      await win.getByText('You, steering (waits for the turn to end)', { exact: true }).count() === 1);
  } finally { await t.close(); }
})();
