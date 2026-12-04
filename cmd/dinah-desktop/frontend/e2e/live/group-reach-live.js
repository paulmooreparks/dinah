// group-reach.js's composer and Settings checks, against the engine itself
// rather than stubs. cmd/dinah-desktop's TestGroupReachPageAgainstEngine
// starts it with the address of a real App on a bus of its own and the
// group's name; the page's bus calls go to that App, its events come back
// as the desktop's bridge would send them, and every other call is a stub.
// It is in a folder of its own, so run.ps1, which runs the suites without
// an engine, leaves it out.
const { launch, PAGE } = require('../lib/page');
// The harness takes its screenshot folder from the second argument (lib/page.js, OUT).
const [server, , group] = process.argv.slice(2);
const REAL = ['BusOverview', 'BusGroupMessages', 'BusMarkGroupRead', 'BusSendToGroup', 'BusGroupReach', 'BusGroupAttentionSettings'];
(async () => {
  if (!server || !group) { console.log('FAIL the check needs the engine\'s address and the group\'s name'); process.exitCode = 1; return; }
  const t = await launch({
    viewport: { width: 1280, height: 900 }, goto: false, args: REAL,
    app: real => Object.fromEntries(real.map(name => [name, (...args) => window.__engine(name, args).then(r => {
      if (r.error) throw r.error;
      return r.result;
    })])),
  });
  const { page: p, ok } = t;
  let polling = true;
  try {
    await p.exposeFunction('__engine', async (method, args) => (await fetch(server + '/call', { method: 'POST', body: JSON.stringify({ method, args }) })).json());
    await p.goto(PAGE);
    await t.waitReady();
    // The engine's events reach the page as the bridge sends them.
    (async () => {
      while (polling) {
        const events = await (await fetch(server + '/events')).json().catch(() => null);
        for (const e of events || []) await p.evaluate(([n, d]) => window.__emit(n, d), [e.name, e.data]).catch(() => {});
        await new Promise(r => setTimeout(r, 150));
      }
    })();
    await p.evaluate(name => dinahBus.openGroup(name), group);
    const room = p.locator('.win[data-win-kind="bus-room"]');
    const box = room.locator('.group-composer textarea');
    await box.waitFor();
    const lineIs = words => p.waitForFunction(w => { const l = document.querySelector('.win[data-win-kind="bus-room"] .group-reach'); return l && l.textContent === w; }, words, { timeout: 5000 }).then(() => true, () => false);
    const line = () => room.locator('.group-reach').textContent();
    ok('unaddressed group post reads as a passive notice', await lineIs('Notice only, wakes nobody. Use @ to ask.'), await line());
    ok('and the placeholder explains notice vs @ action', await box.getAttribute('placeholder') === 'Write a group notice. Type @ to ask a member to act.', await box.getAttribute('placeholder'));
    await box.pressSequentially('@Alpha please look', { delay: 20 });
    ok('a typed mention of a member requests action from that member', await lineIs('Requests action from Alpha'), await line());
    const asked = (await t.calls('BusGroupReach')).pop();
    ok('the page asked the engine with the member\'s ID', asked && asked[2].length === 1 && asked[2][0] !== 'Alpha', JSON.stringify(asked));
    await box.press('Control+Enter');
    await room.locator('[data-bus-message]').last().waitFor();
    ok('the message the engine stored reached whom the line said, so no note is drawn', await p.waitForTimeout(400).then(() => room.locator('.group-reach-note').count()) === 0);
    ok('after the send, the empty box returns to passive notice', await lineIs('Notice only, wakes nobody. Use @ to ask.'), await line());
    await box.pressSequentially('@everyone hello', { delay: 20 });
    ok('a typed @everyone requests action from everyone in the group', await lineIs('Requests action from everyone in the group'), await line());
    await box.fill('');
    ok('cleared again, the line returns to passive notice', await lineIs('Notice only, wakes nobody. Use @ to ask.'), await line());
    await t.shot('group-reach-live');

    await p.evaluate(() => dinahWorkbench.open('settings'));
    const settings = p.locator('#settings');
    await settings.getByRole('tab', { name: 'Chat', exact: true }).click();
    ok('inert engaged-reach controls are absent from Settings -> Chat',
      await settings.locator('#set-group-attention').count() === 0 &&
      await settings.locator('#set-attention-limit').count() === 0 &&
      await settings.locator('#set-attention-minutes').count() === 0);
    const stored = await p.evaluate(() => window.go.main.App.BusGroupAttentionSettings());
    ok('compatible stored attention settings remain readable from the engine', stored && stored.limit === 3 && stored.minutes === 30, JSON.stringify(stored));
  } catch (error) {
    ok('the check ran to its end', false, String(error && error.stack || error));
  } finally {
    polling = false;
    await t.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
