/* Test-only parked-line geometry intervention. It preserves the actual line,
   spinner and lazy applet, but removes the line from the shell's flex flow. */
(function () {
  'use strict';
  const saved = new Map(), ids = new WeakMap();
  let serial = 0;
  function id(node) { if(!node)return null;if(!ids.has(node))ids.set(node,++serial);return ids.get(node); }
  function rect(node) {
    if(!node)return null;const r=node.getBoundingClientRect();
    return {left:r.left,top:r.top,right:r.right,bottom:r.bottom,width:r.width,height:r.height};
  }
  function style(node) {
    if(!node)return null;const s=getComputedStyle(node);
    const names=['display','position','visibility','opacity','overflow','height','minHeight','maxHeight','width','boxSizing','flex','flexGrow','flexShrink','flexBasis','marginTop','marginBottom','paddingTop','paddingBottom','borderTopWidth','borderBottomWidth','animationName','animationPlayState','transform','pointerEvents'];
    return Object.fromEntries(names.map(name=>[name,s[name]]));
  }
  function describe(node) {
    if(!node)return null;
    return {id:id(node),tag:node.tagName,classes:Array.from(node.classList),box:rect(node),style:style(node),
      attributes:{state:node.getAttribute('data-applet-state'),busy:node.hasAttribute('data-applet-busy'),hidden:node.hidden}};
  }
  function animations(spinner) {
    return spinner ? spinner.getAnimations().map(a=>({id:id(a),name:a.animationName||null,playState:a.playState,currentTime:a.currentTime,target:id(a.effect?.target)})) : [];
  }
  function lines() { return [...document.querySelectorAll('[data-win-layer] > .win > .loading.applet-waiting')]; }
  function state() {
    const all=lines().map(line=>{
      const w=line.parentElement, body=line.nextElementSibling, spin=line.querySelector('.spinner');
      return {key:w.dataset.win,win:describe(w),head:describe(w.querySelector(':scope > .win-head')),line:describe(line),body:describe(body),
        spinner:describe(spin),animations:animations(spin),covered:w.hasAttribute('data-dinah-covered'),children:[...w.children].map(describe)};
    });
    return {at:performance.now(),origin:performance.timeOrigin,parked:all.length,instances:document.querySelectorAll('.chat-instance').length,
      rows:document.querySelectorAll('.activity-row').length,tools:document.querySelectorAll('.tool-row').length,covered:document.querySelectorAll('.win[data-dinah-covered]').length,
      spinnerCount:all.filter(x=>x.spinner).length,animations:all.reduce((n,x)=>n+x.animations.length,0),runningAnimations:all.reduce((n,x)=>n+x.animations.filter(a=>a.playState==='running').length,0),lines:all};
  }
  function compare(before, after) {
    const byId=new Map(after.lines.map(x=>[x.line.id,x]));
    const near=(a,b)=>a&&b&&['left','top','right','bottom','width','height'].every(k=>Math.abs(a[k]-b[k])<0.5);
    const clean=before.lines.map(a=>{
      const b=byId.get(a.line.id); if(!b)return {key:a.key,present:false};
      const delta=b.body.box.top-a.body.box.top;
      return {key:a.key,present:true,lineRectSame:near(a.line.box,b.line.box),spinnerRectSame:near(a.spinner?.box,b.spinner?.box),spinnerCenterSame:!!a.spinner&&!!b.spinner&&Math.abs((a.spinner.box.left+a.spinner.box.right)-(b.spinner.box.left+b.spinner.box.right))<1&&Math.abs((a.spinner.box.top+a.spinner.box.bottom)-(b.spinner.box.top+b.spinner.box.bottom))<1,winRectSame:near(a.win.box,b.win.box),headRectSame:near(a.head.box,b.head.box),
        spinnerSame:a.spinner?.id===b.spinner?.id,animationIDsSame:JSON.stringify(a.animations.map(x=>x.id))===JSON.stringify(b.animations.map(x=>x.id)),animationStatesSame:JSON.stringify(a.animations.map(x=>x.playState))===JSON.stringify(b.animations.map(x=>x.playState)),
        bodyTopShift:delta,coveredBefore:a.covered,coveredAfter:b.covered,
        deltaStrip:{left:Math.max(a.body.box.left,b.body.box.left),right:Math.min(a.body.box.right,b.body.box.right),top:Math.min(a.body.box.top,b.body.box.top),bottom:Math.max(a.body.box.top,b.body.box.top)}};
    });
    return {parkedSame:before.parked===after.parked,mountedSame:before.instances===after.instances&&before.rows===after.rows&&before.tools===after.tools,spinnersSame:before.spinnerCount===after.spinnerCount,animationsSame:before.animations===after.animations&&before.runningAnimations===after.runningAnimations,lines:clean};
  }
  function apply() {
    if(saved.size)throw Error('Geometry control is already applied');
    const before=state(), nodes=lines();
    for(const line of nodes) saved.set(line,{inline:line.getAttribute('style'),box:rect(line)});
    // The line remains in the same shell and retains its DOM and animation.
    // Absolute positioning removes only its flex footprint. Match its old
    // border-box coordinates, measured before changing any of the lines.
    for(const [line,original] of saved){
      Object.assign(line.style,{position:'absolute',left:'0px',top:'0px',right:'auto',bottom:'auto',boxSizing:'border-box',width:original.box.width+'px',height:original.box.height+'px'});
    }
    for(const [line,original] of saved){
      const now=rect(line);line.style.left=(original.box.left-now.left)+'px';line.style.top=(original.box.top-now.top)+'px';
    }
    const after=state();return {before,after,comparison:compare(before,after)};
  }
  function revert() {
    const before=state();
    for(const [line,original] of saved){if(!line.isConnected)continue;if(original.inline===null)line.removeAttribute('style');else line.setAttribute('style',original.inline);}
    saved.clear();const after=state();return {before,after,comparison:compare(before,after)};
  }
  window.__parkGeometryProbe={state,apply,revert,compare};
}());
