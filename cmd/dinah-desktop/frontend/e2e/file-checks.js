// The shared file browser's ticks (the checks option of
// vendor/parks-files/filebrowser.js): a folder's tick covers what is under
// it, clearing one child leaves the folder partial, an unavailable entry
// shows its reason and never changes, folders start closed, and without the
// option nothing is drawn differently.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1100, height: 800 } });
  try {
    const { page } = t;
    await page.evaluate(() => {
      // A small tree the host supplies through the browser's source.
      const mk = (name, parent, dir) => { const n = { name, parent, children: dir ? [] : null }; if (parent) parent.children.push(n); return n; };
      const root = mk('', null, true), proj = mk('proj', root, true), src = mk('src', proj, true);
      mk('a.go', src, false); mk('b.go', src, false); const sub = mk('sub', src, true); mk('c.go', sub, false);
      mk('README.md', proj, false); mk('secret.env', proj, false);
      const pathOf = n => !n.parent ? '/' : (n.parent.parent ? pathOf(n.parent) : '') + '/' + n.name;
      const childNamed = (d, name) => (d && d.children || []).find(c => c.name === name) || null;
      const resolve = (dir, p) => { let n = p.startsWith('/') ? root : dir; for (const part of p.split('/').filter(Boolean)) { n = childNamed(n, part); if (!n) return null; } return n; };
      window.__F = { root: () => root, home: () => null, pathOf, resolve, childNamed, kindOf: n => n.children ? 'dir' : 'file', realOf: n => n, size: () => null, displayPath: pathOf, onChange: () => () => {} };
      window.__checkEvents = [];
      window.__makeBrowser = (withChecks) => {
        const host = document.createElement('div');
        host.className = 'fm-test-host';
        host.style.cssText = 'position:fixed;inset:20px;z-index:99999;display:flex;flex-direction:column;background:var(--surface)';
        host.innerHTML = window.pcFileBrowser.markup.body({});
        document.body.appendChild(host);
        const options = { start: '/proj', navigationRoot: '/proj', treeFiles: true, toggleFolders: true };
        if (withChecks) {
          options.checks = {
            state: n => pathOf(n) === '/proj/secret.env' ? { state: 'unavailable', reason: 'It holds credentials.' } : 'clear',
            onChange: e => window.__checkEvents.push({ path: e.path, state: e.state, changes: e.changes.map(c => c.path + '=' + c.state) })
          };
        }
        window.__b = window.pcFileBrowser.create(host, window.__F, options);
        return host;
      };
    });
    const box = path => `.fm-test-host .fm-tree input[data-fb-check="${path}"]`;
    const boxState = path => page.evaluate(sel => { const i = document.querySelector(sel); return i ? (i.indeterminate ? 'partial' : i.checked ? 'ticked' : i.disabled ? 'unavailable' : 'clear') : 'missing'; }, box(path));
    const open = async path => { await page.click(`.fm-test-host .fm-tree a[data-path="${path}"]`); await page.waitForSelector(`.fm-test-host .fm-tree a[data-path="${path}"][aria-expanded="true"]`); };

    // Without the option the browser is as it was: no ticks, and the start
    // folder open in the tree.
    await page.evaluate(() => window.__makeBrowser(false));
    t.ok('without checks no tick is drawn', await page.locator('.fm-test-host .fm-check').count() === 0);
    t.ok('without checks the start folder starts open', await page.getAttribute('.fm-test-host .fm-tree a[data-path="/proj"]', 'aria-expanded') === 'true');
    t.ok('without checks the browser has no checks interface', await page.evaluate(() => window.__b.checks === null));
    await page.evaluate(() => { window.__b.destroy(); document.querySelector('.fm-test-host').remove(); });

    // With it, folders start closed.
    await page.evaluate(() => window.__makeBrowser(true));
    t.ok('with checks folders start closed', await page.getAttribute('.fm-test-host .fm-tree a[data-path="/proj"]', 'aria-expanded') === 'false' &&
      await page.locator('.fm-test-host .fm-tree a[data-path="/proj/src"]').count() === 0);
    await open('/proj');
    t.ok('an opened folder shows its folders closed', await page.getAttribute('.fm-test-host .fm-tree a[data-path="/proj/src"]', 'aria-expanded') === 'false');

    // Tick a folder, clear one child, and the folder is partial.
    await page.click(box('/proj/src'));
    await open('/proj/src');
    t.ok('a ticked folder ticks what is under it', await boxState('/proj/src') === 'ticked' && await boxState('/proj/src/a.go') === 'ticked' && await boxState('/proj/src/b.go') === 'ticked' && await boxState('/proj/src/sub') === 'ticked');
    await page.click(box('/proj/src/b.go'));
    const states = { src: await boxState('/proj/src'), proj: await boxState('/proj'), a: await boxState('/proj/src/a.go'), b: await boxState('/proj/src/b.go'), sub: await boxState('/proj/src/sub') };
    t.ok('clearing one child leaves its folder and the folder above partial', states.src === 'partial' && states.proj === 'partial' && states.a === 'ticked' && states.b === 'clear' && states.sub === 'ticked', JSON.stringify(states));
    const last = await page.evaluate(() => window.__checkEvents[window.__checkEvents.length - 1]);
    // The folder above was already partial once src alone was ticked, so
    // only the entry and its folder change.
    t.ok('the host is told of the change and what followed it', last && last.path === '/proj/src/b.go' && last.state === 'clear' &&
      JSON.stringify(last.changes.slice().sort()) === JSON.stringify(['/proj/src/b.go=clear', '/proj/src=partial']), JSON.stringify(last));
    t.ok('the ticked entries are the fewest paths that cover them', JSON.stringify(await page.evaluate(() => window.__b.checks.ticked())) === JSON.stringify(['/proj/src/a.go', '/proj/src/sub']));
    t.ok('the list shows the same partial folder', await page.evaluate(() => { const i = document.querySelector('.fm-test-host .fm-list input[data-fb-check="/proj/src"]'); return !!i && i.indeterminate; }));

    // Space on the entry ticks it again, and the folder is whole again.
    await page.focus('.fm-test-host .fm-tree a[data-path="/proj/src/b.go"]');
    await page.keyboard.press('Space');
    t.ok('Space ticks the entry with focus and the folder is ticked whole again', await boxState('/proj/src/b.go') === 'ticked' && await boxState('/proj/src') === 'ticked' &&
      JSON.stringify(await page.evaluate(() => window.__b.checks.ticked())) === JSON.stringify(['/proj/src']));

    // An unavailable entry shows why, and a tick of its folder passes it by.
    const why = await page.evaluate(() => { const i = document.querySelector('.fm-test-host .fm-tree input[data-fb-check="/proj/secret.env"]'); const w = i && i.parentElement.querySelector('.fm-check-why'); return i && { disabled: i.disabled, label: i.getAttribute('aria-label'), text: w && w.textContent, shown: !!(w && w.offsetWidth && w.offsetHeight) }; });
    t.ok('an unavailable entry is drawn with its reason showing', why && why.disabled && why.text === 'It holds credentials.' && why.shown && why.label.includes('It holds credentials.'), JSON.stringify(why));
    t.ok('the list shows the unavailable entry\'s reason too', await page.evaluate(() => { const i = document.querySelector('.fm-test-host .fm-list input[data-fb-check="/proj/secret.env"]'); const w = i && i.closest('td').querySelector('.fm-check-why'); return !!(i && i.disabled && w && w.textContent === 'It holds credentials.'); }));
    await page.click(box('/proj'));
    t.ok('ticking its folder leaves the unavailable entry unavailable', await boxState('/proj/secret.env') === 'unavailable' && await boxState('/proj') === 'ticked' && await boxState('/proj/README.md') === 'ticked');
    const reported = await page.evaluate(() => window.__checkEvents[window.__checkEvents.length - 1].changes);
    t.ok('the unavailable entry is not among the changes', !reported.some(c => c.startsWith('/proj/secret.env')), JSON.stringify(reported));
    await t.shot('file-checks');
  } finally { await t.close(); }
})();
