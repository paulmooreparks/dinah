// Run source-level admission and recovery checks in the normal suite inventory.
const { spawnSync } = require('node:child_process');
const path = require('node:path');
const result = spawnSync(process.execPath, ['--test', path.resolve(__dirname, '../../../../scripts/hidden-event-ingestion.test.cjs')], { encoding: 'utf8', windowsHide: true });
if (result.status !== 0) {
  process.stdout.write(result.stdout || ''); process.stderr.write(result.stderr || '');
  throw result.error || new Error('Hidden event budget regressions failed');
}
console.log('PASS hidden event admission, reveal and recovery budgets');
