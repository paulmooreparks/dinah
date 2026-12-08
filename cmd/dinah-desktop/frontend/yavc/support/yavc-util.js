/* Copyright 2026 Paul Parks. SPDX-License-Identifier: Apache-2.0 */
/* The small things every application of the site needs, written once
   (review of 2026-11-03: the HTML escaper had eight copies, the script
   loader ten, the download six). Loaded first, before the applications.

     yavcUtil.esc(s)                  text made safe for HTML and attributes
     yavcUtil.versioned(path)         a site script or stylesheet at this build's version
     yavcUtil.loadScript(src)         a promise; each address is loaded once
     yavcUtil.loadGlobal(src, name)   a promise of window[name], loading src if need be
     yavcUtil.siteFs()                a promise of the site file system, loaded and ready
     yavcUtil.download(name, blob)    hands the person a file through the browser
     yavcUtil.shortcut(key)           a CodeMirror key (Mod-b) as PUDL spells a shortcut (Mod+B)
     yavcUtil.notice(ref, text, kind) PUDL's persistent notice before ref
     yavcUtil.toast(text, kind)      a transient operation result, with a dialog fallback
     yavcUtil.documentCommands(service, application)   a host's commands for a document application, checked
     yavcUtil.hostPath(answer)        a host's answer to where a file is, if it is a path to use, else null
     yavcUtil.nonce()                 the Content-Security-Policy nonce the host gave (pudlHost.editing.nonce), or ''; a style element the page makes carries it
     yavcUtil.glyph(name)             markup for a glyph, drawn without a style attribute, which a policy without 'unsafe-inline' blocks */
