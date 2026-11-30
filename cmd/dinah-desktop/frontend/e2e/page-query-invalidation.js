const {launch}=require('./lib/page');
const {model}=require('./lib/org-chart-fixture');
(async()=>{
 const t=await launch({ready:'workbench',args:model(),app:value=>{
  window.__chart=value;window.__roomReads=0;
  const room={name:'cost-room',title:'Cost Room',members:[{id:'paul',title:'Paul',state:'person'}],counts:{top:'idle',idle:0,closed:0,unknown:0}};
  return {SavedChats:async()=>({generation:'fixture',chats:value.chats.map(c=>({...c,sessionId:c.head||c.chatId,cwd:c.workspace,chatState:c.state}))}),OrgChart:async()=>structuredClone(__chart),BusOverview:async()=>({inbox:[],unread:0,rooms:[room],workspaces:[],links:[]}),BusResolveGroup:async()=>({state:'resolved',room}),BusGroupMessages:async()=>{__roomReads++;if(window.__roomGate)await window.__roomGate;return[];},BusMarkGroupRead:async()=>{}};
 }});
 const count=()=>t.page.evaluate(()=>Object.fromEntries(['OrgChart','BusGroupMessages'].map(n=>[n,__bridgeCalls.filter(c=>c[0]===n).length])));
 const emit=async v=>{await t.emit('bus:changed',{scoped:true,counter:v.revision,full:false,structure:1,identity:1,rooms:[],...v});await t.settled();};
 try{
  await t.page.evaluate(async()=>{await dinahWorkbench.open('org-chart');await dinahBus.openGroup('cost-room');});await t.settled();
  await emit({revision:1,full:true});let before=await count();
  for(let i=1;i<=5;i++){await t.emit('team:state',{lead:{chat:'mara',bus:'lead'},members:[],stateGen:'fixture',stateVer:i});await t.settled();}
  let after=await count();t.ok('team state pushes do not query chart relationships',after.OrgChart===before.OrgChart,JSON.stringify({before,after}));
  before=after;await emit({revision:2,rooms:[{room:'other-room',revision:2}]});after=await count();t.ok('unrelated room changes do not fetch this room or chart',after.BusGroupMessages===before.BusGroupMessages&&after.OrgChart===before.OrgChart,JSON.stringify({before,after}));
  before=after;await emit({revision:3,rooms:[{room:'cost-room',revision:3}]});after=await count();t.ok('relevant room change fetches its messages once without chart work',after.BusGroupMessages===before.BusGroupMessages+1&&after.OrgChart===before.OrgChart,JSON.stringify({before,after}));
  before=after;await emit({revision:4,structure:4});after=await count();t.ok('structure change refreshes the chart without rereading messages',after.OrgChart===before.OrgChart+1&&after.BusGroupMessages===before.BusGroupMessages,JSON.stringify({before,after}));
  before=after;await emit({revision:5,structure:4,identity:5});after=await count();t.ok('identity change refreshes existing message headings',after.BusGroupMessages===before.BusGroupMessages+1,JSON.stringify({before,after}));
  await t.page.evaluate(()=>{__roomGate=new Promise(r=>window.__releaseRoom=r);});before=await count();
  await emit({revision:6,structure:4,identity:5,rooms:[{room:'cost-room',revision:6}]});
  await emit({revision:7,structure:4,identity:5,rooms:[{room:'cost-room',revision:7}]});
  await emit({revision:8,structure:4,identity:5,rooms:[{room:'cost-room',revision:8}]});
  after=await count();t.ok('one room read is active while newer revisions coalesce',after.BusGroupMessages===before.BusGroupMessages+1,JSON.stringify({before,after}));
  await t.page.evaluate(()=>{window.__roomGate=null;__releaseRoom();});await t.settled();after=await count();t.ok('one final room read catches up all revisions',after.BusGroupMessages===before.BusGroupMessages+2,JSON.stringify({before,after}));
  before=after;await t.page.evaluate(()=>__resync());await t.settled();after=await count();t.ok('resync refreshes chart and room conservatively',after.OrgChart===before.OrgChart+1&&after.BusGroupMessages===before.BusGroupMessages+1,JSON.stringify({before,after}));
 }finally{await t.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
