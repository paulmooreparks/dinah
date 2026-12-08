/* Checks the Games mockup in hidden headless Edge, under the shared browser
   lock: it opens with no query on the Games section, at 1440 and 390 wide
   and at Paul's 1920 by 1080 desktop, maximised and floating, light and
   dark; nothing overflows, no control waits for hover, the person sees only
   legal moves, and no seat, bet slot, tab or toolbar button moves while the
   tables play. Pictures and results.json go to the temporary folder's
   games-mockup directory. */
const path = require('path');
const fs = require('fs');
const { pathToFileURL } = require('url');
const e2e = path.resolve(__dirname, '../../../cmd/dinah-desktop/frontend/e2e');
/* A worktree has no node_modules of its own; the main checkout beside it does. */
const deps = [e2e, path.resolve(__dirname, '../../../../studio/cmd/dinah-desktop/frontend/e2e')].find(d => fs.existsSync(path.join(d, 'node_modules/playwright-core')));
const { chromium } = require(path.join(deps, 'node_modules/playwright-core'));
const { acquire } = require(path.join(e2e, 'lib/browser-lock'));
const out = path.join(require('os').tmpdir(), 'games-mockup'); fs.mkdirSync(out, { recursive: true });
const url = pathToFileURL(path.join(__dirname, 'index.html')).href;

async function boxes(p) {
  return p.evaluate(() => {
    const pick = Array.from(document.querySelectorAll('.pk-plate, .gm-toolbar button, .pk-tabs [role=tab], .pk-board, .pk-felt, .gm-statusbar, .pk-info'));
    return pick.map(e => { const r = e.getBoundingClientRect(); return [e.className.split(' ')[0] + ':' + (e.closest('[data-seat]') ? e.closest('[data-seat]').dataset.seat : e.dataset.cmd || e.dataset.tab || ''), Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)].join(' '); });
  });
}

/* What must never overlap or be cut short at a table: every move the
   person can press lies inside the window's visible area, the pot label
   touches no card, no bet touches a plate, no two plates touch, and no
   text on a plate is clipped. */
async function geometry(p) {
  return p.evaluate(() => {
    const faults = [];
    const R = e => e.getBoundingClientRect();
    const meet = (a, b) => a.left < b.right - 0.5 && b.left < a.right - 0.5 && a.top < b.bottom - 0.5 && b.top < a.bottom - 0.5;
    const shown = e => e.getClientRects().length && getComputedStyle(e).visibility !== 'hidden';
    const view = R(document.querySelector('#gm-view')), win = R(document.querySelector('#gm-window'));
    const inside = r => r.left >= Math.max(view.left, win.left) - 0.5 && r.right <= Math.min(view.right, win.right) + 0.5 && r.top >= view.top - 0.5 && r.bottom <= view.bottom + 0.5;
    const controls = document.querySelector('.pk-controls');
    if (controls && !controls.hidden) controls.querySelectorAll('button, input').forEach(c => { if (shown(c) && !inside(R(c))) faults.push('move off screen: ' + (c.textContent.trim() || c.getAttribute('aria-label'))); });
    const pot = document.querySelector('.pk-pot');
    const board = document.querySelector('.pk-board');
    if (board) document.querySelectorAll('.pk-seat .pk-card').forEach(c => { if (shown(c) && meet(R(board), R(c))) faults.push('a seat card over the board'); });
    if (pot && pot.textContent.trim()) document.querySelectorAll('#gm-view .pk-card').forEach(c => { if (shown(c) && meet(R(pot), R(c))) faults.push('pot label under a card'); });
    const plates = Array.from(document.querySelectorAll('.pk-plate')).filter(shown);
    document.querySelectorAll('.pk-bet').forEach(b => plates.forEach(pl => { if (meet(R(b), R(pl))) faults.push('bet under the plate of ' + pl.querySelector('.pk-name-text').textContent); }));
    const centre = Array.from(document.querySelectorAll('.pk-pot, .pk-board')).filter(e => e.textContent.trim() || e.children.length);
    document.querySelectorAll('.pk-bet').forEach(b => centre.forEach(c => { if (meet(R(b), R(c))) faults.push('bet over the ' + c.className + ' ' + JSON.stringify([R(b), R(c)].map(r => [Math.round(r.left), Math.round(r.top), Math.round(r.width), Math.round(r.height)])) + ' ' + b.className + ' ' + b.style.left + ',' + b.style.top); }));
    if (controls && !controls.hidden) plates.forEach(pl => { if (meet(R(controls), R(pl))) faults.push('moves cover the plate of ' + pl.querySelector('.pk-name-text').textContent); });
    plates.forEach((a, i) => plates.slice(i + 1).forEach(b => { if (meet(R(a), R(b))) faults.push('plates touch: ' + a.querySelector('.pk-name-text').textContent + ' and ' + b.querySelector('.pk-name-text').textContent); }));
    plates.forEach(pl => { const b = pl.querySelector('.pk-info'), t = pl.querySelector('.pk-name-text'); if (b && t && meet(R(b), R(t))) faults.push('info button touches the name ' + t.textContent); });
    const area = R(document.querySelector('.pk-felt-wrap'));
    const talkBlocks = Array.from(document.querySelectorAll('.pk-plate, .pk-card, .pk-bet, .pk-board, .pk-controls:not([hidden])')).filter(shown);
    if (pot && pot.textContent.trim()) talkBlocks.push(pot);
    document.querySelectorAll('.pk-say').forEach(say => {
      if (!shown(say)) return;
      const r = R(say);
      if (r.left < area.left - 0.5 || r.right > area.right + 0.5 || r.top < area.top - 0.5 || r.bottom > area.bottom + 0.5) faults.push('talk out of view: ' + say.textContent.slice(0, 20));
      talkBlocks.forEach(b => { if (meet(r, R(b))) faults.push('talk over a ' + b.className.split(' ')[0] + ': ' + say.textContent.slice(0, 20)); });
    });
    plates.forEach(pl => {
      const box = R(pl);
      pl.querySelectorAll(':scope > div, .pk-name-text').forEach(line => {
        const r = R(line);
        if (line.scrollWidth > line.clientWidth + 1 || line.scrollHeight > line.clientHeight + 1 || r.bottom > box.bottom - 1 + 0.5) faults.push('cut short on ' + pl.querySelector('.pk-name-text').textContent + ': ' + line.className);
      });
    });
    return faults;
  });
}
async function noHoverOnly(p) {
  return p.evaluate(() => Array.from(document.querySelectorAll('#gm-window button:not(:disabled), #gm-window a')).filter(b => b.getClientRects().length).every(b => {
    const s = getComputedStyle(b); return s.visibility !== 'hidden' && parseFloat(s.opacity) > 0.5;
  }));
}

