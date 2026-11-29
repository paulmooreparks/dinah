import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
export function policy(paths, { nightly = false, unknown = false } = {}) {
  return {
    fullAppearance: nightly || unknown || paths.some(p => /(?:^|\/)pudl(?:\/|\.)|theme|skin|appearance|\.css$/i.test(p)),
    vulnerabilities: nightly || unknown || paths.some(p => /(?:^|\/)(?:go\.(?:mod|sum)|package(?:-lock)?\.json|npm-shrinkwrap\.json)$/.test(p))
  };
}
const required = ['go', 'browser', 'guards', 'linuxGuards', 'coldStart'];
export function reusable(proof, expected) {
  return proof?.policy === 1 && proof.repository === expected.repository && proof.tree === expected.tree &&
    proof.extensionSha === expected.extensionSha && typeof proof.fullAppearance === 'boolean' && typeof proof.vulnerabilities === 'boolean' && (!expected.fullAppearance || proof.fullAppearance === true) &&
    (!expected.vulnerabilities || proof.vulnerabilities === true) && required.every(name => proof.checks?.[name] === 'success');
}
export function changes(event, kind, git = args => execFileSync('git', args, { encoding: 'utf8' })) {
  if (kind === 'schedule') return policy([], { nightly: true });
  const before = kind === 'pull_request' ? event.pull_request?.base?.sha : event.before;
  const after = kind === 'pull_request' ? event.pull_request?.head?.sha : event.after;
  if (![before, after].every(v => /^[a-f0-9]{40}$/.test(v || '') && !/^0+$/.test(v))) return policy([], { unknown: true });
  try {
    const range = kind === 'pull_request' ? before + '...' + after : before + '..' + after;
    return policy(git(['diff', '--name-only', '-z', range]).split('\0').filter(Boolean));
  } catch { return policy([], { unknown: true }); }
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  if (process.argv[2] === 'matches') {
    process.exitCode = reusable(JSON.parse(readFileSync(process.argv[3], 'utf8')), JSON.parse(readFileSync(process.argv[4], 'utf8'))) ? 0 : 1;
  } else {
    const event = JSON.parse(readFileSync(process.env.GITHUB_EVENT_PATH, 'utf8'));
    console.log(JSON.stringify(changes(event, process.env.GITHUB_EVENT_NAME)));
  }
}
