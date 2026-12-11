const fs=require('node:fs'),path=require('node:path'),{execFileSync}=require('node:child_process');
const w=path.resolve(process.env.DINAH_NATIVE_FIXTURE_ROOT||__dirname),home=path.join(w,'seed-home'),workspace=path.resolve(w,'fixture-workspace');
if(fs.existsSync(home))throw Error('seed exists');
fs.mkdirSync(workspace,{recursive:true});
console.log(execFileSync(w+'/bin/native-preview-seed.exe',[home,workspace],{windowsHide:true,encoding:'utf8'}));
const ids=Array.from({length:38},(_,i)=>'fixture-'+i),keys=ids.map(id=>'item-'+Buffer.from(JSON.stringify(['chat-session',workspace,id])).toString('base64url'));
const q=new URLSearchParams({open:['workspace','in-progress','chat-browser','needs-you','bus',...keys].join(','),min:'workspace',top:keys[37],'z.order':keys.join(',')});
q.set('p.chat-browser','dock-right:0.06,0.05,0.55,0.75,0.15');q.set('p.workspace','dock-left:0.06,0.05,0.55,0.75,0.15');
for(let i=0;i<38;i++){const x=i===37?.43:.015+(i%9)*.05,y=i===37?.065:.025+(i%7)*.029;q.set('p.'+keys[i],'floating:'+x+','+y+',0.55,0.73')}
const layout='?'+q.toString(),settings={hostNotificationsOff:true,setupShown:true,workspace,workspaces:[workspace],recent:[workspace],defaultProvider:'claude'};
fs.writeFileSync(path.join(home,'ui-state.json'),JSON.stringify({version:1,values:{'dinah-workbench-layout':layout,'pudl-theme':'light'}}));
fs.writeFileSync(path.join(home,'native-window.json'),JSON.stringify({version:1,width:3086,height:1700,x:0,y:0,hasPosition:false,maximized:false}));
fs.writeFileSync(path.join(home,'settings.json'),JSON.stringify(settings));
fs.writeFileSync(w+'/seed-layout.json',JSON.stringify({workspace,settings,ids,keys,layout},null,2));
