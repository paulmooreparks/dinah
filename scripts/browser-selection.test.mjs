import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readdirSync } from 'node:fs';
import { resolve } from 'node:path';
import { test } from 'node:test';
const directory = resolve('cmd/dinah-desktop/frontend/e2e');
function list(...args) {
  const result = spawnSync('pwsh', ['-NoProfile', '-File', resolve(directory, 'run.ps1'), ...args, '-List'], { encoding: 'utf8', windowsHide: true });
  assert.equal(result.status, 0, result.stdout + result.stderr);
  return result.stdout.trim().split(/\r?\n/).filter(line => line && !line.startsWith('Share '));
}
test('omitting selection lists every suite', () => {
  const expected = readdirSync(directory).filter(name => name.endsWith('.js')).map(name => name.slice(0, -3)).sort();
  assert.deepEqual(list().sort(), expected);
});
test('unselected shards partition the complete suite inventory once', () => {
  const full = list().sort();
  const shards = Array.from({ length: 8 }, (_, i) => list('-Shard', `${i + 1}/8`));
  for (const shard of shards) assert(shard.length > 0);
  assert.deepEqual(shards.flat().sort(), full);
});
