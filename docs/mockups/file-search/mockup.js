/* This review fixture reads no files and calls no service. */
(function () {
  'use strict';
  const $ = id => document.getElementById(id);
  const sources = {
    atlas: { workspaceName: 'Atlas', sourceName: 'Main folder', folder: 'C:/Examples/Atlas', workspaceOpen: true, watching: 'Watched' },
    beacon: { workspaceName: 'Beacon', sourceName: 'Project folder', folder: 'D:/Examples/Beacon', workspaceOpen: false, watching: 'Rescan only' },
    'atlas-archive': { workspaceName: 'Atlas', sourceName: 'Archive folder', folder: 'E:/Examples/Atlas', workspaceOpen: false, watching: 'Watched' }
  };
  const rows = [
    { id: 'atlas-plan', kind: 'file', title: 'plan.md', workspaceId: 'atlas', sourceId: 'main', relativePath: 'planning/plan.md', fileType: 'md', modifiedAt: '2026-11-27T06:00:00Z', availability: 'available', excerpt: 'The handover includes a checklist and a folder of reference pictures.', recent: true },
    { id: 'beacon-plan', kind: 'file', title: 'plan.md', workspaceId: 'beacon', sourceId: 'project', relativePath: 'release/plan.md', fileType: 'md', modifiedAt: '2026-11-25T08:20:00Z', availability: 'available', excerpt: 'Review the handover with the support team before release.' },
    { id: 'archive-plan', kind: 'file', title: 'plan.md', workspaceId: 'atlas-archive', sourceId: 'archive', relativePath: 'planning/plan.md', fileType: 'md', modifiedAt: '2026-10-10T07:00:00Z', availability: 'available', excerpt: 'The earlier handover used the autumn schedule.' },
    { id: 'atlas-checklist', kind: 'file', title: 'checklist.txt', workspaceId: 'atlas', sourceId: 'main', relativePath: 'release/checklist.txt', fileType: 'txt', modifiedAt: '2026-11-28T01:00:00Z', availability: 'available', excerpt: 'Complete the handover, verify links and record the release.' },
    { id: 'handover', kind: 'deliverable', deliverableId: 'delivery-1', revisionId: 'revision-2', title: 'Release handover', workspaceId: 'atlas', sourceId: 'main', relativePath: 'output/handover.md', fileType: 'md', modifiedAt: '2026-11-27T06:00:00Z', markedAt: '2026-11-27T06:05:00Z', availability: 'available', originatingChat: { busId: 'fixture-chat', title: 'Prepare release handover', available: true } },
    { id: 'missing', kind: 'deliverable', deliverableId: 'delivery-2', revisionId: 'revision-1', title: 'Review pack', workspaceId: 'beacon', sourceId: 'project', relativePath: 'output/review-pack.pdf', fileType: 'pdf', modifiedAt: '2026-11-24T07:00:00Z', markedAt: '2026-11-24T07:10:00Z', availability: 'missing', originatingChat: { busId: 'fixture-review', title: 'Prepare review pack', available: true } },
    { id: 'offline', kind: 'deliverable', deliverableId: 'delivery-3', revisionId: 'revision-1', title: 'Archive summary', workspaceId: 'atlas-archive', sourceId: 'archive', relativePath: 'output/summary.md', fileType: 'md', modifiedAt: '2026-10-10T07:00:00Z', markedAt: '2026-10-10T07:10:00Z', availability: 'offline', originatingChat: null }
  ].map(row => Object.assign({}, sources[row.workspaceId], row));
  const fields = ['scenario', 'coverage', 'scope', 'match', 'workspace', 'type', 'date'];
  function locationText(row, detail = false) { return row.workspaceName + ' · ' + row.sourceName + (detail ? ' · ' + row.folder : ''); }
  function dateText(value) { return new Date(value).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }); }
  function node(tag, text, className) { const el = document.createElement(tag); el.textContent = text; if (className) el.className = className; return el; }
  function available(row) { return row.availability !== 'available' ? row.availability : $('coverage').value === 'offline' && row.workspaceId === 'atlas-archive' ? 'offline' : 'available'; }
  function saveURL(extra = {}) {
    const u = new URL(location.href);
    fields.forEach(id => u.searchParams.set(id, $(id).value));
    u.searchParams.set('q', $('go-to-filter').value);
    Object.entries(extra).forEach(([key, value]) => value === null ? u.searchParams.delete(key) : u.searchParams.set(key, value));
    history.replaceState(null, '', u);
  }
  function openFile(row) {
    if (available(row) !== 'available') return;
    const wasClosed = !sources[row.workspaceId].workspaceOpen;
    sources[row.workspaceId].workspaceOpen = true;
    $('go-to').close(); $('preview').hidden = false;
    $('preview-workspace').textContent = locationText(row, true);
    $('preview-title').textContent = row.title;
    $('preview-path').textContent = row.relativePath;
    $('preview-copy').textContent = row.excerpt || 'This is the saved deliverable. The original file stays in its workspace folder.';
    $('preview-status').textContent = wasClosed ? 'Workspace opened. File opened here. No chat was started.' : 'File opened in its workspace.';
    saveURL({ file: row.id });
  }
  function details(row) {
    $('deliverable-title').textContent = row.title;
    $('deliverable-detail').replaceChildren();
    const values = { Workspace: locationText(row, true), File: row.relativePath, Status: available(row) === 'missing' ? 'Missing file' : available(row) === 'offline' ? 'Folder offline. File status is unknown.' : 'Available', Marked: dateText(row.markedAt), Revision: row.revisionId, 'Originating chat': row.originatingChat?.title || 'Unavailable' };
    Object.entries(values).forEach(([key, value]) => $('deliverable-detail').append(node('dt', key), node('dd', value)));
    if (row.originatingChat?.available) {
      const dt = node('dt', 'Chat'), dd = document.createElement('dd'), button = node('button', 'Open Chat', 'btn btn-sm');
      button.type = 'button'; button.onclick = () => { $('deliverable-dialog').close(); $('go-to').close(); $('preview').hidden = false; $('preview-workspace').textContent = locationText(row, true); $('preview-title').textContent = row.originatingChat.title; $('preview-path').textContent = 'Originating chat'; $('preview-copy').textContent = 'This invented conversation records how the deliverable was prepared.'; $('preview-status').textContent = 'Existing chat opened. No agent request was sent.'; saveURL({ chat: row.originatingChat.busId }); };
      dd.append(button); $('deliverable-detail').append(dt, dd);
    }
    $('deliverable-dialog').showModal();
  }
  function draw() {
    const stage = $('scenario').value, contentMode = stage === 'contents' && $('match').value === 'contents', q = $('go-to-filter').value.trim().toLowerCase();
    $('go-to-title').textContent = stage === 'deliverables' ? 'Deliverables' : 'Find and Open';
    $('match-label').hidden = $('match-wrap').hidden = stage !== 'contents';
    $('filters').hidden = stage === 'names';
    const pdf = $('type').querySelector('[value="pdf"]');
    pdf.hidden = pdf.disabled = contentMode;
    if (contentMode && $('type').value === 'pdf') $('type').value = '';
    $('go-to-filter').placeholder = stage === 'deliverables' ? 'Find a deliverable' : contentMode ? 'Find words inside text files' : 'Find a file by name or path';
    let found = rows.filter(row => (stage === 'deliverables') === (row.kind === 'deliverable'));
    found = found.filter(row => $('scope').value === 'all' || ($('scope').value === 'current' ? row.workspaceId === 'atlas' : sources[row.workspaceId].workspaceOpen));
    if (stage !== 'names') found = found.filter(row => (!$('workspace').value || row.workspaceId === $('workspace').value) && (!$('type').value || row.fileType === $('type').value) && (!$('date').value || row.modifiedAt >= ($('date').value === 'week' ? '2026-11-21' : '2026-10-28')));
    found = found.filter(row => (contentMode ? row.excerpt || '' : row.title + ' ' + row.relativePath).toLowerCase().includes(q));
    found.sort((a,b) => !q && a.recent !== b.recent ? (a.recent ? -1 : 1) : a.title.localeCompare(b.title));
    const coverage = $('coverage').value;
    $('index-status').textContent = coverage === 'indexing' ? 'Indexing… Results so far. Some folders excluded.' : coverage === 'offline' ? 'Offline · Atlas archive. Other folders updated 10:00.' : 'Updated 10:00 · Some folders excluded';
    $('go-to-list').replaceChildren();
    found.forEach(row => {
      const tr = document.createElement('tr'), name = document.createElement('td'), description = document.createElement('td'), status = available(row);
      if (status === 'available') {
        const link = node('a', row.title, 'result-title'); link.href = '?file=' + row.id;
        link.addEventListener('click', event => { event.preventDefault(); openFile(row); }); name.append(link);
        const action = node('button', sources[row.workspaceId].workspaceOpen ? 'Open' : 'Open in Workspace', 'btn btn-sm'); action.type = 'button'; action.onclick = () => openFile(row); name.append(node('span', '', 'row-note'), action);
      } else name.append(node('span', row.title, 'result-title'), node('span', status === 'missing' ? 'Missing file' : 'Folder offline', 'row-note'));
      if (stage === 'deliverables') { const button = node('button', 'Details', 'btn btn-sm'); button.type = 'button'; button.onclick = () => details(row); name.append(document.createTextNode(' '), button); }
      description.append(node('span', locationText(row)), node('span', row.relativePath, 'row-note'));
      const state = sources[row.workspaceId].workspaceOpen ? 'Open workspace' : 'Closed workspace';
      description.append(node('span', state + ' · ' + dateText(row.modifiedAt) + (row.recent && !q ? ' · Recent document' : ''), 'row-note'));
      if (contentMode) description.append(node('div', row.excerpt, 'excerpt'));
      tr.dataset.result = row.id; tr.append(name, description); $('go-to-list').append(tr);
    });
    $('go-to-empty').hidden = found.length !== 0;
    $('go-to-empty').textContent = coverage === 'ready' ? 'No matches in the indexed folders. Check Search coverage for exclusions.' : 'No matches so far. Search coverage is incomplete.';
    $('result-count').textContent = found.length + (found.length === 1 ? ' result' : ' results');
    $('selection').textContent = '';
    pudlGrid.enhance($('go-to-list').closest('table'));
    saveURL();
  }
  function showSearch() { $('preview').hidden = true; draw(); if (!$('go-to').open) $('go-to').show(); $('go-to-filter').focus(); saveURL({ file: null, chat: null }); }
  fields.forEach(id => $(id).addEventListener('change', () => {
    if (id === 'scenario') { $('go-to-filter').value = ''; $('workspace').value = $('type').value = $('date').value = ''; $('match').value = $('scenario').value === 'contents' ? 'contents' : 'names'; }
    if (!$('go-to').open) showSearch(); else draw();
  }));
  $('go-to-filter').addEventListener('input', draw);
  $('go-to-filter').addEventListener('keydown', event => {
    if (event.key === 'ArrowDown') { const row = $('go-to-list').firstElementChild; if (row) { event.preventDefault(); row.focus(); } }
    if (event.key === 'Enter') { const link = $('go-to-list').querySelector('a'); if (link) { event.preventDefault(); link.click(); } }
  });
  $('index-details').onclick = () => {
    $('coverage-copy').textContent = $('coverage').value === 'indexing' ? 'Indexing 2,140 files. Search results are incomplete.' : '2,140 files indexed. Build output and ignored folders are excluded.';
    $('coverage-rows').replaceChildren(); Object.entries(sources).forEach(([id, source]) => {
      const tr = document.createElement('tr'); tr.append(node('td', source.workspaceName), node('td', source.sourceName + ' · ' + source.folder), node('td', id === 'atlas-archive' && $('coverage').value === 'offline' ? 'Offline' : source.watching)); $('coverage-rows').append(tr);
    }); $('index-dialog').showModal();
  };
  $('theme').onclick = () => { const dark = document.documentElement.dataset.theme !== 'dark'; document.documentElement.dataset.theme = dark ? 'dark' : 'light'; $('theme').textContent = dark ? 'Light' : 'Dark'; };
  $('reopen').onclick = $('return').onclick = showSearch;
  const params = new URLSearchParams(location.search);
  fields.forEach(id => { if (params.has(id)) $(id).value = params.get(id); });
  if (!params.has('scope')) $('scope').value = 'all';
  if ($('scenario').value === 'contents' && !params.has('match')) $('match').value = 'contents';
  $('go-to-filter').value = params.get('q') || '';
  const initialFile = rows.find(row => row.id === params.get('file'));
  draw(); if (initialFile) openFile(initialFile); else showSearch();
})();
