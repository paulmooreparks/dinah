// Sessions, workspaces, the model drop-up and Settings against a stub of the
// Go side.
const { launch } = require('./lib/page');
const { choose, shows, rowsOf } = require('./lib/commands');
(async () => {
  const t = await launch({
    viewport: { width: 1280, height: 820 },
    app: () => {
      const emit = window.__emit;
      const models = [['adaptive', 'Adaptive'], ['swe-1-6', 'SWE-1.6'], ['claude-opus-5-5-medium', 'Claude Opus 5.5 Medium'], ['claude-opus-5-5-low', 'Claude Opus 5.5 Low'], ['gpt-6-sol-high', 'GPT-6 Sol High']];
      const mkOpts = (model) => [
        { id: 'mode', name: 'Session Mode', category: 'mode', type: 'select', currentValue: 'accept-edits', options: [{ value: 'accept-edits', name: 'Code' }, { value: 'ask', name: 'Ask' }, { value: 'plan', name: 'Plan' }] },
        { id: 'model', name: 'Model', category: 'model', type: 'select', currentValue: model, options: models.map(m => ({ value: m[0], name: m[1] })) }];
      let pinned = ['claude-opus-5-5-medium', 'gpt-6-sol-high'];
      let defaults = {}; let hidden = []; let firstRemoval = true;
      let ws = 'C:\\Work\\Parser Workspace';
      const recent = ['C:\\Work\\Parser Workspace', 'C:\\Work\\Website'];
      const opts = {};
      let n = 0;
      const listed = { 'C:\\Work\\Parser Workspace': [{ sessionId: 'old-1', provider: 'devin', cwd: 'C:\\Work\\Parser Workspace', title: 'Draft Note 14 design doc', updatedAt: '2026-10-06T09:12:00Z' }], 'C:\\Work\\Website': [{ sessionId: 'web-1', provider: 'devin', cwd: 'C:\\Work\\Website', title: 'Roadmap page review', updatedAt: '2026-10-05T09:12:00Z' }] };
      const state = () => ({ defaultProvider: 'devin', workspace: ws, recent: [ws].concat(recent.filter(r => r !== ws)), approvals: 'dinah', devin: 'devin.exe', catalog: mkOpts('swe-1-6'), defaults, pinned, showThinking: false });
      const rec = (name) => (...a) => { window.__calls.push([name, ...a]); return Promise.resolve(); };
      return {
        State: async () => state(),
        AgentProviders: async () => ['devin', 'codex', 'claude', 'ollama'].map(id => window.__provider(id)),
        // The page reads the saved chats of every workspace once and shows those of the workspace in front; it does not read them again when the workspace changes.
        SavedChats: async () => ({ generation: 'fixture', chats: Object.values(listed).flat().filter(x => hidden.indexOf(x.sessionId) < 0) }),
        NewSessionAt: async () => { const id = 'new-' + (++n); const model = defaults.model || 'swe-1-6'; opts[id] = mkOpts(model); setTimeout(() => emit('agent:options', { sessionId: id, options: opts[id] }), 0); return { sessionId: id, provider: 'devin', cwd: ws, title: '', open: true, working: false, queued: [] }; },
        OpenSessionAt: async (workspace, id) => { opts[id] = mkOpts('swe-1-6');
          emit('agent:update', { sessionId: id, update: { sessionUpdate: 'user_message_chunk', content: { type: 'text', text: 'Draft the Note 14 design doc.' } } });
          emit('agent:update', { sessionId: id, update: { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Here is the draft.' } } });
          emit('agent:options', { sessionId: id, options: opts[id] });
          return { sessionId: id, provider: 'devin', cwd: ws, title: 'Draft Note 14 design doc', open: true, working: false, queued: [] }; },
        Send: async (id, text) => { window.__calls.push(['Send', id, text]); emit('agent:session', { sessionId: id, provider: 'devin', cwd: ws, title: text.slice(0, 30), open: true, working: true, queued: [] }); },
        Queue: rec('Queue'), Steer: rec('Steer'), Unqueue: rec('Unqueue'), Answer: rec('Answer'), Cancel: rec('Cancel'), Stop: rec('Stop'),
        SetWorkspace: async (p) => { ws = p; return state(); }, ForgetWorkspace: async () => state(), ChooseWorkspace: async () => state(), SetApprovals: rec('SetApprovals'),
        SessionOptions: async (id) => opts[id],
        SetSessionOption: async (id, o, v) => { window.__calls.push(['SetSessionOption', id, o, v]); opts[id] = opts[id].map(x => x.id === o ? Object.assign({}, x, { currentValue: v }) : x); return opts[id]; },
        // The stub says one model needs the chat opened again, as the host says of a model that rejects the request a chat made when it was opened.
        SessionOptionNeedsReopen: async (id, o, v) => o === 'model' && v === 'adaptive',
        ReopenSessionWith: async (workspace, id, o, v) => { window.__calls.push(['ReopenSessionWith', id, o, v]); opts[id] = mkOpts(v);
          emit('agent:update', { sessionId: id, update: { sessionUpdate: 'user_message_chunk', content: { type: 'text', text: 'Draft the Note 14 design doc.' } } });
          emit('agent:update', { sessionId: id, update: { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Here is the draft.' } } });
          emit('agent:options', { sessionId: id, options: opts[id] });
          return { sessionId: id, provider: 'devin', cwd: ws, title: 'Draft Note 14 design doc', open: true, working: false, queued: [] }; },
        SetDefault: async (o, v) => { if (v === null) delete defaults[o]; else defaults[o] = v; window.__calls.push(['SetDefault', o, v]); return defaults; },
        SetPinned: async (v, p) => { pinned = pinned.filter(x => x !== v); if (p) pinned.push(v); return pinned; },
        ProviderModelPreferences: async provider => ({provider,catalog:mkOpts('swe-1-6'),defaults,pinned}),
        SetDefaultForProvider: async (provider,o,v) => {if(provider!=='devin')throw new Error('Wrong provider');return window.go.main.App.SetDefault(o,v);},
        SetPinnedForProvider: async (provider,v,on) => {if(provider!=='devin')throw new Error('Wrong provider');return window.go.main.App.SetPinned(v,on);},
        RemoveChat: async id => { if (firstRemoval) { firstRemoval = false; throw new Error('The chat is open in another process.'); } hidden.push(id); }, DeleteSession: async () => { throw new Error('Provider deletion must not be called.'); }, RenameSession: async (id, t) => { window.__calls.push(['RenameSession', id, t]); return t ? { [id]: t } : {}; }, SetShowThinking: rec('SetShowThinking'), SaveHistory: async () => '', ClearHistory: rec('ClearHistory'), SaveRun: async () => ''
      };
    },
    init: () => { window.__calls = []; },
  });
  const p = require('./lib/windows')(t.page);
  const { ok } = t;
  /* A fresh layout has had no New Chat window since 15 November 2026, and in
     its right dock Notifications is the tab in front, so the Chats list behind
     it is not drawn. This suite reads the Chats list and works in New Chat, so
     it brings Chats to the front and opens New Chat first, as the person does. */
  await p.evaluate(() => window.dinahWorkbench.open('chat-browser'));
  await p.openNewChat();
  ok('sidebar shows the workspace name', (await p.$eval('#ws-select', s => s.selectedOptions[0].textContent)).trim() === 'Parser Workspace');
  // Launch waits for UI state, but the session fetch and scheduled list render
  // can still be pending. This assertion needs the expected row to arrive.
  await p.waitForFunction(() => document.querySelector('#sessions a[data-session="old-1"]')?.textContent.includes('Draft Note 14 design doc'));
  ok('the earlier session is listed', (await p.textContent('#sessions')).includes('Draft Note 14 design doc'));
  await t.shot('s-start');
  // The workspace chooser.
  ok('the workspace chooser lists recents', (await p.$$('#ws-select option')).length === 2);
  await p.selectOption('#ws-select', 'C:\\Work\\Website');
  await p.waitForFunction(() => { const text = document.querySelector('#sessions').textContent; return text.includes('Roadmap page review') && !text.includes('Note 14'); });
  ok('switching workspace shows its sessions', (await p.textContent('#sessions')).includes('Roadmap page review') && !(await p.textContent('#sessions')).includes('Note 14'));
  await p.selectOption('#ws-select', 'C:\\Work\\Parser Workspace');
  await p.waitForFunction(() => document.querySelector('#sessions').textContent.includes('Note 14'));
  // Typing with no session starts one.
  await p.fill('.win[data-chat-current] [data-view-id=prompt]', 'Summarise the plan overview.');
  await p.click('.win[data-chat-current] [data-view-id=send]');
  await p.waitForFunction(() => window.__calls.some(c => c[0] === 'Send'));
  const send = await p.evaluate(() => window.__calls.filter(c => c[0] === 'Send'));
  ok('sending with no session starts one and sends to it', send.length === 1 && send[0][1] === 'new-1', JSON.stringify(send));
  const chat = () => p.locator('.win[data-chat-current]');
  ok('the mode reads Work', await shows(chat(), 'mode', 'Work'));
  ok('the model button shows the session model', await shows(chat(), 'model', 'SWE-1.6'));
  // A second session.
  await p.evaluate(() => window.__emit('agent:session', { sessionId: 'new-1', cwd: 'C:\\Work\\Parser Workspace', title: 'Summarise the plan overview', open: true, working: false, queued: [] }));
  await p.click('#chat-browser-view [data-cmd="new-session"].btn');
  await p.waitForFunction(() => document.querySelectorAll('#sessions .md-row').length === 2 && document.querySelector('.win[data-chat-current]')?.dataset.winKind === 'chat');
  ok('New Session opens a draft without creating another agent session', (await p.$$('#sessions .md-row')).length === 2 && (await p.getAttribute('.win[data-chat-current]', 'data-win-kind')) === 'chat');
  ok('the new session has an empty log', !(await p.isHidden('.win[data-chat-current] [data-view-id=log-empty]')));
  // A question from the session not in front.
  await p.evaluate(() => {
    window.__emit('agent:update', { sessionId: 'new-1', update: { sessionUpdate: 'tool_call', toolCallId: 't1', title: 'Ran command', rawInput: { command: 'git push origin main' } } });
    window.__emit('agent:permission', { sessionId: 'new-1', key: 'q1', toolCall: { toolCallId: 't1' }, options: [{ optionId: 'allow_once', name: 'Allow', kind: 'allow_once' }, { optionId: 'reject_once', name: 'Reject', kind: 'reject_once' }] });
    window.__emit('agent:chatstate', { stateGen: 'ui3', stateVer: 1, chats: [{ sessionId: 'new-1', life: 'open', window: true, exec: { state: 'waiting', why: 'Needs your answer or approval' } }], groups: [] });
  });
  await p.waitForFunction(() => document.querySelector('#status-needs .badge')?.textContent === '1');
  await t.settled();
  ok('a background question is counted', (await p.textContent('#status-needs .badge')) === '1');
  ok('it is not shown over this session', await p.isHidden('#needs-you'));
  ok('the session list marks it', (await p.getAttribute('#sessions .session-attention', 'aria-label')) === '1 question waits for you' && /Waiting/.test(await p.getAttribute('#sessions .session-badge > .badge.chat-state-waiting:not(.chat-state-reserve)', 'aria-label')) && (await p.textContent('#sessions .browser-group-title')) === 'Needs You');
  await p.click('#status-needs');
  await p.click('#notifications-status-menu [data-cmd="needs-you"]');
  await p.locator('[data-win="needs-you"]').waitFor();
  await p.waitForFunction(() => document.activeElement && document.activeElement.textContent === 'Allow');
  ok('Notifications opens its own window', await p.isVisible('[data-win="needs-you"]'));
  ok('and focuses Allow', await p.evaluate(() => document.activeElement && document.activeElement.textContent === 'Allow'));
  await t.shot('s-question');
  // Reopen an earlier session.
  await p.click('#sessions a:has-text("Draft Note 14 design doc")');
  await p.waitForFunction(() => { const text = document.querySelector('.win[data-chat-current] [data-view-id=logs]')?.textContent || ''; return text.includes('Here is the draft.') && text.includes('Draft the Note 14 design doc.'); });
  ok('reopening replays the history', (await p.textContent('.win[data-chat-current] [data-view-id=logs]')).includes('Here is the draft.') && (await p.textContent('.win[data-chat-current] [data-view-id=logs]')).includes('Draft the Note 14 design doc.'));
  // The model drop-up.
  const favs = (await rowsOf(p, chat(), 'model')).filter(t => t !== 'No Favorites Yet' && t !== 'All Models…');
  ok('the drop-up offers the session model and the favorites', favs.length === 3 && favs[0].includes('(This Session)'), JSON.stringify(favs));
  await t.shot('s-modelmenu');
  await p.locator('.menu-panel:popover-open .menu-action', { hasText: 'GPT-6 Sol High' }).first().click();
  await p.waitForFunction(() => window.__calls.some(c => c[0] === 'SetSessionOption' && c[3] === 'gpt-6-sol-high'));
  ok('choosing a favorite sets this session only', JSON.stringify(await p.evaluate(() => window.__calls.filter(c => c[0] === 'SetSessionOption').pop())) === JSON.stringify(['SetSessionOption', 'old-1', 'model', 'gpt-6-sol-high']));
  ok('the button follows', await t.until(() => shows(chat(), 'model', 'GPT-6 Sol High'), shown => shown));
  // A choice the host says needs the chat opened again closes and opens the chat with it, and sets nothing on the open session (Paul, 20 November 2026: a model that rejects the request for thinking summaries which the chat made when it was opened).
  await choose(p, chat(), 'model', 'All Models…');
  await p.waitForFunction(() => !!document.querySelector('.win[data-chat-current] [data-view-id=models]')?.open);
  await p.fill('.win[data-chat-current] [data-view-id=models-filter]', 'adaptive');
  await p.click('.win[data-chat-current] [data-view-id=models-list] a:has-text("Adaptive")');
  await p.waitForFunction(() => window.__calls.some(c => c[0] === 'ReopenSessionWith'));
  await t.until(async () => await shows(chat(), 'model', 'Adaptive') && (await p.textContent('.win[data-chat-current] [data-view-id=logs]')).includes('Here is the draft.'), shown => shown);
  const again = await p.evaluate(() => ({ reopen: window.__calls.filter(c => c[0] === 'ReopenSessionWith'), set: window.__calls.filter(c => c[0] === 'SetSessionOption' && c[3] === 'adaptive').length }));
  ok('a choice that needs it opens the chat again with that choice, and sets nothing on the open session', JSON.stringify(again.reopen) === JSON.stringify([['ReopenSessionWith', 'old-1', 'model', 'adaptive']]) && again.set === 0, JSON.stringify(again));
  ok('the chat shows the choice and its history afterwards', await shows(chat(), 'model', 'Adaptive') && (await p.textContent('.win[data-chat-current] [data-view-id=logs]')).includes('Here is the draft.'));
  await choose(p, chat(), 'model', 'All Models…');
  await p.waitForFunction(() => !!document.querySelector('.win[data-chat-current] [data-view-id=models]')?.open);
  ok('All Models opens its own dialog', await p.evaluate(() => document.querySelector('.win[data-chat-current] [data-view-id=models]').open && !document.getElementById('settings').open));
  await t.shot('s-models');
  await p.fill('.win[data-chat-current] [data-view-id=models-filter]', 'low');
  await p.click('.win[data-chat-current] [data-view-id=models-list] a:has-text("Claude Opus 5.5 Low")');
  await p.waitForFunction(() => document.querySelector('.win[data-chat-current] [data-view-id=models]')?.open === false);
  await t.until(() => shows(chat(), 'model', 'Claude Opus 5.5 Low'), shown => shown);
  ok('choosing in the dialog sets the model and closes it', !(await p.evaluate(() => document.querySelector('.win[data-chat-current] [data-view-id=models]').open)) && await shows(chat(), 'model', 'Claude Opus 5.5 Low'));
  // Settings: the default agent's default model in its card, and favorites.
  await p.evaluate(() => document.querySelector('[data-cmd="settings"]').click());
  await p.locator('#settings').getByRole('tab', {name:'Agents',exact:true}).click();
  await p.locator('#agent-default-devin-model').waitFor();
  await t.shot('s-settings');
  await p.locator('#agent-default-devin-model').selectOption('claude-opus-5-5-medium');
  await p.waitForFunction(() => window.__calls.some(c => c[0] === 'SetDefault' && c[2] === 'claude-opus-5-5-medium'));
  ok('the default is saved', JSON.stringify(await p.evaluate(() => window.__calls.filter(c => c[0] === 'SetDefault').pop())) === JSON.stringify(['SetDefault', 'model', 'claude-opus-5-5-medium']));
  await p.locator('#settings').getByRole('tab', {name:'Chat',exact:true}).click();
  await p.click('#favs-summary + [data-open="model-prefs"]');
  await p.locator('#prefs-list .model-row:has-text("Adaptive")').waitFor();
  await p.click('#prefs-list .model-row:has-text("Adaptive") input[type=checkbox]');
  await p.locator('#prefs-list .model-row:has-text("Adaptive") input[type=checkbox]:checked').waitFor();
  ok('pinning a model makes it a favorite', await p.isChecked('#prefs-list .model-row:has-text("Adaptive") input[type=checkbox]'));
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => !document.getElementById('model-prefs').open);
  await p.keyboard.press('Escape');
  await p.click('[data-cmd="new-session"].btn');
  await t.until(() => shows(chat(), 'model', 'Claude Opus 5.5 Medium'), shown => shown);
  ok('a new session starts with the default model', await shows(chat(), 'model', 'Claude Opus 5.5 Medium'));
  // Renaming.
  await p.dblclick('#sessions a:has-text("Draft Note 14 design doc")');
  await p.locator('#sessions input.session-rename').waitFor();
  ok('double-click turns the row into a field', await p.isVisible('#sessions input.session-rename'));
  await p.fill('#sessions input.session-rename', 'Note 14 Error Recovery');
  await p.keyboard.press('Enter');
  await p.waitForFunction(() => window.__calls.some(c => c[0] === 'RenameSession'));
  await p.waitForFunction(() => document.querySelector('#sessions').textContent.includes('Note 14 Error Recovery'));
  ok('Enter saves the name', JSON.stringify(await p.evaluate(() => window.__calls.filter(c => c[0] === 'RenameSession').pop())) === JSON.stringify(['RenameSession', 'old-1', 'Note 14 Error Recovery']));
  ok('the list shows the new name', (await p.textContent('#sessions')).includes('Note 14 Error Recovery'));
  await p.click('#sessions a:has-text("Note 14 Error Recovery")');
  await p.waitForFunction(() => document.querySelector('.win[data-chat-current] .win-title')?.textContent === 'Note 14 Error Recovery');
  ok('the window title shows it', (await p.textContent('.win[data-chat-current] .win-title')) === 'Note 14 Error Recovery');
  await p.click('.win[data-chat-current] [data-view-id=activity]');
  await p.keyboard.press('F2');
  await p.locator('.chat-rename-dialog input.session-rename').waitFor();
  ok('F2 opens the rename form', await p.isVisible('.chat-rename-dialog input.session-rename'));
  await p.keyboard.press('Escape');
  await p.locator('.chat-rename-dialog input.session-rename').waitFor({ state: 'hidden' });
  ok('Esc leaves the name as it was', (await p.textContent('.win[data-chat-current] .win-title')) === 'Note 14 Error Recovery' && !(await p.isVisible('.chat-rename-dialog input.session-rename')));
  await p.evaluate(() => dinahCommands.run('rename-session'));
  await p.fill('.chat-rename-dialog input.session-rename', 'Note 14 Design Doc');
  await p.keyboard.press('Enter');
  await p.waitForFunction(() => document.querySelector('.win[data-chat-current] .win-title')?.textContent === 'Note 14 Design Doc' && document.querySelector('#sessions').textContent.includes('Note 14 Design Doc'));
  ok('the rename action updates the window title', (await p.textContent('.win[data-chat-current] .win-title')) === 'Note 14 Design Doc' && (await p.textContent('#sessions')).includes('Note 14 Design Doc'));
  await t.shot('s-head', { clip: { x: 288, y: 50, width: 992, height: 90 } });
  // A refusal leaves the chat unchanged; another attempt uses the same local operation.
  await p.evaluate(() => dinahCommands.run('remove-session'));
  await p.locator('#remove').waitFor();
  ok('deletion asks first and explains the Recycle Bin', (await p.textContent('#remove-body')).includes('restore it for 30 days'));
  await p.click('#remove-go');
  await p.getByText('The Chat Was Not Deleted', { exact: true }).waitFor();
  ok('a refusal explains why and offers no hiding bypass', (await p.textContent('#remove-body')).includes('open in another process') && await p.locator('#remove-hide').count() === 0);
  await t.shot('s-remove');
  await p.click('#remove-go');
  await p.locator('#remove').waitFor({ state: 'hidden' });
  ok('deletion takes it off the list and closes its window', !(await p.textContent('#sessions')).includes('Note 14 Design Doc') && (await p.textContent('.win[data-chat-current] .win-title')) === 'New Chat');
  // A chat is removed from its row's menu too, without opening it first.
  const unopened = p.locator('#sessions .md-row[data-session-row]').first();
  const unopenedTitle = await unopened.locator('.session-title').textContent();
  const windowsBefore = await p.locator('.win[data-win]').count();
  await unopened.hover();
  await unopened.locator('[data-row-actions]').click();
  await p.getByRole('menuitem', { name: 'Delete Chat…', exact: true }).click();
  await p.waitForFunction(() => document.getElementById('remove').open);
  ok('the menu of a row asks to remove that chat, and opens no window for it', await p.evaluate(() => document.getElementById('remove').open) && (await p.textContent('#remove-body')).includes('"' + unopenedTitle + '"') && await p.locator('.win[data-win]').count() === windowsBefore);
  await p.evaluate(() => document.getElementById('remove').close());
  ok('leaving the question keeps the chat', (await p.textContent('#sessions')).includes(unopenedTitle));
  // Every group's count says how many chat rows it shows, so a hidden chat
  // cannot stay listed under a count that has already dropped it (BL-05).
  const counts = await p.evaluate(() => Array.from(document.querySelectorAll('#sessions .browser-group')).map(g => ({ count: (g.querySelector('.browser-group-count') || {}).textContent, rows: g.querySelectorAll('.md-row[data-session-row]').length })));
  ok('each group\'s count matches the chat rows it shows', counts.length > 0 && counts.every(c => c.count == null || Number(String(c.count).trim()) === c.rows), JSON.stringify(counts));
  await p.evaluate(() => dinahWorkbench.open('chat-browser'));
  // The Chats pane adds no menu to the bar (docs/design/menus.md); Clean Up Chats is a button of the pane.
  ok('Clean Up Chats is available in the Chats pane', await p.locator('[data-win="chat-browser"] button[data-cmd="clean-up-chats"]').first().isEnabled());
  await t.close();
})();
