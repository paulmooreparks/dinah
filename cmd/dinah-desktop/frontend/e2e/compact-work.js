const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1200, height: 900 }, app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ sessionId, cwd, provider: 'codex', open: true, working: true }) }) });
  const p = t.page, id = 'codex:folding';
  const emit = update => p.evaluate(({ id, update }) => __emit('agent:update', { sessionId: id, update }), { id, update });
  try {
    const key = await p.evaluate(id => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }), id);
    const win = p.locator('[data-win="' + key + '"]');
    await win.locator('[data-view-id="prompt"]').waitFor();
    await win.locator('[data-win-action="maximize"]').click();
    await emit({ sessionUpdate: 'user_message_chunk', content: { type: 'text', text: 'Do the work' } });
    await emit({ sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Checking the files.' } });
    const command = 'pwsh -Command "' + 'Long shell script; '.repeat(300) + '"';
    await emit({ sessionUpdate: 'tool_call', toolCallId: 'one', title: command, kind: 'execute', rawInput: { command }, status: 'in_progress' });
    const group = win.locator('.work-group'), step = group.locator('.tool-detail');
    await group.waitFor();
    await p.waitForFunction(() => document.querySelector('.tool-title')?.textContent === 'Running command');
    t.ok('one command creates a collapsed Working disclosure without hiding responses', await group.locator('.card-toggle').getAttribute('aria-expanded') === 'false' && !(await group.textContent()).includes('Checking the files.') && await win.locator('.msg-row').filter({ hasText: 'Checking the files.' }).isVisible());
    t.ok('long script does not increase collapsed row height', (await group.boundingBox()).height < 75);
    t.ok('active work is outside the scrolling transcript', await group.evaluate(el => !!el.closest('.live-work') && !el.closest('.transcript')));
    await emit({ sessionUpdate:'agent_message_chunk', content:{type:'text',text:'A later progress update remains in the transcript.'} });
    await win.locator('[data-view-id="activity"]').evaluate(el => { el.scrollTop = el.scrollHeight; });
    t.ok('later commentary cannot scroll active work away', await group.isVisible() && await win.locator('.msg-row').filter({hasText:'A later progress update'}).evaluate(el => !el.closest('.live-work')));
    const liveFont = await group.locator('.work-title').evaluate(el => { const s=getComputedStyle(el); return [s.fontFamily,s.fontSize,s.fontWeight].join('|'); });
    await t.shot('compact-work-collapsed');
    await win.locator('[data-view-id="activity"]').evaluate(el => { el.scrollTop = 0; });
    await group.locator('.card-toggle').focus(); await p.keyboard.press('Enter');
    t.ok('inner command starts collapsed with a compact heading', !(await step.getAttribute('open')) && (await step.locator('summary').textContent()).includes('Running command'));
    // A line says that it opens with the raised toggle a tree has, turned to the side while the line is closed (Paul, 19 November 2026).
    const toggle = () => step.locator('summary > .tree-toggle').evaluate(el => ({ shown: el.getBoundingClientRect().width > 0, raised: getComputedStyle(el).boxShadow !== 'none', turn: getComputedStyle(el, '::before').transform }));
    const closedToggle = await toggle();
    t.ok('a closed line shows a raised toggle at its start, turned to the side', closedToggle.shown && closedToggle.raised && closedToggle.turn !== 'none', JSON.stringify(closedToggle));
    // The toggle is the one raised thing in the line: the line itself is flat and has no chevron at its end (Paul, 20 November 2026: a button on top of a button).
    const flatLine = () => step.locator('summary').evaluate(el => { const c = getComputedStyle(el), a = getComputedStyle(el, '::after'); return { shadow: c.boxShadow, image: c.backgroundImage, clearBorder: c.borderTopStyle === 'none' || c.borderTopColor === 'rgba(0, 0, 0, 0)', after: a.content, weight: c.fontWeight, inTranscript: !!el.closest('.transcript'), gap: Math.round(el.querySelector('.tree-toggle').getBoundingClientRect().left - el.closest('.tool-group-list').getBoundingClientRect().left), high: Math.round(el.getBoundingClientRect().height) }; });
    const isFlat = f => f.shadow === 'none' && f.image === 'none' && f.clearBorder && (f.after === 'none' || f.after === 'normal');
    const flat = await flatLine();
    t.ok('a line of live work is flat and has no chevron of its own', isFlat(flat) && !flat.inTranscript, JSON.stringify(flat));
    await step.locator('summary').focus(); await p.keyboard.press('Enter');
    await emit({ sessionUpdate: 'tool_call_update', toolCallId: 'one', content: [{ type: 'content', content: { type: 'text', text: 'OUTPUT\n' + 'line\n'.repeat(400) } }] });
    await emit({ sessionUpdate: 'tool_call_update', toolCallId: 'one', status: 'completed' });
    await p.waitForFunction(() => document.querySelector('.tool-title')?.textContent === 'Ran command');
    t.ok('successful command uses finished label', await step.locator('summary .badge').textContent() === 'finished');
    t.ok('an open line has its toggle turned down', (await toggle()).turn === 'none');
    t.ok('completion preserves both expansion choices', await step.evaluate(el => el.open) && await group.locator('.card-toggle').getAttribute('aria-expanded') === 'true');
    t.ok('full command and output are retained in a bounded inspector', await step.locator('.tool-command').textContent() === command && (await step.locator('.tool-output').textContent()).includes('OUTPUT') && (await step.locator('.tool-inspector').boundingBox()).height <= 330);
    // The copy button is the glyph a chat's other copy buttons have, in the head of the inspector, over none of the text wherever the body is scrolled to (Paul, 20 November 2026: the word Copy lay over the text, and once under it).
    const copyPlace = () => step.evaluate(el => { const btn = el.querySelector('.tool-copy'), b = btn.getBoundingClientRect(), body = el.querySelector('.tool-inspector-body').getBoundingClientRect(), box = el.querySelector('.tool-inspector').getBoundingClientRect(), top = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2); return { glyph: !!btn.querySelector(':scope > .glyph'), words: btn.textContent.trim(), label: btn.getAttribute('aria-label'), size: [b.width, b.height, getComputedStyle(btn.querySelector('.glyph')).width].join(' '), message: (m => { const r = m.getBoundingClientRect(); return [r.width, r.height, getComputedStyle(m.querySelector('.glyph')).width].join(' '); })(document.querySelector('.msg-copy')), aboveBody: b.bottom <= body.top + .5, inside: b.left >= box.left && b.right <= box.right + .5 && b.top >= box.top, onTop: !!top && !!top.closest('.tool-copy'), x: Math.round(b.left), y: Math.round(b.top) }; });
    const copyAtRest = await copyPlace();
    const scrolledTo = await step.locator('.tool-inspector-body').evaluate(el => { el.scrollTop = 200; el.scrollLeft = 300; return [el.scrollTop, el.scrollLeft]; });
    const copyScrolled = await copyPlace();
    await step.locator('.tool-inspector-body').evaluate(el => { el.scrollTop = 0; el.scrollLeft = 0; });
    const placed = c => c.glyph && c.words === '' && !!c.label && c.aboveBody && c.inside && c.onTop;
    t.ok('the copy button is the size of a message copy button, glyph and all', copyAtRest.size === copyAtRest.message && /^24 24 /.test(copyAtRest.size), copyAtRest.size + ' / ' + copyAtRest.message);
    t.ok('the copy button is a glyph in the head of the inspector, over none of the text', placed(copyAtRest), JSON.stringify(copyAtRest));
    t.ok('it stays where it is, and can be pressed, while the text is scrolled down and sideways', scrolledTo[0] > 0 && scrolledTo[1] > 0 && placed(copyScrolled) && copyScrolled.x === copyAtRest.x && copyScrolled.y === copyAtRest.y, JSON.stringify([scrolledTo, copyScrolled]));
    await step.locator('.tool-copy').focus(); await p.keyboard.press('Enter');
    t.ok('copy includes the full command and output', await p.evaluate(command => __runtime.some(call => call[0] === 'ClipboardSetText' && call[1].includes(command) && call[1].includes('OUTPUT')), command));
    await t.shot('compact-command-expanded');
    await emit({ sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'The result is ready.' } });
    await p.evaluate(id => __emit('agent:turn', { sessionId: id, stopReason: 'end_turn', seconds: 7 }), id);
    await p.waitForFunction(() => document.querySelector('.work-title')?.textContent === 'Worked for 7 s');
    t.ok('completed work returns to the transcript', await group.evaluate(el => !!el.closest('.transcript')) && await win.locator('[data-view-id="live-work"]').isHidden());
    t.ok('live and completed work use identical typography', liveFont === await group.locator('.work-title').evaluate(el => { const s=getComputedStyle(el); return [s.fontFamily,s.fontSize,s.fontWeight].join('|'); }));
    t.ok('final answer remains outside work', await win.locator('.msg-row').filter({ hasText: 'The result is ready.' }).evaluate(el => !el.closest('.work-group')));
    await group.locator('.card-toggle').focus(); await p.keyboard.press('Enter');
    await win.locator('[data-view-id="activity"]').hover(); await p.mouse.wheel(0, -10000);
    await group.locator('.card-toggle').click();
    t.ok('work can also be expanded with the mouse after scrolling back', await group.locator('.card-toggle').getAttribute('aria-expanded') === 'true');
    const flatDone = await flatLine();
    t.ok('a line has the same height, and its toggle the same clear distance from the left line of the block, live and finished', flat.gap === flatDone.gap && flat.gap >= 10 && flat.high === flatDone.high, JSON.stringify([flat.gap, flatDone.gap, flat.high, flatDone.high]));
    t.ok('a line of finished work in the transcript is flat too, in the weight of text', isFlat(flatDone) && flatDone.inTranscript && flatDone.weight === '400', JSON.stringify(flatDone));
    await t.shot('compact-work-complete');
    await emit({ sessionUpdate: 'user_message_chunk', content: { type: 'text', text: 'Try again' } });
    await emit({ sessionUpdate: 'tool_call', toolCallId: 'two', title: 'second', kind: 'execute', status: 'failed' });
    await p.waitForFunction(() => document.querySelectorAll('.work-group').length === 2);
    t.ok('next turn gets its own work disclosure', await win.locator('.work-group').count() === 2);
    await p.waitForFunction(() => [...document.querySelectorAll('.tool-outcome')].some(el => el.textContent === 'Status: failed'));
    // A failed command is labelled error since the bounded tool groups of 3 December
    // (foundation-tool-display.cjs asserts the same label).
    t.ok('a failed command is labelled error', await win.locator('.tool-detail summary .badge').last().textContent() === 'error');
    t.ok('failed command status remains inspectable', (await win.locator('.tool-outcome').last().textContent()) === 'Status: failed');
    await p.evaluate(id => __emit('agent:session', { sessionId:id, provider:'codex', open:true, working:false }),id);
    await emit({ sessionUpdate:'tool_call', toolCallId:'restored', title:'restored command', kind:'execute', status:'in_progress' });
    await p.waitForFunction(() => document.querySelectorAll('.work-title')[document.querySelectorAll('.work-title').length-1].textContent === 'Worked');
    t.ok('idle catch-up never starts a live work timer', await win.locator('.work-title').last().textContent() === 'Worked' && await win.locator('.tool-group-now').last().textContent() === '');
    await p.evaluate(id => __emit('agent:session', { sessionId:id, provider:'codex', open:true, working:true }),id);
    await emit({ sessionUpdate:'tool_call', toolCallId:'live', title:'live command', kind:'execute', status:'in_progress' });
    await p.waitForFunction(() => [...document.querySelectorAll('.work-title')].at(-1).textContent.startsWith('Working'));
    await p.evaluate(id => __emit('agent:session', { sessionId:id, provider:'codex', open:true, working:false }),id);
    await p.waitForFunction(() => [...document.querySelectorAll('.work-title')].at(-1).textContent === 'Worked');
    t.ok('idle session settles work even without a turn-end event', await win.locator('.tool-group-now').last().textContent() === '');

  } finally { await t.close(); }
})();
