const {launch}=require('./lib/page');
// A workspace another caller selects through SelectWorkspace, such as a set-up
// wizard's Finish, comes to the front in the picker and the status area.
(async()=>{
 const t=await launch({ready:'workbench',app:()=>{
  const paths=['C:/Alpha','C:/Beta'];
  const records=paths.map((executionPath,i)=>({id:'ws_'+i,name:['Alpha','Beta'][i],executionPath,primarySourceId:'root',sources:[{id:'root',kind:'local-folder',path:executionPath}]}));
  Object.assign(__state,{workspace:paths[0],recent:paths,workspaceId:'ws_0',workspaceRecords:records});
  window.__selectByOtherCaller=id=>{const record=records.find(r=>r.id===id);__state.workspace=record.executionPath;__state.workspaceId=record.id;window.__emit('settings:changed',{preferences:{},revision:'invented',workspaceId:record.id});};
  return {State:async()=>({...__state}),SelectWorkspace:async id=>{window.__selectByOtherCaller(id);return {...__state};}};
 }});
 const p=t.page;
 try{
  await p.locator('#ws-select option[value="C:/Beta"]').waitFor({state:'attached'});
  t.ok('the picker starts on the host workspace',await p.locator('#ws-select').inputValue()==='C:/Alpha');
  await p.evaluate(()=>window.__selectByOtherCaller('ws_1'));
  const followed=await p.waitForFunction(()=>document.querySelector('#ws-select').value==='C:/Beta'&&document.querySelector('#status-workspace-name').textContent==='Beta',null,{timeout:5000}).then(()=>true,()=>false);
  t.ok('a selection made by another caller comes to the front',followed,await p.evaluate(()=>({picker:document.querySelector('#ws-select').value,status:document.querySelector('#status-workspace-name').textContent})));
  await p.evaluate(()=>window.__emit('settings:changed',{preferences:{},revision:'other'}));
  t.ok('a settings change that does not say a workspace leaves the selection alone',await p.locator('#ws-select').inputValue()==='C:/Beta');
 }finally{await t.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
