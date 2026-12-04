const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { test } = require('node:test');

test('a stored closed-view receipt retains the in-flight submission and recovery payload', async () => {
  const window = { dinahHelpers: { chatOpen() {} } }, context = vm.createContext({ window });
  vm.runInContext(fs.readFileSync(require.resolve('../../chat-view-model.js'), 'utf8'), context);
  vm.runInContext(fs.readFileSync(require.resolve('../../session-lifecycle.js'), 'utf8'), context);
  const payload = { text: 'Invented recovery text', files: [] };
  const model = window.dinahChatViewModel.create({ serial: 1, rows: [{ id: 'row-1', type: 'message', role: 'you', text: payload.text, steerId: '17', steerState: 'pending', submissionId: 'local-9', restorePayload: payload }] });
  const s = { id: 'fixture', closedView: { model, steerRows: { 17: 'row-1' }, unreportedSteers: [] } };
  const saved = { available: true, messages: [{ foundation: true, seq: '2', role: 'you', text: payload.text, steerId: '17', steerState: 'pending' }] };
  window.dinahChatHistoryPages = { read: async () => saved, admit() {} };
  const lifecycle = window.dinahSessionLifecycle.create({ store: { records: { fixture: s } }, app: () => ({}), drawSavedCopy: async () => ({ closedModel: window.dinahChatViewModel.fromSaved(saved.messages) }), presentHistory() {}, fail: error => { throw error; } });
  await lifecycle.refreshDisplay(s);
  const rows = s.closedView.model.rows();
  assert.equal(rows.length, 1);
  assert.equal(rows[0].submissionId, 'local-9');
  assert.equal(rows[0].restorePayload, payload);
  assert.equal(s.closedView.steerRows[17], rows[0].id);
});
