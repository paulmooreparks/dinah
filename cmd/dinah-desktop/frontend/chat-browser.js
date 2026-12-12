/* The Chats browser draws the session store and owns chat names, removal
   and list grouping. Chat windows are supplied through explicit actions. */
(function () {
  'use strict';

  function create(adapter) {
    const { app, fail, toast, productName, sessionProvider, providerName, notices, sessions, S, applyInfo, show, openSession, workspaceLabel, needsCount, earlierSubagents, browserSection } = adapter;
    const $ = id => document.getElementById(id);

    /* A session's name: the one the person gave it, else Devin's title. */
    var titles = {};
    function title(s) { return (s && (titles[s.id] || s.info.title)) || (s && s.info.open ? 'New Chat' : 'Untitled Chat'); }
    window.dinahHost.on('agent:titles', function (value) { titles = value || {}; if (app().ReadChatDirectory) refreshSessionInventory().catch(fail); else drawSessions(); });

    /* Renaming: the session's row in the list becomes a field. Enter keeps
       the name, Esc leaves it as it was, and an empty name goes back to
       Devin's title. */
    // Renaming from Actions opens a form; sidebar rows retain inline editing.
    function startRename(id, where) {
      id = id || adapter.active();
      if (!id) return;
      if (where !== 'list' && where !== 'workspace') {
        var dialog = document.createElement('dialog'); dialog.className = 'dialog chat-rename-dialog';
        dialog.setAttribute('aria-label', 'Rename Chat');
        dialog.innerHTML = '<h2 class="dialog-title">Rename Chat</h2><form class="vstack gap-3"><label class="form-label">Name of the chat<input class="form-input session-rename" name="title" autocomplete="off"></label><div class="dialog-actions"><button type="button" class="btn" data-rename-cancel>Cancel</button><button type="submit" class="btn btn-primary">Save</button></div></form>';
        var field = dialog.querySelector('input'); field.value = title(sessions[id]);
        var opener = document.activeElement;
        dialog.addEventListener('close', function () { dialog.remove(); if (opener && opener.isConnected) opener.focus({ preventScroll: true }); });
        dialog.querySelector('[data-rename-cancel]').addEventListener('click', function () { dialog.close(); });
        dialog.querySelector('form').addEventListener('submit', function (event) {
          event.preventDefault();
          app().RenameSession(id, field.value).then(function (t) {
            titles = t || {}; drawSessions();
            if (sessions[id] && sessions[id].view) sessions[id].view.refresh();
            dialog.close();
          }).catch(fail);
        });
        document.body.appendChild(dialog); dialog.showModal(); field.focus(); field.select(); return;
      }
      var target = document.querySelector((where === 'workspace' ? '#workspace-chats' : '#sessions') + ' a[data-session="' + CSS.escape(id) + '"]');
      if (!target) return;
      var parent = target.parentNode;
      var input = document.createElement('input');
      input.type = 'text';
      input.className = 'form-input session-rename';
      input.value = title(sessions[id]);
      input.setAttribute('aria-label', 'Name of the session');
      parent.replaceChild(input, target);
      input.focus();
      input.select();
      var done = false;
      function restore() { if (input.parentNode) input.parentNode.replaceChild(target, input); }
      function finish(save) {
        if (done) return;
        done = true;
        restore();
        if (!save) { drawSessions(); return; }
        app().RenameSession(id, input.value).then(function (t) {
          titles = t || {};
          drawSessions();
          if (sessions[id] && sessions[id].view) sessions[id].view.refresh();
        }).catch(fail);
      }
      input.addEventListener('keydown', function (e) {
        if (e.key === 'Enter') { e.preventDefault(); finish(true); }
        else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); finish(false); }
      });
      input.addEventListener('blur', function () { finish(true); });
    }

    /* Single and batch deletion use the same retained local removal. */
    var removing = null;
    function openRemove(id, local) {
      id = id || adapter.active();
      if (!id) return;
      removing = id;
      var s = sessions[id], name = s ? title(s) : local && local.title || 'This chat';
      $('remove-title').textContent = 'Delete Chat?';
      $('remove-body').textContent = '"' + name + '" will move to the Recycle Bin in ' + productName() + '. You can restore it for 30 days. A chat whose agent program cannot unload it may stay loaded until that program stops or the window restarts. Its agent program\'s history is untouched at this step. Open Clean Up Chats to review the Recycle Bin.';
      $('remove-go').textContent = 'Delete';
      $('remove-go').hidden = false;
      $('remove').showModal();
    }
    /* A removed or hidden chat's rows leave every list at once. A list holds
       still while the person is in it (listBusy), and the person usually is
       here, on the row whose menu removed or hid the chat. That row is the
       one change the person asked for, so it goes without waiting, and the
       rest of the list stays held as before. Focus moves to the next chat's
       row in the same list, or the one before it; with neither, it leaves
       the list, which is then free to redraw. */
    function dropRows(id) {
      document.querySelectorAll('.md-row[data-session-row="' + CSS.escape(id) + '"]').forEach(function (row) {
        if (row.contains(document.activeElement)) {
          var all = Array.from((row.closest('.session-list') || row.parentElement).querySelectorAll('.md-row[data-session-row]')), at = all.indexOf(row);
          var others = all.filter(function (r) { return r.dataset.sessionRow !== id; });
          var next = others.find(function (r) { return all.indexOf(r) > at; }) || others.reverse().find(function (r) { return all.indexOf(r) < at; });
          var target = next && next.querySelector('a.md-item, [tabindex="0"], button');
          if (target) target.focus({ preventScroll: true }); else document.activeElement.blur();
        }
        row.remove();
      });
    }
    function dropFromDirectories(id) {
      [$('sessions'), $('workspace-chats')].forEach(function (host) {
        var view = host && listViews.get(host);
        if (!view || !view.directory) return;
        view.directory.ids = (view.directory.ids || []).filter(function (x) { return x !== id; });
        view.directory.retainedIds = (view.directory.retainedIds || []).filter(function (x) { return x !== id; });
        if (view.directory.dropped) view.directory.dropped.add(id);
      });
    }
    function matchesDirectoryHost(host, session) {
      if (!host || !session || !session.info) return false;
      var query = directoryQuery(host);
      if (query.workspace && normalizedWorkspace(session.info.cwd) !== normalizedWorkspace(query.workspace)) return false;
      if (query.filter && !title(session).toLowerCase().includes(query.filter.toLowerCase())) return false;
      return true;
    }
    function includeInDirectories(id, session) {
      [$('sessions'), $('workspace-chats')].forEach(function (host) {
        var view = host && listViews.get(host);
        if (!view || !view.directory) return;
        if (view.directory.dropped) view.directory.dropped.delete(id);
        if (!matchesDirectoryHost(host, session)) return;
        if (!view.directory.ids.includes(id)) view.directory.ids.push(id);
        if (view.directory.retainedIds && !view.directory.retainedIds.includes(id)) view.directory.retainedIds.push(id);
      });
    }
    function removed(id, cutoff) {
      var s = sessions[id];
      if (!adapter.removeSession(id, cutoff)) return;
      ++sessionListGeneration;
      dropRows(id);
      dropFromDirectories(id);
      adapter.disposeChat(s);
      if (s && s.log) s.log.remove();
      window.dinahChatState.setBusyRemoved(id, true);
      // Its cards go with it, those about it and the recovery cards for it as their original chat.
      notices.list(function (e) { return (e.target && e.target.chat === id) || (e.data && e.data.lead === id); }).forEach(function (e) { notices.remove(e.id); });
      listed = listed.filter(function (x) { return x.sessionId !== id; });
      // The removed chat's window closed with it (disposeChat). Nothing opens
      // in its place: showing no chat in a window is New Chat, which the
      // person did not ask for.
      if (adapter.active() === id) show(null); else drawSessions();
    }
    $('remove-go').addEventListener('click', function () {
      var id = removing;
      $('remove-go').disabled = true;
      Promise.resolve().then(function () { return app().RemoveChat(id); }).then(function () {
        $('remove').close();
        removed(id);
      }).catch(function (error) {
        $('remove-title').textContent = 'The Chat Was Not Deleted';
        $('remove-body').textContent = window.dinahHelpers.message(error, 'sentence');
      }).finally(function () { $('remove-go').disabled = false; });
    });
    window.dinahHost.on('chat:removed', function (event) { if (event && event.sessionId) removed(event.sessionId, event.retiredThroughEpoch); });
    window.dinahHost.on('chat:restored', function (event) {
      if (!event || !event.sessionId) return;
      if (!beginRestore(event.sessionId, event.retiredThroughEpoch)) return;
      Promise.resolve(app().ListChatCleanup()).then(function (view) {
        var chat = (view.rows || []).find(function (row) { return row.sessionId === event.sessionId || (row.sessionIds || []).includes(event.sessionId); });
        if (chat) window.dinahChats.restore(chat, event.retiredThroughEpoch);
      }).catch(fail);
    });

    var hiddenCount = 0;
    var listed = [];
    var sessionListGeneration = 0;
    var inventoryRefresh = null, inventoryRefreshKey = '', inventoryRefreshGeneration = 0, inventoryErrorToast = null;
    function clearInventoryError() {
      if (inventoryErrorToast && inventoryErrorToast.isConnected) { var close = inventoryErrorToast.querySelector('.toast-close'); if (close) close.click(); }
      inventoryErrorToast = null;
    }
    function refreshSessions() {
      var key = JSON.stringify([adapter.workspace(), adapter.openPaths()]);
      if (inventoryRefresh && inventoryRefreshKey === key && inventoryRefreshGeneration === sessionListGeneration) return inventoryRefresh;
      inventoryRefreshKey = key;
      var request = refreshSessionInventory();
      inventoryRefreshGeneration = sessionListGeneration;
      inventoryRefresh = request;
      request.finally(function () { if (inventoryRefresh === request) inventoryRefresh = null; });
      return request;
    }
    function refreshNativeSessions() {
      return app().DeclaredProviders().then(function (providers) {
        return Promise.allSettled(providers.map(function (provider) { return app().RefreshProviderSessions(adapter.workspace(), provider.id); }));
      }).then(function (results) {
        return refreshSessions().then(function () { results.forEach(function (result) { if (result.status === 'rejected') fail(result.reason); }); });
      }).catch(fail);
    }
    function refreshSessionInventory() {
      var generation = ++sessionListGeneration;
      if (app().ReadChatDirectory) {
        return Promise.all([readDirectory($('sessions'), true), readDirectory($('workspace-chats'), true)]).then(function () {
          if (generation === sessionListGeneration) drawSessions();
        });
      }
      return app().SavedChats().then(function (inventory) {
        if (generation !== sessionListGeneration) return;
        listed = (inventory.chats || []).map(function (row) {
          return row.resolution === 'repair' && !row.sessionId ? Object.assign({}, row, { sessionId: row.chatId }) : row;
        });
        listed = listed.filter(function (x) { return !adapter.isRemoved(x.sessionId); });
        listed.forEach(function (x) { var s = S(x.sessionId); if (!applyInfo(s, x, true)) return; if (s.view) s.view.refresh(); });
        clearInventoryError();
        drawSessions();
      }).catch(function (error) { if (generation !== sessionListGeneration) return; clearInventoryError(); inventoryErrorToast = toast(String(error), 'danger'); });
    }
    $('chat-filter').addEventListener('input', drawSessions);
    $('chat-scope').addEventListener('change', drawSessions);
    // The lists say when each chat was last used in the regional format,
    // which may arrive after they were first drawn (regional.js).
    document.addEventListener('dinah:locale', drawSessions);
    document.addEventListener('dinah:team-state', drawSessions);

    /* The Chats window's count is the number of busy chats in every open
       workspace, whichever the list shows (dinahChatState.busyCount). PUDL
       draws data-win-count on the window's tab as a neutral badge and reads
       "{n} busy" from the label; none busy removes the count, so the tab
       shows nothing at all. The count uses both aggregate updates and the
       accepted session information used by the list. Only a changed value
       writes the badge. */
    function drawBusyCount() {
      var win = window.dinahHelpers.windowOf('chat-browser');
      if (!win) return;
      var n = window.dinahChatState.busyCount(sessions), put = window.dinahHelpers.setAttr;
      put(win, 'data-win-count-label', 'busy');
      put(win, 'data-win-count', n > 0 ? n : null);
    }
    document.addEventListener('dinah:execution-state', drawSessions);
    document.addEventListener('pudl:windows-change', drawSessions);

    function when(iso) {
      if (!iso) return '';
      var d = new Date(iso), now = new Date();
      if (isNaN(d)) return '';
      if (d.toDateString() === now.toDateString()) return 'Today ' + dinahRegional.format(d, 'clock');
      return dinahRegional.format(d, 'dayTime');
    }

    /* Every chat the window knows, open or closed, as the Group Chats pane
       and the picker of a group chat list them (bus-applets.js). They are
       the chat list's own: the chats of the open workspaces and those open
       in this run. A chat with no title of its own is untitled, and the
       picker asks for one before it can join a group. */
    function knownChats() {
      var ids = listed.map(function (x) { return x.sessionId; });
      Object.keys(sessions).forEach(function (k) { if (ids.indexOf(k) < 0 && sessions[k] && sessions[k].info && sessions[k].info.open) ids.push(k); });
      return Array.from(new Set(ids)).filter(function (id) { return sessions[id] && sessions[id].info && sessions[id].info.resolution !== 'repair' && !sessions[id].info.continuedBy; }).map(chatRef);
    }
    function chatRef(id) {
      var s = sessions[id], state = window.dinahChatState.read(s.info), named = (titles[id] || s.info.title || '').trim(), cwd = s.info.cwd || '';
      var where = cwd ? workspaceLabel(cwd) : '';
      return { id: id, title: named || 'Untitled Chat in ' + where, untitled: !named, cwd: cwd, workspace: where,
        provider: providerName(sessionProvider(s)), exec: state.exec, life: state.life, window: state.window, elsewhere: state.elsewhere, updatedAt: s.info.updatedAt || '' };
    }
    var chatsChanged = 0;
    function announceChats() {
      if (chatsChanged) return;
      chatsChanged = requestAnimationFrame(function () { chatsChanged = 0; document.dispatchEvent(new CustomEvent('dinah:chats')); });
    }
    function beginRestore(id, cutoff) {
      // A stamped result may overtake its removal event. Retire old state first.
      if (cutoff !== undefined) removed(id, cutoff);
      if (!adapter.beginRestore(id, cutoff)) return false;
      window.dinahChatState.setBusyRemoved(id, false);
      drawSessions();
      return true;
    }
    window.dinahChats = {
      known: knownChats,
      refreshInventory: refreshSessions,
      inventory: function () {
        return visibleChatIds('all', '').map(function (id) {
          var session = sessions[id];
          return Object.assign({}, session.info, { sessionId: id, title: title(session), state: window.dinahChatState.read(session.info), workspaceName: session.info.cwd ? workspaceLabel(session.info.cwd) : '', providerName: providerName(sessionProvider(session)), model: session.info.model || '' });
        });
      },
      created: function (info) {
        ++sessionListGeneration;
        var session = S(info.sessionId); applyInfo(session, info, true);
        var at = listed.findIndex(function (entry) { return entry.sessionId === info.sessionId; });
        if (at < 0) listed.push(info); else listed[at] = info;
        includeInDirectories(info.sessionId, session);
        drawSessions(); return openSession(info.sessionId);
      },
      restore: function (row, cutoff) {
        if (!beginRestore(row.sessionId, cutoff)) return;
        ++sessionListGeneration;
        var info = { sessionId: row.sessionId, title: row.title, cwd: row.workspace, provider: row.provider, updatedAt: row.lastActivity, open: false, working: false, chatState: row.chatState || { life: 'closed' } };
        var session = adapter.restoreSession(info, cutoff);
        if (!session) return;
        var at = listed.findIndex(function (entry) { return entry.sessionId === row.sessionId; });
        if (at < 0) listed.push(info); else listed[at] = info;
        includeInDirectories(row.sessionId, session);
        drawSessions();
        if (app().ReadChatDirectory) refreshSessionInventory().catch(fail);
      },
      ref: function (id) { return sessions[id] ? chatRef(id) : null; },
      open: function (id) { return openSession(id); },
      // Giving a chat its title, as renaming it in the list does.
      rename: function (id, name) {
        return Promise.resolve(app().RenameSession(id, name)).then(function (t) {
          titles = t || titles;
          drawSessions();
          if (sessions[id] && sessions[id].view) sessions[id].view.refresh();
          return chatRef(id);
        });
      }
    };

    function drawSessions() {
      announceChats();
      var chats = $('sessions'), workspaceChats = $('workspace-chats');
      // The global badge remains visible even when the Chats pane is hidden.
      // Publish its count and the scoped rows in one render callback.
      window.dinahRender.enqueue(chats, null, function () {
        drawSessionList(chats, $('chat-scope').value, $('chat-filter').value.trim().toLowerCase(), $('sessions-empty'), '');
        drawBusyCount();
      });
      window.dinahRender.enqueue(workspaceChats, workspaceChats, function () {
        drawSessionList(workspaceChats, 'current', '', $('workspace-chats-empty'), 'workspace-');
      });
    }
    var listViews = new WeakMap();
    var chatsOrderInterval = 2000;
    document.addEventListener('pudl:window-close', function (event) {
      if (event.detail.key !== 'chat-browser') return;
      var view = listViews.get($('sessions'));
      if (!view) return;
      clearTimeout(view.orderTimer);
      view.orderTimer = 0;
      view.orderAt = null;
      releaseChatPresses(view);
    });
    function directoryQuery(host) {
      var workspaceList = host === $('workspace-chats');
      return { workspace: workspaceList || $('chat-scope').value !== 'all' ? adapter.workspace() || '' : '', filter: workspaceList ? '' : $('chat-filter').value.trim(), after: '' };
    }
    function readDirectory(host, reset) {
      var view = listView(host), query = directoryQuery(host), key = JSON.stringify([query.workspace, query.filter]);
      if (reset || !view.directory || view.directory.key !== key) {
        var previous = view.directory;
        view.directory = { key: key, ids: [], retainedIds: previous && previous.key === key ? (previous.ids.length ? previous.ids : previous.retainedIds || []).slice() : [], dropped: new Set(), after: '', hasMore: true, pending: null };
      }
      var state = view.directory;
      if (state.pending) return state.pending;
      if (!state.hasMore) return Promise.resolve();
      query.after = state.after;
      state.pending = app().ReadChatDirectory(query).then(function (page) {
        if (view.directory !== state || JSON.stringify([directoryQuery(host).workspace, directoryQuery(host).filter]) !== key) return;
        if (page.hasMore && (!page.after || page.after === state.after)) throw new Error('The chat directory cursor did not advance.');
        (page.chats || []).forEach(function (row) {
          if (adapter.isRemoved(row.sessionId) || state.dropped && state.dropped.has(row.sessionId)) return;
          if (!state.ids.includes(row.sessionId)) state.ids.push(row.sessionId);
          var s = S(row.sessionId);
          if (!applyInfo(s, row, true)) return;
          if (s.view) s.view.refresh();
        });
        state.after = page.after; state.hasMore = !!page.hasMore;
        var ids = new Set();
        [$('sessions'), $('workspace-chats')].forEach(function (list) { var v = listViews.get(list); if (v && v.directory) v.directory.ids.forEach(function (id) { ids.add(id); }); });
        // Session metadata has one owner; the list retains references to it.
        listed = Array.from(ids, function (id) { return S(id).info; });
        clearInventoryError();
      }).catch(function (error) {
        if (view.directory === state) { clearInventoryError(); inventoryErrorToast = toast(String(error), 'danger'); }
      }).finally(function () { if (view.directory === state) { state.pending = null; drawSessions(); } });
      return state.pending;
    }
    document.addEventListener('scroll', function (event) {
      if (!app().ReadChatDirectory) return;
      var scroller = event.target === document ? document.scrollingElement : event.target;
      if (!scroller || !scroller.getBoundingClientRect) return;
      if (scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight > 160) return;
      [$('sessions'), $('workspace-chats')].forEach(function (host) {
        var view = listViews.get(host);
        if (!view || !view.directory || !view.directory.hasMore || view.directory.pending || !host.getClientRects().length || !(scroller === host || scroller.contains(host))) return;
        var bounds = host.getBoundingClientRect(), clip = scroller.getBoundingClientRect();
        if (bounds.bottom > clip.top && bounds.bottom <= Math.min(innerHeight, clip.bottom) + 160) readDirectory(host, false);
      });
    }, true);
    /* The Workspace list holds still while the person is in it: for as long as the pointer is over it, moving or
       not, while a pointer button pressed in it is down, for two seconds after a key pressed in it, and
       while a row menu is open. Leaving the list releases the pointer's hold (Paul, 6 December 2026,
       docs/plans/layout-stability.md). */
    function listBusy(host) {
      var view = listViews.get(host);
      if (host === $('sessions')) return !!view.chatsPress.size || !!host.querySelector('[data-menu-for]');
      return !!(view && (view.pressed.size || host.matches(':hover') || performance.now() < view.keyUntil)) || !!host.querySelector('[data-menu-for]');
    }
    function releaseChatPresses(view) {
      view.chatsPress.forEach(function (press) { clearTimeout(press.timer); });
      view.chatsPress.clear();
    }
    function protectChatClicks(host, view, flush) {
      var pressed = view.chatsPress;
      function release(id, press) {
        if (!press || pressed.get(id) !== press) return;
        clearTimeout(press.timer);
        pressed.delete(id);
        flush();
      }
      function clear() { releaseChatPresses(view); flush(); }
      function link(event) { return event.target.closest?.('a[data-session]'); }
      host.addEventListener('pointerdown', function (event) {
        var anchor = link(event), id = event.pointerId;
        if (!event.isPrimary || event.button !== 0 || !anchor) return;
        release(id, pressed.get(id));
        pressed.set(id, { anchor: anchor, timer: 0 });
      }, true);
      document.addEventListener('pointerup', function (event) {
        var id = event.pointerId, press = pressed.get(id);
        if (!press) return;
        if (event.button !== 0 || press.anchor !== link(event)) release(id, press);
        // A browser may suppress click after pointerup. Bound the hold in
        // that case. A later click still has the same down/up anchor.
        else press.timer = setTimeout(function () { release(id, press); }, chatsOrderInterval);
      }, true);
      document.addEventListener('pointercancel', function (event) { release(event.pointerId, pressed.get(event.pointerId)); }, true);
      document.addEventListener('click', function (event) {
        // The row must still be under the click when its normal opener runs.
        var id = event.pointerId, press = pressed.get(id);
        if (press) setTimeout(function () { release(id, press); }, 0);
      }, true);
      host.addEventListener('contextmenu', clear);
      host.addEventListener('dragstart', clear);
      window.addEventListener('blur', clear);
    }
    function listView(host) {
      var view = listViews.get(host);
      if (view) return view;
      view = { pending: false, signature: '', pressed: new Set(), keyUntil: 0, keyTimer: 0,
        chatsPress: new Map(), order: [], orderAt: null, orderTimer: 0 };
      listViews.set(host, view);
      function flush() { if (view.pending && !listBusy(host)) drawSessions(); }
      function expireKey() {
        view.keyTimer = 0;
        var remaining = view.keyUntil - performance.now();
        if (remaining > 0) { view.keyTimer = setTimeout(expireKey, Math.ceil(remaining)); return; }
        view.keyUntil = 0; flush();
      }
      if (host === $('sessions')) protectChatClicks(host, view, flush);
      else {
        host.addEventListener('keydown', function () {
          clearTimeout(view.keyTimer);
          view.keyUntil = performance.now() + 2000;
          view.keyTimer = setTimeout(expireKey, 2000);
        }, true);
        function trackPointer(event) {
          if (event.buttons) view.pressed.add(event.pointerId); else view.pressed.delete(event.pointerId);
        }
        host.addEventListener('pointerenter', trackPointer);
        host.addEventListener('pointermove', trackPointer);
        host.addEventListener('pointerdown', function (event) { view.pressed.add(event.pointerId); });
        host.addEventListener('pointerleave', function () { flush(); });
        function releasedPointer(event) {
          if (!view.pressed.delete(event.pointerId)) return;
          flush();
        }
        document.addEventListener('pointerup', releasedPointer, true);
        document.addEventListener('pointercancel', releasedPointer, true);
      }
      host.addEventListener('focusout', function () { queueMicrotask(flush); });
      // PUDL marks an open context-menu anchor with data-menu-for.
      new MutationObserver(flush).observe(host, { subtree: true, attributes: true, attributeFilter: ['data-menu-for'] });
      return view;
    }
    var arrange = window.dinahHelpers.arrange;
    function groupCount(section, n) {
      var count = section.querySelector(':scope > .browser-group-head > .browser-group-count');
      if (!count) {
        window.dinahBrowserList.setCount(section, n);
        count = section.querySelector(':scope > .browser-group-head > .browser-group-count');
      }
      var words = n > 99 ? '99+' : String(n), label = n + (n === 1 ? ' item' : ' items');
      if (count.textContent !== words) count.textContent = words;
      if (count.getAttribute('aria-label') !== label) count.setAttribute('aria-label', label);
      if (count.title !== label) count.title = label;
    }
    function visibleChatIds(scope, query, directoryIds) {
      var ids = directoryIds ? directoryIds.slice() : listed.map(function (x) { return x.sessionId; });
      var matched = directoryIds && new Set(directoryIds);
      // Sessions opened in this run that Devin's list does not have yet.
      Object.keys(sessions).forEach(function (k) {
        var s = sessions[k];
        if (ids.indexOf(k) < 0 && s && s.info && s.info.open && adapter.openPaths().some(function (ws) { return normalizedWorkspace(ws) === normalizedWorkspace(s.info.cwd); })) ids.unshift(k);
      });
      ids = Array.from(new Set(ids));
      ids = ids.filter(function (id) { var s = sessions[id]; return !!(s && s.info) && !s.info.continuedBy && (matched && matched.has(id) || (scope === 'all' || sameWs(s.info.cwd)) && title(s).toLowerCase().includes(query)); });
      return ids;
    }
    function drawSessionList(host, scope, query, empty, prefix) {
      if (host.querySelector('input.session-rename')) return;
      var view = listView(host), signature = [scope, query, adapter.workspace()].join('|');
      var chatsPane = host === $('sessions');
      var sameQuery = view.signature === signature;
      var directoryIds = null;
      if (app().ReadChatDirectory) {
        var request = directoryQuery(host), key = JSON.stringify([request.workspace, request.filter]);
        if (!view.directory || view.directory.key !== key) readDirectory(host, false);
        directoryIds = view.directory.ids;
        // Discovery may replace membership later; current rows still read live
        // session metadata while an unchanged-query refresh is outstanding.
        if (!directoryIds.length && view.directory.pending) {
          directoryIds = view.directory.retainedIds;
          if (!directoryIds.length) return;
        }
      }
      var hold = host.childElementCount > 0 && (chatsPane || sameQuery) && listBusy(host);
      view.signature = signature;
      var rows = new Map();
      host.querySelectorAll('.md-row[data-session-row]').forEach(function (row) { rows.set(row.dataset.sessionRow, row); });
      var ids = visibleChatIds(scope, query, directoryIds);
      // Sort the combined workspace list by activity, retaining source order for ties.
      var activity = new Map(ids.map(function (id) {
        var time = Date.parse(sessions[id].info.updatedAt);
        return [id, Number.isFinite(time) ? time : -Infinity];
      }));
      ids.sort(function (a, b) {
        var left = activity.get(a), right = activity.get(b);
        return left === right ? app().ReadChatDirectory ? a < b ? -1 : a > b ? 1 : 0 : 0 : left > right ? -1 : 1;
      });
      var orderChanged = ids.length !== view.order.length || ids.some(function (id, i) { return id !== view.order[i]; });
      var paneOpen = chatsPane && window.pudlWindows.state?.().open.includes('chat-browser');
      if (paneOpen && orderChanged && sameQuery && view.orderAt !== null) {
        var remaining = view.orderAt + chatsOrderInterval - performance.now();
        if (remaining > 0) {
          hold = true;
          if (!view.orderTimer) view.orderTimer = setTimeout(function () {
            view.orderTimer = 0;
            drawSessions();
          }, Math.ceil(remaining));
        }
      }
      var groups = {}, ordered = [];
      ids.forEach(function (id) {
        var s = sessions[id];
        var row = rows.get(id);
        var state = window.dinahChatState.read(s.info), execution = state.exec && state.exec.state;
        var groupName = execution === 'waiting' || execution === 'stuck' ? 'Needs You' : execution === 'working' || execution === 'background' ? 'Working' : 'Chats';
        var earlier = earlierSubagents(s).length;
        // Cache displayed values, including locale-dependent text and live
        // chat state. Unchanged rows retain their badges, focus and DOM nodes.
        var rowSignature = JSON.stringify([title(s), providerName(sessionProvider(s)), s.info.model || '', when(s.info.updatedAt),
          scope === 'all' ? workspaceLabel(s.info.cwd) : '', state, window.dinahChatState.describe(s.info),
          needsCount(id), earlier, id === adapter.active(), s.info.resolution, s.info.reason]);
        var target = chatsPane ? ordered : (groups[groupName] || (groups[groupName] = []));
        if (row && row._chatRowSignature === rowSignature) {
          target.push(row);
          if (earlier && row._subagents) target.push(row._subagents);
          return;
        }
        if (!row) {
          row = document.createElement('div');
          row.className = 'md-row browser-row';
          row.dataset.sessionRow = id;
          row.setAttribute('role', 'listitem');
          row.innerHTML = '<a class="md-item" href="#"><span class="browser-row-line"><span class="browser-row-title session-title"></span><span class="session-attention-slot"></span></span><span class="session-reason"></span><span class="md-meta session-row-meta"></span></a>';
          // A row's context menu pins the chat to the open workspace, when
          // the chat is that workspace's, and removes the chat, so that a
          // chat can be removed without opening it first.
          if (window.dinahPins) window.dinahPins.rowActions(row, function () {
            return sessions[id] && sessions[id].info.resolution !== 'repair' && sameWs(sessions[id].info.cwd) ? chatPin(id) : null;
          }, function () {
            if (!sessions[id] || sessions[id].info.resolution === 'repair') return [];
            return [{ label: 'Delete Chat…', danger: true, run: function () { openRemove(id); } }];
          });
        }
        var a = row.firstChild;
        a.dataset.session = id;
        if (s.info.resolution === 'repair') {
          delete a.dataset.session; a.removeAttribute('href'); a.setAttribute('aria-disabled', 'true');
        } else { a.href = '#'; a.removeAttribute('aria-disabled'); }
        a.querySelector('.session-title').textContent = title(s);
        // The second line says which agent and model, when and, across workspaces, where;
        // the badge says what the chat is doing. The model is the name the host reports
        // (Info.Model), absent when the agent offers no choice or gives it no name.
        var meta = s.info.resolution === 'repair' && !s.info.provider ? [] : [providerName(sessionProvider(s))];
        if (meta.length && s.info.model) meta.push(s.info.model);
        if (s.info.updatedAt) meta.push(when(s.info.updatedAt));
        if (scope === 'all' && s.info.cwd) meta.push(workspaceLabel(s.info.cwd));
        if (window.dinahChatState.read(s.info).life === 'open' && window.dinahChatState.read(s.info).window === false) meta.push('No window');
        a.querySelector('.md-meta').textContent = meta.join(' · ');
        a.querySelector('.md-meta').title = meta.join(' · ');
        var reason = window.dinahChatState.read(s.info).exec;
        var why = s.info.resolution === 'repair' ? s.info.reason || 'This chat needs repair before it can be opened.' : reason && reason.why || '';
        a.querySelector('.session-reason').textContent = why;
        a.querySelector('.session-reason').title = why;
        a.querySelectorAll('.session-badge').forEach(function (badge) { badge.remove(); });
        var line = a.querySelector('.browser-row-line');
        line.classList.add('chat-state-line');
        line.appendChild(window.dinahChatState.badge(s.info, { labelled: true, className: 'session-badge' }));
        var attention = line.querySelector('.session-attention-slot'), n = needsCount(id);
        attention.replaceChildren();
        // The slot keeps the width of the widest count, so a count arriving
        // or going never moves the title.
        var reservedCount = window.dinahBrowserList.badge({ text: '99+', kind: 'warn', cls: 'session-attention-reserve' });
        reservedCount.setAttribute('aria-hidden', 'true'); attention.appendChild(reservedCount);
        if (n) attention.appendChild(window.dinahBrowserList.badge({ text: n > 99 ? '99+' : n, kind: 'warn', cls: 'session-attention', label: n === 1 ? '1 question waits for you' : n + ' questions wait for you' }));
        attention.setAttribute('aria-hidden', String(!n));
        // A row shows its own chat's state only; a team's state is shown
        // where the team is (Paul, 1 November 2026).
        line.querySelectorAll('.team-state-slot').forEach(function (slot) { slot.remove(); });
        a.title = [title(s), window.dinahChatState.describe(s.info).label, meta.join(' · ')].filter(Boolean).join('. ');
        a.setAttribute('aria-label', a.title);
        if (id === adapter.active()) a.setAttribute('aria-current', 'true'); else a.removeAttribute('aria-current');
        target.push(row);
        // A chat with subagents from earlier runs has a Subagents part under
        // its entry, which opens them in the Earlier Subagents window. It is
        // absent until the chat's agent has sent them, which it does when the
        // chat is opened (subagents.go).
        if (earlier && window.dinahSubagents) {
          var part = row._subagents || window.dinahBrowserList.row({ title: 'Subagents', meta: [earlier === 1 ? '1 from an earlier run' : earlier + ' from earlier runs'],
            tooltip: 'Open the subagents of "' + title(s) + '" from earlier runs', onOpen: function () { window.dinahSubagents.openArchive(id, s.info.cwd || adapter.workspace()).catch(fail); },
            data: { earlierSubagents: id } });
          part.classList.add('browser-row-part', 'chat-subagents-part');
          row._subagents = part;
          part.querySelector('.md-meta').textContent = earlier === 1 ? '1 from an earlier run' : earlier + ' from earlier runs';
          target.push(part);
        }
        row._chatRowSignature = rowSignature;
      });
      var active = document.activeElement;
      /* The scroll positions around the list are kept across a rearrangement
         and put back after it. Reading them makes the browser lay the page
         out, so they are read only when rows are about to move: most draws
         change a row's words or nothing, and each used to lay the whole page
         out, twice for every change of a chat's state, once for each list
         (17 November 2026, docs/design/scaling.md). */
      var scrolls = null;
      function place(container, elements) {
        var same = container.childElementCount === elements.length, child = container.firstElementChild;
        for (var i = 0; same && i < elements.length; i++, child = child.nextElementSibling) same = child === elements[i];
        if (same) return;
        if (!scrolls) { scrolls = []; for (var ancestor = host; ancestor; ancestor = ancestor.parentElement) scrolls.push([ancestor, ancestor.scrollTop, ancestor.scrollLeft]); }
        arrange(container, elements);
      }
      view.pending = hold;
      if (!hold) {
        place(host, chatsPane ? ordered : [].concat(groups['Needs You'] || [], groups.Working || [], groups.Chats || []));
        if (paneOpen && (orderChanged || view.orderAt === null)) view.orderAt = performance.now();
        if (chatsPane) view.order = ids;
        if (host.contains(active) && document.activeElement !== active) active.focus({ preventScroll: true });
        if (scrolls) scrolls.forEach(function (saved) { saved[0].scrollTop = saved[1]; saved[0].scrollLeft = saved[2]; });
      }
      if (prefix === 'workspace-') {
        var workspaceGroup = host.closest('.browser-group');
        if (!workspaceGroup.classList.contains('session-browser-group')) workspaceGroup.classList.add('session-browser-group');
        groupCount(workspaceGroup, ids.length);
      }
      empty.hidden = ids.length > 0;
      empty.querySelector('.empty-state-title').textContent = !adapter.workspace() ? 'No Workspace Chosen' : query ? 'No Matching Chats' : 'No Chats Yet';
      empty.querySelector('.empty-state-body').textContent = !adapter.workspace() ? 'Choose a workspace first.' : query ? 'No chat title contains those words.' : 'A chat with an agent in this workspace appears here.';
    }

    // A chat's pin (pins.js); the Pinned group opens it here.
    function chatPin(id) { return { kind: 'chat', title: title(sessions[id]), session: id }; }
    if (window.dinahPins) window.dinahPins.registerOpener('chat', function (pin) { return openSession(pin.session); });

    function sameWs(cwd) { return !cwd || !adapter.workspace() || cwd.toLowerCase().replace(/[\\/]+$/, '') === adapter.workspace().toLowerCase().replace(/[\\/]+$/, ''); }
    function normalizedWorkspace(path) { return (path || '').replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase(); }

    [$('sessions'), $('workspace-chats')].forEach(function (host) {
    host.addEventListener('click', function (e) {
      var a = e.target.closest('a[data-session]');
      if (!a) return;
      e.preventDefault();
      // A chat showing its saved copy comes forward as it is; choosing it is
      // not a need for its agent, and its first click is also the start of a
      // double-click to rename it.
      var s = sessions[a.dataset.session];
      if (s && s.saved && !s.info.open && !s.loading) { adapter.showSavedChat(s); return; }
      openSession(a.dataset.session);
    });
    host.addEventListener('dblclick', function (e) {
      var a = e.target.closest('a[data-session]');
      if (!a) return;
      e.preventDefault();
      startRename(a.dataset.session, host.id === 'sessions' ? 'list' : 'workspace');
    });
    });

    return { title, hasKnownTitle: id => !!titles[id] || !!(sessions[id] && sessions[id].info.title), startRename, openRemove, refreshSessions, refreshNativeSessions, when, drawSessions, chatPin, sameWs, normalizedWorkspace,
      setTitles: value => { titles = value || {}; Object.keys(sessions).forEach(id => { if (sessions[id].view) sessions[id].view.refresh(); }); if (window.dinahWorkbench && window.dinahWorkbench.refreshTitles) window.dinahWorkbench.refreshTitles(); },
      setHiddenCount: value => { hiddenCount = value || 0; },
      hiddenCount: () => hiddenCount, listed: () => listed
    };
  }

  window.dinahChatBrowser = { create };
})();
