const fs = require('node:fs'), path = require('node:path');
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ goto: false });
  const p = t.page;
  try {
    await t.context.route('**/chat-applet.js', route => route.fulfill({ contentType: 'text/javascript', body:
      fs.readFileSync(path.join(__dirname, '../chat-applet.js'), 'utf8') +
      '\n{ const create = dinahChat.create; dinahChat.create = function(adapter) { return window.__pendingChats = create(adapter); }; }' }));
    await t.context.addInitScript(() => {
      const Reader = FileReader;
      window.__finishPendingFiles = [];
      window.FileReader = class {
        readAsDataURL(file) {
          const reader = new Reader();
          reader.onload = () => __finishPendingFiles.push(() => {
            this.result = reader.result;
            if (this.onload) this.onload();
            if (this.onloadend) this.onloadend();
          });
          reader.onerror = () => { if (this.onerror) this.onerror(); };
          reader.readAsDataURL(file);
        }
      };
    });
    await p.goto('http://dinah.test/index.html'); await t.waitReady();
    await p.evaluate(() => dinahWorkbench.open('chat'));
    await p.locator('.win.active textarea').first().fill('An unsent new-chat draft');
    await p.locator('.win.active input[type="file"]').setInputFiles({ name: 'pending.txt', mimeType: 'text/plain', buffer: Buffer.from('Complete pending file bytes') });
    await p.waitForFunction(() => __finishPendingFiles.length === 1);
    await p.evaluate(() => pudlWindows.close('chat')); await t.settled();
    const before = await p.evaluate(() => document.getElementsByTagName('*').length);
    await p.evaluate(() => __finishPendingFiles.shift()()); await t.settled();
    t.ok('a pending attachment completing after close creates no page nodes',
      await p.evaluate(() => document.getElementsByTagName('*').length) === before && await p.locator('#applet-storage .chat-instance').count() === 0);
    await p.evaluate(() => dinahWorkbench.open('chat')); await t.settled();
    const result = await p.evaluate(() => __pendingChats.current().draftState());
    t.ok('new-chat reopening retains the draft and complete late attachment',
      result.text === 'An unsent new-chat draft' && result.attachments[0]?.data === Buffer.from('Complete pending file bytes').toString('base64'), JSON.stringify(result));
    t.ok('the rebuilt draft has one working attachment chip', await p.locator('.win.active .attachment').count() === 1);
    await p.evaluate(() => pudlWindows.close('chat')); await p.evaluate(() => dinahWorkbench.open('chat')); await t.settled();
    t.ok('a second close and reopen preserves the same new-chat draft', await p.evaluate(() => {
      const draft = __pendingChats.current().draftState();
      return draft.text === 'An unsent new-chat draft' && draft.attachments.length === 1;
    }));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
