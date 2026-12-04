const assert=require('node:assert/strict');const {launch}=require('./lib/page');const {choose}=require('./lib/commands');
(async()=>{
 const t=await launch({state:{defaultProvider:'codex',pinned:['other']},app:()=>{
 const info=()=>({sessionId:'reopen',provider:'codex',cwd:'C:/Fixture',title:'Invented reopen',open:true,working:false,queued:[]});
 return {Sessions:async()=>[info()],FoundationChat:async()=>({id:'reopen',workspace:'C:/Fixture',provider:'codex',title:'Invented reopen',activeSessionId:window.__reopened?'after':'before'}),ReadChatDisplay:async()=>({available:true,complete:true,messages:[]}),ReadChatDisplayPrompts:async()=>[],
 SessionOptions:async()=>[{id:'model',category:'model',type:'select',currentValue:window.__reopened?'other':'initial',options:[{value:'initial',name:'Initial Model'},{value:'other',name:'Other Model'}]}],SessionOptionNeedsReopen:async()=>true,
 ReopenSessionWith:async(...args)=>{window.__reopenArgs=args;window.__reopened=true;return info();},SetSessionOption:async()=>{throw Error('This setting must reopen the attachment');}
 };
 }});
 try{const p=t.page;await p.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'reopen'}));const win=p.locator('.win[data-chat-current]');await win.locator('[data-command="model"]:not([hidden])').waitFor({state:'attached'});
 await choose(p,win,'model','Other Model');await p.waitForFunction(()=>!!window.__reopened);await win.locator('[data-command="model"] .toolbar-words').filter({hasText:'Other Model'}).waitFor({state:'attached'});
 assert.deepEqual(await p.evaluate(()=>__reopenArgs),['C:/Fixture','reopen','model','other']);t.ok('a reopen-required model choice reaches the host and refreshes the same chat',true);
 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