(async () => {
  const release = await acquire(); let browser;
  const results = [];
  function ok(name, pass, detail) { results.push({ name, pass: !!pass, detail }); if (!pass) throw Error(name + (detail ? ' ' + JSON.stringify(detail) : '')); }
  try {
    browser = await chromium.launch({ executablePath: 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe', headless: true });
    for (const [w, h] of [[1440, 900], [1920, 1080], [390, 844]]) for (const size of ['max', 'float']) for (const theme of ['light', 'dark']) {
      if (w === 390 && size === 'float') continue;
      const tag = `${w}-${size}-${theme}`;
      if (process.env.GAMES_ONLY && !process.env.GAMES_ONLY.split(',').includes(tag)) continue;
      const p = await browser.newPage({ viewport: { width: w, height: h } });
      const errors = []; p.on('pageerror', e => errors.push(String(e)));
      await p.goto(url);
      await p.waitForFunction(() => document.documentElement.dataset.mockReady === 'true');
      if (theme === 'dark' && await p.evaluate(() => document.documentElement.dataset.theme) !== 'dark') await p.click('#gm-theme');
      if (size === 'float') await p.selectOption('#gm-size', 'float');
      const fits = () => p.evaluate(() => document.documentElement.scrollWidth <= innerWidth && document.querySelector('.gm-toolbar').scrollWidth <= document.querySelector('.gm-toolbar').clientWidth + 1);
      ok(tag + ` opens on the Hold 'Em window`, await p.locator('.gm-home').count() === 1 && await p.locator('#gm-win-title').innerText() === "Hold 'Em");
      ok(tag + ' lists three tables', await p.locator('.gm-table-grid tbody tr').count() === 3);
      ok(tag + ' no table plays while its window is not shown', !(await p.evaluate(() => ['t1', 't2'].some(id => __games.playing(id)))));
      await p.locator('#gm-launcher-btn').click();
      await p.waitForFunction(() => document.querySelector('#gm-launcher').matches(':popover-open') && document.querySelector('#gm-launcher-items').children.length > 0);
      const launched = await p.evaluate(() => ({ items: document.querySelector('#gm-launcher-items').textContent.trim(), cat: (document.querySelector('#gm-launcher [aria-current="true"]') || {}).textContent }));
      ok(tag + ` the launcher opens on Games with Hold 'Em`, launched.items === "Hold 'Em" && /^Games/.test(launched.cat || ''), launched);
      await p.screenshot({ path: path.join(out, 'launcher-' + tag + '.png') });
      await p.locator('#gm-launcher [data-launch]').click();
      await p.locator('.gm-home').waitFor();
      ok(tag + ` Hold 'Em opens from the launcher`, await p.locator('.gm-home').isVisible());
      ok(tag + ' home fits', await fits());
      ok(tag + ' home controls are always shown', await noHoverOnly(p));
      await p.screenshot({ path: path.join(out, 'home-' + tag + '.png') });

      await p.locator('.gm-toolbar [data-cmd="new"]').click();
      await p.locator('#gm-seat-rows .pk-seat-row').first().waitFor();
      ok(tag + ' new table opens with three seats', await p.locator('#gm-seat-rows .pk-seat-row').count() === 3);
      ok(tag + ' usage cap is empty', await p.locator('#gm-new-settings [data-f="cap"]').inputValue() === '');
      for (let k = 0; k < 3; k++) await p.locator('[data-act="add-seat"]').click();
      ok(tag + ' six seats at most', await p.locator('[data-act="add-seat"]').isDisabled() && await p.locator('#gm-seat-rows .pk-seat-row').count() === 6);
      await p.locator('#gm-seat-rows .pk-seat-row').nth(3).locator('[data-f="kind"]').selectOption('person');
      ok(tag + ' only one seat is the person', await p.locator('#gm-seat-rows [data-f="kind"]').evaluateAll(s => s.filter(x => x.value === 'person').length) === 1);
      await p.locator('.gm-new [data-f="bb"]').fill('10');
      ok(tag + ' starting chips stop at 100 big blinds', await p.locator('.gm-new [data-f="stack"]').evaluate(e => e.max === '1000' && e.value === '1000'));
      ok(tag + ' new table fits', await fits());
      await p.screenshot({ path: path.join(out, 'new-' + tag + '.png') });

      await p.goto('about:blank'); await p.goto(url + '#t=t1');
      await p.waitForFunction(() => document.documentElement.dataset.mockReady === 'true');
      if (theme === 'dark' && await p.evaluate(() => document.documentElement.dataset.theme) !== 'dark') await p.click('#gm-theme');
      if (size === 'float') await p.selectOption('#gm-size', 'float');
      await p.waitForTimeout(150);
      const moves = await p.locator('.pk-controls button[data-move]:visible').allTextContents();
      ok(tag + ' person sees fold, call and raise only', moves.join('|') === 'Fold|Call 60|Raise to 100', moves);
      ok(tag + ' person table fits', await fits());
      await p.screenshot({ path: path.join(out, 'my-turn-' + tag + '.png') });
      const g1 = await geometry(p); ok(tag + ' person table: nothing overlaps or is cut short', !g1.length, g1);
      ok(tag + ' Show Every Hand is shown but off while seated', await p.locator('.gm-toolbar [data-cmd="reveal"]').isVisible() && await p.locator('.gm-toolbar [data-cmd="reveal"]').isDisabled());
      ok(tag + ' table controls are always shown', await noHoverOnly(p));
      await p.screenshot({ path: path.join(out, 'my-turn-' + tag + '.png') });
      ok(tag + ` Dinah's bar has the Table menu`, await p.locator('#gm-table-menu-btn').isVisible());
      await p.locator('#gm-table-menu-btn').click();
      await p.waitForFunction(() => document.querySelector('#gm-table-menu').matches(':popover-open') && document.querySelector('#gm-table-menu').children.length > 0);
      const menu = await p.locator('#gm-table-menu .menu-action').allTextContents();
      ok(tag + ' Table menu offers Pause, End Game and Add a Player', menu.slice(0, 3).join('|') === 'Pause|End Game|Add a Player…', menu);
      ok(tag + ' Table menu is on screen', await p.locator('#gm-table-menu').evaluate(e => { const r = e.getBoundingClientRect(); return r.width > 100 && r.top >= 0 && r.bottom <= innerHeight && r.right <= innerWidth; }));
      await p.screenshot({ path: path.join(out, 'table-menu-' + tag + '.png') });
      await p.keyboard.press('Escape');
      await p.locator('.pk-info').nth(1).click();
      await p.waitForTimeout(100);
      const pop = await p.evaluate(() => ({ open: document.querySelector('#gm-pop').matches(':popover-open'), text: document.querySelector('#gm-pop').textContent.slice(0, 80), menu: document.querySelector('#gm-table-menu').matches(':popover-open') }));
      ok(tag + ' a seat\'s bio opens from its info button', pop.open && /Retired riverboat dealer/.test(pop.text), pop);
      await p.screenshot({ path: path.join(out, 'bio-' + tag + '.png') });
      await p.keyboard.press('Escape');
      await p.locator('.pk-controls [data-move="call"]').scrollIntoViewIfNeeded();
      const before = await boxes(p);
      await p.locator('.pk-controls [data-move="call"]').click();
      await p.waitForTimeout(2600);
      const afterCall = await boxes(p);
      const g2 = await geometry(p); ok(tag + ' after the call: nothing overlaps or is cut short', !g2.length, g2);
      ok(tag + ` the first model asked brings Dinah's toast`, /Hold 'Em is using your models/.test(await p.locator('#gm-toasts').innerText()) && /Claude, Codex and Ollama/.test(await p.locator('#gm-toasts').innerText()));
      await p.screenshot({ path: path.join(out, 'toast-' + tag + '.png') });
      await p.locator('#gm-toasts [data-quiet]').check();
      await p.locator('#gm-toasts .toast-close').click();
      ok(tag + ' nothing moves after the person calls', JSON.stringify(before) === JSON.stringify(afterCall), before.filter((b, i) => b !== afterCall[i]).concat(afterCall.filter((b, i) => b !== before[i])));

      await p.goto('about:blank'); await p.goto(url + '#t=t2');
      await p.waitForFunction(() => document.documentElement.dataset.mockReady === 'true');
      if (theme === 'dark' && await p.evaluate(() => document.documentElement.dataset.theme) !== 'dark') await p.click('#gm-theme');
      if (size === 'float') await p.selectOption('#gm-size', 'float');
      await p.waitForTimeout(150);
      const facedown = () => p.locator('.pk-seat .pk-card-back').count();
      const hidden = await facedown();
      await p.locator('.gm-toolbar [data-cmd="reveal"]').click();
      ok(tag + ' Show Every Hand turns the cards up', hidden > 0 && await facedown() === 0, { hidden });
      ok(tag + ' watched table fits', await fits());
      await p.screenshot({ path: path.join(out, 'watched-' + tag + '.png') });
      ok(tag + ' a paused table waits for Play', !(await p.evaluate(() => __games.playing('t2'))));
      const b1 = await boxes(p);
      await p.locator('.gm-toolbar [data-cmd="play"]').click();
      await p.waitForTimeout(3000);
      const b2 = await boxes(p);
      ok(tag + ' nothing moves while models play', JSON.stringify(b1) === JSON.stringify(b2), b1.filter((b, i) => b !== b2[i]));
      ok(tag + ' the status bar shows its words whole', await p.locator('#gm-status').evaluate(e => Array.from(e.children).every(c => c.scrollWidth <= c.clientWidth + 1) && e.scrollWidth <= e.clientWidth + 1));
      const g3 = await geometry(p); ok(tag + ' watched table: nothing overlaps or is cut short', !g3.length, g3);
      await p.locator('#gm-close').click();
      ok(tag + ' closing the window pauses the table at once', !(await p.evaluate(() => __games.playing('t2'))) && await p.locator('#gm-reopen').isVisible());
      await p.locator('#gm-reopen').click();
      ok(tag + ' opening it again does not restart it', !(await p.evaluate(() => __games.playing('t2'))));
      await p.locator('.gm-toolbar [data-cmd="play"]').click();
      ok(tag + ' Play resumes it', await p.evaluate(() => __games.playing('t2')));
      const b3 = await boxes(p);
      await p.locator('.gm-toolbar [data-cmd="play"]').click();
      ok(tag + ' Pause waits for the hand', /Pausing/.test(await p.locator('.gm-toolbar .gm-state').getAttribute('title')));
      ok(tag + ' toolbar keeps its place on Pause', JSON.stringify(b3.filter(x => x.startsWith('btn'))) === JSON.stringify((await boxes(p)).filter(x => x.startsWith('btn'))));

      await p.goto('about:blank'); await p.goto(url + '#t=t3');
      await p.waitForFunction(() => document.documentElement.dataset.mockReady === 'true');
      if (theme === 'dark' && await p.evaluate(() => document.documentElement.dataset.theme) !== 'dark') await p.click('#gm-theme');
      if (size === 'float') await p.selectOption('#gm-size', 'float');
      ok(tag + ' a finished game shows its standings', await p.locator('.pk-standings tbody tr').count() === 2);
      await p.screenshot({ path: path.join(out, 'finished-' + tag + '.png') });
      ok(tag + ' no page errors', errors.length === 0, errors);
      await p.close();
    }
    console.log('PASS ' + results.length + ' checks. Pictures in ' + out);
  } finally {
    fs.writeFileSync(path.join(out, 'results.json'), JSON.stringify(results, null, 2));
    if (browser) await browser.close(); await release();
  }
})().catch(e => { console.error(e.message || e); process.exitCode = 1; });
