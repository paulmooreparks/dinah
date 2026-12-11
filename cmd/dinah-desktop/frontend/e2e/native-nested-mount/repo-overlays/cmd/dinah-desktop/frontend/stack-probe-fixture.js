/* Test-only fixed-geometry paint ownership probe. No product behavior or timers. */
(function () {
  'use strict';
  const marks = new Map();
  const box = element => {
    const r = element.getBoundingClientRect();
    return {left:r.left,top:r.top,right:r.right,bottom:r.bottom,width:r.width,height:r.height};
  };
  const inside = (r,x,y) => x >= r.left && x < r.right && y >= r.top && y < r.bottom;
  const owner = element => element?.closest('.win')?.dataset.win || null;
  function windows() {
    const layer = document.querySelector('[data-win-layer]');
    return layer ? Array.from(layer.children).filter(w=>w.classList.contains('win')) : [];
  }
  function geometry() {
    return windows().map((w,index)=>{
      const style = getComputedStyle(w), body=w.querySelector(':scope > .win-body'), head=w.querySelector(':scope > .win-head');
      return {key:w.dataset.win,index,z:Number(style.zIndex)||0,box:box(w),body:body?box(body):null,head:head?box(head):null,
        shown:!w.hidden&&style.display!=='none'&&style.visibility==='visible'&&Number(style.opacity)>0,covered:w.hasAttribute('data-dinah-covered')};
    });
  }
  function points(samples, facts=geometry()) {
    return samples.map(({x,y,name})=>{
      const stack = facts.filter(w=>w.shown&&inside(w.box,x,y)).sort((a,b)=>b.z-a.z||b.index-a.index).map(w=>w.key);
      const hit = document.elementFromPoint(x,y), observed = [...new Set(document.elementsFromPoint(x,y).map(owner).filter(Boolean))];
      const top = owner(hit);
      return {name,x,y,geometryOwner:stack[0]||null,hitOwner:top,agrees:(stack[0]||null)===top,geometryStack:stack,hitStack:observed,
        hitTag:hit?.tagName||null,hitClass:hit?Array.from(hit.classList).slice(0,8):[]};
    });
  }
  function rgb(n) { return [50+(n%6)*39,55+(Math.floor(n/6)%6)*37,65+(Math.floor(n/36)%6)*31]; }
  function apply(mark) {
    mark.node.style.backgroundColor = 'rgb('+mark.color.join(',')+')';
    mark.node.textContent = mark.glyph;
  }
  function add(w, region, host, index, name, x, y) {
    if (!host || !region) return;
    const regionBox=box(region);
    if(regionBox.width<112||regionBox.height<(name==='title'?28:70)) return;
    const node=document.createElement('span');
    node.setAttribute('aria-hidden','true');
    node.style.cssText='position:absolute;left:0;top:0;width:28px;height:24px;box-sizing:border-box;pointer-events:none;z-index:1;display:grid;place-items:center;font:700 11px/1 monospace;color:white;text-shadow:0 1px 1px black;border:0;padding:0;margin:0;overflow:hidden;';
    const mark={node,key:w.dataset.win,name,region,host,color:rgb(index),glyph:String(index).padStart(2,'0')};
    apply(mark); host.appendChild(node);
    const initial=box(node);
    node.style.left=(x-initial.left)+'px'; node.style.top=(y-initial.top)+'px';
    marks.set(mark.key+'|'+name,mark);
  }
  function install(keys) {
    remove();
    const before=geometry(), selected=keys?new Set(keys):null;
    windows().forEach((w,i)=>{
      if(selected&&!selected.has(w.dataset.win)) return;
      const body=w.querySelector(':scope > .win-body'), head=w.querySelector(':scope > .win-head');
      if(head){const r=box(head);add(w,head,head,i,'title',r.left+72,r.top+3);}
      if(body&&body.firstElementChild){const r=box(body),host=body.firstElementChild;add(w,body,host,i,'body-near',r.left+12,r.top+36);add(w,body,host,i,'body-far',r.right-46,r.bottom-40);}
    });
    const after=geometry();
    return {before,after,geometryUnchanged:JSON.stringify(before)===JSON.stringify(after),snapshot:snapshot()};
  }
  function snapshot() {
    const facts=geometry(), results=[];
    for(const mark of marks.values()){
      if(!mark.node.isConnected) continue;
      const r=box(mark.node), region=box(mark.region), style=getComputedStyle(mark.node), hostBox=box(mark.host);
      const samples=[{name:'upper-left',x:r.left+4,y:r.top+4},{name:'lower-right',x:r.right-4,y:r.bottom-4},{name:'glyph-center',x:(r.left+r.right)/2,y:(r.top+r.bottom)/2}];
      const hits=points(samples,facts);
      const fits=r.width>0&&r.height>0&&inside(region,r.left+1,r.top+1)&&inside(region,r.right-1,r.bottom-1)&&inside(hostBox,r.left+1,r.top+1)&&inside(hostBox,r.right-1,r.bottom-1)&&r.left>=0&&r.top>=0&&r.right<=innerWidth&&r.bottom<=innerHeight;
      results.push({key:mark.key,name:mark.name,box:r,region,hostBox,color:mark.color,glyph:mark.glyph,visible:style.visibility==='visible'&&style.display!=='none'&&Number(style.opacity)>0,fits,hits,
        eligible:fits&&style.visibility==='visible'&&style.display!=='none'&&Number(style.opacity)>0&&hits.every(h=>h.agrees&&h.hitOwner===mark.key)});
    }
    return {at:performance.now(),origin:performance.timeOrigin,viewport:{width:innerWidth,height:innerHeight,dpr:devicePixelRatio},windows:facts,marks:results};
  }
  function change(key,name) {
    const m=marks.get(key+'|'+name); if(!m||!m.node.isConnected) throw Error('Fixture marker is absent');
    m.color=m.color.map(v=>255-v);m.glyph=m.glyph.endsWith('*')?m.glyph.slice(0,-1):m.glyph+'*';apply(m);
    return snapshot();
  }
  function remove() { for(const m of marks.values())m.node.remove();marks.clear(); }
  window.__stackProbe={install,snapshot,points,change,remove};
}());
