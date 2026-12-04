const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path');
const { launch, OUT } = require('./lib/page');
(async () => {
  const t = await launch({ viewport: { width: 1600, height: 1000 }, app: () => {
    const info = () => ({ sessionId: 'pin-fixture', provider: 'claude', cwd: 'C:/Fixture', title: 'Invented pinned prompt', open: true });
    return { AgentProviders: async () => [{ id: 'claude', name: 'Claude', installed: true, available: true }], Sessions: async () => [info()], FoundationChat: async () => ({ ...info(), activeSessionId: 'invented-attachment' }), ReadChatDisplayPrompts: async () => [], ReadChatDisplay: async () => ({ available: true, complete: true, messages: [
      { foundation: true, seq: '1', role: 'you', text: 'Invented receiving prompt. ' + 'Read the quiet workshop description and keep all complete paragraphs visible. '.repeat(10) },
      { foundation: true, seq: '2', role: 'agent', text: Array.from({ length: 30 }, (_, i) => 'Paragraph ' + i + '. ' + 'An invented workshop has a wooden bench and carefully stored tools. '.repeat(3)).join('\n\n') + '\n\nINVENTED_DONE' }
    ] }) };
  }});
  try {
    const p = t.page;
    await p.evaluate(() => dinahWorkbench.open({ kind: 'chat-session', workspace: 'C:/Fixture', path: 'pin-fixture' }));
    await p.getByText('INVENTED_DONE', { exact: true }).waitFor(); await t.settled();
    const activity = p.locator('.win.active [data-view-id="activity"]'); await activity.hover(); await p.mouse.wheel(0,-100);
    await p.waitForFunction(() => document.querySelector('.win.active [data-view-id="activity"]').dataset.following === 'false');
    await p.evaluate(() => {
      const win = document.querySelector('.win.active'), view = win.querySelector('[data-view-id="activity"]'), pin = win.querySelector('[data-view-id="pin"]');
      const prompt = view.querySelector('[data-foundation-seq="1"]'), line = view.querySelector('[data-foundation-seq="2"] .msg-text p').firstChild;
      const range = document.createRange(); range.setStart(line,0); range.setEnd(line,Math.min(10,line.length));
      window.__pinMeasure = () => { const r = range.getBoundingClientRect(), v = view.getBoundingClientRect(); return { at: performance.now(), relative: r.top-v.top, lineHeight:r.height, viewport:v.height, scrollTop:view.scrollTop, extent:view.scrollHeight, pinHidden:pin.hidden, pinHeight:pin.offsetHeight, promptBottom:prompt.getBoundingClientRect().bottom-v.top }; };
      view.scrollTop += prompt.getBoundingClientRect().bottom-view.getBoundingClientRect().top+8;
      window.__pinTrace = { scroll:[], frames:[], wheel:[] };
      window.addEventListener('scroll', event => { if (event.target === view && __pinTrace.active) __pinTrace.scroll.push(__pinMeasure()); },true);
      view.addEventListener('wheel',event=>{if(__pinTrace.active)__pinTrace.wheel.push({at:performance.now(),delta:event.deltaY});},{capture:true,passive:true});
    });
    await t.settled();
    const before = await p.evaluate(() => __pinMeasure()); assert.equal(before.pinHidden,false); assert.ok(before.promptBottom<=-4 && before.promptBottom>=-12); assert.ok(before.relative>=0 && before.relative<before.viewport);
    await t.shot('pin-place-before');
    await p.evaluate(() => { __pinTrace.active=true; function frame(){if(!__pinTrace.active)return;__pinTrace.frames.push(__pinMeasure());requestAnimationFrame(frame);} requestAnimationFrame(frame); });
    await p.mouse.wheel(0,-24); await p.waitForFunction(() => __pinMeasure().pinHidden); await t.settled();
    const after = await p.evaluate(() => { __pinTrace.active=false; return { final:__pinMeasure(),trace:__pinTrace }; });
    const input = after.trace.scroll.find(f=>!f.pinHidden && f.promptBottom>=4);
    assert.ok(input,'capture the actual browser scroll before the hide handler');
    const result = { before, input, after:after.final, intendedDelta:input.scrollTop-before.scrollTop, intendedLineMovement:input.relative-before.relative, hideLineMovement:after.final.relative-input.relative, trace:after.trace };
    fs.mkdirSync(OUT,{recursive:true});fs.writeFileSync(path.join(OUT,'pin-place.json'),JSON.stringify(result,null,2));await t.shot('pin-place-after');
    assert.ok(Math.abs(result.intendedLineMovement+result.intendedDelta)<=1);
    assert.ok(Math.abs(result.hideLineMovement)<=1,'pin hide must keep the visible line in the place reached by the intended scroll');
    assert.ok(after.final.relative>=0 && after.final.relative<after.final.viewport);
    await p.evaluate(() => { __pinTrace.scroll=[]; __pinTrace.frames=[]; __pinTrace.wheel=[]; __pinTrace.active=true; });
    await p.mouse.wheel(0,24); await p.waitForFunction(() => !__pinMeasure().pinHidden); await t.settled();
    const reverse = await p.evaluate(() => { __pinTrace.active=false; return { final:__pinMeasure(),trace:__pinTrace }; });
    const reverseInput = reverse.trace.scroll.find(f=>f.pinHidden && f.promptBottom<4);
    assert.ok(reverseInput); assert.ok(Math.abs(reverse.final.relative-reverseInput.relative)<=1,'pin show must not add movement to the reverse gesture');
    result.reverse = { input:reverseInput, after:reverse.final, trace:reverse.trace };
    fs.writeFileSync(path.join(OUT,'pin-place.json'),JSON.stringify(result,null,2));
    await activity.focus(); await p.keyboard.press('Control+Home'); await p.waitForFunction(()=>__pinMeasure().scrollTop===0 && __pinMeasure().pinHidden); await t.settled();
    assert.equal(await p.evaluate(()=>__pinMeasure().scrollTop),0); assert.equal(await p.evaluate(()=>__pinMeasure().pinHidden),true);
    await activity.focus(); await p.keyboard.press('Control+End'); await p.waitForFunction(()=>{const view=document.querySelector('.win.active [data-view-id="activity"]');return view.dataset.following==='true'&&view.scrollHeight-view.clientHeight-view.scrollTop<=2;}); await t.settled();
    assert.ok(await activity.evaluate(view=>view.dataset.following==='true' && view.scrollHeight-view.clientHeight-view.scrollTop<=2));
    t.ok('pin hide preserves the line reached by a real upward wheel gesture',true);
  } finally { await t.close(); }
})().catch(error=>{console.error(error);process.exitCode=1;});
