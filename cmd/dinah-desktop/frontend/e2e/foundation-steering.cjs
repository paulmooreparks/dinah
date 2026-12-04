const assert=require('node:assert/strict');
const {launch}=require('./lib/page');
(async()=>{
 const t=await launch({app:()=>{
  const info=()=>({sessionId:'steering',cwd:'C:/Fixture',title:'Invented steering',provider:'codex',open:true,working:true,queued:[],chatState:{life:'open',window:true,exec:{state:'working',why:'Turn in progress'}}});
  return {Sessions:async()=>[info()],FoundationChat:async()=>({id:'steering',workspace:'C:/Fixture',provider:'codex',title:'Invented steering'}),ReadChatDisplayPrompts:async()=>[],CanSteer:async()=>true,
   ReadChatDisplay:async()=>{window.__displayReads=(window.__displayReads||0)+1;return {available:true,complete:true,messages:sessionStorage.getItem('steered')?[{foundation:true,seq:'1',role:'you',text:'Invented steering input',provider:'codex',steerId:'-9',steerState:'accepted'}]:[]};},
   Steer:async()=>{await new Promise(resolve=>{window.__acceptSteer=resolve;__emit('agent:steer',{sessionId:'steering',steer:-9,state:'pending'});});sessionStorage.setItem('steered','yes');__emit('agent:update',{sessionId:'steering',update:{sessionUpdate:'foundation_changed'}});await new Promise(r=>setTimeout(r,100));__emit('agent:steer',{sessionId:'steering',steer:-9,state:'accepted'});}
  };
 }});
 const p=t.page;
 const open=()=>p.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'steering'}));
 async function verify(){await p.locator('.win[data-chat-current] [data-steer="accepted"] .msg-label').getByText('You, steering (accepted by the agent)',{exact:true}).waitFor();assert.equal(await p.locator('.win[data-chat-current] [data-steer="accepted"]').count(),1);}
 try{
  await open();await p.locator('.win[data-chat-current] [data-view-id="prompt"]').fill('Invented steering input');await p.locator('.win[data-chat-current] [data-view-id="steer-send"]').click();
  await p.locator('.win[data-chat-current] [data-steer="pending"]').waitFor();
  const reads=await p.evaluate(()=>__displayReads);
  await p.evaluate(()=>__emit('agent:update',{sessionId:'steering',update:{sessionUpdate:'foundation_changed'}}));
  await p.waitForFunction(reads=>__displayReads>reads,reads);await t.settled();
  await p.locator('.win[data-chat-current] [data-steer="pending"]').waitFor();t.ok('pending steering remains visible through a stored refresh',true);
  await p.evaluate(()=>{__emit('agent:steer',{sessionId:'steering',steer:-9,state:'queued'});});await p.locator('.win[data-chat-current] [data-steer="queued"]').waitFor();
  await p.evaluate(()=>__acceptSteer());await verify();t.ok('accepted steering survives stored display replacement',true);
  const key=await p.locator('.win[data-chat-current]').getAttribute('data-win');await p.evaluate(k=>pudlWindows.close(k),key);await open();await verify();
  await p.reload();await t.waitReady();await open();await verify();t.ok('steering receipt survives close, reopen and reload',true);await t.shot('foundation-steering');
 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
