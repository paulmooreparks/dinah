const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path'), vm = require('node:vm');
function model(seed) {
  const window = {};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../cmd/dinah-desktop/frontend/chat-view-model.js'), 'utf8'), { window });
  return window.dinahChatViewModel.create(seed);
}
function tool(id, text, status = 'completed') {
  return { sessionUpdate: 'tool_call', toolCallId: id, title: 'Invented command', kind: 'execute', status,
    content: [{ type: 'content', content: { type: 'text', text } }] };
}
test('tool text survives view disposal at the live cut rather than the saved cut', () => {
  const m = model();
  m.apply(tool('a', 'x'.repeat(20000), 'in_progress'));
  m.apply({ ...tool('a', 'y'.repeat(20000)), sessionUpdate: 'tool_call_update' });
  const row = m.rows()[0];
  assert.equal(row.text.slice(0, 20000), 'x'.repeat(20000));
  assert.equal(row.text.length, 32817);
  assert.equal(row.cut, true);
  assert.equal(row.status, 'completed');
  m.apply({ ...tool('a', 'ignored'), sessionUpdate: 'tool_call_update' });
  assert.equal(m.rows()[0].text, row.text);
});
test('closed events reduce into bounded rows without document access or a replay queue', () => {
  const m = model();
  for (let n = 0; n < 620; n++) m.apply(tool(String(n), 'Invented output'));
  assert.equal(m.rows().length, 469);
  assert.equal(m.omitted(), 151);
  for (let n = 620; n < 870; n++) m.apply(tool(String(n), ''));
  assert.equal(m.rows().length, 568);
  assert.equal(m.omitted(), 302);
  assert.equal(m.rows().at(-1).toolCallId, '869');
});

test('tool output preserves every presentation content kind used by the current renderer', () => {
  const m = model();
  m.apply({ sessionUpdate: 'tool_call', toolCallId: 'mixed', title: 'Mixed result', content: [
    { type: 'diff', path: 'invented.txt' },
    { type: 'content', content: { type: 'text', text: 'Plain output' } },
    { type: 'content', content: { type: 'resource', resource: { text: 'Resource output' } } },
    { type: 'terminal', terminalId: 'invented-terminal' }
  ] });
  assert.equal(m.rows()[0].text, 'Changed invented.txt\nPlain output\nResource output\nTerminal invented-terminal');
});

test('a plan and a status do not split an unkeyed provider message', () => {
  const m = model();
  const chunk = text => ({ sessionUpdate: 'agent_message_chunk', content: { type: 'text', text } });
  m.apply(chunk('First'));
  m.apply({ sessionUpdate: 'plan', entries: [{ content: 'Invented step', status: 'pending' }] });
  m.apply(chunk(' second'));
  m.apply({ sessionUpdate: 'dinah_status', text: 'Invented status' });
  m.apply(chunk(' third'));
  assert.equal(m.rows().filter(row => row.type === 'message').length, 1);
  assert.equal(m.rows()[0].text, 'First second third');
});

