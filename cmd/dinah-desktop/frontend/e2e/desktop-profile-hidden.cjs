'use strict';
const fs = require('node:fs'), path = require('node:path'), http = require('node:http');
const { spawnSync } = require('node:child_process');
const { hiddenDesktop } = require('./lib/hidden-desktop.cjs');
const [desktop, agent, out] = process.argv.slice(2);

function request(url, token) {
  return new Promise((resolve, reject) => {
    const req = http.get(url, { headers: token ? { Authorization: 'Bearer ' + token } : {} }, res => {
      const chunks = [];
      res.on('data', chunk => chunks.push(chunk));
      res.on('error', reject);
      res.on('end', () => resolve({ status: res.statusCode, data: Buffer.concat(chunks) }));
    });
    req.setTimeout(10000, () => req.destroy(Error('Profile request timed out')));
    req.on('error', reject);
  });
}

(async () => {
  const t = await hiddenDesktop({ desktop, agent, out, profiling: true });
  let failure = null;
  try {
    await t.start();
    const dir = path.join(t.home, 'diagnostics', 'profiling');
    const file = await t.until(() => fs.existsSync(dir) && fs.readdirSync(dir).find(name => name.startsWith('desktop-profile-')), 'the private profiling receipt');
    const receipt = JSON.parse(fs.readFileSync(path.join(dir, file), 'utf8'));
    t.check('The receipt belongs to the isolated hidden program.', receipt.pid === t.pid && new URL(receipt.url).hostname === '127.0.0.1');
    t.check('The real endpoint refuses a missing token.', (await request(receipt.url + '/debug/pprof/heap')).status === 401);
    t.check('The real endpoint refuses forced GC.', (await request(receipt.url + '/debug/pprof/heap?gc=1', receipt.token)).status === 400);
    for (const [name, route] of [['heap', '/debug/pprof/heap'], ['cpu', '/debug/pprof/profile?seconds=1']]) {
      const result = await request(receipt.url + route, receipt.token);
      t.check('The hidden program returns a binary ' + name + ' profile.', result.status === 200 && result.data[0] === 0x1f && result.data[1] === 0x8b);
      const profile = path.join(out, name + '.pb.gz');
      fs.writeFileSync(profile, result.data, { mode: 0o600 });
      const opened = spawnSync('go', ['tool', 'pprof', '-top', profile], { windowsHide: true, encoding: 'utf8' });
      fs.writeFileSync(path.join(out, name + '-top.txt'), (opened.stdout || '') + (opened.stderr || ''));
      t.check('go tool pprof opens the hidden program ' + name + ' profile.', opened.status === 0);
    }
    const logs = [path.join(out, 'desktop.log'), ...fs.readdirSync(t.home).filter(name => name.endsWith('.log')).map(name => path.join(t.home, name))];
    t.check('Ordinary fixture logs exclude the bearer token.', logs.every(file => !fs.existsSync(file) || !fs.readFileSync(file, 'utf8').includes(receipt.token)));
    t.check('The page reported no errors.', t.errors.length === 0, t.errors);
    t.keep({ pid: t.pid, heap: 'heap.pb.gz', cpu: 'cpu.pb.gz', forcedGC: false });
  } catch (error) { failure = error; console.log('FAIL the profiling proof could not finish :: ' + String(error.stack || error)); }
  await t.finish(failure);
})();
