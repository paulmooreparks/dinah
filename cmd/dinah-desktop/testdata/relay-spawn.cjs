// Keep the provider's actual piped-stdio launch shape, without windowsHide.
const {spawn} = require('node:child_process');
const relay = spawn(process.argv[2], process.argv.slice(3), {
  stdio: ['pipe', 'pipe', 'pipe'], windowsHide: false
});
relay.on('error', error => { console.error(error.message); process.exitCode = 1; });
process.stdin.pipe(relay.stdin);
relay.stdout.pipe(process.stdout);
relay.stderr.pipe(process.stderr);
relay.stdin.on('error', error => {
  if (error.code !== 'EPIPE') { console.error(error.message); process.exitCode = 1; }
});
relay.on('exit', code => { process.stdin.destroy(); process.exitCode = code ?? 1; });
