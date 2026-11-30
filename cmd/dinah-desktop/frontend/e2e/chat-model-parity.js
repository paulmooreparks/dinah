const path = require('node:path');
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ app: () => ({ OpenSessionAt: async (cwd, sessionId) =>
    ({ sessionId, cwd, provider: 'codex', open: true, working: false }) }) });
  try {
    await t.page.addScriptTag({ path: path.join(__dirname, '../chat-view-model.js') });
    await t.page.evaluate(async () => {
      const id = 'codex:model-parity';
      await dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: id });
      window.__model = dinahChatViewModel.create();
      const updates = [
        { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'First' } },
        { sessionUpdate: 'plan', entries: [{ content: 'Invented step', status: 'pending' }] },
        { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: ' second' } },
        { sessionUpdate: 'dinah_status', text: 'Invented status' },
        { sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: ' third' } },
        { sessionUpdate: 'tool_call', toolCallId: 'mixed', title: 'Mixed result', content: [
          { type: 'diff', path: 'invented.txt' },
          { type: 'content', content: { type: 'text', text: 'Plain output' } },
          { type: 'content', content: { type: 'resource', resource: { text: 'Resource output' } } },
          { type: 'terminal', terminalId: 'invented-terminal' }
        ] },
        { sessionUpdate: 'tool_call_update', toolCallId: 'mixed', status: 'completed',
          content: [{ type: 'content', content: { type: 'text', text: 'x'.repeat(40000) } }] },
        { sessionUpdate: 'agent_message_chunk', turnId: 'turn', itemId: 'answer', contentMode: 'append', content: { type: 'text', text: 'Draft' } },
        { sessionUpdate: 'agent_message_chunk', turnId: 'turn', itemId: 'answer', contentMode: 'snapshot', content: { type: 'text', text: 'Final answer' } },
        { sessionUpdate: 'agent_message_chunk', turnId: 'turn', itemId: 'answer', contentMode: 'append', content: { type: 'text', text: ' ignored' } }
      ];
      updates.forEach(update => __model.apply(update));
      __emit('agent:updates', { sessionId: id, updates });
    });
    await t.page.waitForFunction(() => [...document.querySelectorAll('.win.active .msg-row')].some(row => row._msg?.text === 'Final answer'));
    await t.settled();
    const result = await t.page.evaluate(() => {
      const root = document.querySelector('.win.active');
      return {
        messages: [...root.querySelectorAll('.msg-row')].map(row => row._msg.text),
        tools: [...root.querySelectorAll('.tool-row')].map(row => ({ text: row._tool.text, status: row._tool.status })),
        expectedMessages: __model.rows().filter(row => row.type === 'message').map(row => row.text),
        expectedTools: __model.rows().filter(row => row.type === 'tool').map(row => ({ text: row.text, status: row.status }))
      };
    });
    t.ok('the detached model matches live message continuity and snapshot suppression', JSON.stringify(result.messages) === JSON.stringify(result.expectedMessages));
    t.ok('the detached model matches live tool content and the 32768-character cut', JSON.stringify(result.tools) === JSON.stringify(result.expectedTools));
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
