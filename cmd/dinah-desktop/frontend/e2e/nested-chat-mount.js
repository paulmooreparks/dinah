// A parked saved-chat mount must not replace its window's geometry. The
// first lower chat's exposure notification is temporarily held to inspect
// the actual waiting status; a second chat tests natural passive exposure.
// The remaining checks use invented saved history and actual input/resize.
const fs=require('node:fs'),path=require('node:path');
const {launch}=require('./lib/page');
const out=process.argv[3] || path.join(require('node:os').tmpdir(),'dinah-nested-chat-mount');
fs.mkdirSync(out,{recursive:true});
const ids=['held-chat','natural-chat','front-chat'];
const keys=ids.map(id=>'item-'+Buffer.from(JSON.stringify(['chat-session','C:/Fixture',id])).toString('base64url'));
const query=new URLSearchParams({open:['workspace','bus',...keys].join(','),top:keys[2],'z.order':keys.join(',')});
query.set('p.workspace','dock-left:0.06,0.05,0.55,0.75,0.20'); query.set('p.bus','dock-right:0.06,0.05,0.55,0.75,0.20');
const initial=['0.30,0.22,0.25,0.30','0.49,0.37,0.22,0.24','0.23,0.12,0.65,0.70'];
keys.forEach((k,i)=>query.set('p.'+k,'floating:'+initial[i]));
(async()=>{
 const t=await launch({viewport:{width:1600,height:1000},args:{ids,keys,layout:'?'+query.toString()},app:({ids,layout})=>{
  window.__reads=[];window.__opens=[];window.__releaseHistory={};window.__historyGate=new Set();
  const opened=new Set();
  const messages=id=>Array.from({length:40},(_,i)=>({role:i%2?'agent':'you',text:'Invented '+id+' row '+i+'. '+'Words of the fixture answer.\n\n'.repeat(3)}));
  return {ReadUIState:async()=>({version:1,values:{'dinah-workbench-layout':layout}}),
   Sessions:async()=>ids.map(sessionId=>({sessionId,title:sessionId,cwd:'C:/Fixture',provider:'codex',open:false,working:false,queued:[]})),
   StartupChatWork:async()=>[],ResolveSessionContinuation:async id=>id,
   SavedConversation:async id=>{__reads.push({id,at:performance.now()});if(__historyGate.has(id))await new Promise(r=>__releaseHistory[id]=r);return {available:true,complete:true,streamGen:opened.has(id)?'quality-'+id:undefined,streamThrough:0,messages:messages(id)}},
   OpenSessionAt:async(cwd,sessionId)=>{__opens.push({sessionId,at:performance.now()});opened.add(sessionId);return {sessionId,cwd,provider:'codex',open:true,resumed:true,streamGen:'quality-'+sessionId,streamHead:0}},
   ChatEvents:async(id,gen)=>({gen,head:0,events:[],truncated:false,reset:false})
  };
 },init:({keys})=>{
  window.__trace=[];window.__holdExposure=false;
  window.__snapshot=key=>{
   const w=document.querySelector('[data-win="'+key+'"]'),b=w?.querySelector(':scope > .win-body'),r=w?.querySelector('[data-applet="dinah-chat-session"]'),l=w?.querySelector('.applet-waiting'),prompt=w?.querySelector('[data-view-id="prompt"]');
   const box=e=>{if(!e)return null;const q=e.getBoundingClientRect();return [q.x,q.y,q.width,q.height]};
   const css=e=>e?{display:getComputedStyle(e).display,visibility:getComputedStyle(e).visibility}:null;
   const hit=e=>{if(!e)return false;const a=e.getBoundingClientRect();for(let yy=a.top+3;yy<a.bottom;yy+=8)for(let xx=a.left+3;xx<a.right;xx+=8){const p=document.elementFromPoint(xx,yy);if(p&&(p===e||e.contains(p)))return true}return false};
   return {at:performance.now(),key,covered:w?.hasAttribute('data-dinah-covered'),busy:w?.getAttribute('aria-busy'),title:w?.querySelector('.win-title')?.textContent,body:box(b),bodyClient:b?[b.clientLeft,b.clientTop,b.clientWidth,b.clientHeight]:null,bodyCSS:css(b),mount:box(r),mountCSS:css(r),nested:!!(b&&r&&b!==r&&b.contains(r)),state:r?.dataset.appletState,line:box(l),lineCSS:css(l),lineInBody:!!(b&&l&&b.contains(l)),lineRole:l?.getAttribute('role'),lineText:l?.textContent?.trim(),lineHit:hit(l),instance:!!w?.querySelector('.chat-instance'),prompt:!!prompt,reads:window.__reads?.map(x=>x.id),opens:window.__opens?.map(x=>x.sessionId)};
  };
  for(const name of ['pudl:window-seen','pudl:window-visibility','pudl:applet-start'])document.addEventListener(name,e=>{
   const key=e.detail?.key||e.target?.closest?.('[data-win]')?.dataset?.win;
   if(!keys.includes(key))return;
   const x=__snapshot(key);try{__trace.push({name,reason:e.detail?.reason,...x})}catch{}
   if(__holdExposure&&key===keys[0]&&name!=='pudl:applet-start')e.stopImmediatePropagation();
  },true);
 }});
 const p=t.page,check=(label,pass,detail)=>{t.ok(label,!!pass,detail===undefined?'':JSON.stringify(detail));};
 const loc=k=>p.locator('[data-win="'+k+'"]'),snap=k=>p.evaluate(k=>__snapshot(k),k),shots=[],scrolls=[];
 async function save(label,k){const s=await snap(k);shots.push({label,...s});return s}
 async function place(places){await p.evaluate(places=>{const q=new URLSearchParams(location.search);for(const [k,v] of Object.entries(places))q.set('p.'+k,'floating:'+v);history.replaceState(history.state,'',location.pathname+'?'+q.toString()+location.hash);window.dispatchEvent(new PopStateEvent('popstate'))},places);await t.settled()}
 try{
  await loc(keys[2]).locator('.activity-row').filter({hasText:'Invented front-chat row 39'}).waitFor({state:'visible'});
  await save('first settled held state',keys[0]);await save('first settled natural state',keys[1]);
  await p.waitForFunction(keys=>keys.slice(0,2).every(k=>document.querySelector('[data-win="'+k+'"] [data-applet-state="waiting"]')),keys);
  const parked=await save('wholly covered parked',keys[0]),natural=await save('natural parked',keys[1]);await p.evaluate(()=>__historyGate.add('held-chat'));
  check('wholly covered history untouched before exposure',!parked.reads.includes(ids[0])&&!natural.reads.includes(ids[1]),{parked,natural});
  check('waiting line has status role and window aria-busy',parked.lineRole==='status'&&parked.busy==='true',parked);check('waiting mount is display:none',parked.mountCSS.display==='none',parked);
  {
   check('parked mount is separate, permanent body keeps layout',parked.nested&&parked.bodyCSS.display!=='none'&&parked.bodyCSS.visibility==='visible'&&parked.body[2]>0&&parked.body[3]>0,parked);
   check('waiting status belongs to body and is hidden while wholly covered',parked.lineInBody&&parked.covered&&parked.lineCSS.visibility==='hidden'&&!parked.lineHit,parked);
  }
  // The first exposure's event is held for this one chat only so a real parked
  // loading line can be examined while partially exposed before starting it.
  // The second chat exercises the ordinary passive exposure path without a hold.
  await p.evaluate(()=>{__holdExposure=true});
  await place({[keys[2]]:'0.48,0.12,0.47,0.70'});
  const exposed=await save('partially exposed held loading line',keys[0]);
  check('partially exposed lower window has potential visible content',await p.evaluate(k=>pudlWindows.visibility(k).ready&&pudlWindows.visibility(k).visible,keys[0]),exposed);
  check('held exposure has no history read and keeps mount waiting',exposed.state==='waiting'&&!exposed.reads.includes(ids[0]),exposed);
  check('role=status loading line is visible/hit-testable inside stable body during held exposure',exposed.nested&&exposed.lineInBody&&exposed.lineRole==='status'&&exposed.lineCSS.visibility==='visible'&&exposed.lineHit&&exposed.mountCSS.display==='none'&&!exposed.covered&&exposed.body[2]>0&&exposed.body[3]>0,exposed);
  await t.shot('held-exposed-loading');
  await p.evaluate(k=>{__holdExposure=false;pudlApplets.start(k).catch(e=>__trace.push({error:String(e)}))},keys[0]);
  await p.waitForFunction(()=>typeof __releaseHistory['held-chat']==='function');
  const loading=await save('actual start held history read',keys[0]);
  check('actual start reads history, removes waiting line and preserves running applet readiness semantics',loading.reads.includes(ids[0])&&!loading.line&&loading.state==='running'&&loading.busy===null&&loading.title===parked.title,loading);
  await p.evaluate(()=>{__historyGate.delete('held-chat');__releaseHistory['held-chat']()});
  await loc(keys[0]).locator('.activity-row').filter({hasText:'Invented held-chat row 39'}).waitFor({state:'visible'});
  await p.waitForFunction(k=>pudlApplets.started(k)&&!document.querySelector('[data-win="'+k+'"]').hasAttribute('aria-busy'),keys[0]);
  const ready=await save('held chat ready and scrollable',keys[0]);
  check('completed start retains same host body and clears busy',ready.instance&&ready.prompt&&!ready.line&&ready.busy===null&&(ready.nested&&ready.body.every((v,i)=>Math.abs(v-parked.body[i])<1)&&ready.mount.every((v,i)=>Math.abs(v-[ready.body[0]+ready.bodyClient[0],ready.body[1]+ready.bodyClient[1],ready.bodyClient[2],ready.bodyClient[3]][i])<1)&&ready.title===parked.title),ready);
  // Passive exposure of the second chat must start naturally, no host start.
  await place({[keys[2]]:'0.08,0.12,0.36,0.70'});
  await loc(keys[1]).locator('.activity-row').filter({hasText:'Invented natural-chat row 39'}).waitFor({state:'visible'});
  const passive=await save('natural exposure started',keys[1]);
  check('passive exposure starts previously covered history without a raise',passive.instance&&passive.reads.includes(ids[1])&&await p.evaluate(k=>pudlWindows.state().top!==k,keys[1]),passive);
  check('passive start retains permanent body geometry and clears status',passive.nested&&passive.body.every((v,i)=>Math.abs(v-natural.body[i])<1)&&!passive.line&&passive.busy===null,passive);
  await p.evaluate(k=>pudlWindows.raise(k),keys[0]);
  const prompt=loc(keys[0]).locator('[data-view-id="prompt"]');
  await prompt.click();await p.keyboard.type('Independent nested draft');
  check('real keyboard input reaches only raised chat',await prompt.inputValue()==='Independent nested draft'&&await loc(keys[1]).locator('[data-view-id="prompt"]').inputValue()==='');
  // Give the transcript enough space to hold a real non-bottom reading anchor.
  await place({[keys[0]]:'0.10,0.08,0.62,0.68'});
  await p.evaluate(k=>pudlWindows.raise(k),keys[0]);
  const activity=loc(keys[0]).locator('[data-view-id="activity"]');
  const readScroll=async label=>{const q=await p.evaluate(k=>{const w=document.querySelector('[data-win="'+k+'"]'),b=w.querySelector(':scope > .win-body'),m=w.querySelector('.dinah-applet'),l=w.querySelector('[data-view-id="activity"]'),row=[...l.querySelectorAll('.activity-row')].find(r=>r.textContent.includes('Invented held-chat row 18.'));
   const g=e=>({client:e.clientHeight,scroll:e.scrollHeight,top:e.scrollTop,overflowY:getComputedStyle(e).overflowY,box:[e.getBoundingClientRect().x,e.getBoundingClientRect().y,e.getBoundingClientRect().width,e.getBoundingClientRect().height]});
   return {at:performance.now(),body:g(b),mount:g(m),activity:g(l),following:l.dataset.following,anchor:row?row.getBoundingClientRect().top-l.getBoundingClientRect().top:null,focus:document.activeElement===w.querySelector('[data-view-id="prompt"]')};
  },keys[0]);scrolls.push({label,...q});return q};
  await readScroll('expanded geometry prior to anchor');
  await p.waitForFunction(k=>{const a=document.querySelector('[data-win="'+k+'"] [data-view-id="activity"]');return a&&a.clientHeight>100&&a.scrollHeight>a.clientHeight+200},keys[0],{timeout:5000});
  await activity.focus();await p.keyboard.press('Control+Home');
  await activity.evaluate(l=>{const row=[...l.querySelectorAll('.activity-row')].find(r=>r.textContent.includes('Invented held-chat row 18.'));l.scrollTop+=row.getBoundingClientRect().top-l.getBoundingClientRect().top-55});
  await p.waitForFunction(k=>document.querySelector('[data-win="'+k+'"] [data-view-id="activity"]').dataset.following==='false',keys[0],{timeout:5000});
  await prompt.click();const before=await readScroll('before actual resize');
  check('one scroll owner: transcript overflows, permanent body and nested mount do not scroll',before.activity.scroll>before.activity.client&&['auto','scroll'].includes(before.activity.overflowY)&&before.body.overflowY==='hidden'&&before.mount.overflowY==='hidden'&&before.body.scroll<=before.body.client+1&&before.mount.scroll<=before.mount.client+1,before);
  check('reading anchor is visible and not at the bottom',before.anchor>=0&&before.anchor<before.activity.client&&before.activity.top>0&&before.activity.top<before.activity.scroll-before.activity.client-20,before);
  const b1=await loc(keys[0]).boundingBox(),sx=b1.x+b1.width-2,sy=b1.y+b1.height-2;
  await p.mouse.move(sx,sy);await p.mouse.down();await p.mouse.move(sx,sy+66,{steps:9});await p.mouse.up();await t.settled();
  const b2=await loc(keys[0]).boundingBox(),after=await readScroll('after actual resize');
  check('pointer resize changes height without width and preserves transcript reading anchor',b2.height-b1.height>45&&Math.abs(b2.width-b1.width)<2&&Math.abs(after.anchor-before.anchor)<2&&Math.abs(after.activity.top-before.activity.top)<2,{b1,b2,before,after});
  await prompt.click();await place({[keys[2]]:'0.02,0.02,0.94,0.93'});await p.evaluate(k=>pudlWindows.raise(k),keys[2]);await t.settled();
  const hidden=await snap(keys[0]);check('resized saved chat becomes wholly covered without losing its body',hidden.covered&&hidden.nested&&hidden.bodyCSS.visibility==='visible'&&hidden.body[3]>0,hidden);
  const coveredScroll=await readScroll('while covered');
  await p.evaluate(k=>pudlWindows.raise(k),keys[0]);await t.settled();const revealed=await readScroll('revealed');
  check('cover and reveal retain scrollTop, row anchor and keyboard focus',Math.abs(coveredScroll.activity.top-after.activity.top)<2&&Math.abs(revealed.activity.top-after.activity.top)<2&&Math.abs(revealed.anchor-after.anchor)<2&&revealed.focus,{after,coveredScroll,revealed});
  await p.keyboard.press('End');await p.keyboard.type(' retained');
  check('keyboard resumes the retained draft without a click',await prompt.inputValue()==='Independent nested draft retained'&&await loc(keys[1]).locator('[data-view-id="prompt"]').inputValue()==='');
  await t.shot('nested-ready');
 }catch(e){fs.writeFileSync(path.join(out,'failure.json'),JSON.stringify({error:String(e),stack:e.stack,shots,scrolls,trace:await p.evaluate(()=>__trace).catch(()=>[]),reads:await p.evaluate(()=>__reads).catch(()=>[])},null,2));throw e}
 finally{try{fs.writeFileSync(path.join(out,'nested-receipt.json'),JSON.stringify({keys,shots,scrolls,trace:await p.evaluate(()=>__trace).catch(()=>[]),reads:await p.evaluate(()=>__reads).catch(()=>[]),opens:await p.evaluate(()=>__opens).catch(()=>[])},null,2))}finally{await t.close()}}
})().catch(e=>{console.error(e);process.exitCode=1});
