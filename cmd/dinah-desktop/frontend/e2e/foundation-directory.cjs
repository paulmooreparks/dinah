const assert=require('node:assert/strict');
const {launch}=require('./lib/page');
(async()=>{
 const t=await launch({state:{workspace:'C:/Fixture',workspaces:['C:/Fixture','C:/Other'],recent:['C:/Fixture','C:/Other']},ready:'ui-state',app:()=>({
  ReadChatDirectory:async q=>{
   window.__directoryCalls.push({...q});const rows=window.__catalog.filter(c=>(!q.workspace||c.cwd.toLowerCase()===q.workspace.toLowerCase())&&c.title.toLowerCase().includes(q.filter.toLowerCase())).sort((a,b)=>Date.parse(b.updatedAt)-Date.parse(a.updatedAt)||a.sessionId.localeCompare(b.sessionId));
   const start=Number(q.after||0),page={generation:'fixture-directory',chats:rows.slice(start,start+100),after:String(start+100),hasMore:start+100<rows.length};
   if(q.filter.toLowerCase()==='delayed')await new Promise(resolve=>window.__releaseDirectory=resolve);return page;
  },
  RenameSession:async(id,title)=>{window.__catalog.find(c=>c.sessionId===id).title=title;const value={[id]:title};window.__emit('agent:titles',value);return value;}
 }),init:()=>{
  window.__directoryCalls=[];window.__catalog=Array.from({length:350},(_,n)=>({sessionId:'chat-'+String(n).padStart(3,'0'),chatId:'chat-'+String(n).padStart(3,'0'),title:n===299?'Rare Match':n===98?'Delayed item':'Chat '+n,cwd:n<300?'C:/Fixture':'C:/Other',provider:'codex',updatedAt:new Date(Date.UTC(2026,0,1)+(350-n)*1000).toISOString(),open:false,resolution:'ready'}));
 }});
 const p=t.page;
 async function count(host){return p.locator(host+' .md-row[data-session-row]').count();}
 async function bottom(host){await p.locator(host).evaluate(el=>{for(let s=el;s;s=s.parentElement){if(s.scrollHeight>s.clientHeight+1&&/(auto|scroll)/.test(getComputedStyle(s).overflowY)){s.scrollTop=s.scrollHeight;s.dispatchEvent(new Event('scroll'));return;}}throw Error('No scrolling list ancestor');});}
 try{
  await p.evaluate(()=>pudlWindows.open('chat-browser'));
  await t.until(()=>Promise.all([count('#sessions'),count('#workspace-chats')]),v=>v.every(n=>n===100));
  assert.ok(await p.evaluate(()=>__directoryCalls.every(q=>!q.after)),'directory eagerly drained on open');
  for(const host of ['#sessions','#workspace-chats']){await bottom(host);await t.until(()=>count(host),n=>n===200);await bottom(host);await t.until(()=>count(host),n=>n===300);}
  t.ok('both existing list surfaces traverse beyond 100 and 200',true);
  await p.locator('#chat-filter').fill('Rare');await t.until(()=>count('#sessions'),n=>n===1);assert.equal(await p.locator('#sessions .md-row[data-session-row]').getAttribute('data-session-row'),'chat-299');
  await p.locator('#chat-filter').fill('Delayed');await p.waitForFunction(()=>!!window.__releaseDirectory);
  await p.locator('#chat-filter').fill('Rare');await t.until(()=>count('#sessions'),n=>n===1);await p.evaluate(()=>__releaseDirectory());await t.settled();assert.equal(await p.locator('#sessions .md-row[data-session-row]').getAttribute('data-session-row'),'chat-299');
  t.ok('server filter reaches older metadata and rejects stale filter results',true);
  await p.locator('#chat-filter').fill('');await p.locator('#chat-scope').selectOption('all');await t.until(()=>count('#sessions'),n=>n===100);
  for(const expected of [200,300,350]){await bottom('#sessions');await t.until(()=>count('#sessions'),n=>n===expected);}
  assert.equal(await count('#workspace-chats'),300);
  t.ok('workspace scope is applied before the cursor limit',true);
  await p.locator('#chat-filter').fill('Rare');await t.until(()=>count('#sessions'),n=>n===1);await p.evaluate(()=>go.main.App.RenameSession('chat-299','Changed title'));await t.until(()=>count('#sessions'),n=>n===0);
  await p.evaluate(()=>{__catalog.push({sessionId:'new-chat',chatId:'new-chat',title:'Rare new chat',cwd:'C:/Fixture',provider:'codex',updatedAt:new Date(Date.UTC(2027,0,1)).toISOString(),open:false,resolution:'ready'});return dinahChats.refreshInventory();});await t.until(()=>count('#sessions'),n=>n===1);assert.equal(await p.locator('#sessions .md-row[data-session-row]').getAttribute('data-session-row'),'new-chat');
  for(const method of ['SavedChats','SavedConversation','ChatHistory','OpenSessionAt','ReadChatDisplay'])assert.equal((await t.calls(method)).length,0,method);
  t.ok('rename and new-chat changes reset directory cursors without history/provider reads',true);
 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