(function () {
    'use strict';
    if (window.yavcUtil) { return; }

    function esc(s) { return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }

    /* This build's version, written into this script's own address by the
       page (internal/web), for the site's other shared scripts. */
    var V = (function () { var m = /[?&]v=([^&]+)/.exec((document.currentScript && document.currentScript.src) || ''); return m ? decodeURIComponent(m[1]) : (window.yavcStaticVersion || '0'); })();
    function versioned(path) { return path + (path.indexOf('?') < 0 ? '?' : '&') + 'v=' + encodeURIComponent(V); }

    var loading = {};
    /* The sentence for a file that a reduced package leaves out on purpose (docs/content-release-downloads.md, "Profiles"), or
       null. The list is in this script: the package build for a reduced profile writes it in place of null on the next line, so a
       reduced package says it has omissions before anything is asked, and a full package, which leaves the line as it is, makes no
       request at all. A missing file in a full package is a fault and is reported as one. */
    var omittedByBuild = null; // yavc-content: omissions
    function omission(src) {
        var url;
        try { url = new URL(src, document.baseURI); } catch (err) { return Promise.resolve(null); }
        var at = url.pathname.lastIndexOf('/content/');
        if (at < 0 || !omittedByBuild) { return Promise.resolve(null); }
        var inside = url.pathname.slice(at + 1);
        return Promise.resolve(omittedByBuild).then(function (list) {
            if (!list || list.version !== 1 || !Array.isArray(list.omitted)) { return null; }
            for (var i = 0; i < list.omitted.length; i++) {
                var f = list.omitted[i], paths = f && Array.isArray(f.paths) ? f.paths : [];
                for (var j = 0; j < paths.length; j++) {
                    if (typeof paths[j] === 'string' && (inside === paths[j] || paths[j].endsWith('/') && inside.startsWith(paths[j]))) { return typeof f.message === 'string' ? f.message.slice(0, 200) : null; }
                }
            }
            return null;
        });
    }
    function loadScript(src) {
        if (!loading[src]) {
            loading[src] = new Promise(function (resolve, reject) {
                var s = document.createElement('script');
                s.src = src;
                s.onload = function () { resolve(); };
                s.onerror = function () {
                    delete loading[src];
                    // A package built for one applet leaves some features out and says so, so a missing file is reported as the choice it was.
                    omission(src).then(function (said) { var err = new Error(said || src + ' did not load'); if (said) { err.omitted = true; } reject(err); });
                };
                document.head.appendChild(s);
            });
        }
        return loading[src];
    }
    /* A stylesheet the page adds while it runs. The promise settles when the
       sheet has loaded, so a caller can wait for it before drawing what it
       styles, and is rejected when the sheet does not load. A sheet already
       loaded from the same address is not added again. A link that has not
       loaded is not waited for, since one that has already failed never
       fires again, so a new link is added and the cached sheet is used. */
    var styling = {};
    function loadStyle(href, attributes) {
        var url = new URL(href, document.baseURI).href;
        if (!styling[url]) {
            styling[url] = new Promise(function (resolve, reject) {
                var loaded = Array.prototype.some.call(document.querySelectorAll('link[rel="stylesheet"]'), function (l) { return l.href === url && l.sheet; });
                if (loaded) { resolve(); return; }
                var link = document.createElement('link');
                link.rel = 'stylesheet'; link.href = href;
                Object.keys(attributes || {}).forEach(function (name) { link.setAttribute(name, attributes[name]); });
                link.addEventListener('load', function () { resolve(); }, { once: true });
                link.addEventListener('error', function () { delete styling[url]; link.remove(); reject(new Error(href + ' did not load')); }, { once: true });
                document.head.appendChild(link);
            });
        }
        return styling[url];
    }
    function loadGlobal(src, name) {
        if (window[name]) { return Promise.resolve(window[name]); }
        return loadScript(src).then(function () {
            if (!window[name]) { throw new Error(src + ' loaded without ' + name); }
            return window[name];
        });
    }

    var fsReady = null;
    function siteFs() {
        if (!fsReady) {
            fsReady = loadGlobal(versioned('/static/sitefs.js'), 'pcSiteFs')
                .then(function (F) { return F.load().then(function () { return F; }); })
                .catch(function (err) { fsReady = null; throw err; });
        }
        return fsReady;
    }

    function download(name, blob) {
        var url = URL.createObjectURL(blob), a = document.createElement('a');
        a.href = url; a.download = name;
        document.body.appendChild(a); a.click(); a.remove();
        setTimeout(function () { URL.revokeObjectURL(url); }, 10000);
    }

    /* A key as CodeMirror and the key-binding files write it (Mod-Shift-z,
       Ctrl-`, Alt--) in PUDL's spelling for a command's shortcut
       (Mod+Shift+Z), which PUDL shows per platform, as Ctrl or as the
       command key. */
    var KEY_PARTS = { mod: 'Mod', ctrl: 'Ctrl', c: 'Ctrl', control: 'Ctrl', alt: 'Alt', a: 'Alt', option: 'Alt', shift: 'Shift', s: 'Shift', meta: 'Meta', m: 'Meta', cmd: 'Meta' };
    function shortcut(key) {
        if (!key) { return undefined; }
        return String(key).split(/-(?!$)/).map(function (part, i, all) {
            if (i === all.length - 1) { return part.length === 1 ? part.toUpperCase() : part; }
            return KEY_PARTS[part.toLowerCase()] || part;
        }).join('+');
    }

    /* A message the person should see in full: PUDL's notice, dismissible,
       placed before ref (one per place, reused). An error (true or
       'danger') is a danger notice and is announced at once; 'problem' is
       a danger notice announced politely, for a fault in what the person
       is typing, which a preview redraws as they type and must not
       interrupt (PUDL review of the D2 drawings, 2026-11-03); 'warn' is a
       warning, announced politely; 'info' is a plain notice. A status line is
       for passing messages only (PUDL README, notices and toasts; review of
       2026-11-03: errors were shown three ways). Resolves to the notice;
       an empty text hides it. */
    function notice(ref, text, kind) {
        var host = ref && ref.parentNode;
        if (!host) { return null; }
        var n = ref.previousElementSibling && ref.previousElementSibling.classList.contains('yavc-notice') ? ref.previousElementSibling : null;
        if (!n) {
            n = document.createElement('div');
            n.className = 'notice yavc-notice';
            n.hidden = true;
            n.innerHTML = '<div class="notice-content"><p class="notice-body"></p></div><button class="notice-close" type="button" aria-label="Dismiss"></button>';
            n.querySelector('.notice-close').addEventListener('click', function () { n.hidden = true; n.dispatchEvent(new CustomEvent('yavc:notice-closed', { bubbles: true })); });
            host.insertBefore(n, ref);
        }
        if (!text) { n.hidden = true; return n; }
        var urgent = kind === true || kind === 'danger';
        n.classList.toggle('danger', urgent || kind === 'problem');
        n.classList.toggle('warn', kind === 'warn');
        n.setAttribute('role', urgent ? 'alert' : 'status');
        n.querySelector('.notice-body').textContent = text;
        n.hidden = false;
        return n;
    }

    /* Failed commands are transient. Persistent diagnostics and validation
       continue to use notice beside their owning content or field. */
    function toast(text, kind) {
        var severity = kind === true ? 'danger' : kind;
        function show() { return window.pudlToast(String(text), {kind: severity}); }
        if (window.pudlToast) { return Promise.resolve(show()); }
        var base = new URL((window.pudlHost || {}).pudl || '/pudl/', document.baseURI);
        return loadScript(versioned(new URL('pudl-toast.js', base).href)).then(show).catch(function () {
            return window.yavcDialog.open({title:'Operation Could Not Be Completed', body:'<p>'+esc(text)+'</p>', buttons:[{id:'ok',label:'OK',primary:true}]});
        });
    }

    /* Native modal dismissal can restore focus to its opener and thereby
       raise the old application. Preserve an explicit destination selected
       while the modal was open, without overriding subsequent focus moves. */
    /* Menu commands can load a dialog asynchronously after their row has
       been removed. Capture the actual invoker at activation, following
       PUDL's documented data-menu-anchor (including submenu anchors).
       A later input abandons that invocation; the first modal consumes it. */
    var menuInvoker=null, inputSerial=0;
    function menuAnchor(target) {
        var row=target&&target.closest&&target.closest('button,a[href],[role="menuitem"],[role="menuitemradio"],[role="menuitemcheckbox"]');
        var panel=row&&row.closest('.menu-panel[popover]'), seen=new Set();
        while(panel&&!seen.has(panel)){
            seen.add(panel);
            var id=panel.getAttribute('data-menu-anchor'), anchor=id&&document.getElementById(id);
            if(!anchor&&panel.id){
                var controls=Array.from(document.querySelectorAll('[popovertarget]')).filter(function(control){return control.getAttribute('popovertarget')===panel.id;});
                if(controls.length===1)anchor=controls[0];
            }
            if(!anchor)return null;
            panel=anchor.closest('.menu-panel[popover]');
            if(!panel)return anchor;
        }
        return null;
    }
    function trackInput(event) {
        if(!event.isTrusted)return;
        inputSerial++;
        menuInvoker=null;
        if(event.type==='click'||event.type==='keydown'&&(event.key==='Enter'||event.key.length===1&&!event.ctrlKey&&!event.metaKey&&!event.altKey))menuInvoker=menuAnchor(event.target);
    }
    if(document.addEventListener)['pointerdown','keydown','click'].forEach(function(type){document.addEventListener(type,trackInput,true);});
    function modalFocus(dialog) {
        var opener=menuInvoker||document.activeElement, windows=window.pudlWindows, closedAt=inputSerial, closedFocus=null;
        menuInvoker=null;
        function top(){return windows?windows.state().top:null;}
        var origin=top();
        return {
            close:function(){
                closedAt=inputSerial;
                var destination=top();
                if(dialog.open)dialog.close();
                if(windows&&destination&&destination!==origin&&(top()===origin||top()===destination)&&windows.state().open.includes(destination))windows.raise(destination);
                closedFocus=document.activeElement;
            },
            restore:function(dismissed){
                if(closedAt!==inputSerial||!opener||opener===document.body||!opener.isConnected||!opener.focus)return;
                if(document.querySelector('dialog[open]')&&!(opener.closest&&opener.closest('dialog[open]')))return;
                var active=document.activeElement;
                if(active&&active!==document.body&&active!==opener&&!dialog.contains(active)&&!(dismissed&&active===closedFocus))return;
                if(windows&&top()!==origin)return;
                opener.focus({preventScroll:true});
            }
        };
    }

    /* Compare the documented PUDL command presentation, excluding callback
       identity. Read dynamic fields with the command as their receiver. */
    function commandState(table) {
        var fields=['id','label','glyph','shortcut','disabled','reason','checked','choice','value','danger','badge','hidden','current','action','bind','glyphOnly','choiceLabel','toolbarChoice','toolbarPriority'];
        function value(command,key){var v=command[key];return typeof v==='function'?v.call(command):v;}
        function row(command){
            if(!command||typeof command!=='object')return command;
            var state={};fields.forEach(function(key){var v=value(command,key);if(v!==undefined)state[key]=v;});
            state.runnable=typeof command.run==='function';
            var items=value(command,'items');if(Array.isArray(items))state.items=items.map(row);
            return state;
        }
        return JSON.stringify(table.map(row));
    }
    function commandChanges(table,report,alive) {
        var previous=null,pending=false;
        return function(){
            if(pending||!alive())return;
            pending=true;
            Promise.resolve().then(function(){
                pending=false;if(!alive())return;
                var next=commandState(table());if(next===previous)return;
                previous=next;report();
            });
        };
    }

    /* The commands a host adds to a document application
       (docs/document-commands-contract.md), read once and checked, since
       they are drawn in the application's own menus. It gives { declared,
       state(d, context) }: the declarations that keep the rules, and a
       command's state for a document with an exception counted as not
       present. A host with no such service gives no declarations. */
    function documentCommands(service, application) {
        var declared = [];
        if (!service || service.version !== 1 || typeof service.list !== 'function' || typeof service.state !== 'function' || typeof service.run !== 'function') { return { declared: declared, state: function () { return { present: false, disabled: false }; } }; }
        try {
            (service.list(application) || []).slice(0, 8).forEach(function (d) {
                if (!d || typeof d.id !== 'string' || !/^[a-z][a-z0-9-]{0,39}$/.test(d.id) || typeof d.label !== 'string' || !d.label.trim() || d.label.length > 64 || /[\x00-\x1f\x7f]/.test(d.label)) { return; }
                if (declared.some(function (x) { return x.id === d.id; })) { return; }
                declared.push({ id: d.id, label: d.label, glyph: typeof d.glyph === 'string' && /^[a-z0-9-]{1,40}$/.test(d.glyph) ? d.glyph : undefined,
                    shortcut: typeof d.shortcut === 'string' && /^(?:(?:Mod|Ctrl|Alt|Shift)\+){0,3}(?:[A-Z0-9]|F[1-9]|F1[0-2])$/.test(d.shortcut) ? d.shortcut : undefined,
                    menu: d.menu === 'review' ? 'review' : 'file', context: d.context === true,
                    /* One command may stand in place of Save, the first that asks. */
                    replaces: d.replaces === 'save' && !declared.some(function (x) { return x.replaces; }) ? 'save' : null,
                    after: typeof d.after === 'string' && /^[a-z][a-z0-9-]{0,39}$/.test(d.after) ? d.after : null });
            });
        } catch (err) { declared = []; }
        return { declared: declared, state: function (d, context) {
            var s = null;
            try { s = service.state(d.id, context); } catch (err) { s = null; }
            return { present: !!(s && s.present === true), disabled: !!(s && s.disabled), reason: s && typeof s.reason === 'string' ? s.reason.slice(0, 200) : undefined };
        } };
    }

    /* A host's answer to where a file is (contentWorkspace.resolvePath, docs/content-workspace-contract.md): the path to read, or
       null where the answer is not one this application will use. A usable path is a string of at most 4096 characters that
       begins with ~/ or a single /, and has no control character and no backslash. This is the one test of an answer, so that
       Editor, Docs and Slides cannot come to accept different ones. */
    function hostPath(answer) {
        return typeof answer === 'string' && answer.length <= 4096 && /^(~\/|\/(?!\/))/.test(answer) && !/[\u0000-\u001f\u007f\\]/.test(answer) ? answer : null;
    }

    /* Plain text goes through PUDL's accessor (PUDL 0.109.0 docs/EDIT-MENUS.md), which uses the host's transport when the host has
       set one and navigator.clipboard otherwise. That accessor carries text only, and the same guide leaves any rich-format
       clipboard to the editor, so HTML is read and written with navigator.clipboard.read and write where the page has them
       (decision 210). */
    function textClipboard() {
        var bridge = window.pudlClipboard;
        var api = bridge && typeof bridge.readText === 'function' && typeof bridge.writeText === 'function' ? bridge : navigator.clipboard;
        if (!api) throw new Error('Clipboard access is unavailable. Use the keyboard shortcut.');
        return api;
    }
    function richClipboard(method) {
        var api = navigator.clipboard;
        return api && typeof api[method] === 'function' && (method === 'read' || window.ClipboardItem) ? api : null;
    }
    var clipboard = Object.freeze({
        readText: async function () { return textClipboard().readText(); },
        writeText: async function (text) { return textClipboard().writeText(text); },
        read: async function (rich) {
            var api = rich ? richClipboard('read') : null, data = { text: '' };
            if (api) {
                var items = await api.read();
                for (var i = 0; i < items.length; i++) {
                    for (var type of ['text/plain', 'text/html']) {
                        if (items[i].types.indexOf(type) < 0) continue;
                        var blob = await items[i].getType(type);
                        if (blob.size > (type === 'text/html' ? 4194304 : 1048576)) throw new Error('The clipboard content is too large to paste.');
                        data[type === 'text/html' ? 'html' : 'text'] = await blob.text();
                    }
                    if (data.text || data.html) break;
                }
            } else data.text = await textClipboard().readText();
            if (typeof data.text !== 'string' || data.text.length > 262144 || (data.html || '').length > 1048576) throw new Error('The clipboard content is too large to paste.');
            return data;
        },
        write: async function (data) {
            if (data.text.length > 262144 || (data.html || '').length > 1048576) throw new Error('The selected content is too large to copy.');
            var api = data.html ? richClipboard('write') : null;
            if (api) {
                return api.write([new ClipboardItem({ 'text/plain': new Blob([data.text], { type: 'text/plain' }), 'text/html': new Blob([data.html], { type: 'text/html' }) })]);
            }
            return textClipboard().writeText(data.text);
        }
    });

    /* The font families a font field suggests. A person may type any other family, or a list of them. */
    var fontChoices = Object.freeze(['Arial', 'Aptos', 'Calibri', 'Cambria', 'Candara', 'Consolas', 'Courier New', 'Garamond', 'Georgia', 'Helvetica', 'Inter', 'Liberation Sans', 'Liberation Serif', 'Palatino Linotype', 'Roboto', 'Segoe UI', 'Tahoma', 'Times New Roman', 'Trebuchet MS', 'Verdana', 'monospace', 'sans-serif', 'serif', 'system-ui']);
    /* The nonce a host that sends style-src 'self' 'nonce-...' gives Docs (docs/editing-settings-contract.md, "A nonce"): a string of the characters a nonce has, from
       pudlHost.editing, version 1. Anything else is no nonce. */
    function nonce() {
        var e = (window.pudlHost || {}).editing;
        return e && e.version === 1 && typeof e.nonce === 'string' && /^[A-Za-z0-9+/_=-]{8,200}$/.test(e.nonce) ? e.nonce : '';
    }
    /* A glyph is markup with its name, and the style that gives it its picture is set here with the style object, since an inline style attribute is blocked by a policy
       with no 'unsafe-inline' and a nonce does not cover one. Every glyph that is added to the page, now or later, gets its picture. */
    function glyph(name) { return '<span class="glyph" data-glyph="' + esc(name) + '" aria-hidden="true"></span>'; }
    function paintGlyphs(node) {
        if (!node || node.nodeType !== 1) { return; }
        var list = node.matches('[data-glyph]') ? [node] : [];
        if (node.firstElementChild) { list = list.concat(Array.from(node.querySelectorAll('[data-glyph]'))); }
        list.forEach(function (g) { var name = g.getAttribute('data-glyph'); if (/^[a-z0-9-]+$/.test(name) && g.style.getPropertyValue('--glyph') === '') { g.style.setProperty('--glyph', 'var(--glyph-' + name + ')'); } });
    }
    paintGlyphs(document.documentElement);
    if (typeof MutationObserver === 'function') { new MutationObserver(function (records) { records.forEach(function (r) { Array.prototype.forEach.call(r.addedNodes, paintGlyphs); }); }).observe(document, { childList: true, subtree: true }); }

    window.yavcUtil = Object.freeze({ clipboard: clipboard, nonce: nonce, glyph: glyph, hostPath: hostPath, fontChoices: fontChoices, documentCommands: documentCommands, esc: esc, versioned: versioned, loadScript: loadScript, loadStyle: loadStyle, loadGlobal: loadGlobal, siteFs: siteFs, download: download, shortcut: shortcut, notice: notice, toast: toast, modalFocus: modalFocus, commandState: commandState, commandChanges: commandChanges, version: V });
})();
