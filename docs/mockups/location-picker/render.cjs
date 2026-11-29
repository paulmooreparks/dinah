// This review driver changes only the rendered DOM of the existing picker.
// It does not implement the location-mode API.
const fs = require('fs');
const path = require('path');
const os = require('os');
const { launch, PAGE } = require('../../../cmd/dinah-desktop/frontend/e2e/lib/page');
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
  const page = t.page;
  try {
    await page.goto(PAGE);
    await t.waitReady();
    await page.evaluate(() => { window.__pickDone = dinahFilePicker.pick({ mode: 'save', title: 'Choose Location', okLabel: 'Use This Folder', start: '/workspaces/alpha/documents', name: '', saveKind: async dir => dir.ref && dir.ref.sourceId === 'local' && dir.writable ? { kind: 'file' } : { why: 'Choose a writable folder.' }, commit: () => { throw Error('This picture does not commit a selection.'); } }); });
    const dlg = page.locator('dialog.dinah-picker');
    await dlg.locator('[data-pick="ok"]').waitFor({ state: 'visible' });
    await page.waitForFunction(() => !document.querySelector('dialog.dinah-picker [data-pick="ok"]').disabled);
    const geometry = await dlg.evaluate(d => {
      const rect = e => { const r = e.getBoundingClientRect(); return {x:r.x,y:r.y,width:r.width,height:r.height}; };
      const field = d.querySelector('.fb-pick-field'), height = field.getBoundingClientRect().height;
      const before = {dialog:rect(d), browser:rect(d.querySelector('.fb-pick-browse'))};
      field.style.minHeight = height + 'px';
      field.querySelector('label').remove();
      field.querySelector('input').remove();
      d.querySelector('[data-pick="computer"]').remove();
      const folder = d.querySelector('[data-pick="folder"]');
      folder.style.visibility = 'hidden'; folder.disabled = true; folder.setAttribute('aria-hidden','true');
      return {before,after:{dialog:rect(d),browser:rect(d.querySelector('.fb-pick-browse'))}};
    });
    t.ok('the dialog and browser keep their existing bounds', JSON.stringify(geometry.before) === JSON.stringify(geometry.after));
    t.ok('location mode has no file name field or computer button', await dlg.locator('input[data-pick="input"], [data-pick="computer"]').count() === 0);
    t.ok('the caller confirmation label is shown', await dlg.locator('[data-pick="ok"]').textContent() === 'Use This Folder');
    for (const theme of ['light','dark']) {
      await page.evaluate(theme => document.documentElement.setAttribute('data-theme', theme), theme);
      await page.evaluate(() => document.fonts.ready);
      await t.settled();
      await dlg.screenshot({path:path.join(__dirname,theme+'.png')});
    }
    fs.writeFileSync(path.join(__dirname,'geometry.json'),JSON.stringify({base:'13380f11083fce3849a99f016176b72020bc5d16',geometry,scope:'Rendered review variant only; no location API implemented.'},null,2)+'\n');
    await dlg.locator('[data-pick="cancel"]').click();
    await page.evaluate(() => window.__pickDone);
  } finally { await t.close(); }
})().catch(e => { console.error(e); process.exitCode = 1; });
