const assert = require('node:assert/strict');
const { test } = require('node:test');
const fs = require('node:fs'), vm = require('node:vm');
const { webcrypto } = require('node:crypto');

function fixture() {
  const log = () => ({ querySelectorAll: () => [] });
  const session = id => ({ id, log: log(), info: { open: false, cwd: 'C:/Invented' } });
  const records = { fixture: session('fixture') }, gates = new Map(), calls = [], errors = [];
  function hold(phase) {
    let resolve, reject;
    const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
    const queue = gates.get(phase) || []; queue.push(promise); gates.set(phase, queue);
    return { resolve, reject };
  }
  function step(phase, value) {
    calls.push(phase);
    const gate = (gates.get(phase) || []).shift();
    return gate ? gate.then(() => value) : Promise.resolve(value);
  }
  const api = { FoundationChat: () => step('metadata-read', { activeSessionId: 'attachment', workspace: 'C:/Invented', provider: 'claude' }), SessionOptionNeedsReopen: async () => true };
  const window = { crypto: webcrypto, dinahHelpers: { chatOpen: method => step(method, { open: true }) },
    dinahChatHistoryPages: { read: () => step('display-read', { available: true, streamGen: 'g', streamThrough: 0, messages: [] }) } };
  vm.runInNewContext(fs.readFileSync(require.resolve('../../session-lifecycle.js'), 'utf8'), { window, performance, setTimeout, clearTimeout });
  const lifecycle = window.dinahSessionLifecycle.create({
    store: { records, get: id => records[id], applyInfo: (s, info) => Object.assign(s.info, info) },
    app: () => api, workspace: () => 'C:/Invented', fail: error => errors.push(error),
    drawSavedCopy: () => step('draw', { log: log(), rows: {} }), startLog: () => true,
    catchUpLog: () => step('catch-up'), presentHistory() {},
    drainAgentEvents: () => step('event-drain'), refreshOptions: () => step('option-refresh')
  });
  return { records, session, api, lifecycle, hold, calls, errors, progress: id => JSON.parse(JSON.stringify(window.dinahRestoreProgress.snapshot(id))) };
}
const tick = () => new Promise(resolve => setImmediate(resolve));

for (const phase of ['metadata-read', 'display-read', 'draw', 'catch-up', 'OpenSessionAt', 'event-drain', 'option-refresh']) {
  test('an unresolved ' + phase + ' remains observable without advancing restoration', async () => {
    const f = fixture(), gate = f.hold(phase);
    const pending = f.lifecycle.restoreChat(f.records.fixture); await tick();
    const before = f.progress('fixture'), callCount = f.calls.length;
    assert.equal(before.entries.length, 1); assert.equal(before.entries[0].phase, phase);
    assert.equal(before.entries[0].attemptCount, 1);
    assert.match(before.entries[0].attemptId, /^[0-9a-f]{32}:1$/);
    assert.ok(Number.isFinite(before.entries[0].enteredMonoMs));
    assert.ok(Number.isFinite(Date.parse(before.entries[0].enteredUtc)));
    assert.deepEqual(f.progress('fixture'), before); assert.deepEqual(f.progress('fixture'), before);
    assert.equal(f.calls.length, callCount);
    assert.equal(f.progress('other').entries.length, 0);
    gate.resolve(); await pending;
    assert.deepEqual(f.progress().entries, []); assert.deepEqual(f.errors, []);
  });
}

test('joined restores retain one attempt, while a later restore increments its count', async () => {
  const f = fixture(), gate = f.hold('display-read');
  const first = f.lifecycle.restoreChat(f.records.fixture); await tick();
  const before = f.progress('fixture');
  const joined = f.lifecycle.restoreChat(f.records.fixture); await tick();
  assert.deepEqual(f.progress('fixture'), before);
  assert.equal(f.calls.filter(c => c === 'display-read').length, 1);
  gate.resolve(); await Promise.all([first, joined]);
  const laterGate = f.hold('display-read'), later = f.lifecycle.restoreChat(f.records.fixture); await tick();
  const after = f.progress('fixture').entries[0];
  assert.equal(after.attemptCount, 2); assert.notEqual(after.attemptId, before.entries[0].attemptId);
  laterGate.resolve(); await later;
});

test('a failed await cleans up without retaining its error', async () => {
  const f = fixture(), gate = f.hold('draw'), pending = f.lifecycle.restoreChat(f.records.fixture); await tick();
  gate.reject(new Error('PRIVATE invented error text')); await pending;
  assert.equal(f.errors.length, 1); assert.deepEqual(f.progress().entries, []);
  assert.ok(!JSON.stringify(f.progress()).includes('PRIVATE'));
});

test('a synchronous legacy metadata failure leaves no diagnostic record', () => {
  const f = fixture(); delete f.api.FoundationChat;
  f.api.ResolveSessionContinuation = () => { throw new Error('PRIVATE metadata failure'); };
  assert.throws(() => f.lifecycle.restoreChat(f.records.fixture), /PRIVATE metadata failure/);
  assert.deepEqual(f.progress().entries, []);
});

test('a requested model reopen reports its own held provider await', async () => {
  const f = fixture(); f.records.fixture.info.open = true;
  const gate = f.hold('ReopenSessionWith');
  const pending = f.lifecycle.setOption('fixture', 'model', 'invented-model'); await tick();
  assert.equal(f.progress().entries[0].phase, 'ReopenSessionWith');
  gate.resolve(); await pending;
  assert.deepEqual(f.progress().entries, []);
});

test('an obsolete attempt cannot advance or clear the replacement record', async () => {
  const f = fixture(), oldGate = f.hold('metadata-read');
  const old = f.lifecycle.restoreChat(f.records.fixture); await tick();
  const nextGate = f.hold('draw'); f.records.fixture = f.session('fixture');
  const next = f.lifecycle.restoreChat(f.records.fixture); await tick();
  const current = f.progress('fixture');
  assert.equal(current.entries[0].phase, 'draw'); assert.equal(current.entries[0].attemptCount, 2);
  oldGate.resolve(); await old;
  assert.deepEqual(f.progress('fixture'), current);
  nextGate.resolve(); await next; assert.deepEqual(f.progress().entries, []);
});

test('the active registry is bounded and reports omissions without blocking work', async () => {
  const f = fixture(), gates = [], work = [];
  for (let i = 0; i < 257; i++) {
    const id = 'invented-' + i; f.records[id] = f.session(id);
    gates.push(f.hold('metadata-read')); work.push(f.lifecycle.restoreChat(f.records[id]));
  }
  await tick();
  const snapshot = f.progress();
  assert.equal(snapshot.entries.length, 256); assert.equal(snapshot.omittedAttempts, 1); assert.equal(snapshot.truncated, true);
  assert.ok(Buffer.byteLength(JSON.stringify(snapshot)) < 128 * 1024);
  gates.forEach(gate => gate.resolve()); await Promise.all(work);
  assert.deepEqual(f.progress().entries, []); assert.equal(f.errors.length, 0);
});
