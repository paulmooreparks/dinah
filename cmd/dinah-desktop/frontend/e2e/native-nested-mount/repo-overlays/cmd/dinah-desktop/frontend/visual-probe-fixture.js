(function(){
  'use strict';
  const traceOn=window.__visualProbeMode==='on';
  const telemetry={timeOrigin:performance.timeOrigin,traceOn,marks:[],frames:[],snapshots:[],longTasks:[],pudl:[],pudlDropped:0,pudlInputCount:0,pudlSequenceGaps:0,pudlLastSeq:0,pudlAggregated:[],pudlAggregateOverflow:0,overflow:false};
  const pudlBuckets=new Map();
  if(traceOn)window.__pudlTraceSink=row=>{
    telemetry.pudlInputCount++;if(row.seq!==telemetry.pudlLastSeq+1)telemetry.pudlSequenceGaps++;
    telemetry.pudlLastSeq=row.seq;
    const high=['attempt','windowMark','mutation-delivery'].includes(row.kind), rail=['chat-browser','needs-you','bus'].includes(row.ownerKey);
    if(high){
      const bin=Math.floor(row.t/50)*50,name=row.data?.name||'',same=row.data?.same??null;
      const key=JSON.stringify([bin,row.kind,name,same,rail?row.ownerKey:'other']);
      let b=pudlBuckets.get(key);
      if(!b){if(pudlBuckets.size>=25000){telemetry.pudlAggregateOverflow++;return}b={bin,kind:row.kind,name,same,owner:rail?row.ownerKey:'other',count:0,firstSeq:row.seq,lastSeq:row.seq,firstAt:row.t,lastAt:row.t,example:row.data};pudlBuckets.set(key,b)}
      b.count++;b.lastSeq=row.seq;b.lastAt=row.t;
      if(!rail)return;
    }
    if(telemetry.pudl.length<50000)telemetry.pudl.push(row);else telemetry.pudlDropped++;
  };
  const ids=new WeakMap();let next=0,frame=0,last=-Infinity,layer=null,layerObserver=null,windowObserver=null,railObserver=null,coverObserver=null;
  const seen=new WeakSet(),railsSeen=new WeakSet();
  const railKeys=new Set(['chat-browser','needs-you','bus']);
  function id(node){if(!node)return null;if(!ids.has(node))ids.set(node,++next);return ids.get(node)}
  function mark(kind,extra={}){if(!traceOn&&kind.startsWith('fe-')&&!(window.__presentationFixtureConfig?.cycle&&['fe-work-clock','fe-work-heading','fe-aggregate'].includes(kind)))return;if(telemetry.marks.length>=30000){telemetry.overflow=true;return}telemetry.marks.push({kind,at:performance.now(),...extra})}
  function box(node){const r=node?.getBoundingClientRect();return r?[r.x,r.y,r.width,r.height]:null}
  function hash(str){let h=2166136261;for(let i=0;i<str.length;i++)h=Math.imul(h^str.charCodeAt(i),16777619);return (h>>>0).toString(16)}
  function nodeState(el){if(!el)return null;const css=getComputedStyle(el);return {id:id(el),connected:el.isConnected,hidden:el.hidden??false,display:css.display,visibility:css.visibility,opacity:css.opacity,box:box(el)}}
  function snapshot(){
    if(!layer)return;
    const wins=Array.from(layer.children).filter(el=>el.classList.contains('win')), rails=wins.filter(el=>railKeys.has(el.dataset.win));
    if(traceOn)window.__pudlSampleAnimations?.();
    const animation=document.getAnimations().map(a=>{const target=a.effect?.target;return {name:a.animationName||a.constructor.name,playState:a.playState,target:id(target),win:target?.closest?.('.win')?.dataset.win||null,tag:target?.tagName||null,classes:String(target?.className||'').slice(0,100)}});
    const front=wins.find(w=>w.dataset.win===window.__visualProbeFrontKey),activity=front?.querySelector('[data-view-id="activity"]'),frontBody=front?.querySelector('.win-body'),frontHead=front?.querySelector('.win-title');
    const frontText=activity?.textContent||'',frontRecord=front?{key:front.dataset.win,window:nodeState(front),body:nodeState(frontBody),activity:nodeState(activity),title:frontHead?.textContent?.slice(0,90)||'',textLength:frontText.length,textHash:hash(frontText.slice(0,8192)),clock:Array.from(front.querySelectorAll('.work-title')).slice(0,20).map(e=>({id:id(e),text:e.textContent,box:box(e)}))}:null;
    telemetry.snapshots.push({at:performance.now(),foreground:frontRecord,cover:document.getElementById('start-screen')?.hidden??null,front:wins.find(w=>w.classList.contains('active'))?.dataset.win||null,windows:wins.length,covered:wins.filter(w=>w.hasAttribute('data-dinah-covered')).length,rails:rails.map(w=>{
      const b=Array.from(w.children).find(el=>el.classList.contains('win-body')),c=b?.firstElementChild,t=b?.textContent||'',head=w.querySelector('.win-title');
      return {key:w.dataset.win,window:nodeState(w),body:nodeState(b),content:nodeState(c),title:head?.textContent?.slice(0,90)||'',class:w.className,covered:w.hasAttribute('data-dinah-covered'),textHash:hash(t.slice(0,4096)),textLength:t.length,badges:b?.querySelectorAll('.notice-chat-state').length||0}
    }),animations:animation});
  }
  function watch(el){
    if(!el?.classList?.contains('win')||seen.has(el))return;
    seen.add(el);windowObserver.observe(el,{attributes:true,attributeOldValue:true,attributeFilter:['class','style','hidden','data-dinah-covered','data-win-edge','data-win-state','data-win-count','data-win-state-label','data-win-progress','data-win-detail','data-win-attention','data-win-glyph']});
    if(railKeys.has(el.dataset.win)&&!railsSeen.has(el)){railsSeen.add(el);railObserver.observe(el,{attributes:true,childList:true,characterData:true,subtree:true})}
  }
  function attach(){
    if(layer)return;
    layer=document.querySelector('[data-win-layer]');if(!layer)return;
    windowObserver=new MutationObserver(records=>{
      const useful=records.map(r=>({key:r.target.dataset.win,attr:r.attributeName,old:String(r.oldValue??'').slice(0,240),value:String(r.target.getAttribute(r.attributeName)??'').slice(0,240)}));
      mark('window-mutation',{count:useful.length,records:useful.slice(0,150),omitted:Math.max(0,useful.length-150)});
    });
    railObserver=new MutationObserver(records=>{
      let child=0,attrs=0,text=0,badge=0,rail=new Set();
      for(const r of records){const el=r.target.nodeType===1?r.target:r.target.parentElement;rail.add(el?.closest('.win')?.dataset.win||'');if(r.type==='childList'){child++;for(const n of [...r.addedNodes,...r.removedNodes])if(n.nodeType===1&&n.matches('.notice-chat-state'))badge++;}else if(r.type==='attributes')attrs++;else text++;}
      mark('rail-mutation',{rails:[...rail],child,attrs,text,badge,targets:records.slice(0,16).map(r=>({id:id(r.target),type:r.type,attr:r.attributeName||null}))});
    });
    for(const el of layer.children)watch(el);
    layerObserver=new MutationObserver(records=>{for(const r of records)for(const el of r.addedNodes)watch(el);mark('layer-mutation',{count:records.length})});
    layerObserver.observe(layer,{childList:true});
    const cover=document.getElementById('start-screen');
    if(cover){coverObserver=new MutationObserver(()=>mark('cover-state',{hidden:cover.hidden}));coverObserver.observe(cover,{attributes:true,attributeFilter:['hidden']})}
    mark('probe-attached',{layer:id(layer)});
  }
  function tick(ts){const at=performance.now();telemetry.frames.push({at,ts});if(!layer)attach();if(at-last>=150){last=at;snapshot()}frame=requestAnimationFrame(tick)}
  const targetIds=['fixture-37','fixture-4'];
  let activityPrepared=false,gate=null,cycleStarted=false;
  function workStates(){return targetIds.map(sessionId=>{const s=window.dinahChatState.read({sessionId});return {sessionId,life:s.life||null,state:s.exec?.state||null,tasks:s.exec?.tasks||0,subagents:s.exec?.subagents||0}})}
  function busy(s){return s.life==='open'&&(s.state==='working'||s.state==='background'||s.tasks>0||s.subagents>0)}
  function quiet(s){return s.life==='open'&&s.state==='idle'&&!busy(s)}
  function waitState(predicate,label,timeout=25000){
    return new Promise((resolve,reject)=>{
      let timer=null;
      function done(){const states=workStates();if(predicate(states)){clearTimeout(timer);document.removeEventListener('dinah:execution-state',done);mark('phase-state',{label,states});resolve(states)}}
      document.addEventListener('dinah:execution-state',done);
      timer=setTimeout(()=>{document.removeEventListener('dinah:execution-state',done);reject(Error('No actual state '+label))},timeout);
      done();
    });
  }
  function pause(ms){return new Promise(resolve=>setTimeout(resolve,ms))}
  async function gatePhase(phase){
    snapshot();
    mark('phase-paint-gate-request',{phase});
    const request={phase,at:performance.now(),timeOrigin:performance.timeOrigin,foreground:telemetry.snapshots.at(-1)?.foreground,states:workStates()};
    await window.go.main.App.ReportNativeStartup({visualGate:request});
    await new Promise(resolve=>{gate={phase,resolve}});
    mark('phase-paint-gate-released',{phase});
  }
  async function turn(n){
    mark('phase-work-request',{n,states:workStates()});
    const app=window.go.main.App;
    await Promise.all(targetIds.map(id=>app.Send(id,'Invented rail tick '+n,null,[])));
    mark('phase-work-send-return',{n});
    await waitState(states=>states.every(busy),'working-'+n,12000);
    mark('phase-work-active',{n,states:workStates()});
    await waitState(states=>states.every(quiet),'idle-'+n,30000);
    mark('phase-work-ended',{n,states:workStates()});
  }
  async function prepareActivity(){
    if(!window.__visualProbeActive||activityPrepared)return;activityPrepared=true;
    try{
      mark('phase-setup-start');
      const app=window.go.main.App,workspace=window.__visualProbeWorkspace;
      await Promise.all(targetIds.map(async sessionId=>{const info=await app.OpenSessionAt(workspace,sessionId);mark('phase-open',{sessionId,open:!!info?.open})}));
      await waitState(states=>states.every(quiet),'setup-idle',20000);
      // Legitimate setup raises the background and then the intended foreground before the measured quiet phase.
      await window.pudlWindows.raise(window.__visualProbeBackgroundKey);
      await window.pudlWindows.raise(window.__visualProbeFrontKey);
      await window.dinahCommands.idle();await window.dinahRender.idle();
      mark('phase-setup-ready');await gatePhase('quiet1');
      cycleStarted=true;mark('phase-quiet-start',{n:1,states:workStates()});await pause(8000);
      mark('phase-quiet-end',{n:1});await turn(1);
      await window.dinahCommands.idle();await window.dinahRender.idle();await gatePhase('quiet2');
      mark('phase-quiet-start',{n:2,states:workStates()});await pause(8000);
      mark('phase-quiet-end',{n:2});await turn(2);mark('phase-cycle-complete');
    }catch(e){mark('phase-error',{message:String(e?.message||e).slice(0,240)})}
  }
  window.__visualProbe={mark,recentDeliveries(){return telemetry.marks.filter(m=>m.kind==='bridge-delivery').slice(-40)},startActivity:prepareActivity,releaseGate(phase){if(gate?.phase===phase){const next=gate;gate=null;next.resolve()}},flush(){
    cancelAnimationFrame(frame);
    for(const o of [layerObserver,windowObserver,railObserver,coverObserver,po])o?.disconnect();
    snapshot();telemetry.pudlAggregated=Array.from(pudlBuckets.values());mark('probe-flush');
    return window.go.main.App.ReportNativeStartup({visualTelemetry:telemetry});
  }};
  let po=null;
  if(PerformanceObserver.supportedEntryTypes.includes('longtask')){po=new PerformanceObserver(list=>telemetry.longTasks.push(...list.getEntries().map(e=>({start:e.startTime,duration:e.duration}))));po.observe({entryTypes:['longtask']})}
  document.addEventListener('pudl:windows-change',e=>mark('windows-change',{top:e.detail?.top||null,count:e.detail?.open?.length??null}));
  document.addEventListener('dinah:execution-state',e=>mark('execution-state',{changed:e.detail?.changed?.length??null,groupsChanged:e.detail?.groupsChanged??null}));
  document.addEventListener('dinah:session-info',()=>mark('session-info'));
  document.addEventListener('dinah:window-uncovered',e=>mark('window-uncovered',{key:e.detail?.window?.dataset.win||null}));
  document.addEventListener('DOMContentLoaded',attach,{once:true});
  mark('probe-init');frame=requestAnimationFrame(tick);
})();
