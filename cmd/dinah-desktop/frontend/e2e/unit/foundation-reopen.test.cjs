const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { test } = require('node:test');

function fixture() {
  const log = () => ({ querySelectorAll: () => [] });
  const s = { id: 'fixture', log: log(), info: { open: true, resumed: true, cwd: 'C:/Fixture' }, foundationAttachment: 'old', foundationTimes: new Map([['old-turn', 9]]) };
  const calls = [], errors = [];
  let attachment = 'old', release, releaseOptions;
  const api = {
    FoundationChat: async () => ({ activeSessionId: attachment, workspace: 'C:/Fixture', title: 'Invented chat', provider: 'codex' }),
    SessionOptionNeedsReopen: async () => true
  };
  const window = {
    dinahHelpers: { chatOpen: async (method, args) => {
      calls.push([method, args]);
      if (api.rejectReopen) throw new Error('Invented allocation failure');
      attachment = 'new';
      return { open: true, resumed: false };
    } },
    dinahChatHistoryPages: { read: async () => {
      if (api.holdRead) { api.holdRead = false; await new Promise(resolve => { release = resolve; }); }
      return { available: true, messages: [] };
    } }
  };
  vm.runInNewContext(fs.readFileSync(require.resolve('../../session-lifecycle.js'), 'utf8'), { window, setTimeout });
  const adapter = { store: { records: { fixture: s }, get: () => s, applyInfo: (s, info) => Object.assign(s.info, info) }, app: () => api, workspace: () => 'C:/Fixture', fail: e => errors.push(e), show() {}, drawSavedCopy: async () => ({ log: log(), rows: {} }), presentHistory() {}, drainAgentEvents: async () => {}, refreshOptions: async () => {
    if (api.holdOptions) { api.holdOptions = false; await new Promise(resolve => { releaseOptions = resolve; }); }
    s.options = ['new'];
  } };
  const lifecycle = window.dinahSessionLifecycle.create(adapter);
  return { s, api, calls, errors, lifecycle, release: () => release(), releaseOptions: () => releaseOptions() };
}

test('a model reopen requested during restoration runs after that restoration', async () => {
  const f = fixture(); f.api.holdRead = true;
  const restoring = f.lifecycle.restoreChat(f.s);
  await new Promise(resolve => setImmediate(resolve));
  const reopening = f.lifecycle.setOption('fixture', 'model', 'other');
  await new Promise(resolve => setImmediate(resolve));
  f.release();
  await Promise.all([restoring, reopening]);
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0][0], 'ReopenSessionWith');
  assert.equal(f.calls[0][1][3], 'other');
  assert.equal(f.s.foundationAttachment, 'new');
  assert.equal(f.s.foundationTimes.size, 0);
});

test('a model choice is not lost after restoration has passed its open check', async () => {
  const f = fixture(); f.api.holdOptions = true;
  const restoring = f.lifecycle.restoreChat(f.s);
  await new Promise(resolve => setImmediate(resolve));
  const reopening = f.lifecycle.setOption('fixture', 'model', 'other');
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(f.calls.length, 0);
  assert.equal(f.s.info.open, true);
  f.releaseOptions();
  await Promise.all([restoring, reopening]);
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0][0], 'ReopenSessionWith');
  assert.equal(f.s.foundationAttachment, 'new');
});

test('a failed model reopen preserves the live session and rejects the choice', async () => {
  const f = fixture(); f.api.rejectReopen = true;
  await assert.rejects(f.lifecycle.setOption('fixture', 'model', 'other'), /Invented allocation failure/);
  assert.equal(f.s.info.open, true);
  assert.equal(f.s.info.resumed, true);
  assert.equal(f.s.foundationAttachment, 'old');
  assert.equal(f.s.foundationTimes.get('old-turn'), 9);
  assert.equal(f.s.reopenWith, undefined);
});
