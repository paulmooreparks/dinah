const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => ({ OpenSessionAt: async (cwd, sessionId) => ({ cwd, sessionId, provider: 'codex', open: true }) }) });
  const p = t.page;
  try {
    const keys = await p.evaluate(async () => {
      const keys = [];
      for (const id of ['codex:live-reference', 'codex:closed-reference']) {
        keys.push(await dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id }));
        __emit('agent:update', { sessionId: id, update: { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Initial response.' } } });
      }
      return keys;
    });
    await t.settled();
    await p.evaluate(key => pudlWindows.close(key), keys[1]);
    await p.evaluate(() => {
      for (const id of ['codex:live-reference', 'codex:closed-reference']) {
        __emit('agent:arriving', { sessionId: id, messages: [{ id: 71, from: 'Invented sender', text: 'An invented delivered message.' }, { id: 81, from: 'Another invented sender', text: 'An invented waiting message.' }], more: 1 });
        __emit('agent:updates', { sessionId: id, updates: [
          { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: ' More of the same response.' } },
          { sessionUpdate: 'agent_thought_chunk', content: { type: 'text', text: 'Invented thought.' } },
          { sessionUpdate: 'tool_call', toolCallId: 'next', title: 'Read invented file', kind: 'read', status: 'in_progress' },
          { sessionUpdate: 'tool_call_update', toolCallId: 'next', status: 'completed', content: [{ type: 'content', content: { type: 'text', text: 'Complete invented tool result.' } }] },
          { sessionUpdate: 'plan', entries: [{ content: 'Invented plan step', status: 'completed' }] },
          { sessionUpdate: 'usage_update', used: 4000, size: 10000, windowKnown: true, cost: { amount: 0.12, currency: 'USD' } },
          { sessionUpdate: 'dinah_status', text: 'Invented retained warning.', kind: 'warning' },
          { sessionUpdate: 'dinah_delivered', message: { delivered: { id: 71, from: 'Invented sender' }, text: 'An invented delivered message.' } },
          { sessionUpdate: 'dinah_team_sent', message: { delivered: { id: 72, roomTitle: 'Invented group' }, text: 'An invented sent message.' } }
        ] });
        __emit('agent:file', { sessionId: id, path: 'invented.txt', bytes: 42 });
        __emit('agent:turn', { sessionId: id, stopReason: 'max_turn_requests', seconds: 3 });
      }
    });
    await t.settled();
    await p.evaluate(() => dinahOpenChat('codex:closed-reference')); await t.settled();
    const result = await p.evaluate(keys => {
      const read = key => {
        const log = document.querySelector('[data-win="' + CSS.escape(key) + '"] [data-view-id="logs"] > ol');
        return log && [...log.querySelectorAll('.activity-row')].map(row => {
          const copy = row.cloneNode(true); copy.querySelectorAll('time').forEach(time => time.remove());
          return { classes: row.className, text: copy.textContent.replace(/\s+/g, ' ').trim() };
        });
      };
      return { live: read(keys[0]), closed: read(keys[1]) };
    }, keys);
    t.ok('closed event reduction reconstructs the same row kinds and text as live rendering', !!result.live && JSON.stringify(result.live) === JSON.stringify(result.closed), JSON.stringify(result));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
