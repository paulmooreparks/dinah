import assert from 'node:assert/strict';
import { test } from 'node:test';
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, readdirSync, rmSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { spawn } from 'node:child_process';
import { hiddenStress, selectedChecks, validateBudget } from './hidden-stress.mjs';
const root=resolve('.');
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
   writeFileSync(join(folder,'wrapper.log'),'wrapper');writeFileSync(join(folder,'cold-start-hidden','desktop.log'),'desktop');
   writeFileSync(join(folder,'cold-start-hidden','dinah-desktop.exe'),'never upload');
   mkdirSync(join(folder,'cold-start-hidden','home'));writeFileSync(join(folder,'cold-start-hidden','home','settings.json'),'never upload');
   return {code:1,cutoff:false};
  }});
  assert.equal(calls,1);assert.equal(result.failed,true);assert.equal(result.completedRounds,0);
  assert.deepEqual(readdirSync(join(out,'round-1','cold-start-hidden')).sort(),['desktop.log','receipt.json','wrapper.log']);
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

test('supervisor stops its worker and descendant at the deadline and leaves another process alive',{skip:process.platform!=='win32'},async()=>{
 const dir=fixture();const unrelated=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{windowsHide:true,stdio:'ignore'});
 try{
 const script=join(dir,'worker.cjs'),pidfile=join(dir,'pid.json');
 writeFileSync(script,`const {spawn}=require('node:child_process');const fs=require('node:fs');const c=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{windowsHide:true,stdio:'ignore'});fs.writeFileSync(process.argv[2],JSON.stringify([process.pid,c.pid]));setInterval(()=>{},1000);`);
 const result=await hiddenStress({root,out:join(dir,'evidence'),filter:'cold-start-hidden',milliseconds:3000,bin:dir,workerSpec:()=>({command:process.execPath,args:[script,pidfile],cwd:dir})});
 assert(result.interrupted);assert.equal(result.completedRounds,0);assert(existsSync(pidfile));
 for(const pid of JSON.parse(readFileSync(pidfile))) assert.throws(()=>process.kill(pid,0));
 assert.doesNotThrow(()=>process.kill(unrelated.pid,0));
 }finally{unrelated.kill();rmSync(dir,{recursive:true,force:true});}
});
