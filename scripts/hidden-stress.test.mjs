import assert from 'node:assert/strict';
import { test } from 'node:test';
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, readdirSync, rmSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { hiddenStress, selectedChecks, validateBudget, removeScratch } from './hidden-stress.mjs';
const root=resolve('.');
const supervisor=process.env.STRESS_WORKER||join(tmpdir(),'dinah-stressworker-repair.exe');
function fixture(){return mkdtempSync(join(tmpdir(),'hidden-stress-contract-'));}
function receipt(folder,name,passed){mkdirSync(join(folder,name),{recursive:true});writeFileSync(join(folder,name,'receipt.json'),JSON.stringify({passed}));}

test('only named isolated gate checks can be selected',()=>{
 for(const n of [0,-1,NaN,Infinity,3600001]) assert.throws(()=>validateBudget(n));
 assert.doesNotThrow(()=>validateBudget(3600000));
 const m={gate:['cold-start-hidden']};
 assert.deepEqual(selectedChecks('cold-start-hidden,cold-start-hidden',m),['cold-start-hidden']);
 for(const s of ['', '../cold-start-hidden','answer-origin-hidden','missing']) assert.throws(()=>selectedChecks(s,m));
});

test('first failure ends execution and evidence excludes programs and isolated homes',async()=>{
 const dir=fixture();let calls=0;
 try {
  const out=join(dir,'evidence');
  const result=await hiddenStress({root,out,filter:'cold-start-hidden,decisions-hidden',milliseconds:1000,bin:dir,runWorker:async(_,folder)=>{
   calls++;receipt(folder,'cold-start-hidden',false);
   writeFileSync(join(folder,'cold-start-hidden','agent.jsonl'),'{"session":"invented","error":"connect deadline"}\n');
   writeFileSync(join(folder,'wrapper.log'),'wrapper');writeFileSync(join(folder,'cold-start-hidden','desktop.log'),'desktop');
   writeFileSync(join(folder,'cold-start-hidden','dinah-desktop.exe'),'never upload');
   mkdirSync(join(folder,'cold-start-hidden','home'));writeFileSync(join(folder,'cold-start-hidden','home','settings.json'),'never upload');
   return {code:1,cutoff:false};
  }});
  assert.match(readFileSync(join(out,'round-1','cold-start-hidden','agent.jsonl'),'utf8'),/connect deadline/);
  assert.equal(calls,1);assert.equal(result.failed,true);assert.equal(result.completedRounds,0);
  assert.deepEqual(readdirSync(join(out,'round-1','cold-start-hidden')).sort(),['agent.jsonl','desktop.log','receipt.json','wrapper.log']);
  assert(!readdirSync(dir).some(n=>n.startsWith('hidden-stress-scratch-')));
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('completed rounds are counted and a deadline cutoff is never counted as passed',async()=>{
 const dir=fixture();let calls=0;
 try{
 const result=await hiddenStress({root,out:join(dir,'evidence'),filter:'cold-start-hidden',milliseconds:1000,bin:dir,runWorker:async(_,folder)=>{
  calls++;receipt(folder,'cold-start-hidden',true);return {code:0,cutoff:calls===3};
 }});
 assert.equal(result.completedRounds,2);assert.equal(result.completedChecks,2);assert(result.interrupted);assert(!result.failed);assert.equal(calls,3);
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('a missing or false receipt cannot pass despite exit zero',async()=>{
 const dir=fixture();try{
 const result=await hiddenStress({root,out:join(dir,'evidence'),filter:'cold-start-hidden',milliseconds:1000,bin:dir,runWorker:async()=>({code:0,cutoff:false})});
 assert(result.failed);assert.equal(result.completedChecks,0);
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('supervisor waits for an orphaned descendant holding a scratch file and leaves another process alive',{skip:process.platform!=='win32'},async()=>{
 const dir=fixture();const unrelated=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{windowsHide:true,stdio:'ignore'});
 try{
 const script=join(dir,'worker.cjs'),pidfile=join(dir,'pid.json');
 const ready=join(dir,'locked-ready'),holder=join(dir,'file-holder.exe'),holderSource=join(dir,'file-holder.go');
 writeFileSync(holderSource,`package main
 import("os";"syscall";"time")
 func main(){p,e:=syscall.UTF16PtrFromString(os.Args[1]);if e!=nil{panic(e)};h,e:=syscall.CreateFile(p,syscall.GENERIC_READ|syscall.GENERIC_WRITE,0,nil,syscall.CREATE_ALWAYS,syscall.FILE_ATTRIBUTE_NORMAL,0);if e!=nil{panic(e)};defer syscall.CloseHandle(h);if e=os.WriteFile(os.Args[2],[]byte("ready"),0600);e!=nil{panic(e)};for{time.Sleep(time.Hour)}}`);
 const built=spawnSync('go',['build','-o',holder,holderSource],{cwd:root,encoding:'utf8',windowsHide:true});assert.equal(built.status,0,built.stderr);
 writeFileSync(script,`const {spawn}=require('node:child_process');const fs=require('node:fs');const c=spawn(process.argv[3],[process.argv[4],process.argv[5]],{detached:true,windowsHide:true,stdio:'ignore'});fs.writeFileSync(process.argv[2],JSON.stringify([process.pid,c.pid]));const timer=setInterval(()=>{if(fs.existsSync(process.argv[5])){clearInterval(timer);process.exit(0);}},20);`);
 const result=await hiddenStress({root,out:join(dir,'evidence'),filter:'cold-start-hidden',milliseconds:10000,bin:dir,supervisor,workerSpec:({folder})=>({command:process.execPath,args:[script,pidfile,holder,join(folder,'locked.bin'),ready],cwd:dir})});
 assert(result.interrupted,JSON.stringify(result)+' '+readFileSync(join(dir,'evidence','round-1','cold-start-hidden','wrapper.log'),'utf8'));assert.equal(result.completedRounds,0);assert(existsSync(pidfile));assert(existsSync(ready));assert.deepEqual(result.cleanupWarnings,[]);
 for(const pid of JSON.parse(readFileSync(pidfile))) assert.throws(()=>process.kill(pid,0));
 assert.doesNotThrow(()=>process.kill(unrelated.pid,0));
 }finally{unrelated.kill();rmSync(dir,{recursive:true,force:true});}
});


test('bounded removal retries transient locks and persistent failures remain warnings',async()=>{
 const dir=fixture();let attempts=0;
 try{
  const folder=join(dir,'transient');mkdirSync(folder);
  const warning=await removeScratch(folder,{milliseconds:500,remove:(p,options)=>{if(++attempts<3)throw Object.assign(Error('locked'),{code:'EPERM'});rmSync(p,options);}});
  assert.equal(warning,null);assert.equal(attempts,3);assert(!existsSync(folder));
  const result=await hiddenStress({root,out:join(dir,'evidence'),filter:'cold-start-hidden',milliseconds:1000,bin:dir,
   runWorker:async(_,folder)=>{receipt(folder,'cold-start-hidden',true);return{code:0,cutoff:false};},
   cleanup:async folder=>({path:folder,code:'EPERM'})});
  assert.equal(result.completedRounds,1);assert.equal(result.failed,false);assert(result.cleanupWarnings.length>0);
  const saved=JSON.parse(readFileSync(join(dir,'evidence','summary.json')));assert.equal(saved.completedRounds,1);assert(saved.cleanupWarnings.length>0);
 }finally{rmSync(dir,{recursive:true,force:true});}
});

test('hosted hidden failure evidence names the invented agent record',()=>{
 const workflow=readFileSync(join(root,'.github/workflows/build.yml'),'utf8');
 assert.match(workflow,/hidden-reports\/\*\/agent\.jsonl/);
});
