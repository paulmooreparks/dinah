import assert from 'node:assert/strict';
import { test } from 'node:test';
import { goOutcomes, validate } from './guard-results.mjs';
const manifest={go:[{package:'./internal/x',tests:['TestOne','TestNoForbiddenTermsInTrackedFiles','TestUnix'],onlyOn:{TestUnix:['linux']}}],browser:['keyboard']};
function result(one='pass', forbidden='skip', unix='skip') {return {goos:'windows',outcomes:{'./internal/x':{TestOne:one,TestNoForbiddenTermsInTrackedFiles:forbidden,TestUnix:unix}}};}
test('listed test presence, skip and platform rules remain enforced without reruns',()=>{
 assert.deepEqual(validate(manifest,result(),{keyboard:'pass'},true),[]);
 for(const state of ['skip','fail',null])assert(validate(manifest,result(state),{keyboard:'pass'},true).length);
 assert(validate(manifest,result(),{},true).length);
 assert(validate(manifest,result('pass','pass'),{keyboard:'pass'},true).length);
 assert(validate(manifest,result('pass','skip','pass'),{keyboard:'pass'},true).length);
 assert(validate(manifest,result(),{keyboard:'pass'},false).length);
});
test('Go reports contain only package, test and terminal action',()=>{
 const report=goOutcomes('noise\n'+JSON.stringify({Package:'studio/internal/x',Test:'TestOne',Action:'pass',Output:'must not retain'})+'\n'+JSON.stringify({Package:'studio/internal/x',Test:'TestOne/sub',Action:'fail'}),'studio');
 assert.deepEqual(report,{schema:1,goos:process.platform==='win32'?'windows':process.platform==='darwin'?'darwin':'linux',outcomes:{'./internal/x':{TestOne:'pass'}}});
 assert(!JSON.stringify(report).includes('must not retain'));
});
