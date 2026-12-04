const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const {chromium}=require('playwright-core');
(async()=>{
 const browser=await chromium.launch({executablePath:'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',headless:true});
 try{
 const p=await browser.newPage();await p.setContent('<textarea id="box">Unsent draft</textarea>');
 await p.addScriptTag({path:path.join(process.cwd(),'cmd/dinah-desktop/frontend/composer.js')});
 await p.evaluate(()=>{
  const box=document.getElementById('box');let chat='one';const held=new Map();let hold=false;
  const text=n=>n===70?'Unicode α😀\n'.repeat(9000):'Prompt '+n;
  const calls=[];const h=dinahComposer.remoteHistory({chat:()=>chat,read:()=>box.value,write:v=>{box.value=v;},error:e=>calls.push({error:String(e)}),references:async(id,cursor,newer)=>{
   calls.push({cursor,newer});const seq=Number(cursor||'999');return Array.from({length:70},(_,i)=>i+1).filter(n=>newer?n>seq:n<seq).sort((a,b)=>newer?a-b:b-a).slice(0,32).map(n=>({seq:String(n),bytes:String(new TextEncoder().encode(text(n)).length)}));
  },range:async(id,source,offset)=>{
   const body=text(Number(source)),at=Number(offset),part={text:body.slice(at,at+32000),next:String(Math.min(body.length,at+32000)),done:at+32000>=body.length};
   if(hold)await new Promise(resolve=>held.set(source+':'+offset,resolve));return part;
  }});
  window.test={box,h,calls,text,held,setHold:v=>hold=v,setChat:v=>chat=v};
  window.key=key=>{box.setSelectionRange(key==='ArrowUp'?0:box.value.length,key==='ArrowUp'?0:box.value.length);h.key({key,preventDefault(){}},box);};
 });
 await p.evaluate(()=>test.h.load());await p.evaluate(()=>key('ArrowUp'));
 await p.waitForFunction(()=>test.box.value===test.text(70));
 assert.equal(await p.evaluate(()=>test.h.draft(test.box.value)),'Unsent draft');
 for(let n=69;n>=35;n--){await p.evaluate(()=>key('ArrowUp'));await p.waitForFunction(n=>test.box.value===test.text(n),n);}
 assert.ok(await p.evaluate(()=>test.calls.some(c=>c.cursor==='39'&&!c.newer)));
 for(let n=36;n<=70;n++){await p.evaluate(()=>key('ArrowDown'));await p.waitForFunction(n=>test.box.value===test.text(n),n);}
 await p.evaluate(()=>key('ArrowDown'));await p.waitForFunction(()=>test.box.value==='Unsent draft');
 await p.evaluate(()=>{test.setHold(true);key('ArrowUp');key('ArrowUp');});
 await p.waitForFunction(()=>test.held.has('70:0')&&test.held.has('69:0'));
 await p.evaluate(()=>{test.setHold(false);test.held.get('69:0')();});await p.waitForFunction(()=>test.box.value==='Prompt 69');
 await p.evaluate(()=>test.held.get('70:0')());assert.equal(await p.locator('#box').inputValue(),'Prompt 69');
 await p.evaluate(()=>{test.setHold(true);key('ArrowUp');});await p.waitForFunction(()=>test.held.has('68:0'));
 await p.evaluate(()=>{test.box.value='New typing';test.h.input();test.held.get('68:0')();});
 assert.equal(await p.locator('#box').inputValue(),'New typing');
 await p.evaluate(()=>{test.setHold(false);key('ArrowUp');});await p.waitForFunction(()=>test.box.value===test.text(70));
 await p.evaluate(()=>{test.setHold(true);key('ArrowUp');});await p.waitForFunction(()=>test.held.has('69:0'));
 await p.evaluate(()=>{test.setChat('other');test.box.value='Other chat draft';test.held.get('69:0')();});
 assert.equal(await p.locator('#box').inputValue(),'Other chat draft');
 console.log('PASS complete Unicode recall, older-reference pages, draft restoration, reversed replies, typing and chat ownership');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
