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
const spadesUrl = pathToFileURL(path.join(__dirname, 'spades.html')).href;
const bridgeUrl = pathToFileURL(path.join(__dirname, 'bridge.html')).href;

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
    document.querySelectorAll('.sp-card-btn').forEach(c => { if (shown(c) && !inside(R(c))) faults.push('card in hand off screen: ' + c.dataset.card); });
    const pot = document.querySelector('.pk-pot');
    const board = document.querySelector('.pk-board');
    if (board) document.querySelectorAll('.pk-seat .pk-card').forEach(c => { if (shown(c) && meet(R(board), R(c))) faults.push('a seat card over the board'); });
    if (pot && pot.textContent.trim()) document.querySelectorAll('#gm-view .pk-card').forEach(c => { if (shown(c) && meet(R(pot), R(c))) faults.push('pot label under a card'); });
    const plates = Array.from(document.querySelectorAll('.pk-plate')).filter(shown);
    document.querySelectorAll('.pk-bet').forEach(b => plates.forEach(pl => { if (meet(R(b), R(pl))) faults.push('bet under the plate of ' + pl.querySelector('.pk-name-text').textContent); }));
    const centre = Array.from(document.querySelectorAll('.pk-pot, .pk-board')).filter(e => e.textContent.trim() || e.children.length);
    document.querySelectorAll('.pk-bet').forEach(b => centre.forEach(c => { if (meet(R(b), R(c))) faults.push('bet over the ' + c.className + ' ' + JSON.stringify([R(b), R(c)].map(r => [Math.round(r.left), Math.round(r.top), Math.round(r.width), Math.round(r.height)])) + ' ' + b.className + ' ' + b.style.left + ',' + b.style.top); }));
    if (controls && !controls.hidden) plates.forEach(pl => { if (meet(R(controls), R(pl))) faults.push('moves cover the plate of ' + pl.querySelector('.pk-name-text').textContent); });
    document.querySelectorAll('.sp-trick .pk-card').forEach(c => plates.forEach(pl => { if (meet(R(c), R(pl))) faults.push('trick card on the plate of ' + pl.querySelector('.pk-name-text').textContent); }));
    const spMain = document.querySelector('.sp-main');
    if (spMain) {
      const least = parseFloat(getComputedStyle(spMain).getPropertyValue('--hcard-h')) * parseFloat(getComputedStyle(document.documentElement).fontSize) / 2;
      document.querySelectorAll('.sp-trick .pk-card').forEach(c => { if (R(c).height < least - 0.5) faults.push('trick card too small: ' + Math.round(R(c).height) + ' under ' + Math.round(least)); });
      document.querySelectorAll('.sp-trick .sp-who').forEach(w => { if (shown(w)) plates.forEach(pl => { if (meet(R(w), R(pl))) faults.push('trick label on a plate'); }); });
    }
    if (spMain) {
      const half = parseFloat(getComputedStyle(spMain).getPropertyValue('--hcard-h')) * parseFloat(getComputedStyle(document.documentElement).fontSize) / 2;
      document.querySelectorAll('.br-chip').forEach(c => { if (R(c).height < half - 0.5) faults.push('dummy card too small: ' + Math.round(R(c).height) + ' under ' + Math.round(half)); });
    }
    document.querySelectorAll('.br-dummy').forEach(d => {
      plates.forEach(pl => { if (meet(R(d), R(pl))) faults.push('dummy on the plate of ' + pl.querySelector('.pk-name-text').textContent); });
      document.querySelectorAll('.sp-trick .pk-card, .sp-trick .sp-who').forEach(c => { if (shown(c) && meet(R(d), R(c))) faults.push('trick under the dummy'); });
      d.querySelectorAll('.br-chip').forEach(c => { if (!inside(R(c))) faults.push('dummy card off screen'); });
    });
    plates.forEach((a, i) => plates.slice(i + 1).forEach(b => { if (meet(R(a), R(b))) faults.push('plates touch: ' + a.querySelector('.pk-name-text').textContent + ' and ' + b.querySelector('.pk-name-text').textContent); }));
    plates.forEach(pl => { const b = pl.querySelector('.pk-info'), t = pl.querySelector('.pk-name-text'); if (b && t && meet(R(b), R(t))) faults.push('info button touches the name ' + t.textContent); });
    const area = R(document.querySelector('.pk-felt-wrap'));
    const talkBlocks = Array.from(document.querySelectorAll('.pk-plate, .pk-card, .pk-bet, .pk-board, .pk-controls:not([hidden]), .sp-score, .sp-reveal:not([hidden]), .sp-who, .br-strip, .br-dummy')).filter(shown);
    if (pot && pot.textContent.trim()) talkBlocks.push(pot);
    document.querySelectorAll('.pk-say').forEach(say => {
      if (!shown(say)) return;
      const r = R(say);
      if (say.scrollHeight > say.clientHeight + 1 || (!say.classList.contains('is-short') && say.scrollWidth > say.clientWidth + 1)) faults.push('talk clipped in its bubble: ' + say.textContent.slice(0, 20) + ' ' + JSON.stringify([say.scrollWidth, say.clientWidth, say.scrollHeight, say.clientHeight, say.className, say.getAttribute('style')]));
      if (r.left < area.left - 0.5 || r.right > area.right + 0.5 || r.top < area.top - 0.5 || r.bottom > area.bottom + 0.5) faults.push('talk out of view: ' + say.textContent.slice(0, 20));
      talkBlocks.forEach(b => { if (meet(r, R(b))) faults.push('talk over a ' + b.className.split(' ')[0] + ': ' + say.textContent.slice(0, 20) + ' ' + JSON.stringify([r, R(b)].map(x => [Math.round(x.left), Math.round(x.top), Math.round(x.width), Math.round(x.height)])) + ' seat ' + say.parentElement.className + ' style ' + say.getAttribute('style')); });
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

/* The Spades window and table, at the same sizes and in the same themes. */
async function spadesStates(p, tag, theme, ok) {
  const open = async hash => {
    await p.goto('about:blank'); await p.goto(spadesUrl + (hash || ''));
    await p.waitForFunction(() => document.documentElement.dataset.mockReady === 'true');
    if (theme === 'dark' && await p.evaluate(() => document.documentElement.dataset.theme) !== 'dark') await p.click('#gm-theme');
    await p.waitForTimeout(150);
  };
  const fits = () => p.evaluate(() => document.documentElement.scrollWidth <= innerWidth && document.querySelector('.gm-toolbar').scrollWidth <= document.querySelector('.gm-toolbar').clientWidth + 1);
  await open('');
  ok(tag + ' Spades opens on its tables', await p.locator('.gm-table-grid tbody tr').count() === 4 && await p.locator('#gm-win-title').innerText() === 'Spades');
  ok(tag + ' Spades list fits', await fits());
  await p.screenshot({ path: path.join(out, 'sp-home-' + tag + '.png') });
  await p.locator('.gm-toolbar [data-cmd="new"]').click();
  await p.locator('.sp-seat-row').first().waitFor();
  ok(tag + ' Spades form has four seats in two partnerships', await p.locator('.sp-seat-row').count() === 4 && await p.locator('.sp-pair').count() === 2 && await p.locator('[data-act="add-seat"], [data-act="remove-seat"]').count() === 0);
  ok(tag + ' Spades hand limit defaults to 100, with no buy-in', await p.locator('.gm-new [data-f="limit"]').inputValue() === '100' && await p.locator('.gm-new [data-f="stack"]').count() === 0);
  ok(tag + ' Spades form fits', await fits());
  await p.screenshot({ path: path.join(out, 'sp-new-' + tag + '.png') });

  await open('#t=s1');
  const bids = await p.locator('.sp-bids button').allTextContents();
  ok(tag + ' Spades bids are Nil and 1 to 13, with no 0', bids.join(',') === 'Nil,1,2,3,4,5,6,7,8,9,10,11,12,13', bids);
  ok(tag + ' Spades bid table fits', await fits());
  let g = await geometry(p); ok(tag + ' Spades bid: nothing overlaps or is cut short', !g.length, g);
  await p.screenshot({ path: path.join(out, 'sp-bid-' + tag + '.png') });
  ok(tag + ' Spades Table menu', await p.locator('#gm-table-menu-btn').isVisible());
  await p.locator('.sp-bids [data-bid="3"]').click();
  await p.waitForFunction(() => document.querySelectorAll('.sp-card-btn:not(:disabled)').length > 0, null, { timeout: 30000 });
  const hand = await p.evaluate(() => {
    const t = __spades.tables.s1, ok = __spades.legal(t, 0);
    const on = Array.from(document.querySelectorAll('.sp-card-btn:not(:disabled)')).map(b => b.dataset.card);
    const grey = Array.from(document.querySelectorAll('.sp-card-btn.is-greyed')).every(b => b.disabled);
    return { same: on.length === ok.length && on.every(c => ok.includes(c)), grey, off: document.querySelectorAll('.sp-card-btn:disabled').length, total: document.querySelectorAll('.sp-card-btn').length };
  });
  ok(tag + ' Spades: only legal cards can be played, the rest greyed', hand.same && hand.grey && hand.off === hand.total - (hand.total - hand.off), hand);
  g = await geometry(p); ok(tag + ' Spades play: nothing overlaps or is cut short', !g.length, g);
  ok(tag + ' Spades toast', /Spades is using your models/.test(await p.locator('#gm-toasts').innerText()));
  await p.screenshot({ path: path.join(out, 'sp-play-' + tag + '.png') });
  if (await p.locator('#gm-toasts .toast-close').count()) await p.locator('#gm-toasts .toast-close').click();
  const before = await boxes(p);
  await p.locator('.sp-card-btn:not(:disabled)').first().click({ position: { x: 5, y: 12 } });
  await p.waitForTimeout(1500);
  const after = await boxes(p);
  ok(tag + ' Spades: nothing moves as cards are played', JSON.stringify(before.filter(b => !b.startsWith('pk-board'))) === JSON.stringify(after.filter(b => !b.startsWith('pk-board'))), before.filter((b, i) => b !== after[i]));

  await open('#t=s2');
  ok(tag + ' Spades model table opens paused', !(await p.evaluate(() => __spades.playing('s2'))));
  await p.locator('.gm-toolbar [data-cmd="play"]').click();
  await p.waitForTimeout(2500);
  g = await geometry(p); ok(tag + ' Spades model table: nothing overlaps or is cut short', !g.length, g);
  await p.locator('.gm-toolbar [data-cmd="reveal"]').click();
  ok(tag + ' Spades Show Every Hand shows four hands', await p.locator('.sp-reveal-row').count() === 4);
  await p.waitForTimeout(1500);
  await p.screenshot({ path: path.join(out, 'sp-every-hand-' + tag + '.png') });
  g = await geometry(p); ok(tag + ' Spades every hand shown: nothing overlaps or is cut short', !g.length, g);
  await p.screenshot({ path: path.join(out, 'sp-every-hand-' + tag + '.png') });
  ok(tag + ' Spades model table fits', await fits());
  await p.screenshot({ path: path.join(out, 'sp-watched-' + tag + '.png') });
  await p.locator('#gm-close').click();
  ok(tag + ' Spades: closing pauses at once', !(await p.evaluate(() => __spades.playing('s2'))));
  await p.locator('#gm-reopen').click();
  ok(tag + ' Spades: reopening does not restart', !(await p.evaluate(() => __spades.playing('s2'))));

  await open('#t=s3');
  ok(tag + ' Spades: a game ended by the hand limit shows its winners', /North and South win/.test(await p.locator('.sp-outcome').innerText()) && /hand limit/i.test(await p.locator('.sp-outcome').innerText()));
  await p.screenshot({ path: path.join(out, 'sp-limit-' + tag + '.png') });
  await open('#t=s4');
  ok(tag + ' Spades: a game won on points shows its winners', /East and West win/.test(await p.locator('.sp-outcome').innerText()));
}

/* The Bridge window and table, at the same sizes and in the same themes. */
async function bridgeStates(p, tag, theme, ok) {
  const open = async hash => {
    await p.goto('about:blank'); await p.goto(bridgeUrl + (hash || ''));
    await p.waitForFunction(() => document.documentElement.dataset.mockReady === 'true');
    if (theme === 'dark' && await p.evaluate(() => document.documentElement.dataset.theme) !== 'dark') await p.click('#gm-theme');
    await p.waitForTimeout(150);
  };
  const fits = () => p.evaluate(() => document.documentElement.scrollWidth <= innerWidth && document.querySelector('.gm-toolbar').scrollWidth <= document.querySelector('.gm-toolbar').clientWidth + 1);
  await open('');
  ok(tag + ' Bridge opens on its tables', await p.locator('.gm-table-grid tbody tr').count() === 5 && await p.locator('#gm-win-title').innerText() === 'Bridge');
  await p.screenshot({ path: path.join(out, 'br-home-' + tag + '.png') });
  await p.locator('.gm-toolbar [data-cmd="new"]').click();
  await p.locator('.sp-seat-row').first().waitFor();
  ok(tag + ' Bridge form: four seats, a hand limit of 20, no buy-in, and the table settings', await p.locator('.sp-seat-row').count() === 4 && await p.locator('.sp-pair').count() === 2 &&
    await p.locator('.gm-new [data-f="limit"]').inputValue() === '20' && await p.locator('.gm-new [data-f="stack"]').count() === 0 &&
    await p.locator('.gm-new [data-f="pace"], .gm-new [data-f="turn"], .gm-new [data-f="cap"], .gm-new .switch').count() === 4 && await p.locator('.gm-new [data-f="cap"]').inputValue() === '');
  ok(tag + ' Bridge form fits', await fits());
  await p.screenshot({ path: path.join(out, 'br-new-' + tag + '.png') });

  await open('#t=b1');
  ok(tag + ' Bridge auction marks the dealer', await p.locator('.br-auction-table th.is-dealer').innerText().then(s => /East/.test(s)));
  ok(tag + ' Bridge box offers no Double before an opponent bids', await p.locator('.br-box [data-call="X"], .br-box [data-call="XX"]').count() === 0 && await p.locator('.br-box [data-level]').count() === 7);
  let g = await geometry(p); ok(tag + ' Bridge auction: nothing overlaps or is cut short', !g.length, g);
  ok(tag + ' Bridge auction fits', await fits());
  await p.screenshot({ path: path.join(out, 'br-auction-' + tag + '.png') });
  await p.locator('.br-box [data-level="1"]').click();
  ok(tag + ' Bridge strains for one', await p.locator('.br-box [data-call^="1"]').count() === 5);
  await p.locator('.br-box [data-call="1s"]').click();
  await p.waitForFunction(() => document.querySelector('.br-box [data-call="P"]'), null, { timeout: 30000 });
  const offered = await p.evaluate(() => { const t = __bridge.tables.b1, ok = __bridge.legalCalls(t.hand, 0); return { level: Array.from(document.querySelectorAll('.br-box [data-level]')).map(b => +b.dataset.level), min: Math.min.apply(null, ok.filter(c => /^\d/.test(c)).map(c => +c[0])), x: document.querySelectorAll('.br-box [data-call="X"]').length, okX: ok.includes('X') }; });
  ok(tag + ' Bridge box offers only legal levels and calls', offered.level[0] === offered.min && offered.x === (offered.okX ? 1 : 0), offered);
  await p.locator('.br-box [data-call="P"]').click();
  await p.waitForFunction(() => document.querySelectorAll('.br-chip:not(:disabled)').length > 0, null, { timeout: 30000 });
  ok(tag + ' Bridge shows the contract and declarer', /2♠ by South/.test(await p.locator('.br-strip').innerText()) && /Vulnerable/.test(await p.locator('.br-strip').innerText()));
  const dummy = await p.evaluate(() => {
    const t = __bridge.tables.b1, ok = __bridge.legal(t, t.hand.dummy);
    const on = Array.from(document.querySelectorAll('.br-chip:not(:disabled)')).map(b => b.dataset.dummy);
    return { same: on.length === ok.length && on.every(c => ok.includes(c)), ownOff: Array.from(document.querySelectorAll('.sp-card-btn')).every(b => b.disabled && b.classList.contains('is-greyed')) };
  });
  ok(tag + ' Bridge: the declarer plays the dummy\'s legal cards, own hand greyed', dummy.same && dummy.ownOff, dummy);
  await p.screenshot({ path: path.join(out, 'br-dummy-' + tag + '.png') });
  g = await geometry(p); ok(tag + ' Bridge dummy: nothing overlaps or is cut short', !g.length, g);
  if (await p.locator('#gm-toasts .toast-close').count()) await p.locator('#gm-toasts .toast-close').click();
  await p.locator('.br-chip:not(:disabled)').first().click();
  await p.waitForFunction(() => document.querySelectorAll('.sp-card-btn:not(:disabled)').length > 0 || document.querySelectorAll('.br-chip:not(:disabled)').length > 0, null, { timeout: 30000 });
  const own = await p.evaluate(() => {
    const t = __bridge.tables.b1, h = t.hand;
    if (h.turn !== 0) return { skip: true };
    const ok = __bridge.legal(t, 0), on = Array.from(document.querySelectorAll('.sp-card-btn:not(:disabled)')).map(b => b.dataset.card);
    return { same: on.length === ok.length && on.every(c => ok.includes(c)), chipsOff: document.querySelectorAll('.br-chip:not(:disabled)').length === 0 };
  });
  ok(tag + ' Bridge: on the declarer\'s own turn, own legal cards only', own.skip || (own.same && own.chipsOff), own);
  g = await geometry(p); ok(tag + ' Bridge play: nothing overlaps or is cut short', !g.length, g);

  await open('#t=b2');
  const asDummy = await p.evaluate(() => ({ note: (document.querySelector('.br-hand-note') || {}).textContent || '', pressable: document.querySelectorAll('.sp-card-btn:not(:disabled)').length }));
  ok(tag + ' Bridge: as the dummy, the person presses nothing', /dummy/.test(asDummy.note) && asDummy.pressable === 0, asDummy);
  g = await geometry(p); ok(tag + ' Bridge as dummy: nothing overlaps or is cut short', !g.length, g);
  await p.screenshot({ path: path.join(out, 'br-as-dummy-' + tag + '.png') });
  await p.locator('[data-tab="score"]').evaluate(b => b.click());
  ok(tag + ' Bridge score sheet: four deals, part scores and totals', await p.locator('.br-sheet tbody tr').count() === 4 && /Part scores carried/.test(await p.locator('.br-sheet').textContent()));

  await open('#t=b3');
  ok(tag + ' Bridge model table opens paused', !(await p.evaluate(() => __bridge.playing('b3'))));
  await p.locator('.gm-toolbar [data-cmd="settings"]').click();
  ok(tag + ' Bridge Settings has pace, seconds, cap and talk', await p.locator('#gm-settings[open] [data-f="pace"], #gm-settings[open] [data-f="turn"], #gm-settings[open] [data-f="cap"], #gm-settings[open] .switch').count() === 4);
  await p.locator('#gm-settings-cancel').click();
  await p.locator('.gm-toolbar [data-cmd="play"]').click();
  await p.waitForTimeout(2500);
  g = await geometry(p); ok(tag + ' Bridge model table: nothing overlaps or is cut short', !g.length, g);
  await p.locator('.gm-toolbar [data-cmd="reveal"]').click();
  ok(tag + ' Bridge Show Every Hand shows four hands', await p.locator('.sp-reveal-row').count() === 4);
  await p.waitForTimeout(1500);
  g = await geometry(p); ok(tag + ' Bridge every hand shown: nothing overlaps or is cut short', !g.length, g);
  ok(tag + ' Bridge model table fits', await fits());
  await p.screenshot({ path: path.join(out, 'br-every-hand-' + tag + '.png') });
  await p.locator('#gm-close').click();
  ok(tag + ' Bridge: closing pauses at once', !(await p.evaluate(() => __bridge.playing('b3'))));
  await p.locator('#gm-reopen').click();
  ok(tag + ' Bridge: reopening does not restart', !(await p.evaluate(() => __bridge.playing('b3'))));

  await open('#t=b4');
  ok(tag + ' Bridge: the finished game shows its winners', /North and South win/.test(await p.locator('.sp-outcome').innerText()));
  await p.screenshot({ path: path.join(out, 'br-finished-' + tag + '.png') });
  await open('#t=b5');
  ok(tag + ' Bridge: a tie is a shared win', /shared win/i.test(await p.locator('.sp-outcome').innerText()));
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
      ok(tag + ` the launcher opens on Games with Hold 'Em`,  /Hold 'Em/.test(launched.items) && /Spades/.test(launched.items) && /^Games/.test(launched.cat || ''), launched);
      await p.screenshot({ path: path.join(out, 'launcher-' + tag + '.png') });
      await p.locator(`#gm-launcher [data-launch="Hold 'Em"]`).click();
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
      await spadesStates(p, tag, theme, ok);
      await bridgeStates(p, tag, theme, ok);
      ok(tag + ' no page errors', errors.length === 0, errors);
      await p.close();
    }
    console.log('PASS ' + results.length + ' checks. Pictures in ' + out);
  } finally {
    fs.writeFileSync(path.join(out, 'results.json'), JSON.stringify(results, null, 2));
    if (browser) await browser.close(); await release();
  }
})().catch(e => { console.error(e.message || e); process.exitCode = 1; });
