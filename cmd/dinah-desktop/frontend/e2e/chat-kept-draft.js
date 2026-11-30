const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ goto: false, app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  const p = t.page;
  try {
    await t.context.route('**/chat-applet.js', route => route.fulfill({ contentType: 'text/javascript',
      body: fs.readFileSync(path.join(__dirname, '../chat-applet.js'), 'utf8') +
        '\n{ const create = dinahChat.create; dinahChat.create = function(adapter) { return window.__draftChats = create(adapter); }; }' }));
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'codex:kept-draft' }));
    await p.locator('.win.active textarea').first().fill('A complete unsent draft');
    await p.locator('.win.active input[type="file"]').setInputFiles({ name: 'unsent.txt', mimeType: 'text/plain', buffer: Buffer.from('Invented retained file') });
    await p.waitForFunction(() => [...document.querySelectorAll('.win.active .attachment')].some(node => node.textContent.includes('unsent.txt')));
    const result = await p.evaluate(() => {
      const box = document.querySelector('.win.active textarea'); box.setSelectionRange(2, 11, 'backward');
      const chat = __draftChats.current();
      const kept = chat.draftState();
      const plain = value => {
        if (!value || typeof value !== 'object') return typeof value !== 'function';
        if (value instanceof Node) return false;
        return Object.values(value).every(plain);
      };
      chat.restoreDraftState({ text: '', attachments: [], mentions: [], recall: { entries: [], at: -1, typing: null } });
      chat.restoreDraftState(kept);
      return { plain: plain(kept), text: box.value, start: box.selectionStart, end: box.selectionEnd, direction: box.selectionDirection,
        attachment: kept.attachments[0], shown: document.querySelector('.win.active .attachment')?.textContent };
    });
    t.ok('the retained draft contains no DOM or callbacks', result.plain);
    t.ok('the composer restores text and directional selection', result.text === 'A complete unsent draft' && result.start === 2 && result.end === 11 && result.direction === 'backward', JSON.stringify(result));
    t.ok('an unsent file keeps its complete bytes and chip', result.attachment.data === Buffer.from('Invented retained file').toString('base64') && result.shown.includes('unsent.txt'), JSON.stringify(result));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
