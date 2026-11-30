const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { test } = require('node:test');
const frontend = path.join(__dirname, '../cmd/dinah-desktop/frontend');
function shell(hidden) {
  const listeners = new Map(), frames = new Map(), delivered = [];
  let serial = 0;
  const document = { hidden, addEventListener: (name, fn) => { const list = listeners.get(name) || []; list.push(fn); listeners.set(name, list); } };
  const c = vm.createContext({ document, performance, TextEncoder, console, Set, Map, Promise,
    ResizeObserver: class { observe() {} unobserve() {} },
    requestAnimationFrame: fn => { frames.set(++serial, fn); return serial; }, cancelAnimationFrame: id => frames.delete(id),
    setTimeout: fn => { throw new Error('Unexpected delayed error: ' + fn); },
    events: { dispatch: (name, data) => delivered.push([name, data]) },
    chats: { ensure() {}, reduceClosed() { return false; } }, S: () => ({}), sequence: { receive: (name, data) => delivered.push([name, data]) },
  });
  c.window = c;
  vm.runInContext(fs.readFileSync(path.join(frontend, 'render-scheduler.js'), 'utf8'), c);
  const app = fs.readFileSync(path.join(frontend, 'app.js'), 'utf8');
  const start = app.indexOf('  var agentEvents = '), end = app.indexOf('  /* An error is shown', start);
  assert.ok(start >= 0 && end > start);
  vm.runInContext(app.slice(start, end), c);
  return { c, frames, delivered, visibility(value) { document.hidden = value; for (const fn of listeners.get('visibilitychange') || []) fn(); } };
}
test('twenty thousand hidden events and the resync barrier finish without frames', async () => {
  const s = shell(true);
  for (let n = 1; n <= 20000; n++) s.c.queueAgentEvent('agent:update', { sessionId: 'fixture', gen: 'g', n, update: { text: 'delta ' + n } });
  assert.equal(s.frames.size, 0);
  assert.equal(s.delivered.length, 20000);
  assert.equal(s.c.agentEvents.length - s.c.agentEventHead, 0);
  let drained = false;
  s.c.drainAgentEvents().then(() => { drained = true; });
  await Promise.resolve();
  assert.equal(drained, true);
  assert.equal(s.delivered.at(-1)[1].n, 20000);
});
test('visible admission is bounded even when no frames are delivered', () => {
  const s = shell(false);
  for (let n = 1; n <= 10000; n++) s.c.queueAgentEvent('agent:update', { sessionId: 'fixture', n, text: 'x'.repeat(100) });
  assert.ok(s.c.agentEvents.length - s.c.agentEventHead <= 256);
  s.visibility(true);
  assert.equal(s.delivered.length, 10000);
  assert.equal(s.c.agentEvents.length - s.c.agentEventHead, 0);
});
test('held events cover a truncated log before any loss is declared', async () => {
  for (const missing of [false, true]) {
    const c = vm.createContext({ console, TextEncoder, Set, Map, Promise }); c.window = c;
    vm.runInContext(fs.readFileSync(path.join(frontend, 'chat-sequence.js'), 'utf8'), c);
    let answer, losses = 0;
    const delivered = [];
    const seq = c.dinahChatSequence.create({ app: () => ({ ChatEvents: () => new Promise(resolve => { answer = resolve; }) }),
      loading: () => false, reset() {}, loss() { losses++; }, deliver: (name, data) => delivered.push(data.n) });
    seq.receive('agent:update', { sessionId: 'fixture', gen: 'g', n: 1 });
    seq.receive('agent:update', { sessionId: 'fixture', gen: 'g', n: 3 });
    await Promise.resolve();
    if (!missing) seq.receive('agent:update', { sessionId: 'fixture', gen: 'g', n: 2 });
    answer({ gen: 'g', head: 3, truncated: true, events: [{ n: 3, name: 'agent:update', data: {} }] });
    await new Promise(setImmediate);
    assert.deepEqual(delivered, missing ? [1, 3] : [1, 2, 3]);
    assert.equal(losses, missing ? 1 : 0);
    assert.equal(seq.diagnostics().heldEvents, 0);
  }
});

