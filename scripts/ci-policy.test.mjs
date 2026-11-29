import assert from 'node:assert/strict';
import { test } from 'node:test';
import { policy, reusable, changes } from './ci-policy.mjs';
test('appearance and module paths select their expensive checks independently', () => {
  assert.deepEqual(policy(['docs/readme.md']), { fullAppearance: false, vulnerabilities: false });
  for (const path of ['x.css', 'cmd/dinah-desktop/frontend/pudl/pudl.js', 'internal/appearance/service.go', 'themes/mineral.json','frontend/theme-data.js','frontend/skin-assets.js']) assert(policy([path]).fullAppearance);
  for (const path of ['go.mod', 'go.sum', 'a/go.mod', 'e2e/package-lock.json', 'e2e/package.json']) assert(policy([path]).vulnerabilities);
  assert(policy([], { nightly: true }).fullAppearance);
  assert(policy([], { unknown: true }).vulnerabilities);
});
test('unknown or unavailable diffs run the complete expensive checks', () => {
  assert.deepEqual(changes({}, 'workflow_dispatch'), { fullAppearance: true, vulnerabilities: true });
  assert(changes({before:'a'.repeat(40),after:'b'.repeat(40)}, 'push', () => { throw Error('missing base'); }).fullAppearance);
});
test('reuse requires the identical tree, pinned extension and every test gate', () => {
  const expected = { repository: 'owner/repo', tree: 'a', extensionSha: 'b' };
  const proof = { ...expected, policy: 1, fullAppearance:false, vulnerabilities:false, checks: Object.fromEntries(['go','browser','guards','linuxGuards','coldStart'].map(k => [k,'success'])) };
  assert(reusable(proof, expected));
  for (const key of ['tree','extensionSha','repository']) assert(!reusable({...proof,[key]:'different'}, expected));
  for (const status of ['skipped','failure','cancelled',undefined]) assert(!reusable({...proof,checks:{...proof.checks,go:status}}, expected));
  assert(!reusable({...proof,policy:0},expected));
  assert(!reusable(proof,{...expected,fullAppearance:true}));
  assert(!reusable(proof,{...expected,vulnerabilities:true}));
  assert(reusable({...proof,fullAppearance:true,vulnerabilities:true},{...expected,fullAppearance:true,vulnerabilities:true}));
});

test('push and PR diffs use the tested change range and preserve unusual path characters',()=>{
 const before='a'.repeat(40),after='b'.repeat(40);
 let args;
 assert.deepEqual(changes({before,after},'push', a=>{args=a;return 'folder with spaces/x.css\0go.mod\0';}),{fullAppearance:true,vulnerabilities:true});
 assert.equal(args.at(-1),before+'..'+after);
 changes({pull_request:{base:{sha:before},head:{sha:after}}},'pull_request',a=>{args=a;return '';});
 assert.equal(args.at(-1),before+'...'+after);
});
