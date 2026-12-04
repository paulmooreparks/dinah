const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path');
const { launch, OUT } = require('./lib/page');
(async () => {
  const t = await launch({ app: () => {
    window.__workPhase=0;
    const info=()=>({sessionId:'dock-fixture',provider:'claude',cwd:'C:/Fixture',title:'Invented dock',open:true,working:__workPhase!==2});
    const row=(seq,role,text)=>({foundation:true,seq:String(seq),role,text,provider:'claude',providerSessionId:'attachment',hostTurn:'1',messageComplete:true});
    return {Sessions:async()=>[info()],FoundationChat:async()=>({...info(),workspace:'C:/Fixture',activeSessionId:'attachment'}),ReadChatDisplayPrompts:async()=>[],ReadChatDisplay:async()=>({available:true,complete:true,work:{providerSessionId:'attachment',hostTurn:'1',active:__workPhase===1},messages:[row(1,'you','Invented working prompt'),row(2,'agent','A complete interim reply. '.repeat(80)),...(__workPhase?[{...row(3,'tool','Invented output'),toolCallId:'call',toolTitle:'Invented tool',toolStatus:__workPhase===1?'in_progress':'completed',toolOutput:true}]:[])]})};
  }});
  try {
    const p=t.page; await p.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'dock-fixture'}));
    await p.locator('.win.active [data-foundation-seq="2"]').waitFor(); await t.settled();
    await p.evaluate(()=>{const win=document.querySelector('.win.active'),view=win.querySelector('[data-view-id="activity"]'),dock=win.querySelector('[data-view-id="live-work"]'),log=win.querySelector('.run-log[aria-live]');
      window.__dockMeasure=()=>({at:performance.now(),client:view.clientHeight,dockHeight:dock.getBoundingClientRect().height,dockHidden:dock.hidden,bottom:view.scrollHeight-view.clientHeight-view.scrollTop,following:view.dataset.following,sameLog:win.querySelector('.run-log[aria-live]')===log});
      window.__dockTrace=[];window.__dockActive=true;function frame(){if(!__dockActive)return;__dockTrace.push(__dockMeasure());requestAnimationFrame(frame);}requestAnimationFrame(frame);
    });
    const before=await p.evaluate(()=>__dockMeasure());assert.equal(before.dockHidden,true);
    await p.evaluate(()=>{__workPhase=1;__emit('agent:update',{sessionId:'dock-fixture',update:{sessionUpdate:'foundation_changed'}});});
    await p.waitForFunction(()=>!__dockMeasure().dockHidden);await t.settled();const during=await p.evaluate(()=>__dockMeasure());
    await p.evaluate(()=>{__workPhase=2;__emit('agent:turn',{sessionId:'dock-fixture',providerSessionId:'attachment',hostTurn:'1',stopReason:'end_turn',seconds:3});__emit('agent:update',{sessionId:'dock-fixture',update:{sessionUpdate:'foundation_changed'}});});
    await p.waitForFunction(()=>__dockMeasure().dockHidden);await t.settled();const after=await p.evaluate(()=>{__dockActive=false;return {final:__dockMeasure(),frames:__dockTrace};});
    fs.mkdirSync(OUT,{recursive:true});fs.writeFileSync(path.join(OUT,'dock-geometry.json'),JSON.stringify({before,during,after},null,2));
    assert.ok(during.dockHeight>0);assert.ok(Math.abs(before.client-during.client-during.dockHeight)<=1);assert.equal(after.final.client,before.client);
    // The terminal work group also moves into the transcript. A sample before
    // the queued tail alignment may see that new row's extent. Keep the sample
    // and separately require that alignment on the next sampled frame.
    assert.ok(after.frames.every(frame=>frame.sameLog&&frame.following==='true'&&Math.abs(frame.client+frame.dockHeight-before.client)<=1));
    assert.ok(after.frames.every((frame,i)=>frame.bottom<=2 || i+1<after.frames.length&&after.frames[i+1].bottom<=2), 'tail alignment must recover by the next sampled frame');
    assert.ok(after.final.bottom<=2);
    await t.shot('live-work-viewport');t.ok('first tool and terminal change viewport height only by the live work dock',true);
  } finally {await t.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
