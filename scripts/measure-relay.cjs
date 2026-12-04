// Measures the private memory of the helper processes of N open chats, hidden, with the relay program beside the
// window program ("relay") or absent ("legacy"). Usage: node measure.cjs <bin> <e2e> <outRoot> <chats>
'use strict';
const fs = require('node:fs'), path = require('node:path');
const { spawnSync } = require('node:child_process');
const [bin, e2e, outRoot, chatsArg] = process.argv.slice(2);
const N = Number(chatsArg || 20);
const { hiddenDesktop } = require(path.join(e2e, 'lib', 'hidden-desktop.cjs'));

function memory(pids) {
  const list = pids.join(',');
  if (!pids.length || pids.some(p => !Number.isSafeInteger(p) || p <= 0)) throw Error('Invalid owned process IDs.');
  const r = spawnSync('powershell.exe', ['-NoProfile', '-Command', `$ErrorActionPreference='Stop'; @(Get-Process -Id ${list} | ForEach-Object { $p=$_; $parent=(Get-CimInstance Win32_Process -Filter ('ProcessId = '+$p.Id)).ParentProcessId; [pscustomobject]@{Id=$p.Id;ProcessName=$p.ProcessName;Path=$p.Path;Started=$p.StartTime.ToUniversalTime().ToString('o');Parent=$parent;PrivateMemorySize64=$p.PrivateMemorySize64;WorkingSet64=$p.WorkingSet64} }) | ConvertTo-Json -Compress`], { encoding: 'utf8', windowsHide: true });
  if (r.status !== 0) throw Error('Owned process measurement failed: ' + r.stderr);
  const v = JSON.parse(r.stdout || '[]');
  return Array.isArray(v) ? v : [v];
}
function verifyOwned(samples, desktop, expectedPath) {
  for (const p of samples) {
    if (path.resolve(p.Path).toLowerCase() !== path.resolve(expectedPath).toLowerCase()) throw Error('Unexpected helper path.');
    const seen = new Set(); let node = p;
    while (node.Id !== desktop.Id) {
      if (seen.has(node.Id) || seen.size >= 8 || Date.parse(node.Started) < Date.parse(desktop.Started)) throw Error('Helper ancestry is not owned.');
      seen.add(node.Id); node = memory([node.Parent])[0];
    }
    if (node.Started !== desktop.Started) throw Error('Desktop process identity changed.');
  }
}
const sleep = ms => new Promise(r => setTimeout(r, ms));

async function run(label, withRelay) {
  const out = path.join(outRoot, label);
  const t = await hiddenDesktop({ desktop: path.join(bin, 'dinah-desktop.exe'), command: path.join(bin, 'dinah.exe'), agent: path.join(bin, 'decisions-agent.exe'), out, setupShown: true });
  let failure = null, receipt = null;
  try {
    // The window registers its chats' helpers when each chat opens, so the relay program is placed first.
    if (withRelay) fs.copyFileSync(path.join(bin, 'dinah-mcp-relay.exe'), path.join(out, 'dinah-mcp-relay.exe'));
    await t.start();
    await t.call('NoteJudgementSetupShown');
    await t.call('SetAgentExecutable', 'devin', t.agent); await t.call('SetWorkspace', t.workspace);
    const sessions = [];
    for (let i = 1; i <= N; i++) {
      const s = await t.call('NewSessionWithProviderAt', t.workspace, 'devin');
      await t.call('RenameSession', s.sessionId, 'Relay ' + i);
      sessions.push(s.sessionId);
    }
    for (const id of sessions) await t.call('Send', id, 'fixture helper', null, null);
    const helpers = await t.until(() => { const h = t.records().filter(x => x.helper); return h.length >= N && h; }, N + ' helpers started');
    const errors = t.records().filter(x => x.helperError);
    if (helpers.length !== N || errors.length || new Set(helpers.map(h => h.helper)).size !== N) throw Error('Expected one connected helper per chat with no errors.');
    await sleep(8000);
    const pids = helpers.map(h => h.helper);
    const sample1 = memory(pids), desktop1 = memory([t.pid]);
    const expectedPath = path.join(out, withRelay ? 'dinah-mcp-relay.exe' : 'dinah-desktop.exe');
    verifyOwned(sample1, desktop1[0], expectedPath);
    await sleep(20000);
    const sample2 = memory(pids), desktop2 = memory([t.pid]);
    verifyOwned(sample2, desktop2[0], expectedPath);
    if (sample2.length !== N || sample2.some(p => !sample1.some(first => first.Id === p.Id && first.Started === p.Started))) throw Error('Helper process identity changed between samples.');
    const kb = v => v.map(p => p.PrivateMemorySize64);
    const sum = a => a.reduce((x, y) => x + y, 0);
    receipt = { label, chats: N, helperProgram: [...new Set(helpers.map(h => h.program))], helperErrors: errors, alive: sample2.length,
      helperPrivateBytes: kb(sample2), helperPrivateTotal: sum(kb(sample2)), helperPrivateMean: Math.round(sum(kb(sample2)) / Math.max(1, sample2.length)),
      helperPrivateTotalAt8s: sum(kb(sample1)), desktopPrivateBytesAt8s: desktop1[0] && desktop1[0].PrivateMemorySize64, desktopPrivateBytesAt28s: desktop2[0] && desktop2[0].PrivateMemorySize64,
      helperNames: [...new Set(sample2.map(p => p.ProcessName))] };
    receipt.ownedProcesses = sample2;
    receipt.desktopProcess = desktop2[0];
    fs.writeFileSync(path.join(out, 'finish-helpers'), '');
    await sleep(1500);
  } catch (e) { failure = e; }
  await t.finish(failure);
  if (failure) throw failure;
  return receipt;
}

(async () => {
  const results = [];
  for (const [label, withRelay] of [['legacy', false], ['relay', true]]) results.push(await run(label, withRelay));
  fs.writeFileSync(path.join(outRoot, 'summary.json'), JSON.stringify(results, null, 2));
  console.log(JSON.stringify(results.map(r => ({ label: r.label, chats: r.chats, helpers: r.helperProgram, alive: r.alive, meanMB: (r.helperPrivateMean / 1048576).toFixed(1), totalMB: (r.helperPrivateTotal / 1048576).toFixed(1), desktopMB: (r.desktopPrivateBytesAt28s / 1048576).toFixed(0) })), null, 1));
})().catch(e => { console.error(e && e.stack || e); process.exit(1); });
