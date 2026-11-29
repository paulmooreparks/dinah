const path = require('path');
const os = require('os');
const { launch, PAGE } = require('./lib/page');
const base = path.join(os.tmpdir(), 'Fixture');
(async () => {
  const t = await launch({
    viewport: { width: 1280, height: 900 },
    args: { base, sep: path.sep },
    state: { workspace: base, workspaceId: 'w1', workspaceRecords: [{ id: 'w1', name: 'Alpha Delivery', mountAlias: 'alpha', primarySourceId: 'local', sources: [
      { id: 'local', name: 'Working Documents', mountAlias: 'documents', kind: 'local-folder', path: base },
      { id: 'wiki', name: 'Team Wiki', mountAlias: 'wiki', kind: 'sample-wiki' }] }], recent: [base] },
    app: (args) => {
      // An entry of the local folder is local, as Go marks it, whether or
      // not it can be written; the wiki's entries are not.
      const item = (p, title, directory, kind, source, extra) => Object.assign({ path: p, title, directory, kind, actions: directory ? ['list'] : ['read', 'preview', 'edit-text', 'open-external', 'rename'] },
        source ? { ref: { workspaceId: 'w1', sourceId: source, path: p.split('/').slice(4).join('/') } } : {}, source === 'local' ? { local: true } : {}, extra || {});
      const entries = [
        item('/', '/', true, 'catalog'), item('/workspaces', 'Workspaces', true, 'catalog'),
        Object.assign(item('/workspaces/alpha', 'Alpha Delivery', true, 'workspace'), { ref: { workspaceId: 'w1', sourceId: '', path: '' } }),
        item('/workspaces/alpha/documents', 'Working Documents', true, 'local-folder', 'local', { writable: true }),
        item('/workspaces/alpha/documents/Drafts', 'Drafts', true, 'directory', 'local', { writable: true }),
        item('/workspaces/alpha/documents/locked', 'locked', true, 'directory', 'local'),
        item('/workspaces/alpha/documents/readme.md', 'readme.md', false, 'file', 'local', { writable: true }),
        item('/workspaces/alpha/documents/note.md', 'note.md', false, 'sample-note', 'local', { writable: true }),
        item('/workspaces/alpha/wiki', 'Team Wiki', true, 'sample-wiki', 'wiki'),
        item('/workspaces/alpha/wiki/P-1', 'Design Page', false, 'page', 'wiki', { url: 'https://wiki.example/P-1', actions: ['read', 'preview'] })
      ];
      const stat = p => { const found = entries.find(x => x.path === p); if (!found) throw Error('Resource unavailable'); return JSON.parse(JSON.stringify(found)); };
      return {
        ReadUIState: async () => JSON.parse(localStorage.getItem('fixture-ui') || '{"version":1,"values":{}}'), SaveUIState: async value => localStorage.setItem('fixture-ui', JSON.stringify(value)),
        StatWorkspaceMount: async p => stat(p),
        StatWorkspaceMountExpected: async p => stat(p),
        ResolveWorkspaceResourceMount: async ref => stat(entries.find(x => x.ref && x.ref.workspaceId === ref.workspaceId && x.ref.sourceId === ref.sourceId && x.ref.path === (ref.path || '')).path),
        ListWorkspaceMountsExpected: async (p, start, limit) => window.go.main.App.ListWorkspaceMounts(p, start, limit),
        ListWorkspaceMounts: async p => ({ entries: entries.filter(x => x.path !== '/' && (x.path.slice(0, x.path.lastIndexOf('/')) || '/') === p).map(x => stat(x.path)), nextStart: -1 }),
        PreviewWorkspaceResource: async ref => ({ resource: null, blocks: [{ line: 1, html: '<p>' + ref.path + '</p>' }], problems: [] }),
        // Go's answer on this system: the folder's own path joined with the
        // system's separator, as package filepath joins it.
        WorkspaceLocalPath: async ref => { if (ref.sourceId !== 'local') throw Error('this operation needs a mounted local file'); return [args.base].concat(ref.path ? ref.path.split('/') : []).join(args.sep); },
        ShowWorkspaceResource: async ref => { window.__shown.push(ref); },
        RenameDocumentFile: async () => { throw Error('not renamed in this suite'); },
        OpenWorkspaceResource: async ref => { window.__opened.push(ref); },
        CreateWorkspaceFolder: async (ref, name) => { const made = item('/workspaces/alpha/documents/' + (ref.path ? ref.path + '/' : '') + name, name, true, 'directory', 'local', { writable: true }); entries.push(made); return JSON.parse(JSON.stringify(made)); }
      };
    },
    init: () => { window.__shown = []; window.__opened = []; },
    goto: false,
  });
  const p = t.page, dlg = p.locator('dialog.dinah-picker');
  const shape = () => dlg.evaluate(d => {
    const rect = e => { const r=e.getBoundingClientRect(); return [r.x,r.y,r.width,r.height]; };
    return {dialog:rect(d),browser:rect(d.querySelector('.fb-pick-browse')),bar:rect(d.querySelector('.fb-pick-bar'))};
  });
  const open = async (mode='location') => {
    await p.evaluate(mode => {
      window.__resolved=false; window.__selection=null; window.__commits=0; window.__allowed=true; window.__gateCalls=0;
      window.__pickDone=dinahFilePicker.pick({mode,title:'Choose Parent',okLabel:'Use This Page',start:'/workspaces/alpha/documents',name:'copy.md',
        saveKind:async dir => { __gateCalls++; if (window.__holdGate) { window.__holdGate=false; await new Promise(resolve => { window.__releaseGate=resolve; }); } return __allowed && dir.writable ? {kind:'file'} : {why:'This parent does not allow a new child.'}; },
        commit:() => { __commits++; return true; }
      }).then(value => { __resolved=true; __selection=value; return value; });
    },mode);
    await p.waitForFunction(() => { const b=document.querySelector('dialog.dinah-picker [data-pick="ok"]'); return b && !b.disabled; });
  };
  const cancel = async () => { await dlg.locator('[data-pick="cancel"]').click(); return p.evaluate(() => __pickDone); };
  const menu = p.locator('.context-menu:popover-open');
  const menuLabels = async target => { await target.click({button:'right'}); await menu.waitFor(); const labels=await menu.locator('.menubar-words').allTextContents(); await p.keyboard.press('Escape'); return labels; };
  try {
    await p.goto(PAGE); await t.waitReady();
    await open('save'); const normal=await shape(); await cancel();
    await open(); const location=await shape();
    t.ok('location bounds match the normal dialog and browser',JSON.stringify(normal)===JSON.stringify(location));
    for (const theme of ['light','dark']) {
      await p.evaluate(value=>document.documentElement.setAttribute('data-theme',value),theme);
      await t.settled(); await t.shot('location-'+theme);
    }
    await p.evaluate(()=>document.documentElement.setAttribute('data-theme','light'));
    t.ok('the title and confirmation label come from the caller',await dlg.locator('.dialog-title').textContent()==='Choose Parent'&&await dlg.locator('[data-pick="ok"]').textContent()==='Use This Page');
    t.ok('location mode has no name field or computer button',await dlg.locator('[data-pick="input"], [data-pick="label"], [data-pick="computer"]').count()===0);
    t.ok('location mode has no new-folder control',await dlg.locator('[data-pick="folder"]').count()===0);
    const file=dlg.locator('tr[data-name="readme.md"]'), folder=dlg.locator('tr[data-name="Drafts"]');
    t.ok('files remain visible',await file.isVisible());
    const fileRows=await menuLabels(file), folderRows=await menuLabels(folder), background=await menuLabels(dlg.locator('[data-fb="main"]'));
    t.ok('entry and background menus have no writing action',[...fileRows,...folderRows,...background].every(x=>!['Rename…','New Folder…','Save','Use This Page','Upload…','Delete'].includes(x)));
    await file.dblclick(); await p.keyboard.press('Enter');
    t.ok('opening a file cannot choose or save it',await p.evaluate(()=>!__resolved&&__commits===0));
    await dlg.locator('tr[data-name="locked"]').dblclick();
    await p.waitForFunction(()=>{const d=document.querySelector('dialog.dinah-picker');return d.querySelector('[data-pick="readonly"]').textContent.includes('does not allow');});
    t.ok('an ineligible parent disables confirmation and keeps the not-allowed mark',await dlg.locator('[data-pick="ok"]').isDisabled()&&await dlg.locator('[data-pick="readonly"] .glyph').count()===1);
    t.ok('eligibility changes do not move the browser',JSON.stringify(location)===JSON.stringify(await shape()));
    await dlg.locator('[data-pick="up"]').click(); await p.waitForFunction(()=>!document.querySelector('dialog.dinah-picker [data-pick="ok"]').disabled);
    await p.evaluate(()=>{window.__allowed=false;}); await dlg.locator('[data-pick="ok"]').click();
    await p.waitForFunction(()=>document.querySelector('dialog.dinah-picker [data-pick="readonly"]').textContent.includes('does not allow'));
    t.ok('confirmation rechecks the parent and rejects revoked eligibility',await p.evaluate(()=>!__resolved&&__commits===0));
    t.ok('cancel returns false',await cancel()===false);
    await open(); await file.click(); await dlg.locator('[data-pick="ok"]').click();
    const selected=await p.evaluate(()=>__pickDone);
    t.ok('location returns only the displayed parent',Object.keys(selected).join(',')==='dir'&&selected.dir.path==='/workspaces/alpha/documents'&&selected.dir.directory);
    t.ok('selection bypasses the save callback and rechecks eligibility',await p.evaluate(()=>__commits===0&&__gateCalls>=2));
    const sizeWritesBefore=await p.evaluate(()=>__bridgeCalls.filter(c=>c[0]==='SaveUIState').length);
    await open();
    await dlg.evaluate(d=>{d.style.width='940px';});
    await t.settled();
    t.ok('location resize writes no size preference',await p.evaluate(()=>__bridgeCalls.filter(c=>c[0]==='SaveUIState').length)===sizeWritesBefore);
    await cancel();
    const writes=await p.evaluate(()=>__bridgeCalls.filter(c=>/Create|Rename|Write|SaveDocument|Upload|Delete/.test(c[0])));
    t.ok('browsing and selecting write no resource',writes.length===0,JSON.stringify(writes));
    await open(); await p.evaluate(()=>{window.__holdGate=true;});
    await dlg.locator('[data-pick="ok"]').click(); await p.waitForFunction(()=>!!window.__releaseGate);
    await dlg.locator('tr[data-name="Drafts"]').dblclick();
    await p.evaluate(()=>{window.__holdGate=false;window.__releaseGate();});
    await p.waitForFunction(()=>!document.querySelector('dialog.dinah-picker [data-pick="ok"]').disabled);
    t.ok('a late confirmation cannot return a parent left during the check',await p.evaluate(()=>!__resolved));
    await cancel();
    const invalid=await p.evaluate(async()=>{try{await dinahFilePicker.pick({mode:'location'});return false;}catch(e){return true;}});
    t.ok('location requires caller labels and the eligibility gate',invalid);
  } finally { await t.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
