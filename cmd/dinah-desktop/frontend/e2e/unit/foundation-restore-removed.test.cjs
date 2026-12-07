const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { test } = require('node:test');

function fixture(opts = {}) {
  const log = () => ({ querySelectorAll: () => [] });
  const s = { id: 'stage-old', log: log(), info: { open: !!opts.open, cwd: 'C:/Fixture' }, view: { refresh() { refreshed++; } } };
  let refreshed = 0;
  const closed = [];
  const errors = [];
  const removedChecks = [];
  const items = {
    'chat:ws-a:stage-old': { kind: 'chat-session', path: 'stage-old' },
    'chat:ws-b:stage-old': { kind: 'chat-session', path: 'stage-old' },
    'chat:ws-a:stage-head': { kind: 'chat-session', path: 'stage-head' },
    'doc:ws-a:readme': { kind: 'document', path: 'stage-old' }
  };
  const api = {
    FoundationChat: async () => {
      if (opts.rejectFoundation) throw new Error('sql: no rows in result set');
      return { activeSessionId: 'att', workspace: 'C:/Fixture', title: 'Invented stage', provider: 'devin' };
    },
    SessionOptionNeedsReopen: async () => true
  };
  if (opts.hasChatRemoved !== false) {
    api.ChatRemoved = async id => {
      removedChecks.push(id);
      if (opts.rejectChatRemoved) throw new Error('Invented host check failure');
      return !!opts.chatRemoved;
    };
  }
  const window = {
    pudlWindows: {
      state: () => ({ open: Object.keys(items) }),
      close: key => closed.push(key)
    },
    dinahWorkbench: {
      item: key => items[key] || null
    },
    dinahHelpers: {
      chatOpen: async () => { throw new Error('Invented open failure'); }
    },
    dinahChatHistoryPages: {
      read: async () => ({ available: true, messages: [] })
    }
  };
  vm.runInNewContext(fs.readFileSync(require.resolve('../../session-lifecycle.js'), 'utf8'), { window, setTimeout });
  const adapter = {
    store: { records: { 'stage-old': s }, get: () => s, applyInfo: (rec, info) => Object.assign(rec.info, info) },
    app: () => api,
    workspace: () => 'C:/Fixture',
    fail: e => errors.push(e),
    show() {},
    drawSavedCopy: async () => ({ log: log(), rows: {} }),
    presentHistory() {},
    drainAgentEvents: async () => {}
  };
  const lifecycle = window.dinahSessionLifecycle.create(adapter);
  return { s, closed, errors, removedChecks, lifecycle, refreshed: () => refreshed };
}

test('restoreFoundation closes stale workbench windows when ChatRemoved is true', async () => {
  const f = fixture({ rejectFoundation: true, chatRemoved: true });
  const out = await f.lifecycle.restoreChat(f.s);
  assert.equal(out, f.s);
  assert.deepEqual(f.removedChecks, ['stage-old']);
  assert.deepEqual(f.closed, ['chat:ws-a:stage-old', 'chat:ws-b:stage-old']);
  assert.equal(f.errors.length, 0);
  assert.equal(f.s.restoring, false);
  assert.equal(f.s.restorePromise, null);
  assert.equal(f.refreshed(), 1);
});

test('restoreFoundation reports the error when ChatRemoved is false, absent, or rejects', async () => {
  for (const opts of [
    { rejectFoundation: true, chatRemoved: false },
    { rejectFoundation: true, hasChatRemoved: false },
    { rejectFoundation: true, rejectChatRemoved: true }
  ]) {
    const f = fixture(opts);
    await f.lifecycle.restoreChat(f.s);
    assert.deepEqual(f.closed, []);
    assert.equal(f.errors.length, 1);
    assert.match(f.errors[0].message, /sql: no rows in result set/);
    assert.equal(f.s.restoring, false);
    assert.equal(f.s.restorePromise, null);
  }
});

test('restoreFoundation still rethrows on model reopen without closing windows', async () => {
  const f = fixture({ open: true, rejectFoundation: true, chatRemoved: true });
  await assert.rejects(f.lifecycle.setOption('stage-old', 'model', 'other'), /sql: no rows in result set/);
  assert.deepEqual(f.removedChecks, []);
  assert.deepEqual(f.closed, []);
  assert.equal(f.errors.length, 0);
});
