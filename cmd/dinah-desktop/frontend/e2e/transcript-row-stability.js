const fs = require('fs'), path = require('path');
const { OUT } = require('./lib/page');
const { start, entry } = require('./lib/decision-answer-fixture');
(async () => {
  const t = await start();
  try {
    await t.chat.locator('.msg:not(.msg-you)').waitFor();
    const results = await t.page.evaluate(async key => {
      const root = document.querySelector('[data-win="' + key + '"]');
      const activity = root.querySelector('[data-view-id="activity"]');
      const log = () => root.querySelector('[data-view-id="logs"] .run-log');
      const frame = () => new Promise(requestAnimationFrame);
      const emit = (name, value) => __emit(name, Object.assign({ sessionId: 'live' }, value));
      let serial = 0;
      const update = value => emit('agent:updates', { updates: [value] });
      const chunk = (kind, text, id) => update({ sessionUpdate: kind + '_chunk', turnId: 'audit', itemId: id || 'audit-' + (++serial), contentMode: 'snapshot', content: { type: 'text', text } });
      const box = el => { if (!el || !el.isConnected) return null; const r = el.getBoundingClientRect(); return [r.x, r.y, r.width, r.height]; };
      const out = []; window.__rowAudit = out; window.__auditProgress = 'setup';
      async function probe(name, row, action, retain = true) {
        window.__auditProgress = name;
        chunk('agent_message', 'Following row ' + (++serial), 'following-' + serial);
        await frame(); await frame(); await frame();
        const following = [...root.querySelectorAll('.msg-row')].at(-1);
        const sample = () => ({ row: box(row), following: box(following), scroll: activity.scrollTop, followingState: activity.dataset.following, keeper: typeof row?._msg?.keepPlace, chrome: [box(root), box(root.querySelector('.composer')), box(document.querySelector('.win-bar'))] });
        const before = sample(); let removed = false;
        const observer = new MutationObserver(records => { if (records.some(r => [...r.removedNodes].some(n => n === row))) removed = true; });
        observer.observe(root, { childList: true, subtree: true });
        action(); const frames = [sample()];
        for (let i = 0; i < 10; i++) { await frame(); frames.push(sample()); }
        observer.disconnect();
        out.push({ name, retain, removed, before, frames });
      }
      // The same-size count must update where it already stands.
      emit('agent:arriving', { messages: [{ id: 900, from: 'paul', text: 'Waiting preview.' }], more: 3 });
      await frame(); await frame();
      await probe('waiting remainder count', root.querySelector('.arriving-more'), () => emit('agent:arriving', { messages: [], more: 4 }));
      // Full message snapshots and incremental Markdown keep the measured outer row.
      chunk('agent_message', 'A measured paragraph.\n\nSecond paragraph.', 'markdown');
      await frame(); await frame();
      const markdown = [...root.querySelectorAll('.msg-row')].at(-1);
      await probe('Markdown snapshot rebuild', markdown, () => chunk('agent_message', 'A replaced paragraph.\n\nSecond paragraph.', 'markdown'));
      await probe('Markdown settled-block append', markdown, () => chunk('agent_message', 'A replaced paragraph.\n\nSecond paragraph.\n\nThird paragraph.', 'markdown'));
      document.body.classList.add('show-thoughts');
      chunk('agent_thought', 'A thought that has already been measured.', 'thought');
      await frame(); await frame();
      // A thought is a row of the transcript since 20 November 2026 and needs no block opened to be measured.
      await probe('thought snapshot', [...root.querySelectorAll('.thought-row')].at(-1), () => chunk('agent_thought', 'A thought with updated words of similar length.', 'thought'));
      update({ sessionUpdate: 'tool_call', toolCallId: 'audit-tool', title: 'Read fixture', kind: 'read', status: 'completed', content: [{ type: 'content', content: { type: 'text', text: 'Original output.' } }] });
      await frame(); await frame();
      const tool = [...root.querySelectorAll('.tool-row')].at(-1), group = tool.closest('.tool-group');
      pudlDisclose.set(group.querySelector('.card'), true); tool.querySelector('details').open = true;
      await probe('tool output and status', tool, () => update({ sessionUpdate: 'tool_call_update', toolCallId: 'audit-tool', title: 'Read fixture again', status: 'failed', content: [{ type: 'content', content: { type: 'text', text: 'Additional output.' } }] }));
      update({ sessionUpdate: 'plan', entries: [{ content: 'Read the fixture.', status: 'pending' }] });
      await frame(); await frame();
      await probe('plan list rebuild', root.querySelector('.plan-row'), () => update({ sessionUpdate: 'plan', entries: [{ content: 'Read the fixture.', status: 'completed' }] }));
      emit('agent:sent', { kind: 'bus', delivered: [{ role: 'delivered', text: 'Line of a long message.\n'.repeat(50), delivered: { id: 901, from: 'paul', kind: 'text' } }] });
      await frame(); await frame();
      const delivered = [...root.querySelectorAll('.delivered-row')].at(-1), card = delivered.querySelector('.card');
      await probe('long delivered message unfolds', delivered, () => pudlDisclose.set(card, true));
      await probe('long delivered message folds', delivered, () => pudlDisclose.set(card, false));
      chunk('agent_message', 'Plain message before paging.', 'bounded');
      await frame(); await frame();
      const bounded = [...root.querySelectorAll('.msg-row')].at(-1);
      await probe('oversized message enters paged view', bounded, () => chunk('agent_message', 'Large text. '.repeat(1500), 'bounded'));
      await probe('oversized message page navigation', bounded, () => [...bounded.querySelectorAll('button')].find(b => b.textContent === 'First').click());
      await probe('oversized message returns to Markdown', bounded, () => chunk('agent_message', 'Plain message after paging.', 'bounded'));
      emit('agent:auth', { provider: 'codex', state: 'required', outside: true, detail: 'Sign in using the fixture program.' });
      await frame(); await frame();
      await probe('sign-in notice dismissal', [...root.querySelectorAll('.msg-row')].at(-1), () => root.querySelector('[data-view-id="signin-dismiss"]').click());
      emit('agent:queue', { queued: ['A queued message.'] });
      await frame(); await frame();
      await probe('queue count and text', [...root.querySelectorAll('.msg-row')].at(-1), () => emit('agent:queue', { queued: ['A queued message.', 'Another queued message.'] }));
      update({ sessionUpdate: 'subagent_spawned', subagentSessionId: 'audit-child', name: 'Fixture child', task: 'Read a fixture.' });
      await frame(); await frame();
      await probe('subagent badge replacement', root.querySelector('[data-subagent="audit-child"]'), () => emit('agent:subagent', { subagent: { id: 'audit-child', parentId: 'live', rootId: 'live', thisRun: true, name: 'Fixture child', task: 'Read a fixture.', state: 'completed' } }));
      const session = markdown._msg.s;
      const imageMessage = markdown._msg;
      imageMessage.images = [{ name: 'fixture.png', mimeType: 'image/png', data: 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aG1kAAAAASUVORK5CYII=' }];
      session.view.acceptRendering([imageMessage], [], [], [], []);
      await frame(); await frame();
      await Promise.all([...markdown.querySelectorAll('img')].map(img => { img.loading = 'eager'; return Promise.race([img.decode(), new Promise((_, reject) => setTimeout(() => reject(new Error('Fixture image did not decode')), 10000))]); }));
      await probe('sent image gallery rebuild', markdown, () => session.view.acceptRendering([imageMessage], [], [], [], []));
      session.trimmed = 1; session.view.trimMarker(session);
      await probe('retained trim marker count', session.log.querySelector('.trimmed-row'), () => { session.trimmed = 2; session.view.trimMarker(session); });
      // The block is closed and opened where a person can do it, in view. Until 20 November 2026 a thought inside the block had it opened before it was first measured, and the probes ran with the block far above the window, where closing it changed nothing that was drawn. A block made by a tool call alone, as in any turn without thinking, and closed by script while far out of view is drawn for one frame at the height it had before; no person can cause that, and it is not checked here.
      const viewed = async run => { activity.dispatchEvent(new WheelEvent('wheel', { deltaY: -100 })); group.scrollIntoView({ block: 'center' }); await frame(); await frame(); await run(); activity.dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true })); await frame(); await frame(); };
      await viewed(() => probe('work group closes', group, () => pudlDisclose.set(group.querySelector('.card'), false)));
      await viewed(() => probe('work group opens', group, () => pudlDisclose.set(group.querySelector('.card'), true)));
      go.main.App.RecoverSteering = async id => id === 'live' ? [{ id: 77, state: 'queued', payload: JSON.stringify({ text: 'Recovered fixture message.' }) }] : [];
      go.main.App.DismissSteering = async () => {};
      await session.view.recoverSteering();
      const recovered = root.querySelector('[data-steering-recovery="77"]');
      await probe('recovered message dismissal', markdown, () => [...recovered.querySelectorAll('button')].find(b => b.textContent === 'Dismiss').click());
      dinahFailures.setEnabled(session, true);
      dinahFailures.record(session, [{ name: 'Fixture command', text: 'Invented failure.' }], 'Fixture chat');
      await probe('failure summary count', root.querySelector('.failure-summary'), () => dinahFailures.record(session, [{ name: 'Other command', text: 'Another invented failure.' }], 'Fixture chat'));
      const summary = root.querySelector('.failure-summary');
      await probe('failure summary dismissal', markdown, () => [...summary.querySelectorAll('button')].find(b => b.textContent === 'Dismiss').click());
      emit('agent:session', { provider: 'codex', cwd: 'C:/Fixture', title: 'live', open: true, working: true, queued: [], chatState: { life: 'open', window: true, exec: { state: 'working', why: 'Fixture turn' } } });
      session.working = true; session.view.setWorking(true);
      const prompt = root.querySelector('[data-view-id="prompt"]');
      prompt.value = 'Steering fixture message.'; prompt.dispatchEvent(new Event('input', { bubbles: true }));
      root.querySelector('[data-view-id="steer-send"]').click();
      for (let i = 0; i < 60 && ![...root.querySelectorAll('.msg-label')].some(el => el.textContent === 'You, steering'); i++) await frame();
      if (![...root.querySelectorAll('.msg-label')].some(el => el.textContent === 'You, steering')) throw new Error('Steering fixture did not submit: ' + root.querySelector('[data-view-id=steer-send]').outerHTML + ' labels ' + [...root.querySelectorAll('.msg-label')].map(e => e.textContent).join('|'));
      emit('agent:steer', { steer: 78, state: 'pending' });
      for (let i = 0; i < 60 && !root.querySelector('[data-steer="pending"]'); i++) await frame();
      const steer = root.querySelector('[data-steer="pending"]');
      await probe('steering pending to delivered', steer, () => emit('agent:steer', { steer: 78, state: 'delivered' }));
      update({ sessionUpdate: 'tool_call', toolCallId: 'live-audit-tool', title: 'Live fixture', kind: 'execute', status: 'in_progress' });
      await frame(); await frame();
      const liveGroup = root.querySelector('[data-view-id="live-work"] .work-group');
      await probe('live work completion moves group to transcript', liveGroup, () => emit('agent:session', { provider: 'codex', cwd: 'C:/Fixture', title: 'live', open: true, working: false, queued: [], chatState: { life: 'open', window: true, exec: { state: 'idle', why: 'Fixture turn ended' } } }), false);
      out.at(-1).groupIdentityRetained = root.contains(liveGroup);
      await probe('queued message becomes a transcript row', [...root.querySelectorAll('.msg-row')].at(-1), () => emit('agent:sent', { kind: 'queued', text: 'Queued fixture message now sent.' }));
      const count = session.log.querySelectorAll('.activity-row').length;
      // A chat trims once it holds more than 200 rows (chat-applet.js, CHAT_MAX_ROWS, the
      // bounded memory work of 30 November 2026), so the fixture fills to the boundary and
      // the next message crosses it.
      const boundary = 200;
      for (let i = count; i < boundary; i++) chunk('agent_message', 'Retention fixture ' + i, 'retention-' + i);
      for (let i = 0; i < 180 && session.log.querySelectorAll('.activity-row').length < boundary; i++) await frame();
      if (session.log.querySelectorAll('.activity-row').length !== boundary) throw new Error('Retention fixture did not reach its boundary');
      const retained = session.log.lastElementChild;
      await probe('retention removes earlier rows', retained, () => chunk('agent_message', 'Message at the retention boundary.', 'retention-final'));
      out.at(-1).trimmed = session.trimmed;
      activity.dispatchEvent(new KeyboardEvent('keydown', { key: 'Home', ctrlKey: true, bubbles: true }));
      await frame(); await frame();
      await probe('unread divider while reading earlier messages', session.log.querySelector('.msg-row'), () => chunk('agent_message', 'New unread fixture message.', 'unread-final'));
      await probe('closing clears obsolete arriving cards', session.log.querySelector('.msg-row'), () => emit('agent:session', { provider: 'codex', cwd: 'C:/Fixture', title: 'live', open: false, working: false, queued: [] }));
      return out;
    }, t.chatKey);
    fs.mkdirSync(OUT, { recursive: true }); fs.writeFileSync(path.join(OUT, 'transcript-row-stability.json'), JSON.stringify(results, null, 2));
    const near = (a, b) => Math.abs(a - b) < 1;
    for (const result of results) {
      const last = result.frames.at(-1);
      const between = (v, a, b) => v >= Math.min(a, b) - 1 && v <= Math.max(a, b) + 1;
      t.ok(result.name + ' begins with a measured row', !!result.before.row && result.before.row[3] > 0);
      t.ok(result.name + ' retains its measured row', !result.retain || !result.removed);
      t.ok(result.name + ' has no temporary height or position excursion', result.frames.every(f => f.row && result.before.row && last.row && between(f.row[3], result.before.row[3], last.row[3])));
      t.ok(result.name + ' keeps following text within the intended final positions in painted frames', result.frames.slice(1).every(f => between(f.following[1], result.before.following[1], last.following[1])));
      t.ok(result.name + ' leaves window, composer and taskbar fixed', result.frames.every(f => f.chrome.every((b, i) => b.every((v, j) => near(v, result.before.chrome[i][j])))));
    }
    await t.shot('transcript-row-stability');
    await require('./lib/transcript-replay-frames')(t);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
