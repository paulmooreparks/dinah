(function(){
  'use strict';
  const cfg=window.__presentationFixtureConfig;if(!cfg)return;
  let phase='boot',started=false,installed=false,changed=null;
  if(cfg.pauseParked){const style=document.createElement('style');style.textContent='.win > .applet-waiting .spinner { animation-play-state:paused !important; }';document.head.appendChild(style);}
  function box(el){if(!el)return null;const r=el.getBoundingClientRect();return {left:r.left,top:r.top,right:r.right,bottom:r.bottom,width:r.width,height:r.height};}
  function ownerAt(x,y){return document.elementsFromPoint(x,y).map(e=>e.closest('.win')?.dataset.win).find(Boolean)||null;}
  function parked(){
    const animations=document.getAnimations(),lines=Array.from(document.querySelectorAll('.win .applet-waiting'));
    const rows=lines.map(line=>{const win=line.closest('.win'),spin=line.querySelector('.spinner'),r=box(spin),l=box(line),x=(r.left+r.right)/2,y=(r.top+r.bottom)/2,owner=ownerAt(x,y),css=getComputedStyle(spin),ls=getComputedStyle(line),body=win.querySelector(':scope > .win-body'),mount=win.querySelector('[data-applet][data-applet-state="waiting"]'),ms=mount&&getComputedStyle(mount);const lineSamples=[.1,.5,.9].flatMap(dx=>[.1,.5,.9].map(dy=>ownerAt(l.left+dx*l.width,l.top+dy*l.height)));return {key:win.dataset.win,covered:win.hasAttribute('data-dinah-covered'),line:l,body:box(body),mount:box(mount),mountState:mount?.dataset.appletState,mountDisplay:ms?.display,mountVisibility:ms?.visibility,lineVisibility:ls.visibility,lineDisplay:ls.display,lineParent:line.parentElement.className,role:line.getAttribute('role'),title:win.querySelector('.win-title')?.textContent,ariaBusy:win.getAttribute('aria-busy'),visibility:css.visibility,display:css.display,animation:animations.filter(a=>a.effect?.target===spin).map(a=>({name:a.animationName,playState:a.playState})),owner,exposed:owner===win.dataset.win&&css.visibility==='visible',lineSamples,lineExposed:ls.visibility==='visible'&&lineSamples.includes(win.dataset.win),spinnerSize:[spin.offsetWidth,spin.offsetHeight]};});
    return {lines:rows.length,running:rows.filter(r=>r.animation.some(a=>a.playState==='running')).length,paused:rows.filter(r=>r.animation.some(a=>a.playState==='paused')).length,exposed:rows.filter(r=>r.exposed).length,exposedLines:rows.filter(r=>r.lineExposed).length,rows};
  }
  function chromeState(){
    const nodes=Array.from(document.querySelectorAll('[data-dock-key],.win-bar [data-win-tab],.win-bar [data-win-stack],.win-bar [data-win-pin],.win-bar .status-item'));
    return nodes.map(el=>{const r=box(el),css=getComputedStyle(el);return {key:el.getAttribute('data-dock-key')||el.getAttribute('data-win-tab')||el.getAttribute('data-win-stack')||el.getAttribute('data-win-pin')||el.id||null,box:r,text:el.textContent.replace(/\s+/g,' ').trim(),label:el.getAttribute('aria-label'),state:el.getAttribute('data-win-state'),count:el.querySelector('.win-item-count')?.textContent||null,shown:r.width>0&&r.height>0&&css.visibility==='visible'&&css.display!=='none',stateBox:box(el.querySelector('.win-item-state')||el.querySelector('.win-state'))};}).filter(x=>x.shown&&(x.box.top<105||x.box.bottom>innerHeight-65));
  }
  function viewState(){
    const front=document.querySelector('[data-win="'+cfg.front+'"]'),activity=front?.querySelector('[data-view-id="activity"]'),rail=document.querySelector('[data-win="needs-you"]'),body=rail?.querySelector(':scope > .win-body');
    const needle='Invented ticking-work control.';let local=null;const locals=[];
    if(activity){const walk=document.createTreeWalker(activity,NodeFilter.SHOW_TEXT);let node;while(node=walk.nextNode()){
      const idx=node.textContent.indexOf(needle);if(idx<0)continue;const range=document.createRange();range.setStart(node,idx);range.setEnd(node,idx+needle.length);const r=range.getBoundingClientRect(),clip=activity.getBoundingClientRect(),style=getComputedStyle(node.parentElement),cx=(r.left+r.right)/2,cy=(r.top+r.bottom)/2;
      local={text:needle,box:{left:r.left,top:r.top,right:r.right,bottom:r.bottom,width:r.width,height:r.height},scrollClip:box(activity),owner:ownerAt(cx,cy),visibility:style.visibility,inside:r.width>0&&r.height>0&&r.left>=clip.left&&r.top>=clip.top&&r.right<=clip.right&&r.bottom<=clip.bottom&&r.left>=0&&r.top>=0&&r.right<=innerWidth&&r.bottom<=innerHeight,scrollTop:activity.scrollTop,scrollHeight:activity.scrollHeight};locals.push(local);}}
    local=locals.filter(r=>r.inside&&r.owner===cfg.front&&r.visibility==='visible').at(-1)||locals.at(-1)||null;
    return {front:{title:front?.querySelector('.win-title')?.textContent,body:box(front?.querySelector(':scope > .win-body')),activity:box(activity),length:activity?.textContent.length??0,unique:activity?.textContent.includes('[fixture-37 /')??false},rail:{body:box(body),title:rail?.querySelector('.win-title')?.textContent,length:body?.textContent.length??0,shown:body?getComputedStyle(body).visibility:null},chrome:cfg.cycle?chromeState():[],local,localCount:locals.length,localRanges:locals,frontState:front?.dataset.winState||null,workHeadings:front?Array.from(front.querySelectorAll('.work-title')).map(e=>e.textContent):[],tool:activity?Array.from(activity.querySelectorAll('.tool-row')).filter(r=>r.querySelector('.tool-title')?.textContent.includes('Invented held tool')).map(r=>({title:r.querySelector('.tool-title')?.textContent,badge:r.querySelector('.badge')?.textContent,retainedStatus:r._tool?.status||null,detail:r.querySelector('.tool-outcome')?.textContent,seq:r.dataset.foundationSeq||null})):[],exec:window.dinahChatState?.read({sessionId:'fixture-37'})?.exec||null,deliveries:cfg.splitGate?window.__visualProbe.recentDeliveries():[]};
  }
  const mark=(kind,x={})=>window.__visualProbe?.mark('presentation-'+kind,x);
  const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
  function topology(){
    const s=window.pudlWindows?.state?.();if(!s)return null;
    return {open:s.open,top:s.top,zOrder:s.zOrder,place:Object.fromEntries(cfg.keys.map(k=>[k,s.place[k]])),count:document.querySelectorAll('[data-win-layer] > .win').length,instances:document.querySelectorAll('.chat-instance').length,rows:document.querySelectorAll('.activity-row').length,tools:document.querySelectorAll('.tool-row').length,elements:document.querySelectorAll('*').length,started:cfg.keys.filter(k=>window.pudlApplets.started(k)),covered:cfg.keys.filter(k=>document.querySelector('[data-win="'+k+'"]')?.hasAttribute('data-dinah-covered'))};
  }
  function state(){return {phase,at:performance.now(),origin:performance.timeOrigin,coverHidden:document.getElementById('start-screen')?.hidden??null,viewport:{width:innerWidth,height:innerHeight,dpr:devicePixelRatio},topology:topology(),views:viewState(),stack:installed?window.__stackProbe.snapshot():null,changed};}
  async function until(fn,description,ms=12000){
    const end=performance.now()+ms;
    while(performance.now()<end){if(fn())return;await new Promise(resolve=>requestAnimationFrame(resolve))}
    throw Error('Timed out waiting for '+description);
  }
  async function settle(){
    await until(()=>cfg.keys.every(k=>!!document.querySelector('[data-win="'+k+'"]')),'all fixture windows');
    const front=document.querySelector('[data-win="'+cfg.front+'"]');
    await until(()=>front?.querySelector('.chat-instance [data-view-id="activity"]')?.textContent.includes('[fixture-37 /'), 'foreground saved history');
    await window.dinahCommands.idle();await window.dinahRender.idle();
  }
  let cycleGate=null;
  async function awaitCycleGate(name){
    phase='cycle-'+name;mark('cycle-gate-request',state());
    const pending=new Promise(resolve=>{cycleGate={name,resolve}});
    await window.go.main.App.ReportNativeStartup({visualGate:{phase:name,at:performance.now(),timeOrigin:performance.timeOrigin}});
    await Promise.race([pending,delay(30000).then(()=>{throw Error('Readable native page gate not released: '+name)})]);
    mark('cycle-gate-released',state());
  }
  const execState=()=>window.dinahChatState.read({sessionId:'fixture-37'})?.exec?.state||null;
  async function runCycle(){
    mark('parked-before',parked());mark('before',state());
    await until(()=>execState()==='idle','initial real session idle',15000);
    const app=window.go.main.App;
    for(let n=1;n<=2;n++){
      await awaitCycleGate('quiet'+n);mark('cycle-quiet-start',{n,state:state()});await delay(8000);mark('cycle-quiet-end',{n,state:state()});
      phase='cycle-work'+n;mark('cycle-work-request',{n,state:state()});
      if(n===1)await app.OpenSessionAt(cfg.workspace,'fixture-37');
      await app.Send('fixture-37','Invented local presentation cycle '+n,null,[]);
      await until(()=>execState()==='working'&&viewState().localCount>=n,'working and actual peer text '+n,18000);mark('cycle-work-active',{n,state:state()});
      await until(()=>execState()==='idle','actual peer cycle ended '+n,28000);await window.dinahCommands.idle();await window.dinahRender.idle();mark('cycle-work-ended',{n,state:state()});
    }
    phase='cycle-complete';mark('cycle-complete',state());
  }
  async function start(){
    if(started)return;started=true;
    try{
      if(cfg.construction==='post'){
        phase='construct';mark('construct',{targetCount:cfg.keys.length});
        history.replaceState(history.state,'',location.pathname+cfg.layout+location.hash);
        window.dispatchEvent(new PopStateEvent('popstate'));
      }
      await settle();
      if(cfg.cycle){await runCycle();return;}
      if(cfg.mountAll){
        phase='mount';const before=topology(),geometryBefore=window.__stackProbe.snapshot().windows;mark('mount-before',{topology:before,geometry:geometryBefore});
        await Promise.race([Promise.all(cfg.keys.map(k=>window.dinahWorkbench.ready(k))),delay(25000).then(()=>{throw Error('Mount all timeout')})]);
        await settle();await delay(1500);
        const after=topology(),geometryAfter=window.__stackProbe.snapshot().windows;
        mark('mount-after',{topology:after,geometry:geometryAfter,geometryUnchanged:JSON.stringify(geometryBefore.map(({covered,...x})=>x))===JSON.stringify(geometryAfter.map(({covered,...x})=>x))});
        if(cfg.coverageMode==='cold'){
          window.__presentationFixture.coverageOverride=new Map(cfg.keys.map(k=>[k,before.covered.includes(k)]));
          window.dinahCovered.update();await delay(1500);await window.dinahRender.idle();
          mark('coverage-override',{topology:topology(),geometry:window.__stackProbe.snapshot().windows});
        }

      }
      if(cfg.geometryMode){
        phase='geometry-initial';const initial=window.__parkGeometryProbe.state();mark('geometry-initial',initial);await delay(3000);
        phase='geometry-apply';const receipt=window.__parkGeometryProbe.apply();window.dinahCovered.update();await delay(1200);await window.dinahCommands.idle();await window.dinahRender.idle();
        const post=window.__parkGeometryProbe.state(),comparison=window.__parkGeometryProbe.compare(receipt.before,post);
        mark('geometry-applied',{before:receipt.before,after:post,comparison});
      }
      phase='before';mark('parked-before',parked());mark('before',state());await delay(3000);
      const receipt=window.__stackProbe.install(cfg.keys);installed=true;phase='markers';mark('installed',{geometryUnchanged:receipt.geometryUnchanged,before:receipt.before,after:receipt.after,eligible:receipt.snapshot.marks.filter(m=>m.eligible).length});await delay(4000);
      const now=window.__stackProbe.snapshot(),target=now.marks.find(m=>m.eligible&&m.key===cfg.front&&m.name==='body-near')||now.marks.find(m=>m.eligible&&m.key===cfg.front)||now.marks.find(m=>m.eligible);
      if(!target)throw Error('No eligible visible marker');
      changed={key:target.key,name:target.name,priorColor:target.color,priorGlyph:target.glyph,box:target.box};
      window.__stackProbe.change(target.key,target.name);phase='changed';mark('changed',{target:changed,state:state()});await delay(4000);
      window.__stackProbe.remove();installed=false;phase='removed';mark('removed',state());await delay(3000);
      mark('parked-after',parked());
      if(cfg.localUpdate){
        phase='local-update';mark('local-start',state());const app=window.go.main.App;
        const opened=await app.OpenSessionAt(cfg.workspace,'fixture-37');mark('local-open',{open:!!opened?.open});
        await app.Send('fixture-37','Invented local presentation control',null,[]);
        mark('local-send-return');
        await until(()=>document.querySelector('[data-win="'+cfg.front+'"] [data-view-id="activity"]')?.textContent.includes('Invented ticking-work control.'),'genuine local peer marker',18000);
        await window.dinahCommands.idle();await window.dinahRender.idle();mark('local-consumed',state());await delay(5000);
      }
      if(cfg.geometryMode){phase='geometry-revert';const receipt=window.__parkGeometryProbe.revert();window.dinahCovered.update();await delay(1200);mark('geometry-reverted',{before:receipt.before,after:window.__parkGeometryProbe.state(),comparison:window.__parkGeometryProbe.compare(receipt.before,window.__parkGeometryProbe.state())});await delay(4000);}
      phase='complete';mark('complete',state());
    }catch(e){phase='error';mark('error',{message:String(e?.message||e).slice(0,300),state:state()})}
  }
  window.__presentationFixture={start,captureSnapshot:state,releaseCycle(name){if(cycleGate?.name===name){const p=cycleGate;cycleGate=null;p.resolve()}}};
})();
