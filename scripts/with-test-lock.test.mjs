import assert from 'node:assert/strict';
import { test,before,after } from 'node:test';
import { spawn } from 'node:child_process';
import { mkdtempSync,writeFileSync,readFileSync,existsSync,rmSync,realpathSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join,resolve } from 'node:path';
const script=resolve('scripts/with-test-lock.ps1');
const supervisorDir=mkdtempSync(join(tmpdir(),'dinah-contract-supervisor-'));
const supervisor=join(supervisorDir,'stressworker.exe');
before(async()=>{
 const started=Date.now();let code=null,timedOut=false,cleanup;
 console.log('TEST_LOCK_PHASE supervisor_build_started at='+new Date().toISOString());
 try{
  const build=spawn('go',['build','-o',supervisor,'./tools/stressworker'],{windowsHide:true,env:{...process.env,CGO_ENABLED:'0'},stdio:['ignore','pipe','pipe']});
  let output='';build.stdout.on('data',b=>output+=b);build.stderr.on('data',b=>output+=b);
  await new Promise((done,reject)=>{
   const timer=setTimeout(()=>{
    timedOut=true;
    console.error('TEST_LOCK_PHASE supervisor_build_timed_out elapsedMs='+(Date.now()-started));
    cleanup=new Promise((complete,fail)=>{
     const stop=spawn('taskkill.exe',['/PID',String(build.pid),'/T','/F'],{windowsHide:true,stdio:'ignore'});
     stop.once('error',fail);stop.once('close',complete);
    });
   },120000);
   build.once('error',error=>{clearTimeout(timer);reject(error);});
   build.once('close',result=>{clearTimeout(timer);code=result;done();});
  });
  if(cleanup)await cleanup;
  assert(!timedOut,'supervisor build exceeded its 120-second budget elapsedMs='+(Date.now()-started)+': '+output);
  assert.equal(code,0,'supervisor build failed: '+output);
 }finally{console.log('TEST_LOCK_PHASE supervisor_build_finished at='+new Date().toISOString()+' elapsedMs='+(Date.now()-started)+' exitCode='+code);}
});
after(()=>rmSync(supervisorDir,{recursive:true,force:true}));
function run(args,options={}) {
 const {buildSupervisor=false,...spawnOptions}=options;
 const supervisorArgs=buildSupervisor||args.includes('-Supervisor')?[]:['-Supervisor',supervisor];
 return new Promise((done,reject)=>{
  const child=spawn('pwsh',['-NoProfile','-File',script,...supervisorArgs,...args],{windowsHide:true,...spawnOptions,stdio:['ignore','pipe','pipe']});
  let output='';child.stdout.on('data',b=>output+=b);child.stderr.on('data',b=>output+=b);
  const timer=setTimeout(()=>{child.kill();reject(Error('wrapper did not finish: '+output));},30000);
  child.once('error',reject);child.once('close',code=>{clearTimeout(timer);done({code,output});});
 });
}
function fixture(){return mkdtempSync(join(tmpdir(),'dinah-lock-limit-'));}

test('hung owned tree reaches limit, releases its lock and preserves unrelated process',async()=>{
 const dir=fixture(),pidfile=join(dir,'pids.json'),lock=join(dir,'lock');
 const unrelated=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{windowsHide:true,stdio:'ignore'});
 try{
  const child=join(dir,'hung.cjs');
  writeFileSync(child,`const {spawn}=require('node:child_process');const fs=require('node:fs');const c=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{windowsHide:true,stdio:'ignore'});fs.writeFileSync(process.argv[2],JSON.stringify([process.pid,c.pid]));setInterval(()=>{},1000);`);
  const result=await run(['-LockPath',lock,'-HoldMinutes','0.03',process.execPath,child,pidfile]);
  assert.notEqual(result.code,0);assert.match(result.output,/lock hold limit reached/i);assert(existsSync(pidfile),result.output);
  for(const pid of JSON.parse(readFileSync(pidfile)))assert.throws(()=>process.kill(pid,0));
  assert.doesNotThrow(()=>process.kill(unrelated.pid,0));
  const next=await run(['-LockPath',lock,process.execPath,'-e','process.exit(0)']);assert.equal(next.code,0,next.output);
 }finally{unrelated.kill();rmSync(dir,{recursive:true,force:true});}
});

