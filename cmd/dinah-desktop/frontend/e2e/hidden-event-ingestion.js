const { launch, OUT, PAGE } = require('./lib/page');
const fs = require('fs'), path = require('path');
(async () => {
  const t = await launch({goto:false,viewport:{width:1440,height:950},init:()=>{
    let hidden=false, serial=1000000, api;
    const raf=requestAnimationFrame.bind(window), cancel=cancelAnimationFrame.bind(window), parked=new Map();
    Object.defineProperty(document,'hidden',{configurable:true,get:()=>hidden});
    Object.defineProperty(document,'visibilityState',{configurable:true,get:()=>hidden?'hidden':'visible'});
    window.requestAnimationFrame=fn=>{if(!hidden)return raf(fn);parked.set(++serial,fn);return serial;};
    window.cancelAnimationFrame=id=>{if(!parked.delete(id))cancel(id);};
    window.__visibility=value=>{hidden=value;const start=performance.now();document.dispatchEvent(new Event('visibilitychange'));const cost=performance.now()-start;if(!hidden){for(const fn of parked.values())raf(fn);parked.clear();}return cost;};
    Object.defineProperty(window,'dinahSessionStore',{configurable:true,get:()=>api,set:value=>{api={...value,create:adapter=>{const store=value.create(adapter);window.__records=store.records;return store;}};}});
  },app:()=>({OpenSessionAt:async(cwd,sessionId)=>({sessionId,cwd,provider:'codex',open:true,working:false})})});
  const p=t.page, report={};
  try{
    await t.context.addInitScript({path:path.resolve(__dirname,'../pudl/pudl-settle.js')});
    await p.goto(PAGE);await t.waitReady();
    for(let i=0;i<16;i++){
      const id='codex:hidden-'+i;
      await p.evaluate(id=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:id}),id);
      await t.emit('agent:update',{sessionId:id,update:{sessionUpdate:'user_message_chunk',content:{type:'text',text:'Initial question.'}}});
      await t.emit('agent:update',{sessionId:id,update:{sessionUpdate:'agent_message_chunk',turnId:'turn',itemId:'answer',contentMode:'append',content:{type:'text',text:'Initial answer.\n\n'+'A fixed paragraph for read-back.\n\n'.repeat(35)}}});
      await p.locator('.win.active .msg-text').filter({hasText:'Initial answer.'}).waitFor();await t.settled();
    }
    const log=p.locator('.win.active [data-view-id=activity]');
    await p.evaluate(()=>pudlSettled());await t.settled();
    await log.focus();await p.keyboard.press('Control+Home');await p.evaluate(()=>pudlSettled());await t.settled();
    await p.waitForFunction(()=>{const win=document.querySelector('.win.active'),log=win.querySelector('[data-view-id=activity]'),row=win.querySelector('.msg-row');return log.scrollTop===0&&log.dataset.following==='false'&&!row.previousElementSibling?.classList.contains('transcript-unread-divider');});
    const geometry=()=>p.evaluate(()=>{const win=document.querySelector('.win.active'),log=win.querySelector('[data-view-id=activity]'),row=win.querySelector('.msg-row');const box=e=>{const r=e.getBoundingClientRect();return[r.x,r.y,r.width,r.height]};return{win:box(win),bar:box(document.querySelector('.win-bar')),scroll:log.scrollTop,anchor:box(row)};});
    report.before=await geometry();
    const structure=()=>p.evaluate(()=>{const win=document.querySelector('.win.active'),log=win.querySelector('[data-view-id=activity]');return{log:log.getBoundingClientRect().toJSON(),rows:Array.from(log.children).slice(0,8).map(e=>({tag:e.tagName,cls:e.className,rect:e.getBoundingClientRect().toJSON()}))};});
    report.treeBefore=await structure();await t.shot('hidden-readback-before');
    report.ingest=await p.evaluate(()=>{
      __visibility(true);const start=performance.now();
      for(let n=0;n<20000;n++){const id='codex:hidden-'+n%16;__emit('agent:update',{sessionId:id,update:{sessionUpdate:'agent_message_chunk',turnId:'turn',itemId:'answer',contentMode:'append',content:{type:'text',text:' delta'+n}}});}
      return{ms:performance.now()-start,updated:Object.values(__records).filter(s=>s.current?.text?.includes('delta')).length,hidden:document.hidden,scheduler:dinahRender.diagnostics()};
    });
    t.ok('all sixteen models ingest twenty thousand hidden events without frames',report.ingest.updated===16,JSON.stringify(report.ingest));
    report.revealMs=await p.evaluate(()=>__visibility(false));
    report.frames=await t.deadline('five reveal frames',p.evaluate(()=>new Promise((resolve,reject)=>{const frames=[];function tick(){try{const win=document.querySelector('.win.active'),log=win.querySelector('[data-view-id=activity]');frames.push({text:win.querySelector('.msg:not(.msg-you) .msg-text').textContent,scroll:log.scrollTop});if(frames.length===5)resolve(frames);else requestAnimationFrame(tick);}catch(error){reject(error);}}requestAnimationFrame(tick);})));
    report.after=await geometry();
    report.treeAfter=await structure();await t.shot('hidden-readback-after');
    const final=await p.evaluate(()=>__records['codex:hidden-15'].current.text);
    t.ok('the first visible frame contains final output with no replay frames',report.frames.every(f=>f.text.replace(/\s+/g,'')===final.replace(/\s+/g,'')),JSON.stringify({lengths:report.frames.map(f=>f.text.length),want:final.length}));
    t.ok('reveal preserves the read-back anchor, window and taskbar',JSON.stringify(report.before)===JSON.stringify(report.after),JSON.stringify({before:report.before,after:report.after}));
    await p.locator('.win.active [data-view-id=jump-end]').click();await t.settled();
    report.tailBefore=await geometry();
    report.tailRevealMs=await p.evaluate(()=>{
      __visibility(true);
      // Keep this burst below the existing large-message paging threshold.
      for(let n=0;n<20000;n++)__emit('agent:update',{sessionId:'codex:hidden-'+n%16,update:{sessionUpdate:'agent_message_chunk',turnId:'turn',itemId:'answer',contentMode:'append',content:{type:'text',text:'z'}}});
      return __visibility(false);
    });
    report.tailFrames=await t.deadline('five following reveal frames',p.evaluate(()=>new Promise((resolve,reject)=>{const frames=[];function tick(){try{const win=document.querySelector('.win.active'),log=win.querySelector('[data-view-id=activity]');frames.push({text:win.querySelector('.msg:not(.msg-you) .msg-text').textContent,gap:log.scrollHeight-log.scrollTop-log.clientHeight,following:log.dataset.following});if(frames.length===5)resolve(frames);else requestAnimationFrame(tick);}catch(error){reject(error);}}requestAnimationFrame(tick);})));
    const tailFinal=await p.evaluate(()=>__records['codex:hidden-15'].current.text);
    t.ok('following readers see final output from the first visible frame',report.tailFrames.every(f=>f.text.replace(/\s+/g,'')===tailFinal.replace(/\s+/g,'')&&f.following==='true'&&Math.abs(f.gap)<1),JSON.stringify(report.tailFrames.map(f=>({length:f.text.length,gap:f.gap,following:f.following}))));
    report.tailAfter=await geometry();
    t.ok('following reveal keeps window and taskbar bounds fixed',JSON.stringify([report.tailBefore.win,report.tailBefore.bar])===JSON.stringify([report.tailAfter.win,report.tailAfter.bar]));
    fs.mkdirSync(OUT,{recursive:true});fs.writeFileSync(path.join(OUT,'hidden-event-reveal.json'),JSON.stringify(report,null,2));
  }finally{await t.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
