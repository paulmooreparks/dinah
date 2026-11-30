/* The host the yavc.app content applets run in (YAVC.md, and
   docs/design/content-applets.md). Each applet is a package of the release
   in yavc/, mounted inside a Dinah window of its own (content-windows.js),
   one document to a window. This file gives the packages what their
   contracts ask a host for, all of it backed by Dinah's own services:

   - contentResources (yavc.app content-resource-contract.md, version 1):
     a resource is a Dinah draft's ID. Reading returns the draft's text and
     revision; a write is the draft service's conditional update, then, for
     a document that has a file, the draft service's save, so a change to an
     existing document is always written to it.
   - snapshot (content-recovery-contract.md, version 2): each window's
     recovery snapshot is a key of Dinah's one UI-state store. flush() puts
     it there at once and returns true; the store's own write, which the
     window's close waits for, makes it durable. The text itself is in the
     draft in any case.
   - documentWindows (document-window-contract.md, version 1): every mount
     is single, and a request to open another document opens a Dinah window
     of its own.
   - config: each applet's settings, also in the UI-state store.

   The project capabilities files.read and files.write are registered here,
   before any package is defined, as the workspace contract requires. Agents
   reach the applets through Dinah's Go broker, never through this page's
   broker directly. */
(function () {
  'use strict';

  var helpers = window.dinahHelpers;
  function api() { return helpers.app(); }
  var BASE = new URL('yavc/', document.baseURI).href;
  var APPS = { editor: 'Editor', docs: 'Docs', diagrams: 'Diagrams', slides: 'Slides' };

  /* ---- Resources -------------------------------------------------------- */

  function baseName(path) { var parts = String(path || '').split(/[\\/]/); return parts[parts.length - 1] || ''; }
  /* The name an applet checks a document's format by: the file's own name,
     or for a new document, its title with the extension of the application
     showing it (a diagram is D2, a deck is Slides' Markdown, anything else
     is Markdown), unless the title has one of its own. */
  var EXTENSIONS = { diagrams: '.d2', slides: '.slides.md' };
  function nameOf(v, resource) {
    var own = baseName(v.origin && v.origin.path);
    // A document of a folder is named by its file; a document of another
    // kind of source (a page on a site) by its title, with the Markdown
    // extension the applet reads the format from.
    // Such a title can end as a file name does ("Release 2.0") and is
    // still the title of a Markdown document.
    var page = false;
    if (own && v.origin && v.origin.kind !== 'local-folder' && v.title && !/\.[A-Za-z0-9]{1,8}$/.test(own)) { own = ''; page = true; }
    if (own) return own;
    var title = v.title || 'Untitled';
    if (page && !/\.(md|markdown)$/i.test(title)) return title + '.md';
    if (/\.[A-Za-z0-9]{1,8}$/.test(title)) return title;
    var mount = resource && Array.prototype.find.call(document.querySelectorAll('.content-applet'), function (m) { return m.dataset.contentResource === resource; });
    return title + (EXTENSIONS[mount && mount.getAttribute('data-applet')] || '.md');
  }

  /* A resource is named for the person, since the applets show it: the
     workspace's name and the file's path in it, or a new document's title.
     The UI state keeps which draft each name stands for, so a window
     restored after a restart finds its draft again. */
  var NAMES = 'content-resources';
  function names() { return window.dinahUIState.get(NAMES, {}); }
  function draftOf(resource) {
    var id = names()[resource];
    if (!id) return Promise.reject(new Error((window.dinahProduct ? window.dinahProduct.name : '') + ' does not know the document ' + resource + '.'));
    return Promise.resolve(id);
  }
  function workspaceName(id) {
    var records = window.dinahWorkspaceBrowser ? window.dinahWorkspaceBrowser.records() : [];
    var owner = records.find(function (r) { return r.id === id; });
    return owner ? owner.name : '';
  }
  /* The resource that stands for a draft, made once and then kept. */
  function resourceFor(v) {
    var all = names(), o = v.origin || {};
    // A document of a folder is named by its path there. A document of
    // another kind of source (a page on a site) is named by its title, as
    // nameOf does, since its path can be made of identifiers.
    var where = o.path && o.kind !== 'local-folder' && v.title && !/\.[A-Za-z0-9]{1,8}$/.test(baseName(o.path)) ? v.title : o.path;
    // Diagrams chooses its language from the resource identifier's suffix.
    // Keep that suffix after labels and collision numbers, as for a file.
    function labelled(name, label) { return name.replace(/(\.[A-Za-z0-9]{1,8})?$/, label + '$1'); }
    var base = where ? (workspaceName(o.workspaceId) ? workspaceName(o.workspaceId) + '/' : '') + where : labelled(v.title || 'Untitled', ' (not saved)');
    var name = base, n = 1;
    // Existing recovery snapshots refer to their assigned identity. Leave
    // legacy identities alone; this naming rule applies to new assignments.
    var legacyBase = where ? base : (v.title || 'Untitled') + ' (not saved)';
    var legacy = Object.keys(all).find(function (k) { return all[k] === v.id && k !== base && (k === legacyBase || k.replace(/ \(\d+\)$/, '') === legacyBase); });
    if (legacy) return legacy;
    /* A name a window shows now stays that window's; one left by a window
       that is gone, such as after a crash, is taken over. */
    function shown(resource) {
      return Array.prototype.some.call(document.querySelectorAll('.content-applet'), function (m) { return m.dataset.contentResource === resource; });
    }
    while (all[name] && all[name] !== v.id && shown(name)) name = labelled(base, ' (' + (++n) + ')');
    Object.keys(all).forEach(function (k) { if (all[k] === v.id && k !== name) delete all[k]; });
    if (all[name] !== v.id) { all[name] = v.id; window.dinahUIState.set(NAMES, all); }
    return name;
  }
  /* A closed window's draft no longer needs its name. */
  function forget(resource) {
    var all = names();
    if (Object.prototype.hasOwnProperty.call(all, resource)) { delete all[resource]; window.dinahUIState.set(NAMES, all); }
    folders.delete(resource);
    closeShowsOf(resource);
  }

  /* The folder of each document that is a file, as a virtual path, which an
     applet asks for to find a file the document refers to by a path of its
     own, such as a saved diagram beside a deck. The applet asks without
     waiting (contentWorkspace.directory), so the folder is found when the
     document is read and when it is saved under a new name. A document that
     has no file yet has none. A document of a source that is not a folder
     of files, such as a page of a wiki, has the folder its source keeps its
     files in, where the source says there is one (DocumentFilesMount), so
     that a diagram attached to a page is drawn in the page's document.
     Such a folder keeps its files by name alone: a document saved there
     from a folder of files still shows a diagram by the path it had,
     mockups/plan.canvas, and the file is there as plan.canvas. So a path
     below such a folder is read as the file of its last name (flatPath),
     as a picture's is by the source itself. */
  var folders = new Map(), flatFolders = new Set();
  function findFolder(resource, v) {
    var o = v && v.origin || {};
    if (o.path && o.kind && o.kind !== 'local-folder' && o.kind !== 'new' && api().DocumentFilesMount) {
      return Promise.resolve(api().DocumentFilesMount({ workspaceId: o.workspaceId, sourceId: o.sourceId, path: o.path })).then(function (path) {
        if (path) { folders.set(resource, String(path)); flatFolders.add(String(path)); } else folders.delete(resource);
      }).catch(function () { folders.delete(resource); });
    }
    if (!o.path || o.kind !== 'local-folder' || !api().ResolveWorkspaceResourceMount) { folders.delete(resource); return Promise.resolve(); }
    return Promise.resolve(api().ResolveWorkspaceResourceMount({ workspaceId: o.workspaceId, sourceId: o.sourceId, path: o.path })).then(function (item) {
      var path = String(item && item.path || ''), at = path.lastIndexOf('/');
      if (at > 0) folders.set(resource, path.slice(0, at)); else folders.delete(resource);
    }).catch(function () { folders.delete(resource); });
  }
  function directory(resource) { return folders.get(String(resource || '')) || null; }
  /* Edit Diagram on a diagram a document shows: the applet gives the
     file's virtual path, and Dinah opens it in Diagrams in a window of its
     own (diagram-picture.js). true says the request was taken, so the
     applet does not ask PUDL for a window of PUDL's. */
  function openDiagram(path) {
    if (!path || !window.dinahDiagramPicture || !window.dinahDiagramPicture.open) return false;
    window.dinahDiagramPicture.open(flatPath(String(path)));
    return true;
  }
  /* A path below a folder that keeps files by name alone, as the file of
     its last name in that folder; any other path as it is. */
  function flatPath(path) {
    var hit = '';
    flatFolders.forEach(function (folder) { if (path.indexOf(folder + '/') === 0 && folder.length > hit.length) hit = folder; });
    return hit ? hit + '/' + path.slice(path.lastIndexOf('/') + 1) : path;
  }
  /* A document's reference to another file, as the path to read
     (contentWorkspace.resolvePath, yavc.app v0.2.78, its
     docs/content-workspace-contract.md). The applet asks before it resolves
     the reference itself, and null leaves it to the applet, which takes the
     reference from the document's folder. Dinah decides for a document
     whose folder keeps files by name alone: every reference the document
     gives by a path of its own is the file of the reference's last name in
     that folder. That holds for a path that leaves the folder too, as
     ../shared/codes.md, which flatPath cannot see once it is resolved,
     since it is then no longer below the folder. A reference that begins
     at a root is not one from the document's folder and is left alone. */
  function resolvePath(request) {
    var resource = String(request && request.resource || ''), reference = String(request && request.reference || '');
    var folder = folders.get(resource);
    if (!folder || !flatFolders.has(folder) || !reference || /^(~|\/)/.test(reference)) return null;
    var name = reference.slice(reference.lastIndexOf('/') + 1);
    return name && name !== '.' && name !== '..' ? folder + '/' + name : null;
  }
  /* A document handed from one application to the other
     (pudlHost.fileResolution.open, yavc.app's
     docs/file-resolution-contract.md). Docs asks it for Open in Editor,
     and the Editor for Open in Docs and for a Markdown document chosen in
     a pane of its own. The applet gives the document by its resource, which
     Dinah knows the draft of, and the document moves to a window of the
     application asked for, as it does when Dinah opens it there itself
     (content-windows.js, open). Dinah offers the opening alone: which
     application a file belongs to is decided in content-windows.js. */
  function openIn(request) {
    var resource = String(request && request.resource || ''), app = String(request && request.applet || '');
    var id = names()[resource];
    if (!id || !APPS[app] || !window.dinahContentWindows) return Promise.reject(new Error('This document cannot be opened in another application from here.'));
    return Promise.resolve(api().GetDraft(id)).then(function (v) { return window.dinahContentWindows.open(v, app); }).then(function () { return true; });
  }
  /* Browse beside a path in an applet's dialog (pudlHost.fileFields,
     version 1, yavc.app's docs/file-fields-contract.md): the picture
     dialog, the forms for a diagram and a code listing, the shared file of
     shortcode definitions and the shared stylesheet. Dinah shows its own
     Open dialog over the workspaces' folders, with the kinds of file the
     field takes, starting in the folder of the document the dialog is
     for, and answers with the file's path, or null when nothing is
     chosen. The applet writes the path from the document's folder where
     the two share one (yavc.app v0.2.80), which is the form a document
     keeps its files by when it is saved somewhere else or published.

     Three choices are refused with the reason, which the applet shows
     beside the field. A file on the computer outside every workspace is
     not copied into one from here, since Dinah has no step that asks
     where it should go. A folder is not chosen, since the dialog chooses
     files. And a document whose folder keeps files by name alone, as a
     page of a wiki keeps its attachments, takes only a file of that
     folder: any other path would be one the page does not have. */
  function chooseFile(request) {
    request = request || {};
    if (request.kind === 'folder') return Promise.reject(new Error('A folder cannot be chosen here. Type its path.'));
    if (!window.dinahFilePicker) return Promise.reject(new Error('Files cannot be browsed here. Type the path.'));
    var stale = function () { return (request.signal && request.signal.aborted) || (typeof request.current === 'function' && !request.current()); };
    if (stale()) return Promise.resolve(null);
    var accept = Array.isArray(request.accept) ? request.accept : String(request.accept || '').split(',');
    accept = accept.map(function (k) { return String(k).trim().toLowerCase(); }).filter(Boolean).map(function (k) { return k.charAt(0) === '.' ? k : '.' + k; });
    /* The document the dialog is for: the applet's own root where the
       request gives it, and otherwise the document of the window in front,
       which is the one a dialog is opened from. */
    var mount = request.host && request.host.closest ? request.host.closest('.content-applet') || (request.host.querySelector && request.host.querySelector('.content-applet')) : null;
    if (!mount && typeof window.pudlWindows?.state === 'function') {
      var top = window.pudlWindows.state().top, front = top ? window.dinahHelpers.windowOf(top) : null;
      mount = front ? front.querySelector('.content-applet') : null;
    }
    var folder = mount ? folders.get(String(mount.dataset.contentResource || '')) : '';
    var flat = !!folder && flatFolders.has(folder), chosen = null;
    return window.dinahFilePicker.pick({ mode: 'open', any: true, title: request.title || 'Choose a File', okLabel: 'Choose', extensions: accept, start: folder || undefined,
      commit: function (choice) {
        if (!choice.node || !choice.node.path) throw new Error('Choose a file in a workspace\'s folders. A file elsewhere on the computer is copied into one with Files first.');
        var path = String(choice.node.path);
        if (flat && path.slice(0, path.lastIndexOf('/')) !== folder) throw new Error('This document is kept where files are attached to it, so choose one of its attached files.');
        chosen = path;
        return true;
      } }).then(function (picked) { return picked && chosen && !stale() ? chosen : null; });
  }

  /* The draft revision each resource's applet last read or wrote, which
     content-windows.js compares with the draft to see a change made
     elsewhere; and the resources whose next write is to replace such a
     change (Keep Mine). */
  var known = new Map(), replacing = new Set();
  function knownRevision(resource) { return known.get(resource) || ''; }
  function keepMine(resource) { replacing.add(resource); }

  /* A read or a write result for a new document, which has no file yet,
     says so (needsLocation, yavc.app content-creation-contract.md), and the
     applets' Save then asks the host's saveAs for a place instead of
     writing the draft. The draft still keeps the text while it has none. */
  function located(result, v) {
    if (v && v.origin && v.origin.kind === 'new') result.needsLocation = true;
    return result;
  }

  function read(request) {
    var resource = String(request.resource || '');
    return draftOf(resource).then(function (id) { return api().GetDraft(id); }).then(function (v) {
      known.set(resource, v.revision);
      return findFolder(resource, v).then(function () {
        return located({ resource: resource, name: nameOf(v, resource), text: v.text, revision: v.revision, writable: true }, v);
      });
    });
  }

  /* Writes are queued per draft, so a save that finishes late cannot be
     overtaken by a later one reaching the draft service first. */
  var queues = new Map();
  function write(request) {
    var resource = String(request.resource || '');
    var prior = queues.get(resource) || Promise.resolve();
    var next = prior.catch(function () {}).then(function () { return draftOf(resource); }).then(function (id) {
      var expected = String(request.expectedRevision || '');
      var replace = replacing.has(resource) ? Promise.resolve(api().GetDraft(id)).then(function (v) { replacing.delete(resource); return v.revision; }) : Promise.resolve(expected);
      return replace.then(function (rev) { return api().UpdateDraft(id, rev, String(request.text)); }).then(function (v) {
        known.set(resource, v.revision);
        if (v.writeBack !== 'save' || !v.changed) return v;
        return api().SaveDraft(id, v.revision);
      }).then(function (v) {
        document.dispatchEvent(new CustomEvent('dinah:content-written', { detail: { resource: resource, draft: v } }));
        return located({ resource: resource, name: nameOf(v, resource), revision: v.revision, writable: true }, v);
      });
    });
    var id = resource;
    queues.set(id, next);
    next.finally(function () { if (queues.get(id) === next) queues.delete(id); }).catch(function () {});
    return next;
  }

  /* ---- Recovery and settings --------------------------------------------- */

  function store() { return window.dinahUIState; }
  function snapshotKey(root) { return 'content-snapshot:' + (windowKey(root) || root.id || 'page'); }
  /* The applets keep each tab's unsaved text in their recovery snapshot,
     for a host without drafts. Dinah's draft is the document's record,
     written at every pause in typing, so the text is left out of the
     snapshot both ways: the applet comes back to the draft's text, never to
     a recovered copy whose revision no longer matches the draft, which it
     then refused to save until Save As (10 November 2026). The snapshot
     keeps the rest: the tabs, the view and the place. */
  function withoutText(v) {
    if (!v || typeof v !== 'object' || !Array.isArray(v.tabs)) return v;
    // The Editor keeps a tab's unsaved text as draft, Slides as text.
    return Object.assign({}, v, { tabs: v.tabs.map(function (tab) {
      if (!tab || typeof tab !== 'object') return tab;
      var out = Object.assign({}, tab);
      if ('text' in out) out.text = null;
      if ('draft' in out) out.draft = null;
      return out;
    }) });
  }
  var snapshot = {
    version: 2,
    join: function (root, take, options) {
      var key = snapshotKey(root), kept = withoutText(store().get(key, null)), left = false, timer = 0;
      if (options && options.validate) options.validate(kept);
      function put() { clearTimeout(timer); timer = 0; if (!left) store().set(key, withoutText(take())); }
      /* The snapshot holds the whole document, and the store sends itself
         whole to Go when it changes, so it is taken once a second while
         typing goes on; the draft keeps the text in any case, and flush
         and leave take it at once. */
      function putSoon() { if (!timer) timer = setTimeout(put, 1000); }
      return {
        kept: kept, focused: false,
        changed: function () { putSoon(); root.dispatchEvent(new CustomEvent('dinah:content-changed', { bubbles: true })); },
        flush: function () { if (left) return false; put(); return true; },
        /* An applet leaves only when its window closes or Dinah mounts it
           afresh (a page going away with the application destroys nothing),
           and either way it is done with its snapshot; its draft keeps the
           document. */
        leave: function () { if (left) return; clearTimeout(timer); left = true; store().set(key, null); }
      };
    }
  };

  var configListeners = new Map();
  function configKey(app) { return 'content-config:' + app; }
  var config = {
    load: function (app, defaults) { return Promise.resolve(Object.assign({}, defaults || {}, store().get(configKey(app), {}))); },
    stored: function (app) { return Promise.resolve(Object.assign({}, store().get(configKey(app), {}))); },
    get: function (app, name) { var all = store().get(configKey(app), {}); return Promise.resolve(Object.prototype.hasOwnProperty.call(all, name) ? all[name] : undefined); },
    set: function (app, next) {
      var merged = Object.assign({}, store().get(configKey(app), {}), next || {});
      store().set(configKey(app), merged);
      (configListeners.get(app) || []).forEach(function (fn) { try { fn(merged); } catch (e) { /* a listener's failure is its own */ } });
      return store().flush();
    },
    onChange: function (app, fn) {
      if (typeof app === 'function') { fn = app; app = '*'; }
      var list = configListeners.get(app) || []; list.push(fn); configListeners.set(app, list);
      return function () { configListeners.set(app, (configListeners.get(app) || []).filter(function (f) { return f !== fn; })); };
    }
  };

  /* ---- Document windows ---------------------------------------------------- */

  /* What each mount bound (document-window-contract.md): the window's key
     to its api, and to whoever waits for it. */
  var bound = new Map(), waiting = new Map();
  /* The key of the content window an applet is mounted in: its window's,
     or an embedded Editor's own (content-windows.js). */
  function windowKey(root) {
    var holder = root.closest('[data-content-key]');
    if (holder) return holder.dataset.contentKey;
    var win = root.closest('[data-win]');
    return win ? win.dataset.win : null;
  }
  function boundApi(key) {
    if (bound.has(key)) return Promise.resolve(bound.get(key));
    return new Promise(function (resolve) { var list = waiting.get(key) || []; list.push(resolve); waiting.set(key, list); });
  }
  var documentWindows = {
    version: 1,
    mode: function () { return 'single'; },
    bind: function (root, given) {
      var key = windowKey(root);
      if (!key) return function () {};
      bound.set(key, given);
      (waiting.get(key) || []).forEach(function (resolve) { resolve(given); });
      waiting.delete(key);
      return function () { if (bound.get(key) === given) bound.delete(key); };
    },
    open: function (root, application, request) {
      var from = windowKey(root);
      return window.dinahContentWindows.route(application, request, from).then(function (routed) {
        return boundApi(routed.key).then(function (target) {
          /* A new document is already the new window's own; anything else
             is the request the window takes. */
          var taken = routed.done ? window.dinahContentWindows.created(routed.key, application).then(function (doc) { return { output: doc }; }) : target.accept(request);
          return Promise.resolve(taken).then(function (result) {
            if (!target.flush()) throw new Error('The new window could not keep its document for recovery.');
            return result;
          });
        });
      });
    },
    split: function () { return Promise.resolve({ moved: [], error: 'Each document already has its own window.' }); }
  };

  /* The api a window's applet bound, for an agent's action routed to that
     window by Dinah (content-windows.js). */
  function accept(key, request) {
    var mounted = document.querySelector('[data-content-key="' + CSS.escape(key) + '"]');
    if (!bound.has(key) && !mounted && window.pudlWindows.state().open.indexOf(key) < 0) return Promise.reject(new Error('The window of that document has closed.'));
    var settle = bound.has(key) ? boundApi(key) : Promise.race([boundApi(key), new Promise(function (resolve, reject) {
      setTimeout(function () { reject(new Error('The window of the document did not start.')); }, 30000);
    })]);
    return settle.then(function (target) { return target.accept(request); });
  }

  /* ---- Installation ------------------------------------------------------- */

  /* ---- Save As and Open -------------------------------------------------
     Both are Dinah's own, through its file picker and the draft service
     (yavc.app content-creation-contract.md). Save As moves the window's
     draft to the file chosen, as Dinah's Editor does, so the window keeps
     its document; Open opens the chosen document in a window of its own,
     never as a second document in the asking window. */

  function windowItem(el) {
    var win = el && el.closest && el.closest('[data-win]');
    var root = win && win.querySelector('[data-item]');
    try { return root ? JSON.parse(root.dataset.item) : null; } catch (e) { return null; }
  }
  function message(err) { return String(err && err.message || err).replace(/^Error: /, ''); }

  /* Save As starts in the folder of the document's file, as in Dinah's
     Editor, or for a new document where the person is. */
  function startFolder(v) {
    var here = window.dinahResources ? window.dinahResources.currentPath() : '/';
    var o = v.origin || {};
    if (!o.path || !api().ResolveWorkspaceResourceMount) return Promise.resolve(here);
    return Promise.resolve(api().ResolveWorkspaceResourceMount({ workspaceId: o.workspaceId, sourceId: o.sourceId, path: o.path })).then(function (item) {
      return item.path.slice(0, item.path.lastIndexOf('/')) || '/';
    }).catch(function () { return here; });
  }

  function saveAs(request, context) {
    var id = names()[String(request.sourceResource || '')];
    var item = windowItem(context && context.host);
    if (!id && item) id = item.path;
    if (!id) return Promise.reject(new Error('The document to save is not one ' + (window.dinahProduct ? window.dinahProduct.name : '') + ' knows.'));
    var draftView = null;
    return Promise.resolve(api().GetDraft(id)).then(function (v) {
      draftView = v;
      return startFolder(v);
    }).then(function (start) {
      var v = draftView, done = null;
      return window.dinahFilePicker.pick({ mode: 'save', title: 'Save As', start: start, name: request.name || nameOf(v, String(request.sourceResource || '')),
        saveKind: window.dinahResources ? window.dinahResources.documentHomes() : undefined,
        commit: function (choice) {
          var name = choice.computer || choice.name;
          var problem = context && context.checkName ? context.checkName(name) : null;
          if (problem) throw new Error(typeof problem === 'string' ? problem : message(problem));
          return Promise.resolve(api().GetDraft(id)).then(function (latest) {
            return api().UpdateDraft(id, latest.revision, String(request.text));
          }).then(function (updated) {
            /* A copy on the computer is only a copy: the window stays with
               its document. */
            if (choice.computer) {
              var ws = updated.origin.workspaceId || (window.dinahHost && window.dinahHost.workspaceId());
              return Promise.resolve(api().ChooseComputerSavePath(ws, choice.computer)).then(function (path) {
                if (!path) return false;
                return Promise.resolve(api().SaveDraftToComputer(id, path, false)).then(function () {
                  if (window.dinahHost) window.dinahHost.toast('Saved a copy.', 'info');
                  return true;
                });
              });
            }
            var ref = choice.dir.ref;
            var target = { workspaceId: ref.workspaceId, sourceId: ref.sourceId, path: (ref.path && ref.path !== '.' ? ref.path + '/' : '') + choice.name };
            var titled = Promise.resolve(updated);
            /* A source that makes its own documents (a page on a site)
               takes the new document under the chosen folder, titled with
               the name given, without the file extension. */
            if (choice.dir.creates && !choice.dir.writable) {
              target.path = ref.path && ref.path !== '.' ? ref.path : '';
              var pageTitle = String(choice.name || '').replace(/\.(md|markdown)$/i, '').trim() || updated.title || 'Untitled';
              titled = Promise.resolve(api().RetitleDraft(id, updated.revision, pageTitle));
            }
            return titled.then(function (ready) { return api().SaveDraftAs(id, ready.revision, target); }).then(function (saved) {
              if (window.dinahHost) (saved.notes || []).forEach(function (note) { window.dinahHost.toast(note, 'warn', { keep: true }); });
              var resource = resourceFor(saved);
              known.set(resource, saved.revision);
              return findFolder(resource, saved).then(function () {
                document.dispatchEvent(new CustomEvent('dinah:content-renamed', { detail: { draft: saved.id, resource: resource, view: saved } }));
                done = { resource: resource, revision: saved.revision, name: nameOf(saved), writable: true };
                return true;
              });
            });
          });
        } }).then(function () { return done; });
    });
  }

  /* A document can refer to another file by its virtual path: a saved
     diagram a slide shows, a stylesheet several documents share, a template
     an export uses. readText gives the applet that file's text, or null
     when there is no such file. The path is under /home or /workspaces
     (~/ is the person's home), and a relative path was already joined to
     the document's folder by the applet. The applet does not say which
     document asks, so the person's own files are what a path can be, in
     any of their workspaces. Dinah reads a text file of up to 1 MiB.
     Neither function uses this, since the applets pass them on alone.

     A file attached to a document's draft is not in the document's folder
     until the draft is saved or published. The Editor and Docs say which
     document asks (options.document, yavc.app v0.2.61), so a file the
     folder does not have is looked for among the files that document's
     draft keeps, by its name, and a diagram attached a moment ago, by the
     person or by an agent, is drawn before anything is published. */
  function readText(path, options) {
    var signal = options && options.signal, max = options && options.maxBytes > 0 ? Math.floor(options.maxBytes) : 0;
    function stopped() { return new DOMException('The read was stopped.', 'AbortError'); }
    if (signal && signal.aborted) return Promise.reject(stopped());
    var where = String(path), draft = names()[String(options && options.document || '')];
    return Promise.resolve().then(function () { return api().ReadWorkspaceMountText(flatPath(where), max); }).then(function (r) {
      if ((r && r.found) || !draft || !api().DraftKeptText) return r;
      return api().DraftKeptText(draft, where.slice(where.lastIndexOf('/') + 1), max);
    }).then(function (r) {
      if (signal && signal.aborted) throw stopped();
      return r && r.found ? r.text : null;
    }, function (err) { throw new Error(message(err)); });
  }
  /* onChange tells the applet that a file may have changed, so that it
     reads again what its document refers to. Dinah learns of a change it
     made itself and of one on disk, in a folder some window shows or in
     the folder of a file readText read lately (the newest 32 such
     folders, in local sources). The applets also read again when the
     window is returned to. */
  var changeListeners = new Set(), watchingFiles = false;
  function onChange(listener) {
    if (typeof listener !== 'function') return function () {};
    changeListeners.add(listener);
    if (!watchingFiles && window.dinahHost) {
      watchingFiles = true;
      window.dinahHost.on('workspace:changed', function (e) {
        if (!e || !/^(content|disk|source)-changed$/.test(e.kind)) return;
        changeListeners.forEach(function (fn) { try { fn(); } catch (err) { /* one listener's failure is its own */ } });
      });
    }
    return function () { changeListeners.delete(listener); };
  }

  /* The file service the applets use for Open (fs.open) and for the files
     a document refers to (fs.readText, fs.onChange). Open opens the chosen
     document in a window of its own and tells the applet that nothing was
     chosen for it. */
  var fs = {
    open: function (options) {
      var mount = options && options.host && options.host.closest && options.host.closest('[data-applet]');
      var app = mount ? mount.getAttribute('data-applet') : 'editor';
      return window.dinahContentWindows.openDocument(app, { title: options && options.title, accept: options && options.accept }).then(function () { return null; });
    },
    readText: readText, onChange: onChange
  };

  function fileServices() {
    return { files: { read: function (resource) { return read({ resource: resource }).then(function (r) { return r.text; }); } } };
  }

  /* ---- Shortcodes the build adds ------------------------------------------
     The two services that give a build's shortcodes to the applets,
     contentWorkspace.shortcodes and contentWorkspace.shortcodeHost, are in
     shortcode-services.js, which a slide show's page loads too. */
  var shortcodes = window.dinahShortcodeServices.shortcodes, shortcodeHost = window.dinahShortcodeServices.shortcodeHost;

  var installed = null;
  function install() {
    if (installed) return installed;
    window.pudlHost = window.pudlHostKit.host({
      pages: BASE + 'content/', pudl: new URL('pudl/', document.baseURI).href,
      contentWorkspace: { version: 1, directory: directory, resources: { resolve: resolvePicture }, suggestions: { subscribe: subscribeSuggestions, decide: decideSuggestion }, shortcodes: shortcodes, shortcodeHost: shortcodeHost, openDiagram: openDiagram, resolvePath: resolvePath }, fileResolution: { open: openIn }, fileFields: { version: 1, choose: chooseFile },
      contentResources: { version: 1, read: read, write: write, saveAs: saveAs }, fs: fs,
      snapshot: snapshot, config: config, documentWindows: documentWindows, presentation: presentation, documentCommands: documentCommands,
      /* The applets' toolbar and its Customize Toolbar dialog are yavc.app's
         own controller, which comes in the package (support/command-toolbar.js,
         decision 9 of its command-toolbar-design.md); what the person
         chooses is kept in the applets' settings under command-toolbars. */
      commandToolbar: { attach: function (root, options) { return window.yavcCommandToolbar.attach(root, Object.assign({}, options, { config: config })); } }
    });
    window.pudlApplets.capability('files.read', fileServices);
    window.pudlApplets.capability('files.write', fileServices);
    installed = Promise.all(Object.keys(APPS).map(function (app) {
      var url = BASE + 'content/' + app + '/applet.json';
      return fetch(url, { credentials: 'same-origin' }).then(function (r) {
        if (!r.ok) throw new Error(url + ': HTTP ' + r.status);
        return r.json();
      }).then(function (m) {
        /* Dinah opens the windows, one per document, so the package's
           handles verbs and its count of numbered windows are left out:
           PUDL must never open a window of its own for one of these. */
        var cfg = window.pudlHostKit.defineFrom(m, url);
        delete cfg.handles; delete cfg.instances;
        window.pudlApplets.define(m.name, cfg);
        return m;
      });
    }));
    return installed;
  }

  /* A mount says which draft it shows (content-windows.js), and gets it as
     its state; a presenter's mount says so too, with the channel the show
     speaks on. */
  document.addEventListener('pudl:applet-state', function (e) {
    var id = e.target && e.target.dataset && e.target.dataset.contentResource;
    if (!id || !e.detail) return;
    e.detail.state = 'file=' + encodeURIComponent(id);
    var channel = e.target.dataset.contentPresenter;
    if (channel) e.detail.state += '&presenter=1&presenter-channel=' + encodeURIComponent(channel);
  });

  /* ---- Pictures and suggestions (yavc.app's document host overlays) ------
     The applets ask their host for two things Dinah owns (v0.2.53,
     docs/design/content-applets.md). A picture a document refers to by
     name, as "shot.png" beside it, is resolved to a URL: Dinah serves a
     draft's own files, and the ones beside the document it was opened
     from, at /draft-file, so the Markdown keeps the name and the window
     shows the picture. The suggestions Dinah keeps beside a draft (an
     agent's proposed changes, applet_documents.go) are published to the
     applet showing it, which marks them in the text with Accept, Reject and
     Edit; a decision comes back here and Dinah applies it to the draft, as
     the review panel does, and the applet shows the new text through its
     ordinary read. */
  function resolvePicture(request, context) {
    var id = names()[String(request && request.resource || '')];
    var href = String(request && request.href || '');
    if (!id || !href || (context && context.current && !context.current())) return Promise.resolve(null);
    var name = href;
    try { name = decodeURIComponent(href); } catch (_) { name = href; }
    return Promise.resolve({ url: '/draft-file?' + new URLSearchParams({ draft: id, name: name }) });
  }
  /* The suggestions of a draft, as the applet takes them: each placed one
     with its place in the text given. An unplaced one stays in the panel. */
  function suggestionSnapshot(v) {
    var spans = v.spans || {};
    var items = [];
    (v.suggestions || []).forEach(function (s) {
      var at = spans[s.id];
      if (!at) return;
      items.push({ id: s.id, start: at[0], end: at[1], before: s.before || '', after: s.after || '', author: s.author || '', reason: s.reason || '',
        group: s.group || '', stale: !!s.stale, edited: !!s.edited, prefix: s.prefix || '', suffix: s.suffix || '' });
    });
    return { revision: v.revision, text: v.text, items: items };
  }
  var suggestionSubscribers = new Map(), suggestionTimers = new Map();
  function publishSuggestions(id) {
    var set = suggestionSubscribers.get(id);
    if (!set || !set.size) return;
    Promise.resolve(api().GetDraft(id)).then(function (v) {
      var snapshot = suggestionSnapshot(v);
      set.forEach(function (sub) { try { sub(snapshot); } catch (_) { /* the applet's own */ } });
    }).catch(function () { /* the next change publishes again */ });
  }
  function publishSuggestionsSoon(id) {
    clearTimeout(suggestionTimers.get(id));
    suggestionTimers.set(id, setTimeout(function () { suggestionTimers.delete(id); publishSuggestions(id); }, 50));
  }
  function subscribeSuggestions(resource, callback, context) {
    var id = names()[String(resource || '')];
    if (!id || typeof callback !== 'function') return function () {};
    var set = suggestionSubscribers.get(id);
    if (!set) { set = new Set(); suggestionSubscribers.set(id, set); }
    set.add(callback);
    watchDrafts();
    var off = function () { var s = suggestionSubscribers.get(id); if (s) { s.delete(callback); if (!s.size) suggestionSubscribers.delete(id); } };
    if (context && context.signal) context.signal.addEventListener('abort', off, { once: true });
    publishSuggestions(id);
    return off;
  }
  var watchingDrafts = false;
  function watchDrafts() {
    if (watchingDrafts || !window.dinahHost) return;
    watchingDrafts = true;
    window.dinahHost.on('draft:changed', function (e) { if (e && e.id && suggestionSubscribers.has(e.id)) publishSuggestionsSoon(e.id); });
  }
  /* ---- Commands of Dinah's in the applets' File menu ------------------------
     pudlHost.documentCommands, version 1 (yavc.app's
     docs/document-commands-contract.md). Publish… stands in the place of
     Save for a document whose source publishes what is written, such as a
     page of a wiki (Paul, 11 November 2026). On such a document the
     applet's Save wrote to the draft, which is kept at every pause anyway,
     so the button, File › Save and Ctrl+S did nothing a person could see
     while the page stayed as it was. The command says replaces: 'save'
     (yavc.app v0.2.71), and where it is present the applet draws its Save
     button and File › Save with this command's label and state and runs
     it for Ctrl+S; for any other document Save is the applet's own. Which
     word the command has is a matter of the kind of place the document is
     kept, one written as the person goes or one others read at once, and
     of no one kind of source. It is the Document menu's own command
     (documents.js): the same question before it writes and the same write. The applet says which document it asks
     about by the document's resource, which is on the window's mount. */
  function controllerOf(resource) {
    if (!resource || !window.dinahDocuments || !window.dinahDocuments.get) return null;
    var mounts = document.querySelectorAll('.content-applet');
    for (var i = 0; i < mounts.length; i++) {
      if (mounts[i].dataset.contentResource !== String(resource) || mounts[i].dataset.contentPresenter) continue;
      var win = mounts[i].closest('[data-win]');
      var c = win ? window.dinahDocuments.get(win.getAttribute('data-win')) : null;
      if (c) return c;
    }
    return null;
  }
  function publishState(resource) {
    var c = controllerOf(resource), can = c && c.canPublish ? c.canPublish() : null;
    if (can === null) return { present: false };
    return { present: true, disabled: !can, reason: can ? '' : 'There are no changes to publish.' };
  }
  /* Request a Change… stands in Review and in the menu of a right click
     on the selection, for a document that has a place an agent can read it
     from (request-change.js). It needs a selection, which the applet says
     it has and gives, as the text it stands for, when the command runs. */
  function requestPresent(resource) {
    var c = controllerOf(resource);
    return !!(c && c.ref && c.ref() && window.dinahRequestChange);
  }
  function requestState(context) {
    if (!requestPresent(context && context.resource)) return { present: false };
    var selected = !!(context && context.selected);
    return { present: true, disabled: !selected, reason: selected ? '' : 'Select the passage you want changed.' };
  }
  function requestChange(context) {
    var c = controllerOf(context && context.resource);
    if (!c || !c.ref || !c.ref()) return Promise.reject(new Error('This document has no place an agent can read it from yet. Save it first.'));
    var selection = context && context.selection;
    if (!selection || !selection.text) {
      return Promise.reject(new Error('The selection could not be matched to the document\'s text. Select the passage in Text view and request the change again.'));
    }
    return window.dinahRequestChange.open({ ref: c.ref(), draftId: names()[String(context.resource)] || '', title: context.name || 'the document', selection: selection.text });
  }
  /* The comment commands stand in Review, so that they can be put on the
     applet's toolbar too (Paul, 18 November 2026). They are the Document
     menu's own (documents.js) for a window that has a comment margin. The
     three that choose which comments are shown are always drawn, and the
     one for the current choice is greyed, so the toolbar never moves when
     the choice changes. */
  var COMMENT_COMMANDS = [
    { id: 'new-comment', label: 'New Comment…', glyph: 'comments', menu: 'review' },
    { id: 'next-comment', label: 'Next Comment', glyph: 'arrow-down', menu: 'review' },
    { id: 'previous-comment', label: 'Previous Comment', glyph: 'arrow-up', menu: 'review' },
    { id: 'show-comments', label: 'Show Open Comments', glyph: 'eye', menu: 'review', shows: 'open', reason: 'The open comments are shown.' },
    { id: 'show-all-comments', label: 'Show All Comments', glyph: 'eye', menu: 'review', shows: 'all', reason: 'Every comment is shown, the resolved ones too.' },
    { id: 'hide-comments', label: 'Hide Comments', glyph: 'eye-off', menu: 'review', shows: 'off', reason: 'The comments are hidden.' }
  ];
  function commentCommand(id) { return COMMENT_COMMANDS.find(function (d) { return d.id === id; }) || null; }
  function commentsAt(resource) { var c = controllerOf(resource); return c && c.comments ? c.comments() : null; }
  function commentState(d, context) {
    var m = commentsAt(context && context.resource);
    if (!m) return { present: false };
    if (d.shows) { var now = m.shown() === d.shows; return { present: true, disabled: now, reason: now ? d.reason : '' }; }
    if (d.id === 'new-comment') return { present: true, disabled: false, reason: '' };
    var none = m.count() === 0;
    return { present: true, disabled: none, reason: none ? 'There are no comments.' : '' };
  }
  function runComment(d, context) {
    var m = commentsAt(context && context.resource);
    if (!m) return Promise.reject(new Error('This document has no comments here.'));
    if (d.shows) { m.setShown(d.shows); return Promise.resolve(); }
    if (d.id === 'new-comment') return Promise.resolve(m.newComment());
    if (m.count() === 0) return Promise.reject(new Error('There are no comments.'));
    return Promise.resolve(d.id === 'next-comment' ? m.next() : m.previous());
  }
  var commandListeners = new Set(), commandStates = '';
  function commandSignature() {
    var parts = [];
    document.querySelectorAll('.content-applet').forEach(function (m) {
      var r = m.dataset.contentResource;
      if (!r || m.dataset.contentPresenter) return;
      var s = publishState(r), comments = commentsAt(r);
      parts.push(r + (s.present ? (s.disabled ? ':off' : ':on') : ':none') + (requestPresent(r) ? ':ask' : '') +
        (comments ? ':comments-' + comments.shown() + '-' + (comments.count() ? 'some' : 'none') : ''));
    });
    return parts.join('|');
  }
  /* Whether there is something to publish changes with the draft and with
     the comments not yet sent, which the applet cannot see. Dinah's own
     commands are redrawn for both, so the applets are told then, and only
     when a document's answer has changed. */
  document.addEventListener('dinah:commands-change', function () {
    if (!commandListeners.size) return;
    var now = commandSignature();
    if (now === commandStates) return;
    commandStates = now;
    commandListeners.forEach(function (fn) { try { fn(); } catch (_) { /* a listener's failure is its own */ } });
  });
  var documentCommands = {
    version: 1,
    list: function (application) {
      /* The key is one CodeMirror leaves free. It took Mod+Shift+U for
         itself, so that key never came here while a text pane had the
         keyboard (yavc.app, 12 November 2026). */
      var publish = { id: 'publish', label: 'Publish…', glyph: 'upload', shortcut: 'Mod+Shift+L', replaces: 'save' };
      /* Diagrams takes the commands since yavc.app v0.2.77: a diagram kept
         where others read it at once, as one attached to a page of a wiki,
         has Publish… in the place of Save as a document has. A diagram has
         no selection of text, so no change is requested on one. */
      if (application === 'diagrams') return [publish];
      /* The contract takes up to eight; these are eight. The comment
         commands' keys stay with the Document menu's rows, which hold them
         whichever window is in front, so they are not declared again here. */
      return application === 'editor' || application === 'docs' ? [publish,
        { id: 'request-change', label: 'Request a Change…', glyph: 'pencil', shortcut: 'Mod+Shift+E', menu: 'review', context: true }]
        .concat(COMMENT_COMMANDS.map(function (d) { return { id: d.id, label: d.label, glyph: d.glyph, menu: d.menu }; })) : [];
    },
    state: function (id, context) {
      if (id === 'request-change') return requestState(context);
      var comment = commentCommand(id);
      if (comment) return commentState(comment, context);
      return id === 'publish' ? publishState(context && context.resource) : { present: false };
    },
    run: function (id, context) {
      if (id === 'request-change') return requestChange(context);
      var comment = commentCommand(id);
      if (comment) return runComment(comment, context);
      var c = id === 'publish' ? controllerOf(context && context.resource) : null;
      if (!c || !c.canPublish || !c.canPublish()) return Promise.reject(new Error('There are no changes to publish.'));
      return Promise.resolve(c.publish());
    },
    onChange: function (callback) {
      if (typeof callback !== 'function') return function () {};
      commandListeners.add(callback);
      return function () { commandListeners.delete(callback); };
    }
  };

  function decideSuggestion(request, context) {
    if (!window.dinahContentWindows || !window.dinahContentWindows.decideSuggestion) return Promise.reject(new Error('Suggestions cannot be decided here.'));
    return window.dinahContentWindows.decideSuggestion(request || {}, context || {});
  }

  /* ---- Presenting ---------------------------------------------------------
     Slides presents full screen in its own window, and opens a presenter
     view (the current slide, the next, the notes and a clock) as a second
     page of the same origin, through window.open, which the show and the
     presenter then speak over a BroadcastChannel (its presentation
     contract). Paul ruled (9 November 2026) that the show is
     full screen and the presenter view a separate window when asked for.
     Dinah has one page, so the presenter URL it gives is its own, and its
     window.open answers that URL with a Dinah window of the presenter kind
     (content-windows.js) rather than a browser popup; both applets are on
     one page, where the channel works as well. Any other address goes to
     the browser's own window.open. */
  /* From yavc.app v0.2.62 the capability is version 2, and offers openShow
     (below, A show on another display) beside presenterURL. */
  var PRESENTER_PATH = '/presenter';
  var presentation = { version: 2, openShow: function (request) { return openShow(request); }, presenterURL: function (args) {
    return PRESENTER_PATH + '?' + new URLSearchParams({ application: String(args.application || ''), resource: String(args.resource || ''), channel: String(args.channel || '') });
  } };
  var browserOpen = window.open;
  window.open = function (url) {
    var u = null;
    try { u = new URL(String(url), location.href); } catch (_) { u = null; }
    if (u && u.origin === location.origin && u.pathname === PRESENTER_PATH && window.dinahContentWindows && window.dinahContentWindows.openPresenter) {
      window.dinahContentWindows.openPresenter(u.searchParams.get('resource'), u.searchParams.get('channel'))
        .catch(function (err) { if (window.dinahHost) window.dinahHost.toast(String(err && err.message || err), 'danger'); });
      // What the opener needs of a popup: that it exists.
      return { closed: false, focus: function () {}, close: function () {} };
    }
    return browserOpen.apply(window, arguments);
  };

  /* ---- A show on another display -----------------------------------------
     From version 2 of the presentation contract (yavc.app docs/
     presentation-contract.md) Slides asks its host to run the show somewhere
     else, and drives it through a port. Dinah runs it in a second copy of
     the window program, full screen on a display the window is not on
     (docs/design/detached-slide-show.md; Paul, 10 November 2026). With one
     display the answer is null, at once, and Slides presents in its own
     window as before. The show's page is in another browser process, so
     the program carries the messages: PostShow one way, and the show:message
     event the other. A message posted before the show's page reads is kept
     for it by the program. Closing the port, or the deck's window, ends the
     show; a show's window the person closes is the port's onclose. */
  var shows = new Map(), listeningShows = false;
  function listenShows() {
    if (listeningShows || !window.dinahHost) return;
    listeningShows = true;
    window.dinahHost.on('show:message', function (e) {
      var show = e && shows.get(e.id), message;
      if (!show || typeof show.port.onmessage !== 'function') return;
      try { message = JSON.parse(e.message); } catch (_) { return; }
      show.port.onmessage(message);
    });
    window.dinahHost.on('show:closed', function (e) {
      var show = e && shows.get(e.id);
      if (!show) return;
      shows.delete(e.id);
      if (!show.closed && typeof show.port.onclose === 'function') show.port.onclose();
    });
  }
  function openShow(request) {
    var resource = String(request && request.resource || ''), id = names()[resource];
    if (!id || !api().OpenShow) return Promise.resolve(null);
    listenShows();
    return Promise.resolve(api().OpenShow({ application: String(request.application || 'slides'), resource: resource, draft: id, folder: folders.get(resource) || '',
      mode: document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light' })).then(function (opened) {
      if (!opened || !opened.id) return null;
      var show = { resource: resource, closed: false, sending: Promise.resolve(), port: null };
      show.port = { onmessage: null, onclose: null,
        postMessage: function (message) {
          if (show.closed) return;
          var text = JSON.stringify(message);
          show.sending = show.sending.then(function () { return api().PostShow(opened.id, text); }).catch(function () { /* The show has ended, which onclose says. */ });
        },
        close: function () {
          if (show.closed) return;
          show.closed = true;
          /* What was posted is passed on before the window goes. */
          show.sending.then(function () { return api().CloseShow(opened.id); }).catch(function () {});
        } };
      shows.set(opened.id, show);
      return show.port;
    }, function (err) {
      if (window.dinahHost && window.dinahHost.toast) window.dinahHost.toast(message(err), 'danger');
      return null;
    });
  }
  /* A deck's window that closes takes its show with it. */
  function closeShowsOf(resource) { shows.forEach(function (show) { if (show.resource === resource) show.port.close(); }); }

  function clearSnapshot(key) { store().set('content-snapshot:' + key, null); }

  window.dinahContentHost = { install: install, accept: accept, read: read, apps: APPS, resourceFor: resourceFor, forget: forget,
    clearSnapshot: clearSnapshot, openShow: openShow, knownRevision: knownRevision, keepMine: keepMine, draftOf: function (resource) { return names()[resource] || ''; } };
})();
