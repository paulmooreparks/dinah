const assert = require('node:assert/strict');
const { launch } = require('./lib/page');
(async () => {
 const t = await launch({ viewport:{width:1600,height:1000}, app: () => {
  const info=id=>({sessionId:id,cwd:'C:/Fixture',provider:id.includes('claude')?'claude':'codex',title:id,open:!id.includes('closed'),working:false,queued:[]});
  return {
   Sessions:async()=>['claude-live','codex-live','claude-closed','codex-closed'].map(info),
   AgentProviders:async()=>['claude','codex'].map(id=>window.__provider(id)),
   FoundationChat:async id=>({id,workspace:'C:/Fixture',title:id,provider:info(id).provider,activeSessionId:id+'-attachment'}),
   ReadChatDisplay:async()=>({available:true,complete:true,messages:[]}), ReadChatDisplayPrompts:async()=>[],
   OpenSessionAt:async(ws,id)=>({...info(id),open:true}),
   SessionOptions:async id=>{const options=[
    {id:'mode',category:'mode',type:'select',currentValue:'ask',options:[{value:'ask',name:'Ask'}]},
    {id:'model',category:'model',type:'select',currentValue:'fixture',options:[{value:'fixture',name:'Fixture Model'}]},
    {id:'effort',category:'thought_level',type:'select',currentValue:'high',options:[{value:'high',name:'High'}]}
   ]; if (window.__holdOptions && id === 'codex-live') await new Promise(resolve=>{window.__releaseOptions=resolve;}); return options; }
  };
 }});
 try {
  for(const id of ['claude-live','codex-live','claude-closed','codex-closed']) {
   await t.page.evaluate(id=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:id}),id);
   for(const command of ['mode','model','effort']) await t.page.locator('.win.active [data-command="'+command+'"]:not([hidden])').first().waitFor({state:'attached',timeout:5000});
   t.ok(id+' restores composer options without an options event',true);
  }
  await t.page.reload(); await t.waitReady();
  await t.page.evaluate(()=>dinahWorkbench.open({kind:'chat-session',workspace:'C:/Fixture',path:'codex-live'}));
  await t.page.locator('.win.active [data-command="model"]:not([hidden])').waitFor({state:'attached'});
  t.ok('page reload restores composer controls',true);
  await t.page.evaluate(()=>{window.__holdOptions=true;window.__resync();});
  await t.page.waitForFunction(()=>!!window.__releaseOptions);
  await t.page.evaluate(()=>{__emit('agent:options',{sessionId:'codex-live',options:[{id:'model',category:'model',type:'select',currentValue:'new',options:[{value:'new',name:'Newer Model'}]}]});window.__holdOptions=false;window.__releaseOptions();});
  await t.page.locator('.win.active [data-command="model"] .toolbar-words').filter({hasText:'Newer Model'}).waitFor({state:'attached'});
  await t.settled();
  assert.match(await t.page.locator('.win.active [data-command="model"]').textContent(),/Newer Model/);
  t.ok('a delayed reread cannot overwrite newer option events',true);
  await t.shot('foundation-composer-options');
 } finally {await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
