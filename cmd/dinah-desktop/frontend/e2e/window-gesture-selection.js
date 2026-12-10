// Window gestures leave transcript selection policy unchanged. The pointer
// selects real rendered text before and after each gesture.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    viewport: { width: 1600, height: 1000 },
    app: () => {
      const info = (id, ws) => ({ sessionId: id, title: id, provider: 'codex', cwd: ws, open: true, working: false, queued: [] });
      return {
        OpenSessionAt: async (ws, id) => {
          for (let i = 0; i < 30; i++) window.__emit('agent:update', { sessionId: id, update: { sessionUpdate: i % 2 ? 'agent_message_chunk' : 'user_message_chunk', content: { type: 'text', text: 'Row ' + i + ' of ' + id + '. ' + 'Words of an answer.\n\n'.repeat(4) } } });
          return info(id, ws);
        },
      };
    },
  });
  const { page: p, ok } = t;
  try {
    const key = id => p.evaluate(id => dinahWorkbench.key({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }), id);
    for (const id of ['codex:under', 'codex:over']) {
      await p.evaluate(id => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }), id);
      await p.waitForFunction(k => document.querySelectorAll('[data-win="' + k + '"] .msg-text').length >= 30, await key(id));
    }
    const under = await key('codex:under'), over = await key('codex:over');
    const frames = () => p.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
    // Places are written to the address, as the window layer keeps them, and a frame is let pass.
    const place = async places => {
      await p.evaluate(places => {
        const query = new URLSearchParams(location.search);
        for (const [k, v] of Object.entries(places)) query.set('p.' + k, 'floating:' + v);
        history.replaceState(history.state, '', location.pathname + '?' + query.toString() + location.hash);
        window.dispatchEvent(new PopStateEvent('popstate'));
      }, places);
      await frames();
    };
    await place({ [under]: '0.10,0.12,0.55,0.70', [over]: '0.28,0.08,0.56,0.72' });
    await p.evaluate(() => {
      const captures = new Map();
      document.addEventListener('gotpointercapture', event => captures.set(event.pointerId, event.target));
      document.addEventListener('lostpointercapture', event => captures.delete(event.pointerId));
      window.__gestureCaptures = captures;
    });
    const state = () => p.evaluate(k => {
      const w = document.querySelector('[data-win="' + k + '"]');
      const msg = w.querySelector('.msg-text'), layer = w.parentElement;
      return {
        selection: getSelection().toString(),
        msg: getComputedStyle(msg).userSelect,
        head: getComputedStyle(w.querySelector('.win-head')).userSelect,
        dragging: layer.classList.contains('dragging'),
        pointerEvents: getComputedStyle(layer).pointerEvents,
        captured: [...__gestureCaptures].some(([id, el]) => w.contains(el) && el.hasPointerCapture(id)),
        box: w.getBoundingClientRect().toJSON()
      };
    }, over);
    async function selectWords() {
      // A Range only locates visible text. Actual pointer events select it.
      const points = await p.evaluate(k => {
        const w = document.querySelector('[data-win="' + k + '"]');
        const words = 'Words of an answer.';
        for (const msg of w.querySelectorAll('.msg-text')) {
          const walker = document.createTreeWalker(msg, NodeFilter.SHOW_TEXT);
          for (let n = walker.nextNode(); n; n = walker.nextNode()) {
            const start = n.textContent.indexOf(words);
            if (start < 0) continue;
            const range = document.createRange();
            range.setStart(n, start);
            range.setEnd(n, start + words.length);
            const b = range.getBoundingClientRect(), y = b.top + b.height / 2;
            if (b.width > 40 && b.height > 5 && msg.contains(document.elementFromPoint(b.left + 1, y)) && msg.contains(document.elementFromPoint(b.right - 1, y))) {
              return [b.left + 1, y, b.right - 1, y];
            }
          }
        }
        throw Error('No visible selectable text');
      }, over);
      await p.mouse.move(points[0], points[1]);
      await p.mouse.down();
      await p.mouse.move(points[2], points[3], { steps: 8 });
      await p.mouse.up();
      return (await state()).selection;
    }
    let result = await selectWords();
    ok('ordinary content pointer drag selects rendered words', result.includes('Words of an answer'), JSON.stringify(result));
    const before = await state();
    await p.evaluate(() => getSelection().removeAllRanges());
    const title = await p.locator('[data-win="' + over + '"] .win-title').boundingBox();
    const x = title.x + 20, y = title.y + title.height / 2;
    await p.mouse.move(x, y);
    await p.mouse.down();
    await p.mouse.move(x - 110, y + 150, { steps: 6 });
    await frames();
    const moving = await state();
    ok('actual title drag moves and captures its pointer', moving.dragging && moving.captured && Math.abs(moving.box.x - before.box.x) > 50 && moving.pointerEvents === 'auto', JSON.stringify(moving));
    ok('title drag creates no accidental text selection', moving.selection === '', JSON.stringify(moving));
    ok('title remains unselectable and ordinary message selection policy is unchanged', moving.head === 'none' && moving.msg === before.msg, JSON.stringify({ before, moving }));
    await p.mouse.up();
    await frames();
    const released = await state();
    ok('release ends gesture and pointer capture without accidental selection', !released.dragging && !released.captured && released.selection === '', JSON.stringify(released));
    result = await selectWords();
    ok('ordinary content remains pointer-selectable after title release', result.includes('Words of an answer'), JSON.stringify(result));
    await p.evaluate(() => getSelection().removeAllRanges());
    const edge = await p.locator('[data-win="' + over + '"] .win-rh[data-edge="e"]').boundingBox();
    const ex = edge.x + edge.width / 2, ey = edge.y + edge.height / 2;
    await p.mouse.move(ex, ey);
    await p.mouse.down();
    await p.mouse.move(ex + 70, ey, { steps: 6 });
    await frames();
    const resizing = await state();
    ok('actual edge resize captures its pointer and changes the width', resizing.dragging && resizing.captured && resizing.box.width > released.box.width + 50, JSON.stringify(resizing));
    ok('edge resize keeps selection policy without accidental text selection', resizing.selection === '' && resizing.msg === before.msg, JSON.stringify(resizing));
    await p.mouse.up();
    await frames();
    const resized = await state();
    ok('resize release ends pointer capture without selecting text', !resized.dragging && !resized.captured && resized.selection === '', JSON.stringify(resized));
    result = await selectWords();
    ok('ordinary content remains pointer-selectable after resizing', result.includes('Words of an answer'), JSON.stringify(result));
    await t.shot('selection-after-drag');
  } finally { await t.close(); }
})();
