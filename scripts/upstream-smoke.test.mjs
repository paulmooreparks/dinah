import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { test } from 'node:test';
const runner = resolve('cmd/dinah-desktop/frontend/e2e/run.ps1');
const sets = JSON.parse(readFileSync(resolve('cmd/dinah-desktop/frontend/e2e/suite-sets.json')));
function list(...args) {
  const result = spawnSync('pwsh', ['-NoProfile', '-File', runner, ...args, '-List'], { encoding: 'utf8', windowsHide: true });
  return { ...result, names: result.stdout.trim().split(/\r?\n/).filter(Boolean) };
}
test('upstream includes the mandatory smoke and all named content/document contracts', () => {
  const result = list('-Set', 'upstream');
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual([...result.names].sort(), [...sets.upstream].sort());
  for (const name of ['keyboard', 'host-menus-order', 'startup-stable', 'ui-state', 'content-save-outcomes', 'document-windows']) assert(result.names.includes(name));
});
test('changelog suites are added, deduplicated and validated', () => {
  const result = list('-Set', 'upstream', '-AdditionalSuites', 'media-viewer,keyboard');
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.names.length, sets.upstream.length + 1);
  assert(result.names.includes('media-viewer'));
  assert.notEqual(list('-Set', 'upstream', '-AdditionalSuites', 'missing-smoke-suite').status, 0);
});
test('a smoke run cannot silently become a shard or an Only selection', () => {
  assert.notEqual(list('-Set', 'upstream', '-Shard', '1/8').status, 0);
  assert.notEqual(list('-Set', 'upstream', '-Only', 'keyboard').status, 0);
});
