/* Dinah owns item identities and applet commands. PUDL owns windows,
   their placement, focus, menus and URL state. */
(function () {
  'use strict';
  // The product's name as people see it (product.js).
  function productName() { return window.dinahProduct ? window.dinahProduct.name : ''; }
  var kinds = new Map();
  // PUDL's documented synchronous preparation runs before adoption and placement.
  window.pudlWindows = window.pudlWindows || {};
  window.pudlWindows.prepare = function (context) {
    var item = decode(context.key) || (kinds.has(context.key) ? { kind: context.key } : null), cfg = item && kinds.get(item.kind);
    if (cfg && cfg.prepare) cfg.prepare(context, item);
  };
  var instances = new Map();
  var launchers = new Map();
  // Explicit destination identities, independent of glyph shape and activation kind.
  var IDENTITY_KINDS = Object.freeze({
    'chat': 'conversation', 'chat-session': 'conversation', 'chat-browser': 'conversation',
    'bus': 'conversation', 'bus-room': 'conversation', 'bus-thread': 'conversation', 'group-picker': 'conversation',
    'needs-you': 'conversation', 'decisions': 'conversation', 'org-chart': 'conversation',
    'chat-cleanup': 'conversation', 'in-progress': 'conversation', 'judgements': 'conversation',
    'chat-failures': 'conversation', 'subagents': 'conversation', 'subagent': 'conversation', 'subagent-archive': 'conversation',
    'editor': 'document', 'content-docs': 'document', 'content-diagrams': 'document', 'content-slides': 'document',
    'content-slides-presenter': 'document', 'document': 'document', 'workspace-resource': 'document', 'diff': 'document',
    'files': 'files', 'workspace': 'tools', 'show-workspace': 'tools', 'terminal': 'tools', 'shell': 'tools',
    'settings': 'tools', 'skills-browser': 'tools', 'skill': 'tools', 'theme-editor': 'tools',
    'extensions': 'tools', 'extension-terminal': 'tools', 'assistant-tasks': 'tools',
    'setup': 'tools', 'help-chats': 'tools', 'open-source-notices': 'tools', 'applet-artifact': 'document',
    'dinah.chat': 'conversation', 'dinah.team': 'conversation', 'dinah.requests': 'conversation', 'dinah.notifications': 'conversation',
    'dinah.documents': 'document', 'yavc.docs': 'document', 'yavc.editor': 'document', 'yavc.diagrams': 'document', 'yavc.slides': 'document',
    'dinah.standalone': 'document', 'dinah.document-comments': 'document', 'dinah.files': 'files',
    'dinah.terminal': 'tools', 'dinah.settings': 'tools', 'dinah.skills': 'tools', 'dinah.windows': 'tools',
    'dinah.diagnostics': 'tools', 'com.parkscomputing.dinah-git': 'tools', 'dinah.workspace': 'tools'
  });
  function identityKind(id) { return Object.prototype.hasOwnProperty.call(IDENTITY_KINDS, id) ? IDENTITY_KINDS[id] : ''; }
  function itemIdentity(item, key) {
    var cfg = kinds.get(item.kind), applet = cfg && (typeof cfg.applet === 'function' ? cfg.applet(item, key) : cfg.applet);
    return identityKind(item.kind) || identityKind(applet && applet.id);
  }
  var svgSerial = 0;
  var embedSerial = 0;
  var layoutKey = 'dinah-workbench-layout';
  /* Where each window was last placed is a saved value of its own. They used
     to be one value, a map of every window that was ever opened, which had
     grown to 80 KB on a long-used installation and was read, changed and
     written whole for every change to any window (17 November 2026,
     docs/design/scaling.md). The old value is still read until it has been
     taken apart, which happens once the saved state may be written. */
  var PLACE = 'dinah-window-place:', OLD_PLACES = 'dinah-window-placements', oldPlaces;
  function rememberedPlace(key) {
    var own = dinahUIState.get(PLACE + key);
    if (own) return own;
    if (oldPlaces === undefined) oldPlaces = dinahUIState.get(OLD_PLACES, null);
    return oldPlaces ? oldPlaces[key] : undefined;
  }
  function saveLayout(event) {
    if (!window.dinahUIState || dinahUIState.isRestoring()) return;
    dinahUIState.set(layoutKey, location.search);
    if (event && event.detail && event.detail.place) Object.keys(event.detail.place).forEach(function (key) { dinahUIState.set(PLACE + key, event.detail.place[key]); });
  }
  document.addEventListener('pudl:windows-change', saveLayout);
  document.addEventListener('dinah:ui-state-restored', function () {
    var old = dinahUIState.get(OLD_PLACES, null);
    oldPlaces = null;
    if (!old) return;
    Object.keys(old).forEach(function (key) { if (dinahUIState.get(PLACE + key) === undefined) dinahUIState.set(PLACE + key, old[key]); });
    dinahUIState.set(OLD_PLACES, undefined);
  });
  /* What a layout that starts from the default windows is given. PUDL's
     window interface exists from the moment the document has been read, and
     a quick start can report its saved state before that, so the work waits
     for PUDL's first arrangement when it has to; it used to be left out. */
  document.addEventListener('dinah:ui-state-restored', function (event) {
    if (event.detail.explicit || event.detail.restored) return;
    if (typeof window.pudlWindows?.state === 'function') freshLayout();
    else document.addEventListener('pudl:windows-change', freshLayout, { once: true });
  });
  function freshLayout() {
    window.pudlWindows.state().open.forEach(function (key) {
      var item = decode(key), cfg = kinds.get(item ? item.kind : key);
      if (cfg && !cfg.mode && !cfg.dockOnly) window.pudlWindows.snap(key, dinahUIState.windowMode(item ? item.kind : key));
    });
    /* A layout that starts from the default windows has Chats in front in
       its dock. PUDL puts the last of the default windows in front, which
       was New Chat until it left that list on 15 November 2026 and has been
       Notifications since, so the list of chats was behind it on a first
       start (Paul, 17 November 2026). The tabs keep their order. */
    if (window.pudlWindows.state().open.indexOf('chat-browser') >= 0) window.pudlWindows.raise('chat-browser');
  }
  document.addEventListener('pudl:window-place', function (event) {
    if (!window.dinahUIState) return;
    var remembered = rememberedPlace(event.detail.key);
    if (remembered) { event.detail.placement = remembered; return; }
    var item = decode(event.detail.key), cfg = kinds.get(item ? item.kind : event.detail.key);
    if (!cfg || cfg.mode || cfg.dockOnly) return;
    var mode = dinahUIState.windowMode(item ? item.kind : event.detail.key);
    var template = document.getElementById('win-source-' + event.detail.key);
    if (template) template.content.querySelector('[data-win]').dataset.winMode = mode;
    var win = window.dinahHelpers.windowOf(event.detail.key);
    if (win) win.dataset.winMode = mode;
  }, true);

  /* The scrolling elements of a window are watched so their positions are
     kept. Each element is looked at once, when it enters the window, and
     the look (a computed style, which lays the page out) is taken once a
     frame for everything that entered since; looking at every element of
     the window again on every change laid the page out for every change. */
  function watchScroll(root, key) {
    if (!window.dinahUIState) return function () {};
    var seen = new WeakSet(), queued = [], frame = 0;
    function consider(el) {
      if (el.closest('[data-ui-scroll-ignore]')) return;
      if (seen.has(el)) return;
      seen.add(el);
      if (['INPUT', 'SELECT'].includes(el.tagName)) return;
      var id = el.dataset.uiScroll || el.dataset.viewId || el.id || (el.classList.contains('win-body') ? 'window-body' : null);
      if (!id) return;
      var style = getComputedStyle(el);
      if (!/(auto|scroll)/.test(style.overflowX + ' ' + style.overflowY)) return;
      dinahUIState.watchScroll(el, 'dinah-scroll:' + (root.dataset.win || key) + ':' + id, { followEnd: el.hasAttribute('data-follow-end'), defer: el.hasAttribute('data-scroll-defer') });
    }
    function scan(scope) {
      if (scope.nodeType !== 1 || scope.closest('[data-ui-scroll-ignore]')) return;
      if (scope.matches('[id], [data-ui-scroll], .win-body')) consider(scope);
      scope.querySelectorAll('[id], [data-ui-scroll], .win-body').forEach(consider);
    }
    function scanQueued() {
      frame = 0;
      var batch = queued;
      queued = [];
      batch.forEach(function (el) { if (el.isConnected) scan(el); });
    }
    scan(root);
    var observer = new MutationObserver(function (records) {
      records.forEach(function (r) { Array.prototype.forEach.call(r.addedNodes, function (n) { if (n.nodeType === 1) queued.push(n); }); });
      if (queued.length && !frame) frame = requestAnimationFrame(scanQueued);
    });
    observer.observe(root, { childList: true, subtree: true });
    return function () { observer.disconnect(); cancelAnimationFrame(frame); dinahUIState.detachScroll(root); };
  }

  function encode(item) {
    var bytes = new TextEncoder().encode(JSON.stringify([item.kind, item.workspace || '', item.path || '']));
    return 'item-' + btoa(Array.from(bytes, function (b) { return String.fromCharCode(b); }).join(''))
      .replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }
  function decode(key) {
    if (!key.startsWith('item-')) return null;
    try {
      var bytes = Uint8Array.from(atob(key.slice(5).replace(/-/g, '+').replace(/_/g, '/')), function (c) { return c.charCodeAt(0); });
      var value = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes));
      if (!Array.isArray(value) || value.length !== 3 || value.some(function (s) { return typeof s !== 'string'; })) return null;
      return { kind: value[0], workspace: value[1], path: value[2] };
    } catch (e) { return null; }
  }
  /* One thing, one window. A kind may say what its items are the same
     thing by (identity, a function of the item): a chat is its session,
     whatever spelling of its folder an item was made with. Windows writes
     one folder with a small or a capital drive letter, the two spellings
     made two keys, and so a chat had a pinned button that never found its
     window and kept the placeholder title, and a second, empty window
     (Paul, 12 November 2026). An item of such a kind is therefore read as
     the item of the window already open for the same thing, or else of the
     pinned button for it, so that every way of asking for it reaches that
     one. */
  function canonical(item) {
    var cfg = item && kinds.get(item.kind);
    if (!cfg || typeof cfg.identity !== 'function' || typeof window.pudlWindows?.state !== 'function') return item;
    var own = encode(item), want, lists;
    try {
      want = String(cfg.identity(item));
      lists = [window.pudlWindows.state().open || [], typeof window.pudlWindows.taskbarState === 'function' ? window.pudlWindows.taskbarState().pins || [] : []];
    } catch (e) { return item; }
    for (var i = 0; i < lists.length; i++) {
      if (lists[i].indexOf(own) >= 0) return item;
      for (var j = 0; j < lists[i].length; j++) {
        var other = decode(lists[i][j]);
        if (!other || other.kind !== item.kind) continue;
        var is;
        try { is = String(cfg.identity(other)); } catch (e) { continue; }
        if (is === want) return Object.assign({}, item, { workspace: other.workspace, path: other.path });
      }
    }
    return item;
  }
  function pinReference(item) {
    var cfg = kinds.get(item.kind);
    if (!cfg || cfg.pinnable === false) return null;
    if (typeof cfg.pinReference === 'function') return cfg.pinReference(item);
    if (item.kind === 'terminal') {
      try { var address = JSON.parse(item.path); return { provider:'shells', id:encode({kind:'shell',path:address[3] || 'dinah'}) }; } catch (_) { return null; }
    }
    if (cfg.singleton || cfg.launcher && !cfg.pinByItem) return { provider:'applets', id:'app-' + item.kind };
    return { provider:'items', id:encode(canonical(item)) };
  }
  function source(item) {
    var cfg = kinds.get(item.kind);
    if (!cfg) throw new Error('Unknown applet: ' + item.kind);
    item = canonical(item);
    var key = cfg.singleton ? item.kind : encode(item);
    if (document.getElementById('win-source-' + key)) return key;
    var template = document.createElement('template');
    template.id = 'win-source-' + key;
    var win = document.createElement('section');
    win.className = 'win dinah-window';
    win.dataset.win = key;
    win.dataset.winKind = item.kind;
    var pin = pinReference(item);
    if (pin) { win.dataset.winDestinationProvider = pin.provider; win.dataset.winDestination = pin.id; }
    else win.dataset.winPinnable = 'false';
    win.dataset.winMode = cfg.mode || (window.dinahUIState ? dinahUIState.windowMode(item.kind) : 'floating');
    win.dataset.winGlyph = cfg.glyph || 'app';
    if (cfg.icon) win.dataset.winIcon = cfg.icon;
    if (cfg.dockOnly) win.setAttribute('data-win-dock-only', '');
    if (cfg.dockOnly || /^dock-/.test(cfg.mode || '')) win.setAttribute('data-win-narrow', 'keep');
    // A desktop file has no public HTTP address to share.
    win.setAttribute('data-win-href', '');
    // A kind that shows status in its title bar (cfg.statuses) has PUDL's
    // status group from the start, empty: PUDL adopts the group with the
    // window, and the kind fills it later (PUDL 0.88.0, WINDOW-STATUS.md).
    win.innerHTML = '<header class="win-head"><h2 class="win-title"></h2>' +
      (cfg.statuses ? '<div class="win-statuses" role="group" aria-label="Window status"></div>' : '') +
      '<nav class="win-chrome" aria-label="Window">' +
      '<button type="button" class="win-btn" data-win-action="minimize" aria-label="Minimize"></button>' +
      '<button type="button" class="win-btn" data-win-action="maximize" aria-label="Maximize or Restore"></button>' +
      '<button type="button" class="win-btn" data-win-action="close" aria-label="Close"></button></nav></header>' +
      (item.kind === 'chat-session'
        ? '<div class="win-body"><div class="dinah-applet" data-applet-fit="fill"></div></div>'
        : '<div class="win-body dinah-applet" data-applet-fit="fill"></div>');
    var kept = cfg.singleton ? null : savedTitles()[key];
    setHostTitle(win, (cfg.titleOf && cfg.titleOf(item)) || (kept && kept.title) || item.title || cfg.title, kept && kept.detail || '');
    var root = win.querySelector('.dinah-applet');
    root.dataset.applet = 'dinah-' + item.kind;
    root.dataset.item = JSON.stringify(item);
    if (cfg.startupStart && window.dinahUIState && dinahUIState.isRestoring()) root.dataset.appletStart = cfg.startupStart;
    if (cfg.loadingText) {
      var pending = document.createElement('p'); pending.className = 'form-help';
      pending.dataset.appletLoading = ''; pending.setAttribute('role', 'status'); pending.textContent = cfg.loadingText;
      root.appendChild(pending);
    }
    groupWindow(win, item);
    template.content.appendChild(win);
    document.body.appendChild(template);
    return key;
  }
  /* Registrations declare the applet identity independently of window kind.
     workspace:false means workspace-free; workspace:true requires a resolved
     owner. Missing metadata or ownership stays ungrouped until regroup runs.
     PUDL owns projection, overflow and represented-window command scope. */
  var grouping = null;
  /* A stack's button already says which workspace its windows are in, so
     each window gives that workspace's name as its group detail: a stack
     row whose own detail only repeats it draws none, and its tooltip and
     spoken name keep it (data-win-group-detail, PUDL 0.97.0). */
  var GROUP_ATTRS = { key: 'data-win-group', label: 'data-win-group-label', glyph: 'data-win-group-glyph', detail: 'data-win-group-detail', workspace: 'data-dinah-group-workspace' };
  function groupWindow(win, item) {
    var cfg = item && kinds.get(item.kind), group = null;
    var applet = cfg && (typeof cfg.applet === 'function' ? cfg.applet(item, win.dataset.win) : cfg.applet);
    var identity = item && (identityKind(item.kind) || identityKind(applet && applet.id));
    if (identity) { if (win.dataset.winIdentityKind !== identity) win.dataset.winIdentityKind = identity; }
    else if (win.hasAttribute('data-win-identity-kind')) win.removeAttribute('data-win-identity-kind');
    if (applet && applet.id && applet.title) {
      var owner = applet.workspace === true && grouping ? grouping(cfg.workspaceOf ? cfg.workspaceOf(item, win.dataset.win) : item.workspace || '') : null;
      if (applet.workspace === false || owner) {
        // Encoding the tuple keeps distinct IDs distinct, including punctuation.
        var groupIdentity = owner ? [applet.id, owner.key] : [applet.id];
        var bytes = new TextEncoder().encode(JSON.stringify(groupIdentity));
        var key = 'applet-' + btoa(Array.from(bytes, function (byte) { return String.fromCharCode(byte); }).join('')).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
        group = { key: key, label: owner ? owner.label + ' (' + applet.title + ')' : applet.title, glyph: applet.glyph || cfg.glyph || 'app', detail: owner ? owner.label : '', workspace: owner ? owner.label : '' };
      }
    }
    Object.keys(GROUP_ATTRS).forEach(function (part) {
      var name = GROUP_ATTRS[part], value = group ? group[part] : '';
      if (value) { if (win.getAttribute(name) !== value) win.setAttribute(name, value); }
      else if (win.hasAttribute(name)) win.removeAttribute(name);
    });
  }
  function windowItem(win) {
    var root = win.querySelector('.dinah-applet');
    try { return root && root.dataset.item ? JSON.parse(root.dataset.item) : null; } catch (err) { return null; }
  }
  function regroup() {
    document.querySelectorAll('template[id^="win-source-"]').forEach(function (template) {
      var win = template.content.querySelector('.win[data-win]');
      if (win) groupWindow(win, windowItem(win));
    });
    document.querySelectorAll('.win[data-win]').forEach(function (win) { groupWindow(win, windowItem(win)); });
  }
  document.addEventListener('dinah:ui-state-restored', regroup);
  /* PUDL copies a window from its markup when it is asked to open it and
     adds the copy to the page later, so a copy taken before the workspaces
     were read, as the windows of the saved layout are at startup, missed
     the regroup that followed and was in no group until a workspace was
     next chosen. Each window is grouped again as it opens. */
  document.addEventListener('pudl:window-open', function (e) {
    var win = e.target;
    if (win && win.matches && win.matches('.win[data-win]')) groupWindow(win, windowItem(win));
  });
  /* A window's title is its applet's to set, and PUDL keeps none (0.66.0),
     while a window restored behind others starts its applet only when it is
     seen. So that such a window shows the title it last had, not its kind's,
     Dinah keeps each open window's last title and detail in its UI
     state and gives them to the window's markup. A window of which there is
     only one, such as the Group Chats pane, always has its kind's title, so
     a kind that is renamed is renamed in a saved layout too; the pane kept
     the title Bus from before it was renamed (28 October 2026). */
  function combinedTitle(title, detail) { return title + (detail ? ' · ' + detail : ''); }
  function setHostTitle(win, title, detail) {
    win.dataset.dinahTitle = title;
    win.dataset.dinahTitleDetail = detail || '';
    win.querySelector('.win-title').textContent = combinedTitle(title, detail);
    win.removeAttribute('data-win-detail');
  }
  /* PUDL's retitle redraws the docks and the taskbar for every window,
     and some applets (the content applets' tab strip) retitle at every
     change of their commands, so a retitle to the title and detail the
     window already has is dropped here before it reaches PUDL. */
  var ownRetitle = false;
  document.addEventListener('DOMContentLoaded', function () {
    if (typeof window.pudlWindows?.retitle !== 'function' || window.pudlWindows.retitle.__dinahGuarded) return;
    var pudlRetitle = window.pudlWindows.retitle;
    window.pudlWindows.retitle = function (key, title, detail) {
      var win = window.dinahHelpers.windowOf(key), t = win && win.querySelector('.win-title');
      /* A document window's title is Dinah's (content-windows.js): the
         document's name and its workspace. The content applets' tab strip
         retitles the window itself, with a mark for unsaved typing and the
         application's name, at every change; those retitles are dropped,
         so the title has one owner and stays still (Paul, 9 November
         2026). */
      if (win && !ownRetitle && /^(editor|content-)/.test(win.dataset.winKind || '')) return;
      if (t && t.textContent === String(title) && (detail === undefined || (win.getAttribute('data-win-detail') || '') === String(detail || ''))) return;
      var result = pudlRetitle.apply(this, arguments);
      // Every retitle that changes a title passes through here, whoever
      // asks for it, and the Window menu lists each window by its title.
      if (window.dinahCommands) window.dinahCommands.changed();
      return result;
    };
    window.pudlWindows.retitle.__dinahGuarded = true;
    /* PUDL draws every command-bound control on the page again once per
       task after anything calls pudlCommands.changed. Dinah's page has
       many windows, each with such controls, and many callers: a keystroke
       in a document, every chat window on a chat-state snapshot, every
       group window on a bus overview, the periodic time and state polls.
       Measured on a real layout of 29 windows, that was ten redraws a
       second at 45 to 160 ms each, and typing in a document cost 385 ms a
       key. Requests made from this page are gathered here into one redraw
       every 20 ms. Agents read commands' live values (pudlCommands.list),
       never the drawn controls, so they see no lag (9 November 2026). */
    if (window.pudlCommands && !window.pudlCommands.changed.__dinahCoalesced) {
      var pudlChanged = window.pudlCommands.changed, due = 0;
      window.pudlCommands.changed = function () {
        if (due) return;
        due = setTimeout(function () { due = 0; pudlChanged(); }, 20);
      };
      /* A change the person must see in the same frame, such as Stop
         appearing when a turn starts, is drawn at once (chat-applet.js,
         setWorking). */
      window.pudlCommands.changed.now = function () {
        if (due) { clearTimeout(due); due = 0; }
        pudlChanged();
      };
      window.pudlCommands.changed.__dinahCoalesced = true;
    }
  });
  function retitle(key, title, detail) {
    var win = window.dinahHelpers.windowOf(key);
    if (!win) return;
    if (detail === undefined) detail = win.dataset.dinahTitleDetail || '';
    // The Window menu lists each window by its title and detail, so a new
    // title is a change of that menu's rows.
    var renamed = win.dataset.dinahTitle !== title || (win.dataset.dinahTitleDetail || '') !== (detail || '');
    win.dataset.dinahTitle = title;
    win.dataset.dinahTitleDetail = detail || '';
    ownRetitle = true;
    try { window.pudlWindows.retitle(key, combinedTitle(title, detail), ''); } finally { ownRetitle = false; }
    document.dispatchEvent(new CustomEvent('dinah:pin-categories-change'));
    if (renamed && window.dinahCommands) window.dinahCommands.changed();
  }
  var TITLES_KEY = 'dinah-window-titles', titlesTimer = 0;
  function savedTitles() {
    try { return (window.dinahUIState && window.dinahUIState.get(TITLES_KEY)) || {}; } catch (err) { return {}; }
  }
  function saveTitles() {
    clearTimeout(titlesTimer);
    titlesTimer = setTimeout(function () {
      if (!window.dinahUIState || typeof window.pudlWindows?.state !== 'function') return;
      var out = {};
      window.pudlWindows.state().open.forEach(function (key) {
        var win = window.dinahHelpers.windowOf(key), t = win && win.querySelector('.win-title');
        if (t && t.textContent.trim()) out[key] = { title: win.dataset.dinahTitle || t.textContent.trim(), detail: win.dataset.dinahTitleDetail || '' };
      });
      try { window.dinahUIState.set(TITLES_KEY, out); } catch (err) { /* A view preference is optional. */ }
    }, 500);
  }
  document.addEventListener('pudl:window-open', function (e) {
    var win = e.target, t = win.querySelector && win.querySelector('.win-title');
    if (!t) return;
    new MutationObserver(saveTitles).observe(t, { childList: true, characterData: true, subtree: true });
    new MutationObserver(saveTitles).observe(win, { attributes: true, attributeFilter: ['data-win-detail'] });
    saveTitles();
  });
  /* The UI state is read after the windows from the address have their
     markup; their kept titles are given then, to the markup and to a window
     whose applet has not started. */
  function applySavedTitles() {
    var saved = savedTitles();
    Object.keys(saved).forEach(function (key) {
      var single = kinds.get(key);
      if (single && single.singleton) return;
      var kept = saved[key], tpl = document.getElementById('win-source-' + key);
      var t = tpl && tpl.content.querySelector('.win-title');
      if (t) {
        setHostTitle(tpl.content.querySelector('.win'), kept.title, kept.detail || '');
      }
      if (typeof window.pudlWindows?.state === 'function' && typeof window.pudlWindows.retitle === 'function' && window.pudlWindows.state().open.indexOf(key) >= 0 && window.pudlApplets && window.pudlApplets.started && !window.pudlApplets.started(key)) {
        retitle(key, kept.title, kept.detail || '');
      }
    });
  }
  // Item metadata can arrive before an idle applet starts. Its registration
  // may supply a known title without mounting the applet or opening a provider.
  function refreshTitles() {
    function refresh(win) {
      var item = windowItem(win), cfg = item && kinds.get(item.kind);
      var name = cfg && cfg.titleOf && cfg.titleOf(item);
      if (!name) return;
      var title = win.querySelector('.win-title');
      if (!title || title.textContent === name) return;
      if (win.isConnected && typeof window.pudlWindows?.retitle === 'function') retitle(win.dataset.win, name);
      else setHostTitle(win, name, win.dataset.dinahTitleDetail || '');
    }
    document.querySelectorAll('template[id^="win-source-"]').forEach(function (tpl) { var win = tpl.content.querySelector('.win'); if (win) refresh(win); });
    document.querySelectorAll('.win[data-win]').forEach(refresh);
  }
  function hydrate() {
    (new URLSearchParams(location.search).get('open') || '').split(',').forEach(function (key) {
      var item = decode(key);
      if (!item && kinds.has(key)) item = { kind: key };
      if (item && kinds.has(item.kind)) source(item);
    });
  }
  // The rows of a window's own menu, as its title bar's menu shows them.
  function windowMenuRows(key) {
    return typeof window.pudlWindows?.menuCommands === 'function' ? window.pudlWindows.menuCommands(key) : [];
  }
  function setWindowState(key, state) {
    var url = new URL(location.href);
    if (state == null) url.searchParams.delete('view.' + key);
    else url.searchParams.set('view.' + key, String(state));
    history.replaceState(history.state, '', url);
    var instance = instances.get(key);
    if (instance && instance.setState) instance.setState(state);
    saveLayout();
  }
  window.dinahWorkbench = {
    identityKind: identityKind,
    /* Another file's answer to a kind of question the engine puts to the
       page (askPage in Go), such as content-windows.js's for the content
       applets' actions. */
    answerAsks: function (op, fn) {
      if (Object.prototype.hasOwnProperty.call(pageAsks, op)) throw new Error('The page already answers ' + op + '.');
      pageAsks[op] = fn;
    },
    /* The open windows of the workspace a question names, as the questions
       above see them. */
    windowsOf: function (args) { return windowsOf(args); },
    retitle: retitle,
    windowMenuRows: windowMenuRows,
    /* What reads the content of a window again, for View > Refresh: the
       window's own reload, where its kind gives one. */
    reloadOf: function (key) {
      var instance = instances.get(key);
      if (!instance || typeof instance.reload !== 'function') return null;
      // A window may say that its list cannot be read just now.
      return !instance.canReload || instance.canReload() ? instance.reload : null;
    },
    applySavedTitles: applySavedTitles, refreshTitles: refreshTitles,
    registerLauncher: function (id, definition) {
      if (!id || !definition.title || typeof definition.run !== 'function') throw new Error('A tool needs an identity, title and launcher.');
      if (launchers.has(id)) throw new Error('Duplicate tool launcher: ' + id);
      launchers.set(id, Object.freeze(Object.assign({}, definition, { id: id, identityKind: identityKind(id) || identityKind(definition.applet) })));
      document.dispatchEvent(new CustomEvent('dinah:launchers-change'));
    },
    unregisterLauncher: function (id) { if (launchers.delete(id)) document.dispatchEvent(new CustomEvent("dinah:launchers-change")); },
    launchers: function () { return Array.from(launchers.values()); },
    embed: function (item, root, opts) {
      var cfg = kinds.get(item.kind);
      if (!cfg) throw new Error('Unknown applet: ' + item.kind);
      var key = 'embedded-' + (++embedSerial) + '-' + encode(item);
      root.classList.add('dinah-applet', 'dinah-embedded-applet');
      root.dataset.embeddedKind = item.kind;
      var instance = cfg.init(root, Object.assign({}, opts, {embedded:true, key:key}), item);
      var stopScroll = watchScroll(root, key), disposed = false;
      return Object.assign({}, instance, {destroy:function () {
        if (disposed) return;
        disposed = true;
        stopScroll();
        if (instance.destroy) instance.destroy();
      }});
    },
    register: function (kind, cfg) {
      kinds.set(kind, cfg);
      if (cfg.launcher) this.registerLauncher(kind, Object.assign({ title: cfg.title, glyph: cfg.glyph, windowTitle: cfg.title }, cfg.launcher));
      // A kind may start when its window is seen, or in idle time after the
      // windows in sight (PUDL 0.66.0's start).
      window.pudlApplets.register('dinah-' + kind, { start: cfg.start || 'open', init: function (root, opts) {
        var key = root.closest('[data-win]').dataset.win;
        var pending = root.querySelector(':scope > [data-applet-loading]'); if (pending) pending.remove();
        var instance = cfg.init(root, opts, JSON.parse(root.dataset.item));
        var stopScroll = watchScroll(root.closest('[data-win]'), key);
        instances.set(key, instance);
        /* A window adds one menu to the bar, which has its kind's name
           (Terminal, Files, Org Chart) and its own commands. No menu is
           called Actions, and none repeats the window commands, which the
           host's Window menu has once (docs/design/menus.md). A window with
           no commands of its own adds nothing: PUDL leaves out a title that
           has no rows, and the title is still given, since PUDL draws a
           menu of its own for a window that gives none. A window with
           menus of its own (the Editor's) gives them itself. */
        var menus = instance.menus || function () {
          // The menu takes its kind's glyph, so it folds to that glyph
          // before the menu bar collapses.
          return { titles: [{ label: cfg.menuTitle || cfg.title, glyph: cfg.glyph || 'app', items: instance.commands ? instance.commands() : [] }] };
        };
        return Object.assign({}, instance, { menus: menus, destroy: function () {
          stopScroll();
          instances.forEach(function (value, id) { if (value === instance) instances.delete(id); });
          if (instance.destroy) instance.destroy();
        } });
      } });
      if (cfg.singleton) source({ kind: kind });
      hydrate();
      document.dispatchEvent(new Event('dinah:pin-categories-change'));
    },
    open: function (item, state) {
      if (typeof item === 'string') item = { kind: item };
      var key = source(item);
      if (state !== undefined) setWindowState(key, state);
      if (window.pudlWindows.state().open.includes(key)) {
        window.pudlWindows.raise(key);
        return Promise.resolve(key);
      }
      return window.pudlWindows.open(key).then(function (result) {
        if (result.status === 'failed' || result.status === 'blocked') throw result.error || new Error('Window could not be opened');
        return key;
      });
    },
    pinReference: pinReference,
    launcherPinReference: function (id) { return {provider:'applets',id:kinds.has(id) ? 'app-' + id : encode({kind:'launcher',path:id})}; },
    pinResolve: function (provider, id) {
      var item = provider === 'applets' && id.startsWith('app-') ? {kind:id.slice(4)} : decode(id);
      if (!item) return null;
      if (provider === 'applets' && item.kind === 'launcher') {
        var launcher = launchers.get(item.path);
        return launcher ? {label:launcher.title,glyph:launcher.glyph || 'app',icon:launcher.icon,identityKind:launcher.identityKind,open:launcher.run} : null;
      }
      var cfg = kinds.get(item.kind);
      if (!cfg || cfg.pinnable === false) return null;
      var ref = pinReference(item);
      if (provider === 'applets') { if (!cfg.singleton && !cfg.launcher) return null; }
      else if (!ref || ref.id !== id || ref.provider !== provider) return null;
      var kept = savedTitles()[id];
      var live = window.dinahHelpers.windowOf(id);
      if (live && live.dataset.dinahTitle) kept = {title:live.dataset.dinahTitle,detail:live.dataset.dinahTitleDetail || ''};
      /* A pinned thing whose window is closed has no kept title, so its
         kind is asked for one before its placeholder is used: a pinned chat
         says its name, not "Loading chat…". */
      var named = '';
      if (!(kept && kept.title) && typeof cfg.titleOf === 'function') { try { named = cfg.titleOf(item) || ''; } catch (e) { named = ''; } }
      return { label: combinedTitle((kept && kept.title) || named || item.title || cfg.title, kept && kept.detail || ''),
        glyph:cfg.glyph || 'app', icon:cfg.icon, identityKind:itemIdentity(item,id),
        open: function () { return cfg.launcher && provider === 'applets' ? cfg.launcher.run() : window.dinahWorkbench.open(item); } };
    },
    ready: async function (key) {
      if (typeof key !== 'string') throw new Error('The destination did not return an opened window');
      await pudlApplets.start(key);
      var win = window.dinahHelpers.windowOf(key);
      if (!win || win.querySelector('[data-applet-state="error"]')) throw new Error('The applet did not initialize');
      var instance = instances.get(key);
      if (!instance) throw new Error('The applet is unavailable');
      await instance.ready;
      return key;
    },
    key: function (item) { return encode(canonical(item)); },
    /* The key of the window or pinned button that is the same thing as
       the one with this key, or the key itself (taskbar-pins.js). */
    /* Whether a window of this key is one the workbench has made markup
       for: one that is open, was open, or is in the layout being opened. */
    known: function (key) { return !!document.getElementById('win-source-' + key); },
    sameAs: function (key) { var item = decode(key); return item ? encode(canonical(item)) : key; },
    // Apply a navigation target without raising a background restored window.
    setState: setWindowState,
    /* A window for a resource: the resource viewer. */
    resourceItem: function (ref, title) {
      return { kind: 'workspace-resource', workspace: ref.workspaceId, path: JSON.stringify([ref.sourceId, ref.path || '']), title: title || 'Resource' };
    },
    resourceRef: function (item) {
      if (item.kind !== 'workspace-resource') return null;
      var parts = JSON.parse(item.path);
      if (!Array.isArray(parts) || parts.length !== 2 || parts.some(function (part) { return typeof part !== 'string'; })) throw new Error('Invalid resource address');
      return { workspaceId: item.workspace, sourceId: parts[0], path: parts[1] };
    },
    namespaceSVG: function (root) {
      root.querySelectorAll('svg:not([data-dinah-svg])').forEach(function (svg) {
        svg.dataset.dinahSvg = String(++svgSerial);
        var ids = new Map(), prefix = 'dinah-svg-' + svgSerial + '-';
        [svg].concat(Array.from(svg.querySelectorAll('[id]'))).forEach(function (el) {
          if (el.id) { ids.set(el.id, prefix + el.id); el.id = prefix + el.id; }
        });
        function references(value) {
          ids.forEach(function (next, old) {
            value = value.replace(new RegExp('#' + old.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(?![\\w-])', 'g'), '#' + next);
          });
          return value;
        }
        [svg].concat(Array.from(svg.querySelectorAll('*'))).forEach(function (el) {
          Array.from(el.attributes).forEach(function (attr) {
            if (attr.name === 'id') return;
            var value = attr.value;
            if (attr.name === 'aria-labelledby' || attr.name === 'aria-describedby') value = value.split(/\s+/).map(function (id) { return ids.get(id) || id; }).join(' ');
            else value = references(value);
            if (value !== attr.value) el.setAttribute(attr.name, value);
          });
          if (el.localName === 'style') el.textContent = references(el.textContent);
        });
      });
    },
    rekey: function (oldKey, item) {
      var key = source(item);
      if (!window.pudlWindows.rekey(oldKey, key, true)) throw new Error('The chat window could not be renamed.');
      // A pinned button for the window goes with it to its new key.
      if (window.dinahTaskbarPins && window.dinahTaskbarPins.move) window.dinahTaskbarPins.move(oldKey, key);
      var instance = instances.get(oldKey);
      instances.delete(oldKey);
      if (instance) instances.set(key, instance);
      if (window.dinahUIState) {
        dinahUIState.migratePrefix('dinah-scroll:' + oldKey + ':', 'dinah-scroll:' + key + ':');
        dinahUIState.migratePrefix('dinah-chart:' + oldKey + ':', 'dinah-chart:' + key + ':');
      }
      var win = window.dinahHelpers.windowOf(key);
      win.dataset.winKind = item.kind;
    var pin = pinReference(item);
    if (pin) { win.dataset.winDestinationProvider = pin.provider; win.dataset.winDestination = pin.id; }
    else win.dataset.winPinnable = 'false';
      win.querySelector('.dinah-applet').dataset.item = JSON.stringify(item);
      // A chat continued into another workspace moves to that one's stack.
      groupWindow(win, item);
      return key;
    },
    /* fn(workspace) answers {key, label} with a stable workspace ID for its
       record's ID, its folder or { mount } (a path under /workspaces), or
       null for none. */
    setGrouping: function (fn) { grouping = fn; regroup(); },
    regroup: regroup,
    item: decode,
    mount: function (root, template, key) {
      root.appendChild(document.getElementById(template).content.cloneNode(true));
      var ids = new Map();
      root.querySelectorAll('[id]').forEach(function (el) {
        var id = el.id;
        el.dataset.viewId = id;
        el.id = key + '-' + id;
        ids.set(id, el.id);
      });
      ['for', 'aria-controls', 'aria-labelledby', 'aria-describedby', 'popovertarget', 'data-menu-anchor'].forEach(function (attr) {
        root.querySelectorAll('[' + attr + ']').forEach(function (el) {
          el.setAttribute(attr, el.getAttribute(attr).split(/\s+/).map(function (id) { return ids.get(id) || id; }).join(' '));
        });
      });
      function selector(s) { return s.replace(/#([a-zA-Z][\w-]*)/g, function (_, id) { return '#' + CSS.escape(ids.get(id) || key + '-' + id); }); }
      return {
        id: function (id) { return root.querySelector(selector('#' + id)); },
        query: function (s) { return root.querySelector(selector(s)); },
        all: function (s) { return root.querySelectorAll(selector(s)); }
      };
    }
  };
  document.addEventListener('DOMContentLoaded', hydrate);
  /* An agent's questions about the open windows and their
     commands (applet_window_commands.go). Only the windows
     of the calling workspace are seen; a window gives its workspace by its
     folder or by its ID. A command is looked up in that window alone, a
     command that would destroy something is left to the person, and one
     that cannot run now is refused with its reason, as PUDL refuses it. */
  function sameFolder(a, b) {
    function norm(s) { return String(s || '').replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase(); }
    return !!a && norm(a) === norm(b);
  }
  function windowsOf(args) {
    if (typeof window.pudlWindows?.state !== 'function') return [];
    return window.pudlWindows.state().open.map(function (key) {
      var win = window.dinahHelpers.windowOf(key), root = win && win.querySelector('.dinah-applet');
      var item = null;
      try { item = root && JSON.parse(root.dataset.item); } catch (err) { item = null; }
      if (!item) return null;
      // A tool's window that belongs to no workspace is every workspace's. The application's own panes, which
      // also have none, and another workspace's windows are not.
      if (!item.workspace) return launchers.has(item.kind) ? { key: key, win: win, root: root, item: item } : null;
      if (!sameFolder(item.workspace, args.workspace) && !(args.workspaceId && item.workspace === args.workspaceId)) return null;
      return { key: key, win: win, root: root, item: item };
    }).filter(Boolean);
  }
  function askedWindow(args) {
    var found = windowsOf(args).filter(function (w) { return w.key === args.window; })[0];
    if (!found) throw new Error('There is no open window ' + JSON.stringify(args.window) + ' in this workspace; list the windows for their keys.');
    if (window.pudlApplets && window.pudlApplets.started && !window.pudlApplets.started(found.key)) {
      throw new Error('The window ' + JSON.stringify(found.win.querySelector('.win-title').textContent.trim()) + ' has not been shown since ' + productName() + ' started, so its commands are not ready; ask the person to bring it to the front.');
    }
    return found;
  }
  function personOnlyCommand(id) {
    return ['pause-and-restart', 'restart-to-update', 'restart-now'].includes(id);
  }
  function agentCommands(commands) {
    return commands.filter(function (command) { return !personOnlyCommand(command.id); }).map(function (command) {
      if (Array.isArray(command.items)) return Object.assign({}, command, { items: agentCommands(command.items) });
      return command;
    });
  }
  var pageAsks = {
    diagnostics: function (args) { return window.dinahAgentDiagnostics.request(args); },
    'extension-first-spend': function (args) { return window.dinahExtensions.firstSpend(args); },
    windows: function (args) {
      var s = window.pudlWindows.state();
      return { windows: windowsOf(args).map(function (w) {
        var out = { window: w.key, kind: w.item.kind, title: w.win.querySelector('.win-title').textContent.trim(), front: s.top === w.key && !s.min[w.key] };
        var detail = w.win.getAttribute('data-win-detail');
        if (detail) out.detail = detail;
        return out;
      }) };
    },
    commands: function (args) {
      return { commands: agentCommands(window.pudlCommands.list(askedWindow(args).root)) };
    },
    run: function (args) {
      if (personOnlyCommand(args.command)) throw new Error("Restarting the application is left to the person in its window.");
      var w = askedWindow(args), cmd = window.pudlCommands.find(args.command, w.root);
      if (!cmd) throw new Error('The window has no command ' + JSON.stringify(args.command) + '; list its commands for their ids.');
      var label = window.pudlCommands.value(cmd, 'label') || cmd.id;
      if (window.pudlCommands.value(cmd, 'danger')) throw new Error(label + ' would destroy something, so it is left to the person to press.');
      return window.pudlCommands.run(cmd.id, args.value, w.root, { owner: { kind: 'agent' } }).then(function () { return { ran: label }; });
    },
    /* A tool's window, opened as Tools opens it; a tool whose window is
       open is brought to the front. */
    open: function (args) {
      var tool = launchers.get(args.tool);
      if (!tool) throw new Error(productName() + ' has no tool ' + JSON.stringify(args.tool) + '; the tools are ' + Array.from(launchers.keys()).join(', ') + '.');
      return Promise.resolve(tool.run()).then(function () {
        var s = window.pudlWindows.state(), keys = s.open.filter(function (k) { var item = decode(k); return (item ? item.kind : k) === args.tool; });
        var key = keys.indexOf(s.top) >= 0 ? s.top : keys[keys.length - 1];
        if (!key) throw new Error('The ' + tool.title + ' window did not open.');
        return { window: key };
      });
    }
  };
  /* The ids of the questions the engine put to the page, kept after they are
     answered, so one that a reread returns after the page answered it is not
     run again. */
  var askedIds = new Set();
  function pageAsked(ask) {
    var answer = window.dinahHelpers.app() && window.dinahHelpers.app().AnswerPage;
    if (!answer || !ask || askedIds.has(ask.id)) return;
    askedIds.add(ask.id);
    if (askedIds.size > 1000) askedIds.delete(askedIds.values().next().value);
    Promise.resolve().then(function () {
      var op = pageAsks[ask.op];
      if (!op) throw new Error(productName() + ' does not know the question ' + ask.op);
      return op(ask.args || {});
    }).then(function (result) { return answer(ask.id, JSON.stringify(result), ''); },
      function (err) { return answer(ask.id, '', (err && err.message) || String(err)); });
  }
  if (window.runtime) {
    window.dinahHost.on('page:ask', pageAsked);
    // After a resync the questions the engine is still waiting on are read again.
    window.dinahHost.onResync(function () {
      var app = window.dinahHelpers.app();
      if (!app || !app.PendingPageAsks) return null;
      return Promise.resolve(app.PendingPageAsks()).then(function (list) { (list || []).forEach(pageAsked); });
    });
  }
  document.addEventListener('pudl:applet-state', function (e) {
    var win = e.target.closest('[data-win]');
    if (win) e.detail.state = new URLSearchParams(location.search).get('view.' + win.dataset.win);
  });
  document.addEventListener('pudl:applet-change', function (e) {
    var win = e.target.closest('[data-win]');
    if (!win) return;
    var url = new URL(location.href), name = 'view.' + win.dataset.win;
    if (e.detail.state == null) url.searchParams.delete(name);
    else url.searchParams.set(name, e.detail.state);
    if (url.href !== location.href) {
      try { history.replaceState(history.state, '', url); }
      catch (err) { /* Local file previews can disallow History API writes. */ }
    }
    saveLayout();
  });
  window.addEventListener('popstate', function () {
    hydrate();
    var query = new URLSearchParams(location.search);
    instances.forEach(function (instance, key) {
      if (instance.setState) instance.setState(query.get('view.' + key));
    });
  });
})();
