import { writeFileSync } from 'node:fs';
const needs = JSON.parse(process.env.CI_NEEDS);
if (needs.plan?.result !== 'success') throw Error('The CI plan did not succeed.');
const plan = needs.plan.outputs, reused = plan.reuse === 'true';
if (!['true','false'].includes(plan.reuse) || !/^[a-f0-9]{40}$/.test(plan.tree || '') || !/^[a-f0-9]{40}$/.test(plan.extension_sha || '') || !['true','false'].includes(plan.full_appearance) || !['true','false'].includes(plan.vulnerabilities) || (reused && !/^\d+$/.test(plan.reused_run || ''))) throw Error('Incomplete CI selection or proof identity.');
const names = {go:'go-tests', browser:'browser', guards:'guards', linuxGuards:'guards-linux', coldStart:'cold-start'};
for (const id of Object.values(names)) {
  const want = reused && id !== 'go-tests' ? 'skipped' : 'success';
  if (needs[id]?.result !== want) throw Error(id + ' expected ' + want + ', got ' + needs[id]?.result);
}
const scan = plan.vulnerabilities === 'true' ? 'success' : 'skipped';
if (needs.vulnerabilities?.result !== scan) throw Error('The required vulnerability scan did not complete.');
if (!reused) {
  const proof = {policy:1, repository:process.env.GITHUB_REPOSITORY, tree:plan.tree, extensionSha:plan.extension_sha,
    fullAppearance:plan.full_appearance === 'true', vulnerabilities:plan.vulnerabilities === 'true',
    checks:Object.fromEntries(Object.entries(names).map(([name,id]) => [name,needs[id].result]))};
  writeFileSync('tested-tree.json', JSON.stringify(proof, null, 2) + '\n');
}
console.log(reused ? 'All tests were proved by run ' + plan.reused_run : 'Every required test gate passed.');
