const assert=require('node:assert/strict');const {launch}=require('./lib/page');
(async()=>{
 const t=await launch({app:()=>{
 const info=()=>({sessionId:'lead',title:'Invented team lead',provider:'codex',cwd:'C:/Fixture',open:true,working:true,queued:[]});
 return {Sessions:async()=>[info()],FoundationChat:async()=>({id:'lead',workspace:'C:/Fixture',title:'Invented team lead',provider:'codex'}),ChatLead:async()=>null,
 Team:async()=>({lead:{chat:'lead',bus:'lead',title:'Invented team lead'},group:'team-room',members:[],stateGen:'fixture',stateVer:1}),
 ReadChatDisplayPrompts:async()=>[],ReadChatDisplay:async()=>({available:true,complete:true,messages:[{foundation:true,seq:'1',role:'delivered',text:'Invented folded team message',delivered:{id:31,room:'team-room',roomTitle:'Invented team',from:'Invented member'}},{foundation:true,seq:'2',role:'agent',provider:'codex',text:'Visible response '+(window.__phase||0)}]})};
 }});
 const p=t.page;
 try{
 await p.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'lead'}));await p.locator('.win[data-chat-current] .team-traffic-fold').waitFor();
 await p.evaluate(()=>{window.__exposed=[];window.__swaps=0;const host=document.querySelector('.win[data-chat-current] [data-view-id="logs"]');window.__observer=new MutationObserver(records=>{for(const record of records)for(const log of record.addedNodes){if(log.nodeType!==1||!log.classList.contains('run-log'))continue;__swaps++;for(const row of log.children){if(row._delivered&&row._delivered.room==='team-room'&&getComputedStyle(row).display!=='none'&&getComputedStyle(row).visibility==='visible')__exposed.push(row.textContent);}}});__observer.observe(host,{childList:true});});
 const anchor=p.locator('.win[data-chat-current] .msg-row').filter({hasText:'Visible response'});
 const before=await anchor.evaluate(el=>el.getBoundingClientRect().top);
 for(let i=1;i<=4;i++){
 await p.evaluate(i=>{__phase=i;__emit('agent:update',{sessionId:'lead',update:{sessionUpdate:'foundation_changed'}});},i);
 await p.waitForFunction(i=>__swaps>=i,i);await t.settled();
 assert.ok(Math.abs(await anchor.evaluate(el=>el.getBoundingClientRect().top)-before)<1,"team folding moved the visible response");
 }
 assert.deepEqual(await p.evaluate(()=>__exposed),[],'a replaced history exposed unfolded team cards before the next paint');
 t.ok('bounded display replacements fold team traffic before exposure',true);await t.shot('foundation-team-refresh');
 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
