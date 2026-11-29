import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, existsSync, rmSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { resolve, join } from 'node:path';
import { test } from 'node:test';
const script=resolve('scripts/ci-test-gate.mjs');
function run(needs, check) {
 const cwd=mkdtempSync(join(tmpdir(),'dinah-ci-gate-'));
 try {
  const result=spawnSync(process.execPath,[script],{cwd,env:{...process.env,CI_NEEDS:JSON.stringify(needs),GITHUB_REPOSITORY:'owner/repo'},encoding:'utf8',windowsHide:true});
  check(result,join(cwd,'tested-tree.json'));
 } finally {rmSync(cwd,{recursive:true,force:true});}
}
function needs(reuse=false,scan=false) {
 return {plan:{result:'success',outputs:{reuse:String(reuse),tree:'a'.repeat(40),extension_sha:'b'.repeat(40),reused_run:'123',full_appearance:'true',vulnerabilities:String(scan)}},
 ...Object.fromEntries(['go-tests','browser','guards','guards-linux','cold-start'].map(k=>[k,{result:reuse&&k!=='go-tests'?'skipped':'success'}])),vulnerabilities:{result:scan?'success':'skipped'}};
}
test('fresh proof requires all full test jobs and any selected scan',()=>{
 run(needs(false,true),(r,file)=>{assert.equal(r.status,0,r.stderr);assert.equal(JSON.parse(readFileSync(file)).checks.browser,'success');});
 for(const name of ['go-tests','browser','guards','guards-linux','cold-start','vulnerabilities']) {
  const n=needs(false,true);n[name].result='failure';run(n,(r,file)=>{assert.notEqual(r.status,0);assert(!existsSync(file));});
 }
 const skipped=needs();skipped.browser.result='skipped';run(skipped,r=>assert.notEqual(r.status,0));
});
test('proved reuse accepts only intentionally skipped tests and creates no new proof',()=>{
 run(needs(true),(r,file)=>{assert.equal(r.status,0,r.stderr);assert(!existsSync(file));});
 for (const name of ['go-tests','vulnerabilities']) { const n=needs(true,true); n[name].result='failure'; run(n,r=>assert.notEqual(r.status,0)); }
 const bad=needs(true);bad.browser.result='failure';run(bad,r=>assert.notEqual(r.status,0));
});
