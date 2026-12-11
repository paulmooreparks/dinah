'use strict';
// A/B/A and independently reviewed low-load references, on fresh copies of one invented seed.
const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const repo = path.resolve(process.env.DINAH_NATIVE_FIXTURE_REPO || '.');
const root = path.resolve(process.env.DINAH_NATIVE_FIXTURE_ROOT || '');
if (!process.env.DINAH_NATIVE_FIXTURE_ROOT || !process.env.DINAH_NATIVE_FIXTURE_REPO) throw Error('Use run.ps1 to supply an isolated root and repository.');
const { hiddenDesktop } = require(path.join(repo, 'cmd/dinah-desktop/frontend/e2e/lib/hidden-desktop.cjs'));
const seed = JSON.parse(fs.readFileSync(path.join(root, 'seed-layout.json'), 'utf8'));
const shell = ['workspace', 'in-progress', 'chat-browser', 'needs-you', 'bus'];
const labels = new Set(['3-baseline-cold-nested-ref', '3-baseline-cold-rail-ref', '38-baseline-cold-nested-A', '38-baseline-cold-nested-B', '38-baseline-cold-nested-A2']);
function config(label) {
  if (!labels.has(label)) throw Error('Unknown regression arm: ' + label);
  const count = Number(label.split('-')[0]);
  const chosen = count === 3 ? [0, 16, 37] : seed.ids.map((_, i) => i);
  const keys = chosen.map(i => seed.keys[i]);
  const q = new URLSearchParams(seed.layout.slice(1));
  q.set('open', [...shell, ...keys].join(','));
  q.set('top', seed.keys[37]);
  q.set('z.order', keys.join(','));
  for (const k of seed.keys) if (!keys.includes(k)) q.delete('p.' + k);
  return { count, chosen, keys, front: seed.keys[37], layout: '?' + q.toString(), construction: 'cold', overlap: 'baseline',
    mountAll: false, coverageMode: 'normal', pauseParked: false, localUpdate: label.includes('-nested-'), geometryMode: false,
    splitGate: false, cycle: false, workspace: seed.workspace };
}
function json(file, value) { fs.writeFileSync(file, JSON.stringify(value, null, 2)); }
function read(file) { return JSON.parse(fs.readFileSync(file, 'utf8')); }
async function run(label) {
  const cfg = config(label);
  const out = path.join(root, 'presentation-r1-' + label), preview = path.join(out, 'preview'), home = path.join(out, 'prepared-home');
  fs.mkdirSync(out); fs.cpSync(path.join(root, 'seed-home'), home, { recursive: true }); fs.mkdirSync(preview);
  const ui = read(path.join(home, 'ui-state.json'));
  ui.values['dinah-workbench-layout'] = cfg.layout;
  json(path.join(home, 'ui-state.json'), ui); json(path.join(out, 'fixture-config.json'), cfg);
  let settings = seed.settings, agent = path.join(root, 'bin', 'dinah.exe');
  if (cfg.localUpdate) {
    agent = path.join(root, 'bin', 'peer-tool-tick', 'claude.exe');
    const adapter = path.join(home, 'claude-agent-acp', '0.101.0', 'node_modules', '@agentclientprotocol', 'claude-agent-acp');
    fs.mkdirSync(path.join(adapter, 'dist'), { recursive: true });
    json(path.join(adapter, 'package.json'), { version: '0.101.0', engines: { node: '>=22' } });
    fs.writeFileSync(path.join(adapter, 'dist', 'index.js'), '// Invented peer.');
    settings = { ...seed.settings, providerExecutables: { claude: agent }, providerDiscovery: { folders: [path.dirname(agent)], providers: ['claude'] } };
  }
  const desktop = path.join(root, 'bin', 'dinah-desktop-presentation-nested-' + (label.endsWith('-nested-B') ? 'B' : 'A') + '.exe');
  const h = await hiddenDesktop({ desktop, agent, out: path.join(out, 'host'), preparedHome: home, nativeStartupProbe: true, setupShown: true, settings,
    extraEnv: { DINAH_STARTUP_SERVICE_TIMINGS: '1', DINAH_PREVIEW_DIR: preview, DINAH_PREVIEW_MODE: 'jitter',
      DINAH_FIXTURE_RAIL_EVENT_TRACE: path.join(out, 'engine-events.jsonl'), DINAH_FIXTURE_FRONT_KEY: seed.keys[37],
      DINAH_FIXTURE_WORKSPACE: seed.workspace, DINAH_FIXTURE_PRESENTATION_CONFIG: path.join(out, 'fixture-config.json'),
      DINAH_FIXTURE_PRESENTATION_LONG: '1', ...(cfg.localUpdate ? { DINAH_FIXTURE_RAIL_PEER_LOG: path.join(out, 'peer-events.jsonl') } : {}) } });
  let error;
  try {
    await h.start(); json(path.join(out, 'first-shell.json'), h.nativeStartup);
    const final = await h.until(() => { try { const d = read(path.join(out, 'host', 'entry.txt')); return d.ready.layoutSettled ? d : false; } catch { return false; } }, 'native views settled', 90000);
    json(path.join(out, 'views-ready.json'), final);
    const { captures, telemetry } = await h.until(() => {
      try {
        const done = read(path.join(preview, 'probe-done.json')), captures = read(path.join(preview, 'preview-timing.json')), telemetry = read(path.join(preview, 'visual-telemetry.json'));
        return done.captures === captures.length ? { captures, telemetry } : false;
      } catch { return false; }
    }, 'native capture and snapshot flush', 100000);
    const evidence = captures.map(x => ({ ...x, bytes: fs.existsSync(path.join(preview, x.File)) ? fs.statSync(path.join(preview, x.File)).size : null }));
    json(path.join(out, 'capture-receipt.json'), evidence);
    const marks = telemetry.marks.filter(e => e.kind.startsWith('presentation-'));
    const status = { label, successful: evidence.filter(x => x.Result.HResult === '00000000' && x.bytes > 0).length, total: evidence.length,
      phases: marks.map(e => ({ kind: e.kind, at: e.at, geometryUnchanged: e.geometryUnchanged, eligible: e.eligible, message: e.message, target: e.target ? { key: e.target.key, name: e.target.name } : undefined })),
      delivered: telemetry.marks.filter(e => e.kind === 'bridge-delivery').length, overflow: telemetry.overflow };
    json(path.join(out, 'status.json'), status); console.log('STATUS', JSON.stringify(status));
    const escaped = root.replace(/'/g, "''");
    const ps = "$p=Get-CimInstance Win32_Process -Filter \"Name='msedgewebview2.exe'\" | Where-Object {$_.CommandLine -like '*" + escaped + "*'}; $p | ForEach-Object {[pscustomobject]@{pid=$_.ProcessId;runtime=(Get-Item -LiteralPath $_.ExecutablePath).VersionInfo.ProductVersion}} | ConvertTo-Json; exit 0";
    fs.writeFileSync(path.join(out, 'runtime.json'), execFileSync('powershell.exe', ['-NoProfile', '-Command', ps], { windowsHide: true, encoding: 'utf8' }));
    if (status.phases.some(p => p.kind === 'presentation-error') || !status.phases.some(p => p.kind === 'presentation-complete')) throw Error('Fixture workload did not complete: ' + label);
  } catch (e) { error = e; } finally { await h.finish(error); }
  if (error) throw error;
}
(async () => { for (const label of process.argv.slice(2)) await run(label); })().catch(e => { console.error(e); process.exitCode = 1; });
