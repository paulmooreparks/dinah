// This fixture owns its hidden host, provider, profile and browser page.
'use strict';
const fs = require('node:fs'), path = require('node:path'), assert = require('node:assert/strict');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require('playwright-core');
const {acquire} = require('./lib/browser-lock');
const [desktop, peer, seed, output, mode = 'hidden'] = process.argv.slice(2);
if (!output || fs.existsSync(output)) throw Error('Supply desktop, peer, seed, fresh output folder and optional mode');
const out = path.resolve(output), home = path.join(out, 'home'), workspace = path.join(out, 'workspace');
fs.mkdirSync(workspace, {recursive:true});
execFileSync(seed, [home, workspace], {windowsHide:true});
const adapter = path.join(home, 'claude-agent-acp', '0.101.0', 'node_modules', '@agentclientprotocol', 'claude-agent-acp');
fs.mkdirSync(path.join(adapter, 'dist'), {recursive:true});
fs.writeFileSync(path.join(adapter, 'package.json'), JSON.stringify({version:'0.101.0', engines:{node:'>=22'}}));
fs.writeFileSync(path.join(adapter, 'dist', 'index.js'), '// Invented protocol peer.\n');
fs.writeFileSync(path.join(home, 'settings.json'), JSON.stringify({hostNotificationsOff:true,setupShown:true}));
const entry = path.join(out, 'entry.txt'), log = path.join(out, 'peer.jsonl');
const report = {mode, errors:[], host:'owned hidden native host with headless Edge shell client', nativeCompositorObserved:false};
let browser, page, child, release;
const read = file => {try{return fs.readFileSync(file,'utf8');}catch{return '';}};
async function until(fn, label) {
 const end = Date.now()+60000;
 while (Date.now()<end) {const value=await fn(); if(value)return value; await new Promise(resolve=>setTimeout(resolve,100));}
 throw Error('Timed out: '+label);
}
const call = (name,...args) => page.evaluate(({name,args})=>go.main.App[name](...args),{name,args});
(async()=>{
 try {
  release = await acquire();
  const fd = fs.openSync(path.join(out,'desktop.log'),'w');
  child = spawn(path.resolve(desktop),[],{windowsHide:true,stdio:['ignore',fd,fd],env:{...process.env,DINAH_HOME:home,DINAH_SHELL_ENTRY_FILE:entry,DINAH_STARTUP_PEER_LOG:log,DINAH_STARTUP_CONTROL_WORKSPACE:workspace}});
  fs.closeSync(fd); report.pid=child.pid;
  const url=await until(()=>read(entry).trim(),'host entry');
  browser=await chromium.launch({channel:'msedge',headless:true}); page=await browser.newPage({viewport:{width:1600,height:1000}});
  page.on('pageerror',error=>report.errors.push(String(error)));
  await page.addInitScript(()=>{
   let real; window.__restoreStages=[];
   Object.defineProperty(window,'dinahSessionLifecycle',{configurable:true,get:()=>real,set:value=>{
    real={create:adapter=>{
     window.__restoreAdapter=adapter;
     const drain=adapter.drainAgentEvents;
     adapter.drainAgentEvents=async(...args)=>{const result=await drain(...args); __restoreStages.push('event-drain-complete'); return result;};
     return value.create(adapter);
    }};
   }});
  });
  await page.goto(url); await page.waitForFunction(()=>window.dinahUIState); await page.evaluate(()=>dinahUIState.ready);
  await call('SetWorkspace',workspace);
  const executable=path.join(out,'claude.exe');fs.copyFileSync(peer,executable);await call('SetAgentExecutable','claude',executable);
  report.display=await until(async()=>{const saved=await call('ReadChatDisplay','invented-restore');return saved.complete&&saved.messages.length===64?saved:false;},'complete invented display projection');
  const faultIndex = mode === 'fault-tool-flush' ? 48 : 16;
  await page.evaluate(seq=>{window.__faultSeq=seq;},report.display.messages[faultIndex].seq);
  await page.evaluate(mode=>{
   window.__restoreMode=mode; const app=go.main.App, read=app.ReadChatDisplay, options=app.SessionOptionState;
   app.ReadChatDisplay=async(...args)=>{const answer=await read(...args); await new Promise(resolve=>{window.__releaseHistory=resolve;});return answer;};
   app.SessionOptionState=async(...args)=>{const answer=await options(...args); __restoreStages.push('options-complete');window.__restoredOptions=answer;return answer;};
   if(mode==='hidden'){
    const enqueue=dinahRender.enqueue;let inject=true;
    dinahRender.enqueue=(key,root,draw,after,label)=>enqueue(key,root,deadline=>{
     const more=draw(label==='chat output'&&root===null&&inject?Math.min(deadline,performance.now()):deadline);
     if(label==='chat output'&&root===null&&more&&inject){inject=false;queueMicrotask(()=>{__restoreStages.push('ordinary-invalidation');const s=__restoreAdapter.store.get('invented-restore');s.view.drawAll(s);});}
     return more;
    },after,label);
   }
  },mode);
  const key=await page.evaluate(workspace=>dinahWorkbench.open({kind:'chat-session',workspace,path:'invented-restore'}),workspace);
  await page.waitForFunction(()=>!!window.__releaseHistory);
  await page.evaluate(({key,mode})=>{
   const s=__restoreAdapter.store.get('invented-restore');document.querySelector('[data-win="'+key+'"]').style.display='none';
   if(mode==='fault-batch'){const restore=s.view.restoreFoundationMessage;s.view.restoreFoundationMessage=(s,saved)=>{const entry=restore(s,saved);if(saved.seq===__faultSeq)throw Error('PRIVATE_FAULT_CANARY');return entry;};}
   if(mode==='fault-flush'){const draw=dinahChatText.draw;dinahChatText.draw=entry=>{if(entry.li.dataset.foundationSeq===__faultSeq)throw Error('PRIVATE_FAULT_CANARY');return draw(entry);};}
   if(mode==='fault-tool-flush'||mode==='fault-group-flush'){
    const restore=s.view.restoreFoundationMessage;
    s.view.restoreFoundationMessage=(s,saved)=>{
     const entry=restore(s,saved);
     if(saved.role==='tool'&&!window.__armedRenderFault){
      window.__armedRenderFault=true;
      const target=mode==='fault-tool-flush'?entry.title:entry.li._group.querySelector('.tool-group-words');
      Object.defineProperty(target,'textContent',{configurable:true,set:()=>{throw Error('PRIVATE_FAULT_CANARY');}});
     }
     return entry;
    };
   }
   __releaseHistory();
  },{key,mode});
  await page.waitForFunction(()=>{const s=__restoreAdapter.store.get('invented-restore');return !s.restoring&&s.info.open&&__restoreStages.includes('options-complete');},{},{timeout:60000});
  report.ui=await page.evaluate(()=>{
   const s=__restoreAdapter.store.get('invented-restore'),root=s.view.diagnosticRoot();
   return {restoring:s.restoring,open:s.info.open,working:s.working,rects:root.getClientRects().length,progress:dinahRestoreProgress.snapshot('invented-restore'),stages:__restoreStages,options:__restoredOptions,
    rows:Array.from(s.log.querySelectorAll('[data-foundation-seq]')).map(row=>({seq:row.dataset.foundationSeq,fallback:!!row.dataset.savedRenderError,text:row.textContent})),errorRows:s.log.querySelectorAll('.saved-render-error').length,pictures:s.log.querySelectorAll('.sent-images img,img[alt="Saved image"]').length};
  });
  report.bus=await call('BusOverview');
  report.requests=read(log).split('\n').filter(Boolean).map(JSON.parse).filter(x=>x.kind==='request-params');
  assert.ok(report.requests.some(x=>x.value.method==='session/resume'&&x.value.params.sessionId==='invented-native'));
  assert.ok(!report.requests.some(x=>['session/new','session/prompt'].includes(x.value.method)));
  assert.ok(report.bus.workspaces.some(ws=>ws.chats.some(chat=>chat.chat==='invented-restore')),'restored provider must join the actual bus');
  assert.equal(report.ui.rects,0);assert.equal(report.ui.restoring,false);assert.equal(report.ui.open,true);assert.equal(!!report.ui.working,false);
  assert.equal(report.ui.rows.length,64);assert.equal(report.ui.pictures,2);assert.equal(report.ui.progress.entries.length,0);
  assert.ok(report.ui.stages.includes('event-drain-complete'));assert.ok(report.ui.options.options.length);
  if(mode==='hidden')assert.ok(report.ui.stages.includes('ordinary-invalidation'),'hidden native fixture must exercise the coalescing window');
  if(mode.startsWith('fault')){
   assert.equal(report.ui.errorRows,1);
   if(mode==='fault-group-flush')assert.equal(report.ui.rows.filter(row=>row.fallback).length,0,'group fallback must preserve all child rows');
   else{
    assert.equal(report.ui.rows.filter(row=>row.fallback).length,1);
    assert.ok(report.ui.rows.find(row=>row.seq===report.display.messages[faultIndex].seq).text.includes(mode==='fault-tool-flush'?'Invented tool output':'Invented saved row 17.'));
   }
   report.applicationLog=await until(()=>{const text=read(path.join(home,'logs','dinah.log'));return text.includes('plain fallback retained')?text:false;},'actual application log');
   assert.ok(!report.applicationLog.includes('PRIVATE_FAULT_CANARY'));
  }
  assert.deepEqual(report.errors,[]);report.passed=true;
 }catch(error){report.failure=String(error);throw error;}
 finally{
  if(page&&!report.ui)report.pending=await page.evaluate(()=>({progress:dinahRestoreProgress.snapshot('invented-restore'),queue:dinahRender.diagnostics(),stages:window.__restoreStages})).catch(()=>null);
  fs.writeFileSync(path.join(out,'receipt.json'),JSON.stringify(report,null,2));
  if(browser)await browser.close();
  if(child&&child.exitCode===null){try{execFileSync('taskkill.exe',['/PID',String(child.pid),'/T','/F'],{windowsHide:true,stdio:'ignore'});}catch{}}
  if(release)await release();
 }
 console.log('PASS native '+mode+' restore reaches idle, provider, bus and options without revealing the window');
})().catch(error=>{console.error(error);process.exitCode=1;});
