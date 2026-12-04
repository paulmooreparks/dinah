const assert=require('node:assert/strict'),{launch}=require('./lib/page');
(async()=>{
const t=await launch({app:()=>({Sessions:async()=>[{sessionId:'empty',provider:'codex',cwd:'C:/Fixture',open:true}],FoundationChat:async()=>({id:'empty',provider:'codex',workspace:'C:/Fixture',title:'Invented filtered handoff'}),ReadChatDisplayPrompts:async()=>[],ReadChatDisplay:async()=>({available:true,complete:true,messages:[{foundation:true,seq:'1',role:'you',text:'',messageComplete:true},{foundation:true,seq:'2',role:'agent',text:'',messageComplete:false},{foundation:true,seq:'3',role:'thought',text:''},{foundation:true,seq:'4',role:'agent',provider:'codex',text:'Visible invented answer',messageComplete:true}]})})});
const p=t.page;const open=()=>p.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'empty'}));
async function verify(){await p.locator('.win[data-chat-current] .msg-row').filter({hasText:'Visible invented answer'}).waitFor();assert.equal(await p.locator('.win[data-chat-current] .activity-row').count(),1);}
try{
 await open();await verify();
 const model=await p.evaluate(()=>{const row={foundation:true,role:'you',text:''};return {empty:dinahChatViewModel.fromSaved([row]).rows().length,picture:dinahChatViewModel.fromSaved([{...row,images:[{mimeType:'image/png',url:'/invented.png'}]}]).rows().length,ranged:dinahChatViewModel.fromSaved([{...row,textSource:{token:'1',offset:'0',bytes:'90000'}}]).rows().length};});assert.deepEqual(model,{empty:0,picture:1,ranged:1});
 const key=await p.locator('.win[data-chat-current]').getAttribute('data-win');await p.evaluate(key=>pudlWindows.close(key),key);await open();await verify();await p.reload();await t.waitReady();await open();await verify();t.ok('filtered empty handoff cards stay absent while picture-only and ranged messages remain available',true);await t.shot('foundation-empty-messages');
}finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
