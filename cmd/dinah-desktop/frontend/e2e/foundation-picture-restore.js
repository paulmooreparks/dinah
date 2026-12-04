const assert = require('node:assert/strict');
const { launch, OUT } = require('./lib/page');
const fs = require('node:fs'), path = require('node:path');
async function run(kind) {
  const t = await launch({ args: kind, viewport: { width: 1600, height: 1000 },
    init: () => {
      let real;
      Object.defineProperty(window, 'dinahSessionLifecycle', { configurable: true, get: () => real, set: value => {
        real = { create: adapter => { window.__pictureAdapter = adapter; return value.create(adapter); } };
      } });
      window.__imageEvents = [];
      window.__pictureDrawErrors = []; window.addEventListener('error', event => __pictureDrawErrors.push(String(event.message)));
      const decode = HTMLImageElement.prototype.decode;
      HTMLImageElement.prototype.decode = function () {
        if (this.closest('.sent-images')) __imageEvents.push({ type: 'decode-call', connected: this.isConnected });
        return decode.call(this);
      };
      for (const type of ['load', 'error']) document.addEventListener(type, event => { if (event.target.tagName === 'IMG' && event.target.closest('.sent-images')) __imageEvents.push({ type, connected: event.target.isConnected, complete: event.target.complete, width: event.target.naturalWidth }); }, true);
    },
    app: kind => {
      const canvas = document.createElement('canvas'); canvas.width = 100; canvas.height = 60;
      const ctx = canvas.getContext('2d'); ctx.fillStyle = '#26776c'; ctx.fillRect(0, 0, 100, 60);
      const url = canvas.toDataURL(kind.includes('jpeg') ? 'image/jpeg' : 'image/png');
      const info = () => ({ sessionId: 'picture-fixture', provider: 'claude', cwd: 'C:/Fixture', title: 'Invented ' + kind, open: !!window.__pictureOpen, working: false });
      const rows = Array.from({ length: 160 }, (_, i) => ({ foundation: true, seq: String(i + 1), role: 'agent', provider: 'claude',
        providerSessionId: 'invented-attachment', hostTurn: '1', messageComplete: true, text: 'Invented saved row ' + i + '. ' + 'Complete paragraph. '.repeat(50) }));
      const back = kind.includes('boundary') ? 64 : kind.includes('75back') ? 75 : kind.includes('121back') ? 121 : kind.includes('144back') ? 144 : 16;
      window.__pictureFirstSeq = String(161 - back); window.__pictureReadbacks = [];
      if (kind !== 'none') for (const i of [160 - back, 161 - back]) Object.assign(rows[i], {
        role: kind.startsWith('user') ? 'you' : 'tool', toolCallId: 'invented-tool-' + i, toolTitle: 'Invented picture result', toolOutput: true, toolStatus: 'completed',
        images: [0, 1].map(() => ({ url, mimeType: kind.includes('jpeg') ? 'image/jpeg' : 'image/png', width: 100, height: 60 })), text: 'Invented picture ' + i
      });
      return {
        AgentProviders: async () => [{ id: 'claude', name: 'Claude', available: true, installed: true }], Sessions: async () => [info()],
        FoundationChat: async () => ({ ...info(), workspace: 'C:/Fixture', activeSessionId: 'invented-attachment' }),
        ReadChatDisplayPrompts: async () => [], ReadChatDisplay: async () => { window.__pictureRead = true; return { available: true, complete: true, before: '96', hasBefore: true, messages: rows.slice(96) }; },
        ReadChatDisplayBefore: async (id, before) => { const end = Number(before), start = Math.max(0, end - 64); __pictureReadbacks.push({ start, end }); return { available: true, complete: true, before: String(start), hasBefore: start > 0, messages: rows.slice(start, end) }; },
        OpenSessionAt: async () => { window.__pictureOpen = true; return info(); },
        SessionOptions: async () => { window.__pictureOptions = true; return []; }
      };
    }
  });
  try {
    const p = t.page;
    await p.evaluate(() => {
      const enqueue = dinahRender.enqueue, ids = new WeakMap(), previous = new Map(); let serial = 0;
      const id = obj => { if (!obj) return 0; if (!ids.has(obj)) ids.set(obj, ++serial); return ids.get(obj); };
      window.__pictureJobs = [];
      dinahRender.enqueue = function (key, root, draw, after, label) {
        const token = id(key), prior = previous.get(token); previous.set(token, id(root));
        if (__pictureJobs.length < 4000) __pictureJobs.push({ stage: 'enqueue', key: token, root: id(root), prior, label, connected: root ? root.isConnected : null, rects: root ? root.getClientRects().length : null });
        return enqueue(key, root, deadline => {
          try { return draw(deadline); }
          catch (error) { __pictureJobs.push({ stage: 'draw-error', key: token, root: id(root), label, error: String(error) }); throw error; }
        }, after, label);
      };
    });
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'picture-fixture' }));
    await p.waitForFunction(() => !!window.__pictureRead); await t.settled();
    const initiallyOpen = await p.evaluate(() => __pictureAdapter.store.get('picture-fixture').info.open);
    if (initiallyOpen && kind !== 'none') {
      for (let page = 0; page < 2; page++) {
        const present = await p.evaluate(() => !!document.querySelector('[data-foundation-seq="' + __pictureFirstSeq + '"]'));
        if (present) break;
        const count = await p.evaluate(() => __pictureReadbacks.length);
        await p.locator('.win.active [data-view-id="activity"]').hover(); await p.mouse.wheel(0, -100000);
        await p.waitForFunction(() => document.querySelector('.win.active [data-view-id="activity"]').dataset.following === 'false');
        await p.waitForFunction(count => __pictureReadbacks.length > count, count);
        await p.waitForFunction(() => __pictureDrawErrors.length || document.querySelector('[data-foundation-seq="' + (__pictureReadbacks.at(-1).start + 1) + '"]'));
        await t.settled();
        if (await p.evaluate(() => __pictureDrawErrors.length > 0)) break;
      }
      if (await p.evaluate(() => !__pictureDrawErrors.length)) {
        await p.locator('.win.active [data-view-id="activity"]').hover(); await p.mouse.wheel(0, -200);
        await p.waitForFunction(() => document.querySelector('.win.active [data-view-id="activity"]').dataset.following === 'false');
        await p.evaluate(() => {
          const row = document.querySelector('[data-foundation-seq="' + __pictureFirstSeq + '"]');
          const group = row.closest('.work-group'); if (group) { const toggle = group.querySelector('.card-toggle'); if (toggle.getAttribute('aria-expanded') === 'false') toggle.click(); }
          const details = row.querySelector('.tool-detail'); if (details) details.open = true;
        });
        await p.locator('[data-foundation-seq] .sent-images img').first().scrollIntoViewIfNeeded();
        await p.waitForFunction(() => document.querySelector('[data-foundation-seq="' + __pictureFirstSeq + '"] .sent-images img')?.naturalWidth === 100);
      }
    }
    const result = await p.evaluate(() => {
      const s = __pictureAdapter.store.get('picture-fixture'), root = s.view.diagnosticRoot();
      return { rootRects: root.getClientRects().length, connected: root.isConnected, restoring: !!s.restoring, open: s.info.open, options: !!window.__pictureOptions,
        progress: dinahRestoreProgress.snapshot('picture-fixture'), queue: dinahRender.diagnostics(), images: __imageEvents, jobs: __pictureJobs,
        readbacks: __pictureReadbacks, imageCount: root.querySelectorAll('.sent-images img').length,
        imageRows: Array.from(root.querySelectorAll('[data-foundation-seq]')).filter(row => row.querySelector('.sent-images')).map(row => ({ seq: row.dataset.foundationSeq, tool: !!row._tool, title: row._tool && row._tool.name, output: row._tool && row._tool.pre.textContent })) };
    });
    result.errors = t.errors;
    fs.mkdirSync(OUT, { recursive: true }); fs.writeFileSync(path.join(OUT, 'picture-' + kind + '.json'), JSON.stringify(result, null, 2));
    await t.shot('picture-' + kind);
    assert.equal(result.restoring, false, kind + ' must complete foreground restoration');
    assert.equal(result.open, true); assert.equal(result.options, true);
    assert.deepEqual(result.errors, []);
    if (kind !== 'none') { assert.equal(result.imageCount, 4); assert.equal(result.imageRows.length, 2); assert.ok(result.imageRows.every(row => row.tool === kind.startsWith('tool'))); }
    t.ok(kind + ' history restores provider and options', true);
  } finally { await t.close(); }
}
(async () => { for (const kind of (process.argv[4] ? [process.argv[4]] : ['tool-png', 'tool-jpeg', 'user-png', 'none'])) await run(kind); })().catch(error => { console.error(error); process.exitCode = 1; });
