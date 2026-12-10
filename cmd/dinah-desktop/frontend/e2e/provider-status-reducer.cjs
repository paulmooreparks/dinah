// Invented snapshots exercise the production reducers without a provider.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const root = path.join(__dirname, '..');
const listeners = [];
const context = vm.createContext({ console, Map, Set, CustomEvent: function (name, init) { this.type = name; this.detail = init.detail; },
  document: { dispatchEvent(event) { listeners.forEach(fn => fn(event)); } } });
context.window = context;
for (const file of ['state-order.js', 'session-store.js', 'chat-view-model.js', 'chat-state.js']) {
  vm.runInContext(fs.readFileSync(path.join(root, file), 'utf8'), context, { filename: file });
}
const failures = [];
function check(name, run) { try { run(); console.log('PASS ' + name); } catch (error) { failures.push(name); console.error('FAIL ' + name + ': ' + error.message); } }
const store = context.dinahSessionStore.create({ createLog: () => ({}), subagentsChanged() {} });
const session = store.get('fixture-chat');
const info = (gen, ver, working) => ({ sessionId: session.id, stateGen: gen, stateVer: ver, open: true, working,
  queued: working ? ['queued'] : [], background: working ? [{ type: 'turn' }] : [],
  chatState: { life: 'open', window: true, exec: { state: working ? 'working' : 'idle', why: working ? 'Turn in progress' : 'No work in progress' } } });
