// Dinah may predeclare its preparation callback before the command API exists.
const path = require('node:path');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ goto: false, ready: false, init: () => {
    window.__hostPrepare = function () {};
    window.pudlWindows = { prepare: window.__hostPrepare };
  } });
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  try {
    await t.context.route('**/pudl/pudl-windows.js', async route => {
      await gate;
      await route.fulfill({ path: path.join(__dirname, '../pudl/pudl-windows.js') });
    });
    await t.page.goto('http://dinah.test/index.html', { waitUntil: 'commit' });
    await t.page.waitForFunction(() => typeof window.dinahOpenWindows === 'function');
    const before = await t.page.evaluate(() => {
      const check = fn => { try { return { value: fn() }; } catch (error) { return { error: String(error) }; } };
      return {
        prepareOnly: typeof pudlWindows.prepare === 'function' && typeof pudlWindows.state !== 'function',
        state: check(() => dinahHelpers.windowState()),
        windows: check(() => dinahOpenWindows()),
        commands: check(() => {
          document.dispatchEvent(new CustomEvent('dinah:commands-change'));
          return true;
        }),
        restored: check(() => {
          document.dispatchEvent(new CustomEvent('dinah:ui-state-restored', { detail: { explicit: false, restored: false } }));
          return true;
        })
      };
    });
    t.ok('the host callback exists while PUDL commands are withheld', before.prepareOnly, JSON.stringify(before));
    t.ok('early state lookup returns no arrangement', !before.state.error && before.state.value === null, JSON.stringify(before));
    t.ok('early window inventory is empty', !before.windows.error && before.windows.value.length === 0, JSON.stringify(before));
    t.ok('early command redraw and restored-state notification are safe', !before.commands.error && !before.restored.error, JSON.stringify(before));
    release();
    await t.page.waitForFunction(() => typeof pudlWindows.open === 'function' && typeof pudlWindows.state === 'function');
    await t.waitReady('workbench');
    t.ok('normal startup completes after the command API loads', await t.page.evaluate(() => typeof pudlWindows.open === 'function' && typeof pudlWindows.state === 'function'));
  } finally { release(); await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