test('normal command preserves arguments, working directory, environment and exit code',async()=>{
 const dir=fixture();try{
  const receipt=join(dir,'receipt.json'),child=join(dir,'normal.cjs');
  writeFileSync(child,`require('node:fs').writeFileSync(process.argv[2],JSON.stringify({args:process.argv.slice(3),cwd:process.cwd(),env:process.env.LOCK_FIXTURE}));process.exit(7);`);
  const result=await run(['-LockPath',join(dir,'lock'),process.execPath,child,receipt,'-e','two words','literal $value'],{cwd:dir,env:{...process.env,LOCK_FIXTURE:'inherited'}});
  assert.equal(result.code,7,result.output);
  const actual=JSON.parse(readFileSync(receipt));
  assert.deepEqual({...actual,cwd:realpathSync.native(actual.cwd)},{args:['-e','two words','literal $value'],cwd:realpathSync.native(dir),env:'inherited'});
  assert.doesNotMatch(result.output,/System\.Threading\.Tasks\.VoidTaskResult/);
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('caller can raise a short hold limit for a known longer command',async()=>{
 const dir=fixture();try{
  const result=await run(['-LockPath',join(dir,'lock'),'-HoldMinutes','0.08',process.execPath,'-e','setTimeout(()=>process.exit(0),2200)']);
  assert.equal(result.code,0,result.output);assert.doesNotMatch(result.output,/lock hold limit reached/i);
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('a script file runs in the child with its arguments and exit code',async()=>{
 const dir=fixture();try{
  const child=join(dir,'script.ps1'),receipt=join(dir,'receipt.txt');
  writeFileSync(child,'param($Receipt,$Value)\n[IO.File]::WriteAllText($Receipt,$Value)\nexit 9\n');
  const result=await run(['-LockPath',join(dir,'lock'),child,receipt,'two words']);
  assert.equal(result.code,9,result.output);assert.equal(readFileSync(receipt,'utf8'),'two words');
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('default policy is twenty minutes and rejects session-changing commands',async()=>{
 assert.match(readFileSync(script,'utf8'),/\$holdMinutes\s*=\s*20/);
 const dir=fixture();try{const result=await run(['-LockPath',join(dir,'lock'),'Set-Location',dir]);assert.notEqual(result.code,0);assert.match(result.output,/external program or script/i);}finally{rmSync(dir,{recursive:true,force:true});}
});

test('an invalid supplied supervisor fails before admission without building a replacement',async()=>{
 const dir=fixture();try{
  const lock=join(dir,'lock');
  const result=await run(['-LockPath',lock,'-Supervisor',join(dir,'missing.exe'),process.execPath,'-e','process.exit(0)']);
  assert.notEqual(result.code,0);assert.match(result.output,/existing absolute file path/);
  assert.doesNotMatch(result.output,/supervisor_build_started|lease_admitted|STRESSWORKER_CHILD_STARTED/);
  assert(!existsSync(lock+'.owner.json'));
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('a failed supervisor build records its phase and never admits a lease',async()=>{
 const dir=fixture();try{
  const lock=join(dir,'lock');
  const result=await run(['-LockPath',lock,process.execPath,'-e','process.exit(0)'],{buildSupervisor:true,env:{...process.env,GOFLAGS:'-not-a-go-build-flag'}});
  assert.notEqual(result.code,0);assert.match(result.output,/supervisor_build_started/);
  assert.match(result.output,/supervisor_build_finished[^\n]*elapsedMs=\d+[^\n]*exitCode=[1-9]\d*/);
  assert.match(result.output,/Could not build the lock process-tree supervisor/);
  assert.doesNotMatch(result.output,/lease_admitted|STRESSWORKER_CHILD_STARTED/);
  assert(!existsSync(lock+'.owner.json'));
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('nested wrapper borrows the ticket and leaves the outer lease held',async()=>{
 const dir=fixture();try{
  const lock=join(dir,'lock'),receipt=join(dir,'borrow.json'),child=join(dir,'nested.ps1');
  const library=resolve('cmd/dinah-desktop/frontend/e2e/lib/browser-lock.ps1').replaceAll("'","''");
  writeFileSync(child,`param($Wrapper,$Lock,$Node,$Receipt,$Supervisor)
& pwsh -NoProfile -File $Wrapper -Supervisor $Supervisor -LockPath $Lock -HoldMinutes 0.08 $Node -e "require('node:fs').writeFileSync(process.argv[1],JSON.stringify({ticket:process.env.DINAH_BROWSER_TEST_TICKET}))" $Receipt
if ($LASTEXITCODE -ne 0) {exit $LASTEXITCODE}
. '${library}'
if (-not (Test-DinahBrowserTicket $Lock $env:DINAH_BROWSER_TEST_TICKET)) {exit 8}
`);
  const result=await run(['-LockPath',lock,'-HoldMinutes','0.2','pwsh','-NoProfile','-File',child,script,lock,process.execPath,receipt,supervisor]);
  assert.equal(result.code,0,result.output);assert(JSON.parse(readFileSync(receipt)).ticket);
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('wrapper exit closes its supervisor pipe and ends only the owned tree',async()=>{
 const dir=fixture(),pids=join(dir,'pids.json'),lock=join(dir,'lock');
 let wrapper;
 try{
  const child=join(dir,'child.cjs');
  writeFileSync(child,`require('node:fs').writeFileSync(process.argv[2],JSON.stringify([process.pid]));setInterval(()=>{},1000);`);
  wrapper=spawn('pwsh',['-NoProfile','-File',script,'-Supervisor',supervisor,'-LockPath',lock,process.execPath,child,pids],{windowsHide:true,stdio:['ignore','ignore','ignore']});
  const exited=new Promise(done=>wrapper.once('close',done));
  const until=async fn=>{const end=Date.now()+15000;while(!fn()){if(Date.now()>end)throw Error('owned process condition did not settle');await new Promise(done=>setTimeout(done,20));}};
  await until(()=>existsSync(pids));
  const owned=JSON.parse(readFileSync(pids));wrapper.kill();await exited;
  await until(()=>owned.every(pid=>{try{process.kill(pid,0);return false;}catch{return true;}}));
  const next=await run(['-LockPath',lock,process.execPath,'-e','process.exit(0)']);assert.equal(next.code,0,next.output);
 }finally{if(wrapper?.exitCode===null)wrapper.kill();rmSync(dir,{recursive:true,force:true});}
});