check('subscribers observe the completed session snapshot', () => {
  let seen;
  store.onInfo(() => { seen = [session.working, session.queued.length, (session.background || []).length]; });
  let notified;
  listeners.push(event => { if (event.type === 'dinah:session-info') notified = session.working; });
  store.applyInfo(session, info('first', 1, true));
  assert.deepEqual(seen, [true, 1, 1]);
  assert.equal(notified, true);
});
check('replaced generations cannot restore an old Working snapshot', () => {
  store.applyInfo(session, info('second', 1, false));
  store.applyInfo(session, info('first', 999, true));
  assert.equal(session.working, false);
  assert.equal(session.info.stateGen, 'second');
});
check('an old catalog snapshot cannot replace a newer event', () => {
  store.applyInfo(session, info('second', 5, true));
  store.applyInfo(session, { sessionId: session.id, working: false, open: false }, true);
  assert.equal(session.working, true);
  store.applyInfo(session, info('second', 4, false), true);
  assert.equal(session.working, true);
  store.applyInfo(session, info('second', 6, false), true);
  assert.equal(session.working, false);
});
check('generation rejection retains bounded owner-local history', () => {
  const order = context.dinahStateOrder;
  for (let n = 0; n < 100; n++) order.accept('fixture', 'bounded', { stateGen: 'generation-' + n, stateVer: 1 });
  const held = order.held('fixture', 'bounded');
  assert.equal(held.previous.length, 8);
  assert.equal(order.accept('fixture', 'bounded', { stateGen: 'generation-98', stateVer: 500 }), false);
  order.forget('bounded');
  assert.equal(order.held('fixture', 'bounded'), null);
});
check('a response held across ten owner replacements cannot regain authority', () => {
  const order = context.dinahStateOrder;
  const value = n => ({ stateGen: 'held-generation-' + n, stateVer: 1, stateEpoch: String(n + 1) });
  const heldResponse = value(0);
  for (let n = 0; n <= 10; n++) order.accept('agent:session', 'held-response', value(n));
  assert.equal(order.accept('agent:session', 'held-response', heldResponse), false);
});
check('decimal epochs compare exactly beyond JavaScript integer precision', () => {
  const order = context.dinahStateOrder, id = 'large-epoch';
  const value = (stateEpoch, stateGen, stateVer = 1) => ({ stateEpoch, stateGen, stateVer });
  assert.equal(order.accept('agent:session', id, value('9007199254740992', 'a')), true);
  assert.equal(order.accept('agent:session', id, value('9007199254740993', 'b')), true);
  assert.equal(order.accept('agent:session', id, value('9007199254740992', 'unseen-old', 999)), false);
  assert.equal(order.accept('agent:session', id, value('9007199254740993', 'b', 2)), true);
  for (const stamp of [undefined, null, '', 9007199254740993, '0', '-1', '01', '1.0', '18446744073709551616']) {
    assert.equal(order.accept('agent:session', id, value(stamp, 'unknown', 999)), false, String(stamp));
  }
  assert.equal(order.accept('agent:session', id, { title: 'unstamped saved state' }), false);
  assert.equal(order.accept('agent:session', id, value('9007199254740993', 'unrelated', 999)), false);
  for (const version of [0, -1, 0.5, NaN, Infinity, '2', 9007199254740992]) {
    assert.equal(order.accept('agent:session', id, value('9007199254740994', 'new-invalid', version)), false);
  }
});
check('host removal cutoff retires even a previously unseen owner across restore', () => {
  const id = 'aggregate-only-cutoff', cutoff = '9007199254740993';
  const value = (stateEpoch, stateGen, stateVer, working) => ({ sessionId: id, stateEpoch, stateGen, stateVer, open: working, working });
  const closed = {sessionId:id, title:'Restored', open:false, working:false};
  assert.equal(store.remove(id, cutoff), true);
  assert.equal(store.applyInfo(store.get(id), value('9007199254740992', 'older', 2, true)), false);
  assert.equal(store.restore(closed), null);
  assert.equal(store.restore(closed, cutoff).working, false);
  assert.equal(store.applyInfo(store.get(id), value(cutoff, 'first-seen-after-restore', 3, true)), false);
  assert.equal(store.applyInfo(store.get(id), value('9007199254740992', 'older', 4, true)), false);
  assert.equal(store.applyInfo(store.get(id), value('9007199254740994', 'reopened', 1, true)), true);
  assert.equal(store.remove(id, cutoff), false);
  assert.equal(store.restore(closed, cutoff).working, true);
  assert.equal(store.applyInfo(store.get(id), value(cutoff, 'first-seen-after-restore', 999, false)), false);
  assert.equal(store.remove(id, '9007199254740995'), true);
  assert.equal(store.restore(closed, cutoff), null);
  assert.equal(store.restore(closed, '9007199254740995').working, false);
  assert.equal(store.applyInfo(store.get(id), value('9007199254740996', 'second-reopen', 1, true)), true);
});
check('a catalog request begun before attachment replacement loses to the newer event', () => {
  const current = store.get('attachment-chat');
  const before = Object.assign({}, info('attachment-owner', 1, false), { sessionId: current.id, stateEpoch: '9007199254740994' });
  store.applyInfo(current, before);
  const heldCatalog = Object.assign({}, before);
  const after = Object.assign({}, before, { stateVer: 2, working: true });
  store.applyInfo(current, after);
  store.applyInfo(current, heldCatalog, true);
  assert.equal(current.working, true);
  const heldEvent = Object.assign({}, before, { stateVer: 999 });
  for (let n = 0; n <= 10; n++) store.applyInfo(current, Object.assign({}, after, { stateGen: 'replacement-' + n, stateEpoch: String(9007199254740995n + BigInt(n)), stateVer: 1 }));
  store.applyInfo(current, heldEvent);
  store.applyInfo(current, heldCatalog, true);
  assert.equal(current.working, true);
  assert.equal(current.info.stateGen, 'replacement-10');
});
check('a retained reducer receives only accepted session snapshots', () => {
  const model = context.dinahChatViewModel.create({});
  store.onInfo((id, value) => model.event('agent:session', value));
  store.applyInfo(session, info('second', 7, true));
  assert.equal(model.snapshot().working, true);
  store.applyInfo(session, info('second', 6, false));
  assert.equal(model.snapshot().working, true);
  store.applyInfo(session, info('second', 8, false));
  assert.equal(model.snapshot().working, false);
});
check('a delayed aggregate does not mask current session prompt state', () => {
  context.dinahChatState.apply({ stateGen: 'aggregate', stateVer: 1, chats: [Object.assign({ sessionId: session.id }, info('second', 8, false).chatState)] });
  assert.equal(context.dinahChatState.read(info('second', 9, true)).exec.state, 'working');
});
check('permission and failure presentation survives separately from Working', () => {
  for (const state of ['waiting', 'stuck']) {
    const value = info('second', 10, true);
    value.chatState.exec = { state, why: state === 'waiting' ? 'Needs your answer or approval' : 'Last turn failed' };
    assert.equal(context.dinahChatState.read(value).exec.state, state);
  }
});
check('a Team member projection is not masked by an older aggregate', () => {
  assert.equal(context.dinahChatState.read({ chat: session.id, life: 'open', exec: { state: 'working', why: 'Turn in progress' } }).exec.state, 'working');
});
if (failures.length) process.exitCode = 1;
