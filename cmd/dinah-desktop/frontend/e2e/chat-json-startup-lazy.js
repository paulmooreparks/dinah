// Startup keeps the existing cover while its visible saved chat draws.
const { launch, PAGE } = require('./lib/page');

(async () => {
  const ids = Array.from({ length: 16 }, (_, i) => 'json-startup-' + i);
  const keys = ids.map(id => 'item-' + Buffer.from(JSON.stringify(['chat-session', 'C:/Fixture', id])).toString('base64url'));
  const query = new URLSearchParams({ open: keys.join(','), top: keys[0], 'z.order': keys.join(',') });
  keys.forEach(key => query.set('p.' + key, 'maximized:0.1,0.1,0.8,0.8'));
  const t = await launch({
    goto: false,
    state: { workspace: 'C:/Fixture', recent: ['C:/Fixture'], defaultProvider: 'devin' },
    args: { ids, keys, layout: '?' + query.toString() },
    app: fixture => ({
      ReadUIState: async () => ({ version: 1, values: { 'dinah-workbench-layout': fixture.layout } }),
      SaveUIStateChanges: async () => {},
      Sessions: async () => fixture.ids.map(id => ({ sessionId: id, provider: 'devin', cwd: 'C:/Fixture', title: id, open: true, streamGen: 'fixture', streamHead: 0 })),
      ResolveSessionContinuation: async id => id,
      SavedConversation: async id => {
        window.__startupReads.push(id);
        if (id === fixture.ids[0]) await new Promise(resolve => { window.__releaseStartupHistory = resolve; });
        return { available: true, complete: true, streamGen: 'fixture', streamThrough: 0, messages: [
          { role: 'you', text: 'Invented picture.', images: [{ name: 'pixel.png', mimeType: 'image/png', data: 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aG1kAAAAASUVORK5CYII=' }] },
          { role: 'tool', text: 'Read invented file' },
          { role: 'tool', text: 'Status: completed\nInvented full result.' },
          ...Array.from({ length: 40 }, (_, n) => ({ role: 'agent', text: 'Invented row ' + n + '. **Rich text** and `code`.', messageComplete: true })),
          { role: 'you', text: 'Invented visible picture.', images: [{ name: 'visible-pixel.png', mimeType: 'image/png', data: 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aG1kAAAAASUVORK5CYII=' }] }
        ] };
      },
      ChatEvents: async () => ({ gen: 'fixture', head: 0, events: [] })
    }),
    init: fixture => {
      window.__startupReads = [];
      window.__startupFrames = [];
      function sample() {
        const cover = document.getElementById('start-screen');
        const win = Array.from(document.querySelectorAll('.win')).find(node => node.dataset.win === fixture.keys[0]);
        if (cover && cover.hidden && win) {
          const rect = win.getBoundingClientRect(), log = win.querySelector('.run-log');
          __startupFrames.push({ rows: win.querySelectorAll('.activity-row').length, x: rect.x, y: rect.y, width: rect.width, height: rect.height,
            scrollTop: log && log.parentElement.scrollTop, scrollHeight: log && log.parentElement.scrollHeight,
            imagesReady: Array.from(win.querySelectorAll('img')).filter(image => image.alt === 'visible-pixel.png').every(image => image.complete && image.naturalWidth > 0) });
        }
        if (__startupFrames.length < 12) requestAnimationFrame(sample);
      }
      requestAnimationFrame(sample);
    }
  });
  try {
    await t.page.goto(PAGE);
    await t.page.waitForFunction(() => typeof __releaseStartupHistory === 'function');
    t.ok('the startup cover remains while saved history is pending', await t.page.evaluate(() => !document.getElementById('start-screen').hidden));
    t.ok('unexposed startup windows make no saved-history calls', await t.page.evaluate(id => __startupReads.length === 1 && __startupReads[0] === id, ids[0]));
    await t.page.evaluate(() => __releaseStartupHistory());
    await t.waitReady();
    await t.settled();
    await t.page.waitForFunction(() => __startupFrames.length >= 12);
    const result = await t.page.evaluate(keys => {
      const windows = Array.from(document.querySelectorAll('.win'));
      const first = windows.find(win => win.dataset.win === keys[0]);
      return { frames: __startupFrames, reads: __startupReads,
        text: first.textContent, rich: first.querySelectorAll('.activity-row strong').length,
        rows: first.querySelectorAll('.activity-row').length,
        backgroundControllers: windows.filter(win => keys.slice(1).includes(win.dataset.win)).reduce((n, win) => n + win.querySelectorAll('.chat-instance').length, 0),
        backgroundRows: windows.filter(win => keys.slice(1).includes(win.dataset.win)).reduce((n, win) => n + win.querySelectorAll('.activity-row').length, 0) };
    }, keys);
    t.ok('the complete visible transcript is present', Array.from({ length: 40 }, (_, n) => 'Invented row ' + n + '.').every(text => result.text.includes(text)) && result.text.includes('Invented full result.') && result.rich === 40);
    t.ok('the first exposed frame contains every restored row and decoded image', result.frames.every(frame => frame.rows === result.rows && frame.imagesReady), JSON.stringify(result.frames));
    t.ok('the exposed window and transcript keep their geometry', result.frames.every(frame => JSON.stringify(frame) === JSON.stringify(result.frames[0])), JSON.stringify(result.frames));
    t.ok('background restored windows retain no controllers or transcript rows', result.backgroundControllers === 0 && result.backgroundRows === 0 && result.reads.length === 1, JSON.stringify({ controllers: result.backgroundControllers, rows: result.backgroundRows, reads: result.reads }));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
