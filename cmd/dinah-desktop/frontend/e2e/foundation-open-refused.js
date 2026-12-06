// A chat on a foundation profile that its provider refuses to open (docs/design/chat-recovery.md).
// restoreFoundation records the refusal on the chat and the note over the prompt draws it, as the
// opening of a chat without the foundation does: a saved model that is no longer offered shows the
// models offered with Open With…, choosing one sends OpenSessionWith (not ReopenSessionWith, which is
// for a chat that is open), and no error notice is raised for the refusal. A refusal with no detail
// shows its text in the note and raises no notice either. A failure before the opening call, such as
// reading the chat's record, says nothing about the provider: it stays an error notice, and the note does
// not say the provider could not open the chat. A failure after the call returned means the chat opened
// but its current history could not be read, and the note says that.
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({
    viewport: { width: 1440, height: 1000 },
    state: { workspace: 'C:/Test', workspaces: ['C:/Test'], recent: ['C:/Test'], defaultProvider: 'claude', approvals: 'devin', promptSendKey: 'enter' },
    app: () => {
      window.__calls = [];
      const refusal = () => {
        const e = new Error("this chat's saved model setting is no longer available from its provider");
        e.detail = { kind: 'unoffered-option', provider: 'claude', option: 'model', optionName: 'Model', saved: 'fable', savedName: 'Fable',
          offered: [{ value: 'claude-fable-5-1[1m]', name: 'Fable', suggested: true }, { value: 'default', name: 'Default' }, { value: 'opus', name: 'Opus' }] };
        return e;
      };
      const opened = new Set();
      const info = id => ({ sessionId: id, provider: 'claude', cwd: 'C:/Test', title: 'Fable Chat', open: opened.has(id) });
      return {
        Sessions: async () => [info('claude:fable'), info('claude:plain'), info('claude:broken'), info('claude:record'), info('claude:after')],
        FoundationChat: async id => {
          if (id === 'claude:record') throw new Error('the chat record could not be read');
          if (id === 'claude:after' && opened.has(id)) throw new Error('the chat record could not be read again');
          return { ...info(id), workspace: 'C:/Test', activeSessionId: 'invented-attachment' };
        },
        ReadChatDisplayPrompts: async () => [],
        ReadChatDisplay: async () => ({ available: true, complete: true, messages: [{ foundation: true, seq: '1', role: 'you', text: 'Write the plan.' }, { foundation: true, seq: '2', role: 'agent', text: 'The plan is written.' }] }),
        SessionOptions: async () => [],
        OpenSessionAt: async (ws, id) => {
          __calls.push(['open', id]);
          if (id === 'claude:plain' || id === 'claude:after') { opened.add(id); return info(id); }
          if (id === 'claude:broken') throw new Error('the provider stopped while the chat was opening');
          throw refusal();
        },
        OpenSessionWith: async (ws, id, option, value, always) => {
          __calls.push(['open-with', id, option, value, always]);
          opened.add(id);
          return info(id);
        },
        ReopenSessionWith: async (ws, id, option, value) => { __calls.push(['reopen-with', id, option, value]); opened.add(id); return info(id); },
      };
    },
    ready: () => window.dinahWorkbench && window.dinahEditor,
  });
  const { page: p, ok } = t;
  try {
    const front = () => p.locator('.win.active');
    const noticeFor = async text => (await t.calls('Log')).some(c => c[1] === 'ui' && c[2] === 'error' && String(c[3]).includes(text));
    await p.evaluate(() => ['claude:fable', 'claude:plain', 'claude:broken', 'claude:record', 'claude:after'].forEach(id => __emit('agent:session', { sessionId: id, provider: 'claude', cwd: 'C:/Test', open: false })));

    // The refusal for a saved model that is not offered is the chat's note, with the models.
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Test', path: 'claude:fable' }));
    await front().locator('[data-view-id="session-note-title"]').getByText(/could not open this session\./).waitFor();
    const openWith = front().locator('[data-view-id="session-open-with"]');
    await openWith.waitFor();
    ok('the refusal on a foundation profile offers Open With…', await openWith.isVisible() && (await openWith.innerText()) === 'Open With…');
    ok('the note says what the provider reported', (await front().locator('[data-view-id="session-note-body"]').innerText()).includes("this chat's saved model setting is no longer available from its provider"));
    ok('the refusal raises no error notice', !(await noticeFor('no longer available')));
    await openWith.click();
    const choices = front().locator('[data-view-id="session-open-with-list"] button');
    await choices.first().waitFor();
    ok('the offered models are listed with the suggestion first', (await choices.allInnerTexts()).join('|') === 'Fable (claude-fable-5-1[1m])|Default|Opus');
    ok('nothing was chosen by itself', await p.evaluate(() => !__calls.some(c => c[0] === 'open-with' || c[0] === 'reopen-with')));

    // Choosing a model, with Always, opens the chat through OpenSessionWith.
    await front().locator('[data-view-id="session-open-with-always"]').check();
    await choices.nth(2).click();
    await p.waitForFunction(() => __calls.some(c => c[0] === 'open-with'));
    await front().locator('[data-view-id="session-note"]').waitFor({ state: 'hidden' });
    ok('choosing a model sends OpenSessionWith with the choice and Always', await p.evaluate(() => JSON.stringify(__calls.find(c => c[0] === 'open-with')) === JSON.stringify(['open-with', 'claude:fable', 'model', 'opus', true])));
    ok('a chat that failed to open is not reopened with the strict route', await p.evaluate(() => !__calls.some(c => c[0] === 'reopen-with')));

    // A chat that opens needs no note and no notice.
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Test', path: 'claude:plain' }));
    await p.waitForFunction(() => __calls.some(c => c[0] === 'open' && c[1] === 'claude:plain'));
    await t.settled();
    ok('a chat that opens has no Open With', await front().locator('[data-view-id="session-open-with"]').isHidden());

    // A refusal with no detail is the chat's note too, and no notice.
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Test', path: 'claude:broken' }));
    await front().locator('[data-view-id="session-note-title"]').getByText(/could not open this session\./).waitFor();
    ok('a refusal with no detail shows its words in the note', (await front().locator('[data-view-id="session-note-body"]').innerText()).includes('the provider stopped while the chat was opening'));
    ok('it offers no Open With…', await front().locator('[data-view-id="session-open-with"]').isHidden());
    ok('and raises no error notice', !(await noticeFor('the provider stopped')));

    // A failure before the opening call is no refusal by the provider: it stays a notice.
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Test', path: 'claude:record' }));
    let noticed = false;
    for (let i = 0; i < 50 && !noticed; i++) { noticed = await noticeFor('the chat record could not be read'); if (!noticed) await new Promise(r => setTimeout(r, 100)); }
    ok('a failure before the opening call raises an error notice', noticed);
    ok('and the provider was never asked to open the chat', await p.evaluate(() => !__calls.some(c => c[1] === 'claude:record')));
    ok('and the note does not say the provider could not open it', !(await front().locator('[data-view-id="session-note-title"]').isVisible()) || !(await front().locator('[data-view-id="session-note-title"]').innerText()).includes('could not open this session'));

    // A failure after the opening call returned: the chat opened, its current history could not be read.
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Test', path: 'claude:after' }));
    await front().locator('[data-view-id="session-note-title"]').getByText('This chat opened, but its current history could not be loaded.').waitFor();
    ok('a failure after the opening call says the chat opened but its history could not be loaded', (await front().locator('[data-view-id="session-note-body"]').innerText()).includes('the chat record could not be read again'));
    ok('and raises no error notice', !(await noticeFor('could not be read again')));
    await t.shot('foundation-open-refused');
  } catch (e) {
    console.log('FAIL ' + e.message);
    t.failures.push('exception');
  } finally { await t.close(); }
})();
