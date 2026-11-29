import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
export function goOutcomes(log, module) {
  const outcomes = {};
  for (const line of log.split(/\r?\n/)) {
    let e; try { e = JSON.parse(line); } catch { continue; }
    if (!e.Test || e.Test.includes('/') || !['pass','fail','skip'].includes(e.Action)) continue;
    const pkg = e.Package === module ? '.' : e.Package?.startsWith(module + '/') ? './' + e.Package.slice(module.length + 1) : null;
    if (pkg) (outcomes[pkg] ||= {})[e.Test] = e.Action;
  }
  return { schema: 1, goos: process.platform === 'win32' ? 'windows' : process.platform === 'darwin' ? 'darwin' : 'linux', outcomes };
}
export function validate(manifest, go, browser, withoutForbidden) {
  const failures = [];
  for (const entry of manifest.go) for (const name of entry.tests) {
    const got = go.outcomes?.[entry.package]?.[name], platforms = entry.onlyOn?.[name];
    if (platforms && !platforms.includes(go.goos)) {
      if (got && got !== 'skip') failures.push(entry.package + ' ' + name + ' ran on the wrong platform');
      continue;
    }
    const want = withoutForbidden && name === 'TestNoForbiddenTermsInTrackedFiles' ? 'skip' : 'pass';
    if (got !== want) failures.push(entry.package + ' ' + name + ' expected ' + want + ', got ' + (got || 'no result'));
  }
  for (const suite of manifest.browser) if (browser[suite] !== 'pass') failures.push(suite + ' expected pass, got ' + (browser[suite] || 'no result'));
  return failures;
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const [mode, input, output] = process.argv.slice(2);
  if (mode === 'go') {
    const module = readFileSync('go.mod','utf8').match(/^module\s+(\S+)/m)[1];
    writeFileSync(output, JSON.stringify(goOutcomes(readFileSync(input,'utf8'), module)) + '\n');
  } else if (mode === 'validate') {
    const files = readdirSync(output), go = JSON.parse(readFileSync(join(output,'guard-go-results.json'),'utf8'));
    if (go.schema !== 1 || go.goos !== 'windows') throw Error('Invalid Go guard outcome report.');
    const browser = {};
    for (const file of files.filter(f => /^guard-browser-results-.*\.json$/.test(f))) {
      const report = JSON.parse(readFileSync(join(output,file),'utf8'));
      if (report.schema !== 1) throw Error('Invalid browser guard outcome report.');
      for (const [name, state] of Object.entries(report.outcomes)) {
        if (name in browser) throw Error('Duplicate browser outcome: ' + name);
        browser[name] = state;
      }
    }
    const failures = validate(JSON.parse(readFileSync(input,'utf8')),go,browser,process.argv.includes('--without-forbidden'));
    for (const failure of failures) console.error(failure);
    process.exitCode = failures.length ? 1 : 0;
    if (!failures.length) console.log('Every listed guard was present and had its required outcome in the full jobs.');
  } else throw Error('Expected go or validate.');
}
