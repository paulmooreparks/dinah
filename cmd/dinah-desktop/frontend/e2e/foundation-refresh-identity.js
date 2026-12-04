const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path');
const { launch, OUT } = require('./lib/page');
(async () => {
  const t = await launch({ init: () => {
    let real;
    Object.defineProperty(window, 'dinahSessionLifecycle', { configurable: true, get: () => real, set: value => {
      real = { create: adapter => { window.__identityStore = adapter.store; return value.create(adapter); } };
    } });
  }, app: () => {
    window.__identityVersion = 0;
    const info = () => ({ sessionId: 'identity', provider: 'claude', cwd: 'C:/Fixture', title: 'Invented identity', open: true, working: true });
    const row = (seq, role, text) => ({ foundation: true, seq: String(seq), role, text, provider: 'claude', providerSessionId: 'attachment', hostTurn: '1', messageComplete: true });
    const canvas = document.createElement('canvas'); canvas.width = 10; canvas.height = 10;
    const image = { url: canvas.toDataURL(), mimeType: 'image/png', width: 10, height: 10 };
    return { Sessions: async () => [info()], FoundationChat: async () => ({ ...info(), activeSessionId: 'attachment', workspace: 'C:/Fixture' }), ReadChatDisplayPrompts: async () => [],
      ReadChatDisplay: async () => ({ available: true, complete: true, messages: [row(1, 'you', 'Invented prompt'), row(2, 'agent', 'Unchanged **reply**.'), row(3, 'agent', __identityVersion ? 'Complete revised reply.' : 'Partial reply.'), { ...row(4, 'tool', __identityVersion ? 'Complete picture output' : 'Picture output'), toolCallId: 'picture', toolTitle: 'Picture step', toolStatus: __identityVersion ? 'completed' : 'in_progress', toolOutput: true, images: [image] }, ...(__identityVersion ? [row(5, 'agent', 'Final marker.')] : [])] }) };
  }});
  try {
    const p = t.page;
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'identity' }));
    await p.getByText('Partial reply.', { exact: true }).waitFor(); await t.settled();
    await p.evaluate(() => {
      const s = __identityStore.get('identity'); window.__oldIdentity = { log: s.log, rows: [1,2,3,4].map(seq => s.log.querySelector('[data-foundation-seq="'+seq+'"]')), group: s.log.querySelector('.work-group'), picture: s.log.querySelector('.sent-images img') };
      const draw = dinahChatText.draw; window.__identityDraws = 0; dinahChatText.draw = m => { __identityDraws++; return draw(m); };
      __identityVersion = 1; __emit('agent:update', { sessionId: 'identity', update: { sessionUpdate: 'foundation_changed' } });
    });
    await p.getByText('Final marker.', { exact: true }).waitFor(); await t.settled();
    const result = await p.evaluate(() => {
      const s = __identityStore.get('identity'); const rows = [1,2,3,4].map(seq => s.log.querySelector('[data-foundation-seq="'+seq+'"]'));
      return { log: s.log === __oldIdentity.log, rows: rows.map((row,i) => row === __oldIdentity.rows[i]), group: s.log.querySelector('.work-group') === __oldIdentity.group, picture: s.log.querySelector('.sent-images img') === __oldIdentity.picture, toolText: rows[3].querySelector('.tool-output').textContent, text: rows[2].querySelector('.msg-text').textContent, pictures: rows[3].querySelectorAll('.sent-images img').length, draws: __identityDraws };
    });
    fs.mkdirSync(OUT,{recursive:true}); fs.writeFileSync(path.join(OUT,'identity.json'),JSON.stringify(result,null,2));
    await t.shot('foundation-refresh-identity');
    assert.equal(result.log,true); assert.deepEqual(result.rows,[true,true,true,true]); assert.equal(result.text,'Complete revised reply.'); assert.equal(result.pictures,1);
    assert.equal(result.group,true); assert.equal(result.picture,true); assert.equal(result.toolText,'Complete picture output');
    assert.ok(result.draws <= 2,'only changed and new messages may need Markdown drawing');
    const repeated = await p.evaluate(async () => {
      const s = __identityStore.get('identity'), log = s.log, rows = Array.from(log.querySelectorAll('[data-foundation-seq]'));
      __identityDraws = 0; __emit('agent:update', { sessionId: 'identity', update: { sessionUpdate: 'foundation_changed' } });
      while (s.boundedRefresh) await s.boundedRefresh;
      return { sameLog: s.log === log, sameRows: rows.every((row,i) => s.log.querySelectorAll('[data-foundation-seq]')[i] === row), draws: __identityDraws };
    });
    assert.deepEqual(repeated,{sameLog:true,sameRows:true,draws:0});
    fs.writeFileSync(path.join(OUT,'identity.json'),JSON.stringify({ ...result,repeated },null,2));
    t.ok('admitted refresh preserves the log and stable rows, updates text and retains the picture',true);
  } finally { await t.close(); }
})().catch(error => { console.error(error); process.exitCode=1; });
