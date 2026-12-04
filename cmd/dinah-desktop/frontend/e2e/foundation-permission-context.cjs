const assert=require('node:assert/strict'),{launch}=require('./lib/page');
(async()=>{
 const t=await launch({ready:'ui-state',app:()=>({
  FoundationChat:async id=>({id,workspace:'C:/Fixture',title:'Permission fixture',provider:'claude'}),
  ReadChatDisplay:async()=>({available:true,complete:true,messages:[],hasBefore:false}),
  ReadChatDisplayPrompts:async()=>[],
  PendingPermissions:async()=>[{key:'partial-tool',sessionId:'permission-fixture',toolCall:{toolCallId:'invented-tool',title:'Search the export',name:'Grep',kind:'search',locations:[{path:'C:/scratch/exact-export-<tag>.md'}],rawInput:{path:'C:/scratch/exact-export-<tag>.md',pattern:'invented'}},options:[{optionId:'allow-once',name:'Allow Once',kind:'allow_once'},{optionId:'reject',name:'Reject',kind:'reject_once'}]}]
 })});
 try{
  const key=await t.page.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'permission-fixture'}));
  const win=t.page.locator('[data-win="'+key+'"]');
  await win.locator('[data-view-id=prompt]').waitFor({state:'visible'});
  await t.page.evaluate(async()=>{for(const request of await window.go.main.App.PendingPermissions()) __emit('agent:permission',request);});
  const card=win.locator('[data-permission-key=partial-tool]');
  await card.waitFor({state:'visible'});
  assert.ok((await card.textContent()).includes('Search the export'));
  assert.equal(await card.locator('.permission-context').textContent(),'Tool: Grep\nKind: search\nPath: C:/scratch/exact-export-<tag>.md');
  assert.equal(await card.locator('tag').count(),0);
  assert.ok(await card.getByRole('button',{name:'Allow Once',exact:true}).isVisible());
  assert.ok(await card.getByRole('button',{name:'Reject',exact:true}).isVisible());
  assert.equal((await t.calls('Answer')).length,0);
  await t.shot('foundation-permission-context');
  t.ok('pending foundation permissions show escaped structured context without granting',true);
 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