test('response and delivery rows preserve the current work group until a turn or user message ends it', () => {
  const m = model();
  m.apply(tool('first', 'First output'));
  m.apply({ sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Response between tools' } });
  m.apply(tool('second', 'Second output'));
  m.apply({ sessionUpdate: 'dinah_delivered', message: { delivered: { id: 71 }, text: 'Invented delivery' } });
  m.apply(tool('third', 'Third output'));
  const tools = () => m.rows().filter(row => row.type === 'tool');
  const firstGroup = tools()[0].group;
  assert.equal(tools()[1].group, firstGroup);
  assert.equal(tools()[2].group, firstGroup);
  m.event('agent:turn', { stopReason: 'end_turn', seconds: 2 });
  m.apply(tool('fourth', 'Next turn output'));
  const secondGroup = tools()[3].group;
  assert.notEqual(secondGroup, firstGroup);
  m.apply({ sessionUpdate: 'user_message_chunk', content: { type: 'text', text: 'Next prompt' } });
  m.apply(tool('fifth', 'Output after prompt'));
  assert.notEqual(tools()[4].group, secondGroup);
});

test('non-provider event rows retain their complete presentation inputs without DOM references', () => {
  const m = model();
  const delivered = { delivered: { id: 7, from: 'invented', answerOrigin: { kind: 'invented' } }, text: 'Complete delivery' };
  m.event('agent:sent', { kind: 'bus', delivered: [delivered] });
  m.event('agent:file', { path: 'invented.txt', bytes: 91, subagent: { name: 'Invented helper' } });
  m.event('agent:turn', { stopReason: 'max_turn_requests', seconds: 42 });
  const rows = m.rows();
  assert.equal(rows[0].message, delivered);
  assert.equal(rows[1].path, 'invented.txt');
  assert.equal(rows[1].subagent.name, 'Invented helper');
  assert.equal(rows[2].stopReason, 'max_turn_requests');
  assert.equal(rows[2].seconds, 42);
  assert.equal(m.event('agent:unsupported', {}), false);
  assert.equal(m.apply({ sessionUpdate: 'unknown' }), false);
});

test('a file or turn ends the current unkeyed response before the next response', () => {
  const m = model();
  const chunk = text => ({ sessionUpdate: 'agent_message_chunk', content: { type: 'text', text } });
  m.apply(chunk('Before file'));
  m.event('agent:file', { path: 'invented.txt', bytes: 1 });
  m.apply(chunk('After file'));
  m.event('agent:turn', { stopReason: 'end_turn' });
  m.apply(chunk('Next turn'));
  assert.equal(JSON.stringify(m.rows().filter(row => row.type === 'message').map(row => row.text)), JSON.stringify(['Before file', 'After file', 'Next turn']));
});
test('message snapshots, images and draft attachment bytes survive in the retained model', () => {
  const m = model();
  const update = { sessionUpdate: 'agent_message_chunk', turnId: 'turn', itemId: 'item', contentMode: 'append', content: { type: 'text', text: 'Invented ' } };
  m.apply(update);
  m.apply({ ...update, contentMode: 'snapshot', content: { type: 'text', text: 'Invented complete message' } });
  m.apply({ ...update, content: { type: 'text', text: 'late duplicate' } });
  assert.equal(m.rows().length, 1);
  assert.equal(m.rows()[0].text, 'Invented complete message');
  m.apply({ sessionUpdate: 'user_message_chunk', content: { type: 'image', mimeType: 'image/png', data: 'invented-image-bytes' } });
  assert.equal(m.rows()[1].images[0].data, 'invented-image-bytes');
  const attachment = { kind: 'file', name: 'invented.txt', data: 'c2VsZWN0ZWQgYnl0ZXM=', mimeType: 'text/plain', size: 14 };
  m.setDraft({ text: 'Unsent', attachments: [attachment], selectionStart: 2, selectionEnd: 4 });
  const draft = m.draft();
  assert.equal(draft.attachments[0], attachment);
  assert.equal(draft.attachments[0].data, 'c2VsZWN0ZWQgYnl0ZXM=');
  assert.equal(draft.selectionEnd, 4);
});

test('a reconstructed item ledger rejects late appends after a final snapshot', () => {
  const m = model();
  const update = { sessionUpdate: 'agent_message_chunk', turnId: 'turn', itemId: 'answer', contentMode: 'snapshot', content: { type: 'text', text: 'Final response' } };
  m.apply(update);
  const restored = model(JSON.parse(JSON.stringify(m.snapshot())));
  restored.apply({ ...update, contentMode: 'append', content: { type: 'text', text: 'Late duplicate' } });
  assert.equal(restored.rows()[0].text, 'Final response');
  restored.apply({ ...update, content: { type: 'text', text: 'Updated final response' } });
  assert.equal(restored.rows()[0].text, 'Updated final response');
});

test('closed mutations invalidate only their retained presentation and keep group completion metadata', () => {
  const m = model({ rows: [
    { id: 'row-1', type: 'plan', entries: [], presentation: 'old plan' },
    { id: 'row-2', type: 'message', role: 'thought', text: 'Thinking', images: [], presentation: 'old thought' }
  ], current: 'row-2', serial: 2, working: true });
  m.apply({ sessionUpdate: 'plan', entries: [{ content: 'Updated plan' }] });
  m.apply({ sessionUpdate: 'agent_thought_chunk', content: { type: 'text', text: ' continues' } });
  assert.equal(m.rows()[0].presentation, null);
  assert.equal(m.rows()[1].text, 'Thinking continues');
  assert.equal(m.rows()[1].presentation, null);
  m.apply(tool('completed', 'Output'));
  const group = m.rows().at(-1).group;
  m.event('agent:turn', { stopReason: 'end_turn', seconds: 9 });
  assert.equal(m.snapshot().groups[group].complete, true);
  assert.equal(m.snapshot().groups[group].seconds, 9);
});

test('an in-flight saved copy appends only its remaining rows and pairs the original tool identity', () => {
  const m = model({ loading: true });
  m.appendSaved([{ role: 'agent', text: 'Already drawn' }, { role: 'tool', text: 'Invented command\nStatus: in_progress' }], 51);
  m.appendSaved([{ role: 'tool', text: 'Status: completed\nRemaining output' }, { role: 'agent', text: 'Final saved response' }], 53, 'saved-52');
  assert.equal(m.rows().filter(row => row.type === 'tool').length, 1);
  assert.equal(m.rows()[1].toolCallId, 'saved-52');
  assert.equal(m.rows()[1].status, 'completed');
  assert.equal(m.rows()[1].text, 'Remaining output');
  assert.equal(m.rows().filter(row => row.type === 'message').length, 2);
});

test('journal stamps retain the same response times and inherit times for tool rows', () => {
  const m = model({ loading: true });
  m.appendSaved([{ role: 'you', text: 'Prompt' }, { role: 'agent', text: 'Response' }, { role: 'tool', text: 'Command\nStatus: completed' }]);
  m.stampTimes([{ kind: 'you', at: '2026-11-30T10:00:00Z' }, { kind: 'agent', at: '2026-11-30T10:00:01Z' }]);
  assert.deepEqual(Array.from(m.rows(), row => row.at), ['2026-11-30T10:00:00Z', '2026-11-30T10:00:01Z', '2026-11-30T10:00:01Z']);
});

test('a delivered message replaces its arriving row and clears the final more marker', () => {
  const m = model();
  m.event('agent:arriving', { messages: [{ id: 17, text: 'Waiting message' }], more: 3 });
  m.event('agent:arriving', { messages: [{ id: 17, text: 'Waiting message' }], more: 3 });
  assert.equal(m.rows().filter(row => row.type === 'arriving').length, 1);
  const id = m.rows()[0].id;
  m.apply({ sessionUpdate: 'dinah_delivered', message: { delivered: { id: 17 }, text: 'Delivered message' } });
  assert.equal(m.rows().length, 1);
  assert.equal(m.rows()[0].id, id);
  assert.equal(m.rows()[0].type, 'delivered');
  assert.equal(m.rows()[0].message.text, 'Delivered message');
});

test('removing an explicitly dismissed row leaves the remaining transcript and omission count intact', () => {
  const m = model();
  m.apply({ sessionUpdate: 'user_message_chunk', content: { type: 'text', text: 'Recovered input' } });
  const removed = m.rows()[0].id;
  m.apply({ sessionUpdate: 'agent_message_chunk', content: { type: 'text', text: 'Remaining response' } });
  m.remove(removed);
  assert.equal(m.rows().length, 1);
  assert.equal(m.rows()[0].text, 'Remaining response');
  assert.equal(m.omitted(), 0);
  assert.equal(m.snapshot().lastYou, null);
});
