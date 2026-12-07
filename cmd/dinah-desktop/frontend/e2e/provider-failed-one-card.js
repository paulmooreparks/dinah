// A provider that fails to start is shown where it is: on the Agents status item,
// on the chat that was opening, and on the held-messages card of a chat woken for
// its messages. The page also raised the provider's raw error as a card of its
// own, so one failed open showed two cards (7 December 2026).
const { launch } = require('./lib/page');
(async () => {
  const t = await launch({ state: { workspace: 'C:/Fixture', recent: ['C:/Fixture'] }, app: () => ({}) });
  const p = t.page;
  try {
    const raw = 'initialize Codex: context deadline exceeded';
    await p.evaluate(raw => __emit('agent:state', { provider: 'codex', state: 'failed', detail: raw, stateGen: 'fixture', stateVer: 2 }), raw);
    await new Promise(resolve => setTimeout(resolve, 1500));
    const cards = await p.evaluate(raw => Array.from(document.querySelectorAll('.toast, [data-notification-id]')).filter(el => el.textContent.includes(raw)).length, raw);
    t.ok('a provider that failed to start raises no raw error card (' + cards + ')', cards === 0);
    const logged = (await t.calls('Log')).filter(c => c[2] === 'error' && String(c[3]).includes(raw)).length;
    t.ok('and no error report of its own (' + logged + ')', logged === 0);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
