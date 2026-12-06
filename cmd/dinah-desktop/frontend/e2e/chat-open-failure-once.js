// A chat that fails to open is tried once. The engine's events for a failed
// opening say the chat opened and then closed; an older engine also left
// historyLoading set on the closed chat. The page took that as a background
// opening to join and opened the chat again, which failed again, and so on:
// one click made eleven to a hundred attempts and as many error toasts, seen
// on the real hidden desktop on 6 December 2026.
const { launch } = require('./lib/page');

(async () => {
  const t = await launch({ app: () => {
    const info = (extra) => Object.assign({ sessionId: 'failing', provider: 'devin', cwd: 'C:/Fixture', title: 'Failing Chat', open: false, working: false }, extra);
    window.__opens = 0;
    return {
      Sessions: async () => [info()],
      FoundationChat: async () => Object.assign(info(), { workspace: 'C:/Fixture', activeSessionId: 'attachment' }),
      ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: true, messages: [{ foundation: true, seq: '1', role: 'agent', text: 'Saved reply.', provider: 'devin', messageComplete: true }] }),
      OpenSessionAt: async () => {
        const gen = 'attempt-' + (++window.__opens);
        // The events of one failed attempt, in the order the engine sent them.
        window.__emit('agent:session', info({ open: true, historyLoading: true, stateGen: gen, stateVer: 1 }));
        await new Promise(resolve => setTimeout(resolve, 30));
        window.__emit('agent:session', info({ open: false, historyLoading: true, stateGen: gen, stateVer: 2 }));
        throw Error('The stand-in agent refuses to load this session.');
      },
      SessionOptions: async () => []
    };
  } });
  const p = t.page;
  try {
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'failing' }));
    await p.waitForFunction(() => window.__opens >= 1);
    // The repeats came every 100 ms or so; three seconds leaves no doubt.
    await new Promise(resolve => setTimeout(resolve, 3000));
    const opens = await p.evaluate(() => window.__opens);
    t.ok('a chat that fails to open is tried once, not again by itself (' + opens + ' attempts)', opens === 1);
    const toasts = await p.evaluate(() => document.querySelectorAll('.toast').length);
    t.ok('the failure is reported at most once (' + toasts + ' toasts)', toasts <= 1);
    // Opening the chat again is the person's choice, and it is tried again once.
    await p.evaluate(() => window.dinahOpenChat('failing'));
    await p.waitForFunction(() => window.__opens >= 2);
    await new Promise(resolve => setTimeout(resolve, 2000));
    const again = await p.evaluate(() => window.__opens);
    t.ok('opening the chat again tries it once more (' + again + ' attempts in all)', again === 2);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