test('held payload pressure recovers every numbered delta from the log', async () => {
  const c = vm.createContext({ console, TextEncoder, Set, Map, Promise }); c.window = c;
  vm.runInContext(fs.readFileSync(path.join(frontend, 'chat-sequence.js'), 'utf8'), c);
  let answer, reads = 0, losses = 0;
  const pending = new Promise(resolve => { answer = resolve; });
  const delivered = [];
  const entries = Array.from({ length: 20000 }, (_, i) => ({ n: i + 1, name: 'agent:update', data: { update: { text: 'delta ' + i } } }));
  const seq = c.dinahChatSequence.create({ app: () => ({ ChatEvents: async (id, gen, after) => { reads++; return reads === 1 ? pending : { gen, head: 20000, events: entries.filter(e => e.n > after) }; } }),
    loading: () => false, reset() {}, loss() { losses++; }, deliver: (name, data) => delivered.push(data.n) });
  seq.info('fixture', { streamGen: 'g', streamHead: 0 });
  for (let n = 2; n <= 20000; n++) seq.receive('agent:update', { sessionId: 'fixture', gen: 'g', n, update: { text: 'payload '.repeat(100) } });
  assert.equal(typeof seq.diagnostics, 'function');
  const pressure = seq.diagnostics();
  assert.ok(pressure.heldEvents <= 256);
  assert.ok(pressure.heldBytes <= 1024 * 1024);
  await Promise.resolve();
  answer({ gen: 'g', head: 10000, events: entries.slice(0, 10000) });
  await seq.catchUp('fixture');
  assert.deepEqual(delivered, entries.map(e => e.n));
  assert.equal(losses, 0);
  assert.equal(seq.diagnostics().heldEvents, 0);
});
test('the first visible frame gets the coalesced current view, with other windows deferred', () => {
  const s = shell(true);
  const current = { id: 'current' }, other = { id: 'other' };
  s.c.document.querySelector = () => current;
  const root = win => ({ isConnected: true, getClientRects: () => [{}], closest: () => win });
  let shown = 0, background = 0;
  s.c.dinahRender.enqueue({}, root(current), () => { shown = 20000; return false; });
  s.c.dinahRender.enqueue({}, root(other), () => { background++; return false; });
  s.visibility(false);
  assert.equal(shown, 20000);
  assert.equal(background, 0);
});
test('aggregate held payloads and generation replacement release their budgets', async () => {
  const c = vm.createContext({ console, TextEncoder, Set, Map, Promise }); c.window = c;
  vm.runInContext(fs.readFileSync(path.join(frontend, 'chat-sequence.js'), 'utf8'), c);
  const seq = c.dinahChatSequence.create({app:()=>({ChatEvents:()=>new Promise(()=>{})}),loading:()=>true,reset(){},loss(){},deliver(){}});
  for(let chat=0;chat<24;chat++){
    const id='chat-'+chat;
    seq.startAt(id,'g',0);
    for(let n=1;n<=255;n++)seq.receive('agent:update',{sessionId:id,gen:'g',n,update:{text:'x'.repeat(3000)}});
    assert.ok(seq.diagnostics().heldEvents<=2048);
    assert.ok(seq.diagnostics().heldBytes<=8*1024*1024);
  }
  for(let chat=0;chat<24;chat++)seq.forget('chat-'+chat);
  assert.equal(seq.diagnostics().heldEvents,0);
  assert.equal(seq.diagnostics().heldBytes,0);
  seq.startAt('next','old',0);
  seq.receive('agent:update',{sessionId:'next',gen:'old',n:2,update:{text:'before'}});
  seq.receive('agent:update',{sessionId:'next',gen:'new',n:1,update:{text:'after'}});
  assert.equal(seq.diagnostics().heldEvents,0);
});
test('a fully truncated recovery log reports loss without a read loop', async () => {
  const c = vm.createContext({ console, TextEncoder, Set, Map, Promise });c.window=c;
  vm.runInContext(fs.readFileSync(path.join(frontend,'chat-sequence.js'),'utf8'),c);
  let reads=0,losses=0;
  const seq=c.dinahChatSequence.create({app:()=>({ChatEvents:async()=>{if(++reads>3)throw Error('Read loop');return{gen:'g',head:1000,truncated:true,events:[]};}}),loading:()=>false,reset(){},loss(){losses++;},deliver(){}});
  seq.startAt('fixture','g',0);
  for(let n=1;n<=1000;n++)seq.receive('agent:update',{sessionId:'fixture',gen:'g',n,update:{text:'payload'}});
  await seq.catchUp('fixture');
  assert.equal(reads,1);
  assert.equal(losses,1);
  assert.equal(seq.state('fixture').last,1000);
});
test('a steady visible stream does not retain consumed queue slots', () => {
  const s=shell(false);
  let n=0;
  for(let i=0;i<129;i++)s.c.queueAgentEvent('agent:update',{sessionId:'fixture',n:++n});
  for(let round=0;round<12;round++){
    const [id,fn]=s.frames.entries().next().value;s.frames.delete(id);fn();
    for(let i=0;i<128;i++)s.c.queueAgentEvent('agent:update',{sessionId:'fixture',n:++n});
  }
  assert.ok(s.c.agentEvents.length<=256,'consumed slots must be compacted');
});

test('a failed reveal job reports its error and allows the other current jobs to finish', () => {
  const s=shell(true), errors=[];
  s.c.setTimeout=fn=>errors.push(fn);
  let finished=false;
  s.c.dinahRender.enqueue('broken',null,()=>{throw Error('fixture draw failure');});
  s.c.dinahRender.enqueue('healthy',null,()=>{finished=true;return false;});
  assert.doesNotThrow(()=>s.visibility(false));
  assert.equal(finished,true);
  assert.equal(errors.length,1);
  assert.throws(errors[0],/fixture draw failure/);
  assert.equal(s.c.dinahRender.diagnostics().pending,0);
});

test('recovery retries a read captured before the held high-water event', async () => {
  const c=vm.createContext({console,TextEncoder,Set,Map,Promise});c.window=c;
  vm.runInContext(fs.readFileSync(path.join(frontend,'chat-sequence.js'),'utf8'),c);
  let reads=0,losses=0;const delivered=[];
  const entries=Array.from({length:300},(_,i)=>({n:i+1,name:'agent:update',data:{}}));
  const seq=c.dinahChatSequence.create({app:()=>({ChatEvents:async()=>++reads===1?{gen:'g',head:0,events:[]}:{gen:'g',head:300,events:entries}}),loading:()=>false,reset(){},loss(){losses++;},deliver:(name,data)=>delivered.push(data.n)});
  seq.startAt('fixture','g',0);
  for(let n=1;n<=300;n++)seq.receive('agent:update',{sessionId:'fixture',gen:'g',n});
  await seq.catchUp('fixture');
  assert.equal(reads,2);assert.equal(delivered.length,300);assert.equal(losses,0);
});
