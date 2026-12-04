// This driver uses an isolated hidden host and invented provider processes.
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require('playwright-core');
const [desktop, peer, seed, output] = process.argv.slice(2);
if (!output || fs.existsSync(output)) throw Error('Supply desktop, peer, seed and a fresh output folder');
const out = path.resolve(output), home = path.join(out, 'home'), workspace = path.join(out, 'workspace');
fs.mkdirSync(workspace, {recursive:true});
execFileSync(seed, [home, workspace], {windowsHide:true});
const adapter = path.join(home, 'claude-agent-acp', '0.101.0', 'node_modules', '@agentclientprotocol', 'claude-agent-acp');
fs.mkdirSync(path.join(adapter, 'dist'), {recursive:true});
fs.writeFileSync(path.join(adapter, 'package.json'), JSON.stringify({version:'0.101.0', engines:{node:'>=22'}}));
fs.writeFileSync(path.join(adapter, 'dist', 'index.js'), '// The invented Node executable is the protocol peer.\n');
const entry = path.join(out, 'entry.txt'), log = path.join(out, 'peer.jsonl');
const report = {runs:[], errors:[], host:'isolated hidden desktop with headless Edge shell client', providers:'invented ACP and Codex peers'};
let browser, page, child;
const read = file => {try {return fs.readFileSync(file, 'utf8');} catch {return '';}};
const records = () => read(log).split('\n').filter(Boolean).map(JSON.parse);
const requests = () => records().filter(x => x.kind === 'request-params').map(x => ({...x.value,provider:x.provider}));
const snapshot = () => JSON.parse(execFileSync('python', ['-c', 'import sqlite3,json,sys; c=sqlite3.connect("file:"+sys.argv[1]+"?mode=ro",uri=True); print(json.dumps({"sessions":c.execute("select id,chat_id,provider,native_id,state from provider_sessions order by id").fetchall(),"chats":c.execute("select id,active_session,generation from chats order by id").fetchall(),"messages":c.execute("select count(*) from messages").fetchone()[0]}))', path.join(home, 'foundation.db')], {windowsHide:true, encoding:'utf8'}));
async function until(fn, label) {
 const end = Date.now()+60000;
 while (Date.now()<end) {const value=await fn(); if(value)return value; await new Promise(resolve=>setTimeout(resolve,100));}
 throw Error('Timed out: '+label);
}
const call = (name, ...args) => page.evaluate(({name,args})=>go.main.App[name](...args), {name,args});
(async()=>{
 try {
  report.before = snapshot();
  const fd = fs.openSync(path.join(out, 'desktop.log'), 'w');
  child = spawn(path.resolve(desktop), [], {windowsHide:true, stdio:['ignore',fd,fd], env:{...process.env,DINAH_HOME:home,DINAH_SHELL_ENTRY_FILE:entry,DINAH_STARTUP_PEER_LOG:log,DINAH_STARTUP_CONTROL_WORKSPACE:workspace}});
  fs.closeSync(fd); report.pid = child.pid;
  const url = await until(()=>read(entry).trim(), 'hidden host entry');
  browser = await chromium.launch({channel:'msedge',headless:true});
  page = await browser.newPage(); page.on('pageerror', error=>report.errors.push(String(error)));
  await page.goto(url); await page.waitForFunction(()=>window.dinahUIState);
  await page.evaluate(()=>dinahUIState.ready);
  await call('SetWorkspace', workspace);
  for (const provider of ['claude','codex','antigravity']) {
   const executable = path.join(out,provider+'.exe');
   fs.copyFileSync(peer,executable);
   await call('SetAgentExecutable', provider, executable);
   const id = 'invented-reopen-'+provider;
   const opened = await call('OpenSessionAt', workspace, id);
   assert.equal(opened.sessionId, id);
   await call('ChatWindows', []);
   // Stop only this fixture's provider to remove its in-memory runtime.
   await call('AgentStop', provider);
   const reopened = await call('OpenSessionAt', workspace, id);
   assert.equal(reopened.sessionId, id);
   const expected = provider==='codex' ? 'thread/resume' : 'session/resume';
   const native = 'invented-native';
   const reconnects = requests().filter(x=>x.provider===provider && x.method===expected && (x.params.threadId===native || x.params.sessionId===native));
   assert.ok(reconnects.length>=2, provider+' must reconnect twice after runtime closure');
   assert.deepEqual(snapshot(), report.before, 'reopen changed Foundation rows');
   report.runs.push({provider,opened,reopened,method:expected,reconnectCount:reconnects.length});
  }
  const forbidden = requests().filter(x=>['session/new','session/prompt','thread/start','turn/start'].includes(x.method));
  assert.deepEqual(forbidden, [], 'ordinary reopen allocated or prompted');
  report.after = snapshot(); report.passed = true;
 } catch(error) {report.failure=String(error); throw error;}
 finally {
  fs.writeFileSync(path.join(out, 'receipt.json'), JSON.stringify(report,null,2));
  if(browser)await browser.close();
  if(child && child.exitCode===null) {try {execFileSync('taskkill.exe',['/PID',String(child.pid),'/T','/F'],{windowsHide:true,stdio:'ignore'});} catch {}}
 }
 console.log('PASS Foundation native reopen retains all rows and submits no turn');
})().catch(error=>{console.error(error);process.exitCode=1;});
