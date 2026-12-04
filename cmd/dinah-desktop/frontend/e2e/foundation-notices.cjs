const assert=require('node:assert/strict'),{launch}=require('./lib/page');
(async()=>{
 const t=await launch({ready:'ui-state',init:()=>{window.__agentBody='BEGIN '+('invented answer '.repeat(150000))+' END';window.__copied='';window.runtime.ClipboardSetText=async text=>{window.__copied=text;return true;};Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async text=>window.__copied=text}});},app:()=>({
  FoundationChat:async id=>({id,workspace:'C:/Fixture',title:'Stored fixture',provider:'codex'}),
  ReadChatDisplay:async()=>({available:true,complete:true,messages:[{foundation:true,seq:'1',role:'agent',text:window.__agentBody.slice(0,2048),textSource:{token:'1',offset:'2048',bytes:String(window.__agentBody.length)},messageComplete:true}],hasBefore:false}),
  ReadChatDisplayText:async q=>{const body=window.__agentBody+' UNSEEN FUTURE';const offset=Number(q.offset);return {text:body.slice(offset,offset+65536),next:String(Math.min(body.length,offset+65536)),done:offset+65536>=body.length};},ReadChatDisplayPrompts:async()=>[],ChatHistory:async()=>{throw Error('Full prompt history must not run');}
 })});
 try{
  const key=await t.page.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'stable-fixture'}));const win=t.page.locator('[data-win="'+key+'"]');await win.locator('.activity-row').first().waitFor({state:'visible'});
  await t.until(()=>win.locator('.activity-row').first().evaluate(row=>{const s=row._msg.s;return !s.loading&&!s.settling&&!s.restoring;}),Boolean);
  assert.ok(await win.locator('[data-view-id=saved-note]').isHidden());await win.locator('.msg-copy').first().click();await t.page.waitForFunction(()=>__copied===__agentBody);assert.ok(await t.page.evaluate(()=>__copied.length>1048576));
  await t.page.evaluate(()=>__emit('agent:permission',{key:'fixture-approval',sessionId:'stable-fixture',toolCall:{title:'Invented permission'},options:[{optionId:'allow',name:'Allow Once',kind:'allow_once'},{optionId:'reject',name:'Reject',kind:'reject_once'}]}));
  await win.locator('[data-permission-key=fixture-approval]').waitFor({state:'visible'});
  await win.locator('.activity-row').first().evaluate(row=>{const s=row._msg.s;s.failed='Invented provider failure';s.view.sessionNote();});
  assert.ok(await win.locator('[data-view-id=session-note]').isVisible());assert.ok((await win.locator('[data-view-id=session-note-body]').textContent()).includes('Invented provider failure'));
  assert.ok(await win.locator('[data-permission-key=fixture-approval]').getByRole('button',{name:'Allow Once',exact:true}).isVisible());assert.ok(await win.locator('[data-view-id=saved-note]').isHidden());
  assert.equal((await t.calls('SavedConversation')).length,0);assert.equal((await t.calls('ChatHistory')).length,0);
  t.ok('approved saved-card suppression leaves genuine failure and permission notices visible',true);
  const reads=(await t.calls('ReadChatDisplay')).length;
  await t.page.evaluate(key=>{pudlWindows.close(key);__emit('agent:sent',{sessionId:'stable-fixture',stored:true});__emit('agent:update',{sessionId:'stable-fixture',update:{sessionUpdate:'foundation_changed'}});},key);
  await t.page.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'stable-fixture'}));
  await t.until(async()=> (await t.calls('ReadChatDisplay')).length>reads,Boolean);
  await win.locator('.activity-row').first().waitFor({state:'visible'});
  assert.equal(await win.locator('.activity-row').count(),1);
  t.ok('closed stored events refresh bounded pages without an empty prompt row',true);

 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
