const {launch}=require('./lib/page');
(async()=>{
 const t=await launch({goto:false,state:{foundation:true,workspace:'C:/Fixture',workspaces:['C:/Fixture']},app:()=>({
  ShellState:async()=>window.__state,
  CompleteShellStartup:async()=>{window.__servicesAt=performance.now();},
  State:async()=>{window.__fullStateAt=performance.now();return window.__state;},
  ReadChatDirectory:()=>new Promise(resolve=>{(window.__directoryReleases||(window.__directoryReleases=[])).push(resolve);}),
  AppletCatalog:()=>new Promise(()=>{}),Extensions:()=>new Promise(()=>{}),DeclaredProviders:()=>new Promise(()=>{}),
  ReportNativeStartup:async report=>{(window.__startupReports||(window.__startupReports=[])).push(report);}
 })});
 try{
  const p=t.page;
  await p.goto('http://dinah.test/index.html');
  await p.waitForFunction(()=>window.__directoryReleases?.length>=2);
  t.ok('the cover stays up until bounded catalog rows arrive',await p.locator('#start-screen').isVisible());
  t.ok('full state and service work have not started before the shell',await p.evaluate(()=>!window.__fullStateAt&&!window.__servicesAt&&!window.__bridgeCalls.some(c=>['AppletCatalog','Extensions','DeclaredProviders'].includes(c[0]))));
  await p.evaluate(()=>window.__directoryReleases.forEach(resolve=>resolve({generation:'fixture',chats:[{sessionId:'fixture-row',chatId:'fixture-row',cwd:'C:/Fixture',title:'Invented saved chat',provider:'fixture',updatedAt:'2026-01-01T00:00:00Z',open:false,chatState:{life:'closed'}}],hasMore:false,after:''})));
  await p.waitForFunction(()=>document.documentElement.dataset.shellDirectoryReady==='true');
  t.ok('shell readiness has rendered the catalog row',await p.locator('#sessions').innerText().then(text=>text.includes('Invented saved chat')),JSON.stringify(await p.evaluate(()=>({sessions:document.getElementById('sessions').textContent,workspace:document.getElementById('workspace-chats').textContent,directoryCalls:window.__bridgeCalls.filter(c=>c[0]==='ReadChatDirectory'),pending:window.__directoryReleases.length}))));
  t.ok('shell readiness leaves the page usable while discovery is held',await p.evaluate(()=>document.getElementById('start-screen').hidden&&!document.body.hasAttribute('aria-busy')));
  await p.waitForFunction(()=>window.__servicesAt&&window.__fullStateAt&&window.__startupReports?.length);
  t.ok('the first native report distinguishes shell readiness from restored views',await p.evaluate(()=>window.__startupReports[0].shellDirectoryReady&&window.__startupReports[0].directoryReady&&!window.__startupReports[0].layoutSettled));
 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
