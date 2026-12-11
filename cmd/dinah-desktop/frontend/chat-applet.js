/* Chat controllers own their views, provider preferences and window lifecycle.
   The shell supplies store access and actions for the surrounding applets. */
(function () {
  'use strict';
  var steerSubmissionSerial = 0;
  ['dragover', 'drop'].forEach(function (name) { window.addEventListener(name, function (event) { if (event.dataTransfer && event.dataTransfer.files && event.dataTransfer.files.length) event.preventDefault(); }); });

  function create(adapter) {
    const { toast, fail, ask, productName, drainAgentEvents, title, drawSessions, refreshSessions, startRename, openRemove, chatPin, sameWs, normalizedWorkspace, when, workspaceLabel, drawDefaults, drawPrefs, scanProviders, sendKeyName, needsCount, waitingApproval, drawNoticeCounts, permissionCard, headsUp, providerStopped, permissions, setTitles, hiddenCount, noWorkspaceYet } = adapter;
    const { app, num, money, duration, contentPct, events } = window.dinahHelpers;
    const on = window.dinahHost.on;
    const $ = id => document.getElementById(id);
    const sessionStore = adapter.store;
    const sessions = sessionStore.records;
    const S = sessionStore.get, applySessionInfo = sessionStore.applyInfo, sessionProvider = sessionStore.provider;

    // Each retained log owns its item ledger. Retired entries hold no DOM row.
    var textItemIndexes = new WeakMap();
    function textItemKey(s, kind, update) {
      return update && typeof update.turnId === 'string' && update.turnId && typeof update.itemId === 'string' && update.itemId &&
        (update.contentMode === 'append' || update.contentMode === 'snapshot') ? JSON.stringify([s.id, kind, update.turnId, update.itemId]) : null;
    }
    function textItemIndex(s) {
      var index = textItemIndexes.get(s.log);
      if (!index) { index = new Map(); textItemIndexes.set(s.log, index); }
      return index;
    }
    function resetMessageItems(s) { if (s.log) textItemIndexes.delete(s.log); }
    var active = null;      // the id of the session in front
    var providers = [], defaultProvider = '', providerCatalogs = {}, providerPins = {}, providerDefaults = {};
    // Each provider's limit on the files in one message, with its default and
    // source, by provider (file_limits.go); State gives them.
    var fileLimits = {}, optionSubstitutions = {};
    /* What the engine declares about a provider (its facts: prices, usage, skills, removal, executable,
       sign-in), from its entry in the list and kept current by providers:facts. Nothing is assumed of a
       provider the list does not have. */
    function providerFact(id, name) {
      var found = providers.filter(function (p) { return p.id === id; })[0];
      return found && found.facts ? found.facts[name] : undefined;
    }
    // Each chat window keeps its own skill groups; they follow the providers' facts when those change.
    var skillGroupUpdates = new Set();
    function refreshSkillGroups() { skillGroupUpdates.forEach(function (update) { update(); }); }
    window.dinahProviderFact = providerFact;
    window.dinahProviderName = providerName;
    window.dinahOwnCommandsProvider = function () { var own = providers.filter(function (p) { return p.facts && p.facts.ownCommands; })[0]; return own ? own.id : ''; };
    // A provider's name is the one the engine's list gives it; one that is not in the list has no name of its own.
    function providerName(id) {
      var found = providers.filter(function (p) { return p.id === id; })[0];
      return found && found.name || 'Agent';
    }
    /* The providers to choose from, with why one cannot be chosen: the chat's
       own is always among them. */
    function providerChoices(chosen) {
      var list = providers;
      if (!list.some(function (p) { return p.id === chosen; })) list = list.concat([{ id: chosen, installed: false, statusWords: 'Not Offered' }]);
      return list.map(function (p) {
        // The words that say what is wrong come from the engine's list, made from the provider's status code.
        return { id: p.id, name: p.name || providerName(p.id), problem: p.status === 'unknown' || p.installed ? '' : p.statusWords || 'Not Ready' };
      });
    }
    function providerOptions(select, chosen) {
      select.replaceChildren();
      providerChoices(chosen).forEach(function (p) {
        var option = new Option(p.name + (p.problem ? ' (' + p.problem + ')' : ''), p.id);
        option.disabled = !!p.problem;
        select.add(option);
      });
      select.value = chosen;
    }
    function rememberCatalog(s) {
      if (s.info.open) loadModelPrices(sessionProvider(s));
      // Replayed options can arrive before the session's provider metadata.
      if (!s.options.length || !s.info.provider) return;
      var id = sessionProvider(s);
      providerCatalogs[id] = s.options;
      if (id === defaultProvider) catalog = s.options;
    }

    /* Subagents (subagents.go, subagents.js): the workers the chat's agent
       starts while it handles a prompt, each a session of its own whose work
       is not the chat's conversation. The chat keeps the list, every
       subagent with its parent, so that the tree and the rows in the chat
       stay current. Paul decided on 28 October 2026 that the Subagents menu,
       the tree and the counts show only this run's subagents, those Dinah saw
       start since it started, and that the earlier ones, which a chat's
       history brings back when it opens, are kept in an archive: the Earlier
       Subagents window, reached from the chat's entry in the Chats pane and
       from the foot of the Subagents menu and the tree. */
    function currentSubagents(s) { return s ? (s.subagents || []).filter(function (x) { return x.thisRun; }) : []; }
    function earlierSubagents(s) { return s ? (s.subagents || []).filter(function (x) { return !x.thisRun; }) : []; }
    function runningSubagents(s) { return currentSubagents(s).filter(function (x) { return x.state === 'running'; }).length; }
    function subagentOf(s, id) { return s ? (s.subagents || []).filter(function (x) { return x.id === id; })[0] || null : null; }
    /* When a subagent ran, as near as the chat can say: the time on its row in
       the chat, which for a replayed chat is the time of the message before it
       (stampReplay). A row no longer in the page has none. */
    function subagentRowTime(s, id) {
      var at = '';
      [s.log, s.keptLog].forEach(function (log) {
        var t = !at && log && log.querySelector('li[data-subagent="' + CSS.escape(id) + '"] > time.activity-time[datetime]');
        if (t) at = t.getAttribute('datetime');
      });
      return at;
    }
    /* A subagent's row in its parent's log: its name, what it was asked to
       do, its state as a glyph and a word, and Open, which shows its work. */
    function drawSubagentRow(li, s, sub) {
      var body = li.querySelector('.subagent-row-body');
      if (!body) {
        body = document.createElement('span');
        body.className = 'subagent-row-body';
        body.innerHTML = '<span class="subagent-row-head"><strong class="subagent-row-name"></strong><span class="subagent-row-state"></span></span><span class="subagent-row-task"></span>';
        li.appendChild(body);
        if (window.dinahSubagents) li.appendChild(window.dinahSubagents.openButton(s.id, sub, s.info.cwd || adapter.workspace()));
      }
      body.querySelector('.subagent-row-name').textContent = 'Subagent ' + (sub.name || '');
      // The task is drawn on two lines at most (app.css); the whole of it is
      // still the element's text, and its tooltip.
      body.querySelector('.subagent-row-task').textContent = sub.task || '';
      body.querySelector('.subagent-row-task').title = sub.task || '';
      if (window.dinahSubagents) body.querySelector('.subagent-row-state').replaceChildren(window.dinahSubagents.badge(sub));
    }
    on('agent:subagent', function (m) {
      var s = m && m.subagent && sessions[m.sessionId];
      if (!s) return;
      var list = (s.subagents || []).slice(), at = list.findIndex(function (x) { return x.id === m.subagent.id; });
      if (at >= 0) list[at] = m.subagent; else list.push(m.subagent);
      s.subagents = list;
      // A chat's entry in the Chats pane offers its earlier subagents.
      if (at < 0 && !m.subagent.thisRun) drawSessions();
      [s.log, s.keptLog].forEach(function (log) {
        if (log) log.querySelectorAll('[data-subagent="' + CSS.escape(m.subagent.id) + '"]').forEach(function (li) { drawSubagentRow(li, s, m.subagent); });
      });
      // A replay announces many at once; the chat is drawn when it ends.
      if (s.view && !s.loading) s.view.refresh();
      // The chat's Subagents menu button counts them (chatCommandTable).
      if (window.pudlCommands) window.pudlCommands.changed();
    });
    /* A menu row's second line is drawn on two lines at most (app.css), as a
       subagent's task in the Subagents menu can be a paragraph long. A line
       that is cut gets its whole text as its tooltip when the menu opens; the
       text itself stays whole, so a screen reader reads all of it. Toggle
       events do not bubble, so the page listens as they pass. */
    document.addEventListener('toggle', function (e) {
      if (e.newState !== 'open' || !e.target.querySelectorAll) return;
      e.target.querySelectorAll('.menu-row-detail, .menubar-detail').forEach(function (d) {
        if (!d.title && d.scrollHeight > d.clientHeight + 1) d.title = d.textContent;
      });
    }, true);
    window.dinahChatSubagents = {
      // This run's subagents, which the tree shows; the earlier ones, which
      // the archive shows; and all of them, for a subagent's window.
      list: function (id) { return currentSubagents(sessions[id]); },
      earlier: function (id) { return earlierSubagents(sessions[id]); },
      all: function (id) { return (sessions[id] && sessions[id].subagents || []).slice(); },
      when: function (id, subId) { return sessions[id] ? subagentRowTime(sessions[id], subId) : ''; },
      title: function (id) { return sessions[id] ? title(sessions[id]) : 'Chat'; },
      workspace: function (id) { return sessions[id] && sessions[id].info.cwd || adapter.workspace(); },
      openChat: function (id) { return openSession(id); }
    };
    // Background entries do not establish an outstanding provider prompt.
    function backgroundWork(s) { return s ? (s.background || []).filter(function (t) { return t.type !== 'turn'; }) : []; }
    function chatWorking(s) { return !!(s && s.working); }

    var providerInventoryReads = new Map();
    function refreshOpenedProvider(info) {
      if (!info || !info.open || !app().RefreshProviderSessions) return;
      var provider = info.provider || sessionProvider(sessions[info.sessionId]), ws = info.cwd || adapter.workspace();
      var key = JSON.stringify([ws, provider]);
      if (providerInventoryReads.has(key)) return;
      var read = Promise.resolve().then(function () { return app().RefreshProviderSessions(ws, provider); }).then(function () {
        return window.dinahChats && window.dinahChats.refreshInventory();
      }).catch(fail).finally(function () { providerInventoryReads.delete(key); });
      providerInventoryReads.set(key, read);
    }
    const sessionLifecycle = window.dinahSessionLifecycle.create({
      store: sessionStore, app: app,
      openedProvider: refreshOpenedProvider,
      workspace: function () { return adapter.workspace(); }, active: function () { return active; },
      chatKey: chatKey,
      isWindowOpen: function (key) { return window.pudlWindows.state().open.includes(key); },
      closeWindow: function (key) { window.pudlWindows.close(key); },
      onWindowsChange: function (fn) { document.addEventListener('pudl:windows-change', fn); },
      offWindowsChange: function (fn) { document.removeEventListener('pudl:windows-change', fn); },
      openChatIds: function () {
        if (typeof window.pudlWindows?.state !== 'function' || !window.dinahWorkbench) return null;
        var ids = [];
        window.pudlWindows.state().open.forEach(function (key) {
          var item = window.dinahWorkbench.item(key);
          if (item && item.kind === 'chat-session' && item.path && ids.indexOf(item.path) < 0) ids.push(item.path);
        });
        return ids;
      },
      chatWindowsFor: chatWindowsFor, fail: fail, toast: toast, providerName: providerName, title: title,
      show: show, showChat: showChat, drawSaved: drawSaved, drawSavedCopy: drawSavedCopy, reconcileDisplay: reconcileDisplay, resetMessageItems: resetMessageItems, replayProgress: replayProgress,
      sessionNote: (...args) => currentChat()?.sessionNote(...args), stateLine: (...args) => currentChat()?.stateLine(...args),
      enqueue: function () { return window.dinahRender.enqueue.apply(window.dinahRender, arguments); },
      drainAgentEvents: drainAgentEvents, rememberCatalog: rememberCatalog, refreshOptions: refreshSessionOptions, drawAgentState: drawAgentState,
      openingNote: openingNote, stampReplay: stampReplay, drawAll: drawAll, presentHistory: presentHistory,
      noWorkspaceYet: noWorkspaceYet,
      startLog: function (id, gen, through) { return adapter.startLog ? adapter.startLog(id, gen, through) : false; },
      logPosition: function (id) { return adapter.logPosition ? adapter.logPosition(id) : null; },
      catchUpLog: function (id) { return adapter.catchUpLog ? adapter.catchUpLog(id) : Promise.resolve(); }
    });
    const { openSession, openSavedRecovery, restoreChat, reconnectChat, reportChatWindows,
      reconnectSaved, openResolvedSession, loadFullHistory, setOption: setChatOption } = sessionLifecycle;
    on('chat:connect', function (value) { retainUnbuilt(S(value.sessionId)); sessionLifecycle.connect(value); });
    document.addEventListener('pudl:windows-change', reportChatWindows);
    document.addEventListener('dinah:ui-state-restored', function () { setTimeout(reportChatWindows, 0); });
    // A layout with no windows to restore changes no window, so the page
    // also says so once it has loaded.
    window.addEventListener('load', function () { setTimeout(reportChatWindows, 2000); });
    /* The saved messages are drawn as the agent's replay would draw them,
       through the same handlers, as a person's words, the agent's words and
       a tool's title and state. */
    /* A saved copy draws only its latest messages: the page keeps no more
       rows than that anyway (trimLog), and building thousands of rows only to
       drop them made restoring a long chat slow. The row at the top counts
       the messages not drawn and exports the full available saved history. */
    var SAVED_DRAW_MESSAGES = 200;
    function drawSavedCopy(owner, saved, reconcile) {
      if (owner.closedView) { var model = window.dinahChatViewModel.fromSaved(saved.messages || []); model.setDraft(owner.closedView.draft); owner.startupHistoryNeeded = false; return Promise.resolve({ closedModel: model, displayOwner: owner }); }
      var view = ensureChat(owner);
      var copy = Object.assign({}, owner, { displayOwner: owner, log: owner.log.cloneNode(false), view: view, savedDraw: null, workGroup: null, lastYou: null });
      copy.reconcileSaved = reconcile === true && saved.legacy !== true;
      var copies = owner.displayCopies || (owner.displayCopies = new Set()); copies.add(copy);
      copy.savedMessages = saved.messages || [];
      return drawSaved(copy, copy.savedMessages).then(function () {
        if (copy.closedModel && sessions[owner.id] === owner && !owner.closedView && owner.view) {
          Object.assign(copy, owner.view.materializeHistory(copy.closedModel, owner)); copy.closedModel = null;
        }
        return copy;
      }).finally(function () { copies.delete(copy); copy.savedMessages = null; });
    }
    function savedEntry(row) { return row && (row._msg || row._thought || row._tool); }
    function savedIdentity(row) {
      var entry = savedEntry(row), source = entry && entry.savedRow;
      if (source && source.foundation && row._tool) return JSON.stringify(['tool', window.dinahChatViewModel.foundationToolUpdate(source).toolCallId]);
      return source && source.foundation && source.seq ? JSON.stringify([source.seq, source.role, source.providerSessionId, source.turnId, source.itemId, source.toolCallId]) : null;
    }
    /* A saved picture's address carries the history's fence, which moves on
       as the chat adds rows, so the same picture comes back under a new
       address on every refresh. Pictures are compared by what they are: the
       key the window gives each one (foundation_display_projection.go), or
       the address when there is no key. A row whose pictures are the same
       keeps its row and its picture elements, so a sent picture does not
       reload while the chat works (7 December 2026). */
    function pictureIdentity(images) {
      return (images || []).map(function (image) { return [image.key || image.url || image.data || '', image.mimeType || '', image.width || 0, image.height || 0]; });
    }
    function samePictures(a, b) { return JSON.stringify(pictureIdentity(a)) === JSON.stringify(pictureIdentity(b)); }
    function savedShape(row) { if (!row || !row.images) return row; var copy = Object.assign({}, row); copy.images = pictureIdentity(row.images); return copy; }
    function plainSaved(entry) { return entry && entry.el && entry.savedRow && ['agent','you','thought'].includes(entry.kind) && !entry.renderFailed && !entry.textSource && !entry.li.dataset.steerId; }
    function sameSaved(old, next) {
      return old && next && !old.renderFailed && !next.renderFailed && old.text === next.text && JSON.stringify(savedShape(old.savedRow)) === JSON.stringify(savedShape(next.savedRow)) && samePictures(old.images, next.images) &&
        ['name','status','kind','command','textSource'].every(function (field) { return JSON.stringify(old[field]) === JSON.stringify(next[field]); });
    }
    function samePlainShape(old, next) {
      if (!plainSaved(old) || !plainSaved(next)) return false;
      function shape(entry) { var source = Object.assign({}, savedShape(entry.savedRow)); delete source.text; delete source.messageComplete; return JSON.stringify(source); }
      return shape(old) === shape(next) && old.label === next.label;
    }
    // A staged copy remains isolated until the existing checkpoint admission.
    // Only stable rows from that admitted copy may keep their live presentation.
    function reconcileDisplay(owner, copy) {
      if (!copy.reconcileSaved || !owner.log || !copy.log || owner.closedView || !owner.view) return;
      var oldLog = owner.log, nextLog = copy.log, prior = new Map(), groups = new Map(), remap = new Map();
      function remember(row) { var key = savedIdentity(row); if (key) prior.set(key, prior.has(key) ? null : row); }
      oldLog.querySelectorAll('[data-foundation-seq]').forEach(remember);
      if (owner.workGroup && !oldLog.contains(owner.workGroup)) owner.workGroup.querySelectorAll('[data-foundation-seq]').forEach(remember);
      oldLog.querySelectorAll('.work-group').forEach(function (group) { if (group._foundationGroupKey) groups.set(group._foundationGroupKey, group); });
      if (owner.workGroup && owner.workGroup._foundationGroupKey) groups.set(owner.workGroup._foundationGroupKey, owner.workGroup);
      function retain(row) {
        var key = savedIdentity(row), oldRow = key && prior.get(key), next = savedEntry(row), old = savedEntry(oldRow);
        if (oldRow && sameSaved(old, next) && (plainSaved(next) || row._tool)) {
          prior.delete(key); old.s = owner; old.savedRow = next.savedRow; remap.set(next, old); return oldRow;
        }
        if (oldRow && samePlainShape(old, next) && !next.skipSavedDraw) {
          prior.delete(key); old.el.replaceChildren(...next.el.childNodes); old.text = next.text; old.savedRow = next.savedRow; old.done = next.done; old.kept = next.kept; old.s = owner;
          if (old.foot && next.foot) old.foot.hidden = next.foot.hidden;
          oldRow.hidden = row.hidden; remap.set(next, old); return oldRow;
        }
        if (oldRow && oldRow._tool && row._tool && !old.renderFailed && !next.renderFailed && !next.skipSavedDraw && !old.textSource && !next.textSource && samePictures(old.images, next.images)) {
          prior.delete(key);
          ['name','status','kind','command','text','drawnText','cut','savedRow'].forEach(function (field) { old[field] = next[field]; });
          ['title','badge','outcome','commandText'].forEach(function (field) { old[field].textContent = next[field].textContent; });
          old.badge.className = next.badge.className;
          old.pre.replaceChildren(...next.pre.childNodes); oldRow.dataset.foundationSeq = row.dataset.foundationSeq;
          oldRow.toggleAttribute('data-foundation-picture-part', row.hasAttribute('data-foundation-picture-part'));
          if (oldRow._time && row._time) {
            oldRow._time.textContent = row._time.textContent;
            var time = row._time.getAttribute('datetime'); if (time === null) oldRow._time.removeAttribute('datetime'); else oldRow._time.setAttribute('datetime', time);
          }
          old.s = owner; remap.set(next, old); return oldRow;
        }
        if (next && next.skipSavedDraw) owner.view.finishSkippedSavedRow(next);
        if (next) next.s = owner;
        return row;
      }
      function align(parent, wanted) {
        var cursor = parent.firstElementChild;
        wanted.forEach(function (row) { if (row === cursor) cursor = cursor.nextElementSibling; else parent.insertBefore(row, cursor); });
        while (cursor) { var next = cursor.nextElementSibling; cursor.remove(); cursor = next; }
      }
      var wanted = Array.from(nextLog.children).map(function (row) {
        if (row._list) {
          var group = groups.get(row._foundationGroupKey);
          if (group) {
            groups.delete(row._foundationGroupKey);
            var children = Array.from(row._list.children).map(retain);
            align(group._list, children); children.forEach(function (child) { child._group = group; });
            ['_complete','_seconds','_started','_foundationTurnKey','_foundationGroupKey'].forEach(function (field) { group[field] = row[field]; });
            ['.work-title','.tool-group-words','.tool-group-now'].forEach(function (selector) { var el = group.querySelector(selector), value = row.querySelector(selector).textContent; if (el.textContent !== value) el.textContent = value; });
            if (group._time && row._time) { group._time.textContent = row._time.textContent; var time = row._time.getAttribute('datetime'); if (time === null) group._time.removeAttribute('datetime'); else group._time.setAttribute('datetime', time); }
            group._session = owner;
            if (copy.workGroup === row) copy.workGroup = group;
            return group;
          }
          Array.from(row._list.children).forEach(function (child) { var kept = retain(child); if (kept !== child) child.replaceWith(kept); kept._group = row; });
          row._session = owner; return row;
        }
        return retain(row);
      });
      // Move only nodes that differ in position. Unchanged rows never leave the log.
      align(oldLog, wanted);
      oldLog.style.transform = nextLog.style.transform;
      var index = textItemIndexes.get(nextLog);
      if (index) { index.forEach(function (entry) { if (remap.has(entry.message)) entry.message = remap.get(entry.message); }); textItemIndexes.set(oldLog, index); }
      else textItemIndexes.delete(oldLog);
      Object.keys(copy.rows || {}).forEach(function (key) { if (remap.has(copy.rows[key])) copy.rows[key] = remap.get(copy.rows[key]); });
      if (remap.has(copy.lastYou)) copy.lastYou = remap.get(copy.lastYou);
      if (remap.has(copy.current)) copy.current = remap.get(copy.current);
      copy.log = oldLog;
    }
    function drawSaved(s, messages) {
      var owner = s.displayOwner || s;
      owner.startupHistoryNeeded = false;
      if (owner.closedView) {
        var model = window.dinahChatViewModel.fromSaved(messages);
        model.setDraft(owner.closedView.draft);
        if (s.displayOwner) s.closedModel = model; else s.closedView.model = model;
        s.loading = false; s.saved = true; s.historyAvailable = true;
        return Promise.resolve();
      }
      /* One draw of a chat's saved copy at a time: the log is cleared once
         and filled over several frames, so a second draw begun before the
         first ended would fill it twice. A newer draw stops the older one,
         which no longer touches the chat; the older one's promise settles
         with the newer one's, so whoever waits on either goes on only once
         the chat's copy is drawn. */
      var older = s.savedDraw, mine = { stopped: false };
      if (older) { older.stopped = true; window.dinahRender.cancel(older.job); }
      s.savedDraw = mine;
      resetMessageItems(s);
      s.log.style.transform = '';
      s.log.innerHTML = ''; s.log.hidden = true; s.settling = true; s.rows = {}; s.current = null; s.foundationTurnKey = null; s.arriving = {}; s.arrivingMore = 0; s.arrivingMoreLi = null;
      // Drawn as a replay is, so that the rows take their times from the
      // session's journal (stampReplay) rather than the time of drawing.
      s.loading = true; s.replayed = 0; s.drawingSaved = true; // what is drawn here is Dinah's copy, not a replay to count
      var index = Math.max(0, messages.length - SAVED_DRAW_MESSAGES), job = {}, limit = messages.length, openTool = null;
      mine.job = job;
      function waitForOutput(after) {
        return new Promise(function (resolve) {
          var finished = false;
          function finish() { if (finished) return; finished = true; mine.finishDraw = null; resolve(); }
          // Closing may replace this copy with its complete retained model.
          // That boundary owns this completion, without running ordinary callbacks.
          mine.finishDraw = finish;
          drawAll(s, function () { if (finished) return; try { if (after) after(); } finally { finish(); } }, true);
        });
      }
      s.trimmed = index;
      ensureChat(s).trimMarker(s);
      var build = new Promise(function (resolve, reject) {
        mine.settle = resolve;
        window.dinahRender.enqueue(job, null, function (deadline) {
          try {
            if (mine.stopped || sessions[s.id] !== (s.displayOwner || s)) { resolve(); return false; }
            if ((s.displayOwner || s).closedView) {
              if (s.displayOwner && !s.closedModel) s.closedModel = window.dinahChatViewModel.fromSaved(messages);
              else if (!s.displayOwner) s.closedView.model.appendSaved(messages.slice(index), index, openTool);
              resolve(); return false;
            }
            var count = 0;
            while (index < limit && count++ < 16 && (count === 1 || performance.now() < deadline)) {
              var i = index++, m = messages[i];
              var priorTail = s.log.lastElementChild, priorGroup = s.workGroup, priorYou = s.lastYou;
              var priorToolTail = priorGroup && priorGroup._list && priorGroup._list.lastElementChild;
              try {
              if (m.foundation) {
                s.current = ensureChat(s).restoreFoundationMessage(s,m);
                if (!s.current) continue;
                s.current.savedRow = m;
                s.current.li.dataset.foundationSeq=m.seq;if(m.picturePart)s.current.li.dataset.foundationPicturePart='true';
                if (m.time) dinahRegional.stamp(s.current.li._time, m.time, 'clock');
                if(m.textSource){s.current.textSource=m.textSource;s.current.readText=function(source){return function(offset){return app().ReadChatDisplayText({chatId:s.id,source:source.token,offset:offset});};}(m.textSource);}
                if(m.images)ensureChat(s).restoreMessageImages(s.current,m.images);
                continue;
              }
              var u = null;
              if (m.role === 'you') { s.current = null; u = { sessionUpdate: 'user_message_chunk', content: { type: 'text', text: m.text } }; }
              else if (m.role === 'context') { s.current = null; s.current = message(s, 'context', m.text || '', 'Saved context'); if(m.textSource){s.current.textSource=m.textSource;s.current.readText=function(source){return function(offset){return app().ReadChatDisplayText({chatId:s.id,source:source.token,offset:offset});};}(m.textSource);} if(m.images)ensureChat(s).restoreMessageImages(s.current,m.images); }
              else if (m.role === 'agent') {
                // Saved rows already have explicit boundaries, including legacy files.
                s.current = null;
                u = { sessionUpdate: 'agent_message_chunk', turnId: m.turnId, itemId: m.itemId,
                  contentMode: m.messageComplete === true ? 'snapshot' : 'append', content: { type: 'text', text: m.text } };
              }
              // A message the bus delivered is drawn as the replay draws it
              // (delivered.go): Dinah's own update, not the agent's.
              else if (m.role === 'delivered') u = { sessionUpdate: 'dinah_delivered', message: m };
              else if (m.role === 'sent') u = { sessionUpdate: 'dinah_team_sent', message: m };
              // A line Dinah said keeps its kind (a warning is drawn as one); a turn's end note has none and is drawn plain.
              else if (m.role === 'status' && m.kind) u = { sessionUpdate: 'dinah_status', text: m.text, kind: m.kind };
              else if (m.role === 'tool') {
                /* The Claude adapter's calls are saved as two rows: the call,
                   and right after it how the call ended, which starts with
                   its status and has no title (RecordToolLocked in
                   sessionhost/history.go). The ending belongs to the call's
                   line. Drawn as a line of its own, it left the call reading
                   "running" for good, beside a line with the title "Status:
                   completed" (Paul's picture of 20 November 2026). An ending
                   with no unfinished call before it, as when the call is
                   older than what is drawn, is a line of its own, and is
                   drawn only if it has output or failed. */
                var saved = (m.text || '').slice(0, 4096), ending = saved.match(/^Status: (\w+)(?:\n|$)/);
                if (ending) {
                  var out = saved.slice(ending[0].length);
                  u = { sessionUpdate: 'tool_call_update', toolCallId: openTool || 'saved-' + i, status: ending[1], content: out ? [{ type: 'content', content: { type: 'text', text: out } }] : undefined };
                  openTool = null;
                } else {
                  var lines = saved.split('\n', 2), st = (lines[1] || '').match(/^Status: (\w+)/);
                  u = { sessionUpdate: 'tool_call', toolCallId: 'saved-' + i, title: lines[0], status: st ? st[1] : undefined };
                  openTool = st && (st[1] === 'completed' || st[1] === 'failed') ? null : 'saved-' + i;
                }
              }
              if (m.role !== 'tool') openTool = null;
              if (u) {
                ensureChat(s).restoreSavedUpdate(s, u);
                var textMessage = m.role === 'you' || m.role === 'agent' ? s.current : s.log.lastElementChild && s.log.lastElementChild._msg;
                if (m.textSource && textMessage && m.role !== 'tool') {
                  textMessage.textSource = m.textSource; textMessage.readText = function (source) { return function (offset) { return app().ReadChatDisplayText({ chatId: s.id, source: source.token, offset: offset }); }; }(m.textSource);
                }
                if (m.images && s.current) ensureChat(s).restoreMessageImages(s.current, m.images);
              }
              else if (m.text && m.role !== 'context') ensureChat(s).prependContinuation([m], s);
              } catch (error) {
                // Remove only additions made by this failed row, preserving
                // the previous rows even when a work group moved into the log.
                var added = priorTail ? priorTail.nextElementSibling : s.log.firstElementChild;
                while (added) { var next = added.nextElementSibling; if (added !== priorGroup && !(priorGroup && added.contains(priorGroup))) added.remove(); added = next; }
                if (priorGroup && priorGroup._list) {
                  added = priorToolTail ? priorToolTail.nextElementSibling : priorGroup._list.firstElementChild;
                  while (added) { var nextTool = added.nextElementSibling; added.remove(); added = nextTool; }
                }
                s.current = null; s.workGroup = priorGroup; s.lastYou = priorYou;
                ensureChat(s).failedSavedRow(s, m, error);
              }
            }
            if (index < limit) return true;
            resolve();
          } catch (error) { reject(error); }
          return false;
        }, null, 'saved history');
      });
      var built = build.then(function () {
        if (mine.stopped || sessions[s.id] !== (s.displayOwner || s)) return;
        s.loading = false;
        s.saved = true; s.historyAvailable = true;
        if (s.closedModel || (s.displayOwner || s).closedView) {
          var model = s.closedModel || s.closedView && s.closedView.model;
          if (model) model.event('history-end');
          stampReplay(s);
          return;
        }
        if (s.displayOwner) {
          s.settling = false;
          stampReplay(s);
          return waitForOutput();
        }
        stampReplay(s);
        // Drawn whether or not the window is in sight: a hidden chat's restore
        // ends here and its reconnect to the agent follows, and the chat must
        // answer the bus hidden as well as shown (Paul, 9 November 2026).
        return waitForOutput(function () {
          if (sessions[s.id] === (s.displayOwner || s)) { presentHistory(s); currentChat()?.sessionNote(); }
        });
      }).finally(function () {
        // A draw stopped by a newer one leaves the chat to that draw.
        if (s.savedDraw !== mine) return;
        s.savedDraw = null; s.loading = false; s.drawingSaved = false; s.savedBuild = null; if (s.view) s.view.drawLoadingChip();
      });
      s.savedBuild = built;
      if (older) older.settle(built);
      return built;
    }
    function presentHistory(s, kept) {
      if (s.startupDisplayPending) return;
      if (s.closedView) { s.closedView.model.event('history-end'); s.closedView.keptModel = null; s.keptLog = null; s.historyKept = null; s.settling = false; return; }
      var chat = ensureChat(s), position = kept && chat.historyPosition();
      var sameLog = kept && kept.log === s.log;
      chat.prepareHistoryLayout(s.log, position);
      if (!sameLog) s.log.style.visibility = 'hidden';
      if (!sameLog && kept && kept.log.parentNode) kept.log.replaceWith(s.log);
      s.keptLog = null;
      s.historyKept = null;
      s.log.hidden = false;
      if (s.id === active) show(s.id);
      chat.replayDone(s);
      if (position && !position.following) chat.historyPosition(position); else chat.scroll(true);
      chat.scrollReady();
      s.settling = false;
      s.log.style.visibility = '';
    }
    /* An option's value as the page writes it, and for the person to read:
       its name, with the value beside it when the two differ (as
       option_substitutions.go writes it). */
    function valueText(v) { return typeof v === 'string' ? v : JSON.stringify(v); }
    function valueWords(name, v) {
      var text = valueText(v);
      return !name ? text : name.toLowerCase() === text.toLowerCase() ? name : name + ' (' + text + ')';
    }
    /* A line in the chat that says what Dinah did or what is the matter, in the words it was sent with. */
    function statusRow(s, text, kind) {
      if (s.closedView) { s.closedView.model.apply({ sessionUpdate: 'dinah_status', text: text, kind: kind }); return; }
      var li = rowFor(s, 'turn-row status-row' + (kind === 'warning' ? ' status-warning' : ''));
      var words = document.createElement('span'); words.className = 'activity-muted'; words.textContent = text;
      li.appendChild(words);
    }
    /* openingNote is a muted line in a chat about how it was opened. */
    function openingNote(s, text) {
      if (s.closedView) { s.closedView.model.event('opening-note', { text: text }); return; }
      var li = rowFor(s, 'turn-row opening-note');
      var words = document.createElement('span'); words.className = 'activity-muted';
      words.textContent = text;
      li.appendChild(words);
    }

    /* The times of a replayed history. Dinah's journal of the session
       holds, in order, when each of the person's messages was sent and when
       each of the agent's began; they are put on the replayed messages in the
       same order, and every row after a message takes that message's time. A
       session Dinah never saw has no journal and shows no times. When
       the journal holds fewer entries of a kind than were replayed, as for a
       session begun in Devin Desktop and carried on here, the times go on the
       latest messages, which are the ones Dinah saw. */
    // A chat that closes takes the cards of the messages that were arriving with it.
    function clearArriving(s) {
      if (s.closedView) s.closedView.model.event('arriving-clear');
      Object.keys(s.arriving || {}).forEach(function (id) { s.arriving[id].remove(); });
      if (s.arrivingMoreLi) s.arrivingMoreLi.remove();
      s.arriving = {}; s.arrivingMore = 0; s.arrivingMoreLi = null;
    }
    function applySessionEvent(info) {
      if (sessionStore.isRemoved(info.sessionId)) return;
      var s = S(info.sessionId);
      var previousProvider = s.info.provider;
      if (!applySessionInfo(s, info)) return;
      if (info.open === false || previousProvider !== s.info.provider) {
        s.pendingOptions = {};
        if (info.open === false) clearArriving(s);
        if (s.foundationTimes) s.foundationTimes.clear();
        s.foundationTerminalKey = null;
        s.foundationAttachment = null;
      }
      /* An open chat still loading its history is an opening the engine
         started, such as a bus wake, and its window joins it. A closed chat is
         not loading, whatever the flag says: a failed opening closes the chat,
         and joining it again opened the chat again and again (6 December 2026).
         The engine's events of the window's own failed opening can also
         arrive after its failure, so after a failure the window joins
         nothing by itself; opening the chat again, Try Again or a message
         from the person start the next attempt (session-lifecycle.js). */
      if (s.info.historyLoading && s.info.open && s.view && !s.loading && !s.openFailed) reconnectChat(s.id, false).catch(function () {});
      rememberCatalog(s);
      if (s.view) {
        s.view.refresh();
        if (previousProvider !== s.info.provider) s.view.loadSkills();
      }
    }
    function sessionsDrawn() {
      drawAgentState();
      drawSessions();
      chatControllers.forEach(function (chat) { chat.refreshMentions(); });
    }
    on('agent:session', function (info) {
      applySessionEvent(info);
      sessionsDrawn();
    });
    /* After a resync the sessions are read again and each one is applied as an
       agent:session event would apply it, so a chat's working state, queue,
       background tasks and subagents catch up; the options, commands,
       accounts and prices follow. The page's own copy of a chat's text is not
       repaired here. */
    window.dinahHost.onResync(function () {
      return Promise.resolve(refreshSessions()).then(function () {
        adapter.listedSessions().forEach(applySessionEvent);
        sessionsDrawn();
        var again = [];
        // Each open chat's options, the titles, the accounts and the Devin prices, as their events carry them.
        Object.keys(sessions).forEach(function (id) {
          if (!sessions[id].info.open || !app().SessionOptions) return;
          again.push(refreshSessionOptions(sessions[id]));
        });
        again.push(loadModelPrices());
        return Promise.all(again);
      });
    });
    function sessionOptions(m) {
      var s = S(m.sessionId);
      s.optionsRevision = (s.optionsRevision || 0) + 1;
      s.options = m.options || [];
      s.pendingOptions = m.pending || {};
      rememberCatalog(s);
      if (s.view) s.view.renderComposerOptions();
      if (m.error) fail(m.error);
    }
    on('agent:options', sessionOptions);

    async function refreshSessionOptions(s) {
      if (!s.info.open || !(app().SessionOptionState || app().SessionOptions)) return;
      var revision = s.optionsRevision || 0, generation = s.info.stateGen, provider = s.info.provider;
      var snapshot = app().SessionOptionState ? await app().SessionOptionState(s.id) : { sessionId: s.id, options: await app().SessionOptions(s.id), pending: {} };
      await drainAgentEvents();
      if (sessions[s.id] !== s || !s.info.open || s.info.stateGen !== generation || s.info.provider !== provider || (s.optionsRevision || 0) !== revision) return;
      if (!snapshot || snapshot.sessionId !== s.id || !window.dinahStateOrder.accept('agent:options', s.id, snapshot, true)) return;
      sessionOptions(snapshot);
    }

    /* ---- Devin's process -------------------------------------------------- */
    var BADGE = { starting: ['accent running', 'starting'], ready: ['positive', 'ready'], stopped: ['', 'off'], failed: ['danger', 'failed'] };
    /* ---- Restarting Devin ---------------------------------------------------
       A restart stops Devin and starts it again, so that it reads its skills,
       settings and MCP servers afresh, as a skill asks after installing them.
       Every session ends with the old process, so a turn that is running
       stops; the session in front is opened again, which replays it. The
       Devin item in the status area opens the menu that offers it. */
    var restarting = false;
    var providerStates = {};
    function frontChat() {
      var key = typeof window.pudlWindows?.state === 'function' && window.pudlWindows.state().top;
      var item = key && window.dinahWorkbench.item(key);
      if (key === 'chat') return chatControllers.get(key);
      // A restored window can use a workspace identity or an older folder
      // spelling. The session owns its controller independently of that key.
      if (item && item.kind === 'chat-session') {
        var s = sessions[item.path];
        return s && s.view || chatControllers.get(key);
      }
      return null;
    }
    document.addEventListener('paste', function (event) {
      var chat = frontChat();
      if (chat && !event.defaultPrevented) chat.paste(event);
    });
    function frontProvider() { var chat = frontChat(); return chat ? chat.provider() : defaultProvider; }
    function drawAgentState() {
      var id = frontProvider(), name = providerName(id), st = providerStates[id] || { state: 'stopped', detail: name + ' is not started' };
      var b = $('status-agent-badge'), v = BADGE[st.state] || ['', st.state];
      /* This runs for every change of any chat's state. Each mark is written
         only when it changes, and the controls it words are taken from the
         commands' own list rather than looked for across the page
         (17 November 2026, docs/design/scaling.md). */
      var put = window.dinahHelpers.setAttr, words = window.dinahHelpers.setText, item = $('status-agent');
      put(b, 'class', 'badge ' + v[0]); words(b, v[1]);
      words(item.querySelector('.status-words'), name);
      put(item, 'data-status-state', st.state === 'failed' ? 'stuck' : st.state === 'starting' ? 'working' : 'idle');
      put(item, 'data-status-text', v[1]);
      put(item, 'data-status-glyph', st.state === 'failed' ? 'warning' : st.state === 'starting' ? 'chat-working' : st.state === 'ready' ? 'tick' : 'ring');
      put(item, 'data-status-colour', st.state === 'failed' ? 'danger' : st.state === 'starting' ? 'accent' : st.state === 'ready' ? 'positive' : 'text-muted');
      put(item, 'title', name + ': ' + st.detail);
      put(item, 'aria-label', name + ': ' + st.detail);
      words($('agent-state'), st.detail + '.');
      put($('agent-menu'), 'aria-label', name);
      words($('agent-menu').querySelector('[data-cmd="sign-in"] .md-meta'), 'Opens ' + name + '\'s sign-in page in your browser');
      window.dinahCommands.controlsFor('restart').forEach(function (b) { words(b.querySelector('span') || b, 'Restart ' + name); });
      window.dinahCommands.controlsFor('sign-in').forEach(function (b) { words(b.querySelector('span') || b, 'Sign In to ' + name + '…'); });
    }
    function restartAgent() {
      if (restarting) return;
      if ($('agent-menu').matches(':popover-open')) $('agent-menu').hidePopover();
      restarting = true;
      var focusedChat = frontChat(), provider = frontProvider();
      var front = focusedChat ? active : null;
      Object.keys(sessions).forEach(function (k) { if (sessionProvider(sessions[k]) === provider) { sessions[k].info.open = false; sessions[k].working = false; } });
      show(front);
      (app().AgentRestart ? app().AgentRestart(provider) : app().Restart()).then(function () {
        restarting = false;
        currentChat()?.loadSkills();
        if (front) return openSession(front);
        refreshSessions();
      }).catch(function (err) { restarting = false; fail(err); });
    }
    /* The agent menu says which agent new chats use and changes it, as
       Settings › Agents does, so the default is set where it is shown. */
    function drawDefaultAgentRows() {
      var host = $('default-agent-rows');
      host.replaceChildren();
      Array.from($('default-provider').options).forEach(function (option) {
        var row = document.createElement('button');
        row.type = 'button'; row.className = 'menu-action'; row.setAttribute('role', 'menuitemradio');
        var chosen = option.value === defaultProvider;
        row.setAttribute('aria-checked', String(chosen));
        // PUDL's check glyph marks the agent in use, and keeps the names aligned.
        var mark = document.createElement('span');
        mark.className = 'glyph'; mark.setAttribute('aria-hidden', 'true');
        mark.style.setProperty('--glyph', 'var(--glyph-check)');
        mark.style.visibility = chosen ? 'visible' : 'hidden';
        row.append(mark, document.createTextNode(' ' + option.textContent));
        row.disabled = option.disabled || $('default-provider').disabled;
        row.addEventListener('click', function () {
          $('agent-menu').hidePopover();
          if (option.value === defaultProvider) return;
          $('default-provider').value = option.value;
          $('default-provider').dispatchEvent(new Event('change'));
        });
        host.appendChild(row);
      });
    }
    /* The Usage… row of the agent menu is for the agent the menu is for: its
       account usage as its usage panel reports it, each window's use in a few
       words, with the warning glyph from 90% on. The row opens the agent's
       usage page. */
    var menuUsageRequest = 0;
    function drawMenuUsage(provider) {
      var note = $('agent-menu-usage'), request = ++menuUsageRequest;
      showMenuUsage('Reading…', false);
      // The chat's usage panel has helpers like these, in a scope of its own.
      var isNum = function (v) { return typeof v === 'number' && Number.isFinite(v); };
      var fmt = function (n) { return Number(n || 0).toLocaleString('en-US'); };
      var windowWords = function (w) {
        var m = w.windowDurationMins;
        return isNum(m) && m > 0 ? (m % 1440 === 0 ? fmt(m / 1440) + ' day' : m % 60 === 0 ? fmt(m / 60) + ' hour' : fmt(m) + ' minute') + ' window' : 'reported window';
      };
      Promise.resolve().then(function () { return app().ProviderUsage ? app().ProviderUsage(provider) : null; }).then(function (info) {
        if (request !== menuUsageRequest) return;
        info = info || { status: 'unavailable' };
        var words = [], warn = false;
        (info.buckets || []).forEach(function (bucket) {
          [bucket.primary, bucket.secondary].forEach(function (w) {
            if (!w || !isNum(w.usedPercent)) return;
            words.push(fmt(w.usedPercent) + '% of the ' + windowWords(w) + ' used');
            if (w.usedPercent >= 90) warn = true;
          });
        });
        var text = words.length ? providerName(provider) + ': ' + words.join('; ') : info.detail || (info.status === 'available' ? 'No quota windows reported.' : 'Account usage is unavailable.');
        showMenuUsage(text, warn);
      }).catch(function (err) { if (request === menuUsageRequest) note.textContent = 'The usage could not be read: ' + String(err); });
    }
    /* A window near its limit is marked with the warning glyph and colour, as
       PUDL marks a status. */
    function showMenuUsage(text, warn) {
      var el = $('agent-menu-usage');
      el.replaceChildren();
      el.classList.toggle('menu-usage-warn', !!warn);
      if (warn) {
        var g = document.createElement('span');
        g.className = 'glyph'; g.setAttribute('aria-hidden', 'true');
        g.style.setProperty('--glyph', 'var(--glyph-warning)');
        el.append(g, document.createTextNode(' '));
      }
      el.append(document.createTextNode(text));
    }
    $('status-agent').addEventListener('click', function () {
      drawAgentState();
      drawDefaultAgentRows();
      var provider = frontProvider();
      drawMenuUsage(provider);
      var n = Object.keys(sessions).filter(function (k) { return sessions[k].working && sessionProvider(sessions[k]) === provider; }).length;
      $('restart-meta').textContent = n
        ? 'Stops ' + (n === 1 ? 'the turn that is running' : 'the ' + n + ' turns that are running') + ', reads the skills, settings and MCP servers again, and reopens this session'
        : 'Reads the skills, settings and MCP servers again, and reopens this session';
    });

    // quiet: a state read again after a resync is not reported as a failure anew.
    function providerStateChanged(st, quiet) {
      providerStates[st.provider || ''] = st;
      drawAgentState();
      if (st.state === 'ready') loadModelPrices(st.provider);
      /* A provider that failed to start is shown on the Agents status item and in
         the state of its chats, and what started it reports the failure: the chat
         that was opening, the held-messages card of a chat woken for its messages,
         or the Agent menu's own action. It raises no card of its own, which made
         two cards of one failed open (7 December 2026). */
      if (st.state === 'stopped') {
        providerStopped(st.provider || '');
      }
    }
    on('agent:state', function (st) { providerStateChanged(st, false); });
    window.dinahHost.onResync(function () {
      if (!app().ProviderStates) return null;
      return Promise.resolve(app().ProviderStates()).then(function (list) { (list || []).forEach(function (st) { if (window.dinahStateOrder.accept("agent:state", st.provider, st, true)) providerStateChanged(st, true); }); });
    });


    var catalog = [], defaults = {}, pinned = [], templates = [], pickedDocument = null;
    var MODES = {
      'accept-edits': ['Work', 'Reads, writes files and runs tools'],
      'ask': ['Ask', 'Answers questions and changes nothing'],
      'plan': ['Plan', 'Proposes a plan and waits for your go-ahead']
    };
    function show(id) {
      active = id;
      var s = id && S(id), chat = (s && s.closedView || !id && closedNewChat) ? null : ensureChat(s);
      markCurrentChat();
      if (chat) chat.refresh();
      drawSessions();
    }
    function rowFor(s, cls) { return ensureChat(s).row(s, cls); }
    function drawAll(s, ready, detached) { if (s.closedView) { if (ready) ready(); return; } return ensureChat(s).drawAll(s, ready, detached); }
    function stampReplay(s) {
      if (app().FoundationChat) return Promise.resolve();
      if (!s.closedView && !s.closedModel) return ensureChat(s).stampReplay(s);
      return Promise.resolve().then(function () { return app().SessionTimes(s.id); }).then(function (entries) {
        if (s.closedModel) s.closedModel.stampTimes(entries || []);
        else if (s.closedView) s.closedView.model.stampTimes(entries || []);
        else if (s.view) s.view.stampEntries(s, entries || []);
      }).catch(function () {});
    }
    function replayProgress(s) { if (s.closedView) return; return ensureChat(s).replayProgress(s); }
    function signInChatInFront() {
      var chat = frontChat();
      if (chat) return chat.signIn();
      var provider = frontProvider();
      if ($('agent-menu').matches(':popover-open')) $('agent-menu').hidePopover();
      return Promise.resolve().then(function () { return app().AgentSignIn ? app().AgentSignIn(provider) : app().SignIn(); }).then(function () {
        toast('Sign-in was requested. Test Connection in Settings checks whether it completed.', 'positive');
      }).catch(fail);
    }


    // Messages are drawn and copied by the renderer every window shares
    // (chat-text.js).
    function copyText(text, said, button) { return window.dinahChatText.copy(text, said, button); }

    function optValues(o) {
      var out = [];
      (o.options || []).forEach(function (v) {
        if (v.options) v.options.forEach(function (g) { out.push({ value: g.value, name: g.name, description: g.description }); });
        else out.push({ value: v.value, name: v.name, description: v.description });
      });
      if (o.category === 'mode') out = out.map(function (v) { var m = MODES[v.value]; return m ? { value: v.value, name: m[0], description: m[1] } : v; });
      return out;
    }
    function byCat(opts, cat) { return (opts || []).filter(function (o) { return o.category === cat; })[0]; }
    function valueName(o, value) {
      var v = optValues(o).filter(function (x) { return x.value === value; })[0];
      return v ? v.name : String(value);
    }

    /* The options the bar over the prompt shows. For an open session, its
       own. With no session in front, what the next session will start with:
       Devin's list from the last session seen, with the defaults and any
       choice made here since; such a choice is applied when the session
       starts. For a past session that is not open, none: nothing can be
       changed until it is. */

    function modelRows(host, o, opts) {
      var rowPins = opts.pinned || pinned, pinModel = opts.pin || toggleDefaultPin;
      host.innerHTML = '';
      var f = (opts.filter || '').trim().toLowerCase();
      var all = optValues(o).filter(function (v) { return !f || (v.name + ' ' + v.value).toLowerCase().indexOf(f) >= 0; });
      var pins = all.filter(function (v) { return rowPins.indexOf(v.value) >= 0; });
      var rest = all.filter(function (v) { return rowPins.indexOf(v.value) < 0; });
      function section(name, vals) {
        if (!vals.length) return;
        var h = document.createElement('div');
        h.className = 'md-section-label';
        h.textContent = name;
        host.appendChild(h);
        vals.forEach(function (v) {
          var r = document.createElement('div');
          r.className = 'md-row model-row';
          var fav = rowPins.indexOf(v.value) >= 0;
          if (opts.choose) {
            r.innerHTML = '<a class="md-item" href="#" role="option"></a><button type="button" class="icon-btn model-pin"><span class="glyph" style="--glyph: var(--glyph-pin)" aria-hidden="true"></span></button>';
            var a = r.firstChild, pin = r.lastChild;
            modelLabel(a, v.name, modelPrice(opts.provider, v.value));
            if (v.description) a.title = v.description;
            if (v.value === opts.current) { a.setAttribute('aria-current', 'true'); a.setAttribute('aria-selected', 'true'); }
            a.setAttribute('aria-disabled', String(!!opts.disabled));
            if (opts.disabled) a.tabIndex = -1;
            a.addEventListener('click', function (e) { e.preventDefault(); if (!opts.disabled) opts.choose(v.value); });
            pin.setAttribute('aria-pressed', String(fav));
            pin.setAttribute('aria-label', (fav ? 'Remove ' : 'Add ') + v.name + (fav ? ' from' : ' to') + ' the favorites');
            pin.title = fav ? 'A favorite. Press to remove it.' : 'Make it a favorite';
            pin.disabled = !!opts.disabled;
            pin.addEventListener('click', function () { pinModel(v.value, !fav).then(opts.redraw); });
          } else {
            r.innerHTML = '<label class="check fav-check"><input type="checkbox"> <span></span></label>';
            var box = r.querySelector('input');
            box.checked = fav;
            r.querySelector('span').textContent = v.name;
            box.disabled = !!opts.disabled;
            box.addEventListener('change', function () { pinModel(v.value, box.checked).then(opts.redraw); });
          }
          host.appendChild(r);
        });
      }
      section('Favorites', pins);
      section(pins.length ? 'All Models' : 'Models', rest);
      if (!all.length) host.innerHTML = '<p class="form-help menu-note">No model matches the filter.</p>';
      var cur = host.querySelector('[aria-current]');
      if (cur && !f) cur.scrollIntoView({ block: 'nearest' });
    }
    function toggleDefaultPin(value, on) {
      return app().SetPinned(value, on).then(function (p) { pinned = p || []; drawDefaults(); });
    }

    /* Devin's model prices, by the model's value, as its command line lists
       them (DESIGN.md, Devin Model Prices). They arrive in the background and
       may never arrive; a model with no price is drawn as it always was. */
    var modelPrices = {}, priceReads = new Map(); // by provider, for each that has prices
    function modelPrice(provider, value) {
      var prices = modelPrices[provider];
      if (!prices || !Object.prototype.hasOwnProperty.call(prices, value)) return null;
      var p = prices[value];
      return p && typeof p.costSummary === 'string' && p.costSummary ? p : null;
    }
    // A context window as a reader says it: 262K, 1M.
    function contextWords(n) {
      if (!(typeof n === 'number' && n > 0 && isFinite(n))) return '';
      if (n >= 1e6) return (Math.round(n / 1e5) / 10) + 'M';
      if (n >= 1e3) return Math.round(n / 1e3) + 'K';
      return String(n);
    }
    // The price, the tier and the context window, as one quiet line.
    function priceWords(p) {
      var words = [p.costSummary];
      if (typeof p.costTier === 'string' && p.costTier) words.push(p.costTier);
      if (contextWords(p.contextTokens)) words.push(contextWords(p.contextTokens) + ' context');
      return words.join(' · ');
    }
    /* A model row's words: the name alone, as before prices existed, or the
       name over its price in PUDL's quiet metadata line. */
    function modelLabel(a, name, price) {
      if (!price) { a.textContent = name; return; }
      a.textContent = '';
      var words = document.createElement('span'); words.textContent = name;
      var meta = document.createElement('span'); meta.className = 'md-meta model-price'; meta.textContent = priceWords(price);
      a.append(words, meta);
    }
    function setModelPrices(provider, prices) {
      modelPrices[provider] = prices && typeof prices === 'object' ? prices : {};
      chatControllers.forEach(function (chat) { chat.pricesChanged(); });
      if ($('model-prefs').open) drawPrefs();
    }
    // Only a provider used by an open chat needs prices.
    function loadModelPrices(provider) {
      if (!app().ModelPrices) return Promise.resolve();
      var used = new Set(Object.keys(sessions).filter(function (id) { return sessions[id].info.open; }).map(function (id) { return sessionProvider(sessions[id]); }));
      var ids = provider ? (used.has(provider) ? [provider] : []) : Array.from(used);
      return Promise.all(ids.filter(function (id) { return providerFact(id, 'prices'); }).map(function (id) {
        if (priceReads.has(id)) return priceReads.get(id);
        var read = Promise.resolve().then(function () { return app().ModelPrices(id); }).then(function (prices) { setModelPrices(id, prices); }).catch(function () {}).finally(function () { priceReads.delete(id); });
        priceReads.set(id, read);
        return read;
      }));
    }
    on('models:prices', function (m) { if (m && providerFact(m.provider, 'prices')) setModelPrices(m.provider, m.prices); });
    // The engine tells the page the facts again when a reported fact replaces a declared one and when the default changes.
    on('providers:facts', function (list) {
      (list || []).forEach(function (f) {
        providers.forEach(function (p) { if (p.id === f.id) { p.facts = f.facts; p['default'] = !!f['default']; } });
        if (f['default']) defaultProvider = f.id;
      });
      refreshSkillGroups();
      loadModelPrices();
    });


    /* Closed chats keep their logical rows and draft independently of a view. */
    var chatControllers = new Map(), chatSerial = 0, closedNewChat = null, providerAccounts = {}, restoredStartupItems = new Map();
    on('agent:account', function (account) { if (account && account.provider) providerAccounts[account.provider] = account; });
    function subscriptionFor(s) { var account = providerAccounts[sessionProvider(s)]; return account && account.subscription ? account.label || providerName(sessionProvider(s)) : ''; }
    var STEER_LABELS = window.dinahChatViewModel.steerLabels;
    var STEER_WAITS_FOR_SUBAGENT = 'You, steering (waiting for the subagent to finish)';
    var STEER_WAITS_FOR_TURN = 'You, steering (waits for the turn to end)';
    var hostOn = on;
    function chatKey(id, ws) { return id ? window.dinahWorkbench.key({ kind: 'chat-session', workspace: ws, path: id }) : 'chat'; }
    function currentChat() {
      var s = active && sessions[active];
      return s ? s.view || null : chatControllers.get('chat');
    }
    function retainedAttachmentOwner(s, draft, handle) {
      function current() { return Array.from(chatControllers.values()).find(function (view) { return view.draftHandle === handle; }); }
      function closed() {
        if (closedNewChat && closedNewChat.draftHandle === handle) return closedNewChat.draft;
        var owner = Object.values(sessions).find(function (session) { return session.closedView && session.closedView.draftHandle === handle; });
        return owner && owner.closedView.draft;
      }
      return { get: function () { var view = current(), kept = closed(); return view ? view.attachmentValues() : (kept || draft).attachments; },
        alive: function () { return !!current() || !!closed(); },
        changed: function () { var view = current(); if (view) view.redrawAttachments(); },
        toast: function (text) { toast(text, 'warn'); },
        limit: function () { var fresh = current(), provider = fresh ? fresh.provider() : s ? sessionProvider(s) : closedNewChat && closedNewChat.provider || defaultProvider; var entry = fileLimits[provider]; return entry && entry.limit > 0 ? { max: entry.limit, reason: entry.reason } : null; }, fail: fail };
    }
    function reduceClosed(name, value) {
      var s = value && value.sessionId && sessions[value.sessionId];
      if (s) retainUnbuilt(s);
      if (!s || !s.closedView) return false;
      // applyInfo notifies the retained model only after accepting this state.
      if (name === 'agent:session') return true;
      if (s.failedHistory) return true;
      if (app().FoundationChat && (name === 'agent:sent' && value.stored || name === 'agent:update' && value.update && value.update.sessionUpdate === 'foundation_changed')) { s.startupHistoryNeeded = true; return true; }
      if (name === 'agent:updates') {
        (value.updates || []).forEach(function (update) { reduceClosed('agent:update', { sessionId: value.sessionId, update: update }); });
        return true;
      }
      var retained = s.closedView, model = retained.model;
      if (name === 'agent:turn' && app().FoundationChat && value.providerSessionId !== s.foundationAttachment) value = Object.assign({}, value, { providerSessionId: null, hostTurn: null });
      if (name === 'agent:sent' && !value.label) {
        value = Object.assign({}, value);
        if (value.kind === 'queued') value.label = 'You, sent when ' + providerName(sessionProvider(s)) + ' finished';
        else if (value.kind === 'asked') value.label = 'Asked by another chat';
        else if (value.kind === 'bus') value.label = 'Messages from the bus';
      }
      model.event(name, value);
      if (name === 'agent:steer') {
        var rowId = retained.steerRows[value.steer];
        if (!rowId && value.state === 'pending' && retained.unreportedSteers.length) rowId = retained.steerRows[value.steer] = retained.unreportedSteers.shift();
        var row = model.rows().find(function (entry) { return entry.id === rowId || entry.steerId === String(value.steer); });
        if (row) { row.label = value.state === 'pending' && runningSubagents(s) > 0 ? STEER_WAITS_FOR_SUBAGENT : STEER_LABELS[value.state] || row.label; row.deliveryUnconfirmed = value.state === 'failed'; row.steerId = String(value.steer); row.steerState = value.state; row.presentation = null; }
        if (value.state !== 'pending' && value.state !== 'queued') delete retained.steerRows[value.steer];
      }
      if (name === 'agent:update' && value.update && value.update.toolCallId && !s.loading) {
        var failed = model.rows().find(function (row) { return row.type === 'tool' && row.toolCallId === value.update.toolCallId; });
        var detail = failed && (retained.failureDetails || []).find(function (entry) { return entry.row === failed.id; });
        if (detail) { detail.name = failed.title; detail.command = failed.command; detail.text = failed.text; }
        if (failed && value.update.status === 'failed' && !failed.rejected && !failed.told) { failed.told = true; retained.failures.push(failed.id); (retained.failureDetails || (retained.failureDetails = [])).push({ row: failed.id, name: failed.title, command: failed.command, text: failed.text }); }
      }
      if (name === 'agent:update' && value.update && value.update.sessionUpdate === 'usage_update') s.usage = s.closedView.model.usage();
      if (name === 'agent:turn') {
        s.stopping = false;
        if (value.seconds != null) s.lastTurn = value.seconds;
        if (s.usage && s.usage.cost) {
          var spent = s.usage.cost.amount - (s.costMark || 0);
          var turn = model.rows().at(-1);
          if (turn && turn.type === 'turn' && spent > 0 && !subscriptionFor(s)) turn.cost = { amount: spent, currency: s.usage.cost.currency };
          s.costMark = s.usage.cost.amount;
        }
        s.suggestion = null; s.suggestionTurn = (s.suggestionTurn || 0) + 1;
        s.suggestionAsked = !!(value.error || value.stopReason === 'cancelled' || value.stopReason === 'steered');
        if (!s.loading) {
          headsUp(s, retained.failureDetails || [], value.error || ''); retained.failures = []; retained.failureDetails = [];
        }
      }
      return true;
    }
    sessionStore.onInfo(function (id, info) {
      var s = sessions[id];
      if (s && s.closedView) s.closedView.model.event('agent:session', info);
    });
    window.dinahChatReferences = { catalog: function () {
      return window.dinahChatMentions.create({ catalogOnly: true, app: app, productName: productName,
        sessions: sessions, normalizedWorkspace: normalizedWorkspace, title: title, workspaceLabel: workspaceLabel,
        active: function () { return null; }, workspace: adapter.workspace });
    } };
    /* Switches one chat to a provider for the assistant: the chat is opened
       if it is closed, and its own switch is run with no dialog. It
       resolves with why it was not switched, or with the chat's new
       identity. */
    window.dinahChatSwitch = function (id, provider) {
      var head = app().ResolveSessionContinuation ? Promise.resolve(app().ResolveSessionContinuation(id)).then(function (h) { return h || id; }, function () { return id; }) : Promise.resolve(id);
      return head.then(function (at) {
        return Promise.resolve(window.dinahOpenChat(at)).then(function () {
          return new Promise(function (resolve) {
            var tries = 0;
            (function wait() {
              var s = sessions[at];
              if (s && !s.loading) { resolve(s); return; }
              if (++tries > 120) { resolve(null); return; }
              setTimeout(wait, 250);
            })();
          });
        }).then(function (s) {
          var view = s && ensureChat(s);
          if (!view || !view.switchQuietly) return { why: 'it could not be opened' };
          return view.switchQuietly(provider);
        });
      }).catch(function (err) { return { why: window.dinahHelpers.message(err, 'sentence') }; });
    };
    window.dinahChatSkills = { targets: function () {
      return Array.from(chatControllers.values()).map(function (chat) { return chat.skillTarget(); }).filter(Boolean);
    } };
    dinahSkills.subscribe(function (catalog) { chatControllers.forEach(function (chat) { chat.applySkillCatalog(catalog); }); });
    function ensureChat(s, buildReason) {
      /* A session has one chat, found by the session rather than by a key
         made from its folder: the agent may report the folder spelled
         otherwise (case, separators) than the window it was started in, and
         a second chat for the session would take its log and draw every
         update a second time. */
      if (s && s.view && Array.from(chatControllers.values()).indexOf(s.view) >= 0) return s.view;
      var item = s ? { kind: 'chat-session', workspace: s.info.cwd || adapter.workspace(), path: s.id } : { kind: 'chat', workspace: adapter.workspace() };
      var key = s ? chatKey(s.id, item.workspace) : 'chat';
      if (!chatControllers.has(key)) chatControllers.set(key, makeChat(item, key, null, buildReason));
      return chatControllers.get(key);
    }
    /* A bus sender as a heading writes it: the person's name for the person's
       bus handle (person_name.go), anyone else as the bus has them. Shared by
       every chat, so it lives outside the chat controller. */
    function speakerName(from) {
      var person = window.dinahPerson || {};
      if (!from || from !== person.handle) return from || '';
      return person.chosen || person.account || 'you';
    }
    /* A chat that sent a message is shown by its title as it is now, which the
       bus's chats give by the chat's session on the bus (bus-applets.js), so a
       renamed chat's cards follow it. A chat no longer open keeps the title it
       had when the message came. */
    function deliveredSender(d) {
      var chat = d.fromSession && window.dinahBus && window.dinahBus.chat(d.fromSession);
      if (chat) return chat.title + (chat.workspace ? ' (workspace ' + chat.workspace + ')' : '');
      return speakerName(d.from) + (d.workspace ? ' (workspace ' + d.workspace + ')' : '');
    }
    function deliveredHeading(d) {
      d = d || {};
      var from = deliveredSender(d);
      if (window.dinahDecisionAnswerCard.valid(d.answerOrigin)) return 'Answer from ' + from + ' in Decisions';
      if (d.kind === 'result') return d.from ? 'Reply from ' + from : 'Completion report from ' + productName();
      if (d.kind === 'release') return 'Release notice from ' + from;
      if (d.kind === 'verdict') return 'Verdict from ' + from;
      return 'Message from ' + from;
    }
    // A changed name, the person's or a chat's, rewrites the headings of the
    // cards already drawn.
    function redrawDeliveredHeadings() {
      Object.values(sessions).forEach(function (session) {
        if (session.closedView) [session.closedView.model, session.closedView.keptModel].forEach(function (model) {
          if (model) model.rows().forEach(function (row) { if (row.type === 'delivered' || row.type === 'sent') row.presentation = null; });
        });
      });
      document.querySelectorAll('li.delivered-row').forEach(function (li) {
        var el = li.querySelector('.delivered-heading');
        if (el && li._delivered) window.dinahHelpers.setText(el, deliveredHeading(li._delivered));
      });
    }
    document.addEventListener('dinah:person-name', redrawDeliveredHeadings);
    document.addEventListener('dinah:bus-chats', redrawDeliveredHeadings);
    var preparedChats = new WeakMap();
    var diagnosticBuilds = new WeakMap();
    function noteDiagnosticBuild(root, reason) {
      if (!diagnosticBuilds.has(root)) diagnosticBuilds.set(root, {
        reason: ['initial-visible', 'user-exposure', 'startup-work', 'bus-wake'].includes(reason) ? reason : 'unknown',
        utc: new Date().toISOString()
      });
    }
    function retainUnbuilt(s) {
      var item = s && restoredStartupItems.get(s.id);
      if (!s || s.view || s.closedView || !item) return;
      if (!s.info.cwd && item) s.info.cwd = item.workspace;
      s.startupHistoryNeeded = true;
      var draft = { text: '', attachments: [], mentions: [] };
      s.closedView = { draft: draft, draftHandle: {}, model: window.dinahChatViewModel.create({ draft: draft }),
        groups: {}, position: null, draftMedia: [], failures: [], failureDetails: [], steerRows: {}, unreportedSteers: [],
        logAttributes: [['class', 'activity run-log'], ['data-ui-scroll-ignore', ''], ['aria-live', 'polite']] };
    }
    function activatePreparedChat(win) {
      var prepared = preparedChats.get(win);
      if (!prepared) return null;
      preparedChats.delete(win);
      return makeChat(prepared.item, win.dataset.win, prepared);
    }
    function prepareClosedChat(context, item, override) {
      var s = item.kind === 'chat' ? { info: {}, closedView: closedNewChat } : sessions[item.path], retained = override || s && s.closedView;
      if (!retained) return;
      var root = document.createElement('div'); root.className = 'chat-instance';
      noteDiagnosticBuild(root, context.diagnosticReason);
      var prefix = context.key + '-view' + (++chatSerial), view = window.dinahWorkbench.mount(root, 'chat-editor', prefix);
      var log = document.createElement('ol');
      retained.logAttributes.forEach(function (attribute) { log.setAttribute(attribute[0], attribute[1]); });
      log.hidden = !!(s.startupHistoryNeeded || s.loading && !s.quiet);
      if (!s.loading) log.style.visibility = '';
      var bindings = [], groups = new Map(), groupState = retained.model.snapshot().groups;
      function fromHTML(html) { var template = document.createElement('template'); template.innerHTML = html; return template.content.firstElementChild; }
      retained.model.rows().forEach(function (record) {
        var li = record.presentation && fromHTML(record.presentation);
        if (li && record.drawings) li.querySelectorAll('[data-retained-svg]').forEach(function (placeholder) {
          placeholder.replaceWith(window.dinahDiagrams.element(record.drawings[Number(placeholder.dataset.retainedSvg)]));
        });
        if (!li) {
          li = document.createElement('li'); li.className = 'activity-row';
          var time = document.createElement('time'); time.className = 'activity-time'; li.appendChild(time);
          if (record.at) dinahRegional.stamp(time, new Date(record.at), 'clock');
          if (record.type === 'tool') {
            li.classList.add('tool-row');
            li.insertAdjacentHTML('beforeend', '<details class="tool-detail"><summary><span class="tree-toggle" aria-hidden="true"></span><span class="tool-title"></span><span class="badge"></span></summary><div class="tool-inspector"><div class="tool-inspector-head"><span class="tool-outcome"></span><button type="button" class="icon-btn msg-act tool-copy" aria-label="Copy the command and its output" title="Copy the command and its output"><span class="glyph" style="--glyph: var(--glyph-copy)" aria-hidden="true"></span></button></div><div class="tool-inspector-body"><pre class="tool-command"></pre><pre class="tool-output"></pre></div></div></details>');
          } else if (record.type === 'message' && record.role !== 'thought') {
            li.classList.add('msg-row');
            var message = window.dinahChatText.card({ you: record.role === 'you', text: record.text, label: record.label || (record.role === 'you' ? 'You' : providerName(record.provider || sessionProvider(s))) });
            message.cwd = s.info.cwd; li.appendChild(message.div); window.dinahChatText.draw(message);
            message.div.querySelector('.msg-head').insertBefore(time, message.div.querySelector('.msg-tools'));
            if (record.images && record.images.length) message.el.appendChild(window.dinahChatText.gallery(record.images.filter(function (image) { return /^image\/(png|jpeg|gif|webp|bmp)$/i.test(image.mimeType || '') && (image.data || image.url); }).map(function (image) { return { name: image.name, src: image.url || 'data:' + image.mimeType + ';base64,' + image.data }; })));
          } else if (record.type === 'thought' || record.role === 'thought') {
            li.classList.add('thought-row'); var label = document.createElement('span'); label.className = 'thought-label'; label.textContent = 'Thinking';
            var thought = document.createElement('span'); thought.className = 'thought'; thought.textContent = record.text; li.append(label, thought);
          } else if (record.type === 'plan') {
            li.classList.add('plan-row'); li.insertAdjacentHTML('beforeend', '<span><strong>Plan</strong><ol class="plan"></ol></span>');
            record.entries.forEach(function (entry) { var item = document.createElement('li'), status = entry.status === 'completed' ? 'done' : entry.status === 'in_progress' ? 'now' : ''; item.textContent = entry.content + (status ? ' (' + status + ')' : ''); li.querySelector('.plan').appendChild(item); });
          } else if (record.type === 'delivered' || record.type === 'sent') {
            var entry = record.message || {}, d = entry.delivered || {}, text = entry.text || '';
            var decision = window.dinahDecisionAnswerCard.valid(d.answerOrigin), hostResult = !decision && d.kind === 'host_result';
            li.className = 'activity-row delivered-row' + (decision ? ' decision-answer-row' : hostResult ? ' host-result-row' : '');
            var heading = record.type === 'sent' ? 'Sent to ' + (d.roomTitle || 'the team chat') : deliveredHeading(d);
            var card = decision ? window.dinahDecisionAnswerCard.create(d.answerOrigin, heading) : document.createElement('section');
            if (!decision) { card.className = 'card disclosure delivered-card' + (hostResult ? ' host-result-card' : ''); card.innerHTML = '<div class="card-head"><button type="button" class="card-toggle" aria-expanded="' + !(text.length > 1200 || text.split('\n').length > 16) + '"></button><span class="card-title delivered-heading"></span><span class="card-summary delivered-summary"></span></div><div class="card-body msg-text delivered-text"></div>'; }
            card.dataset.kind = d.kind || 'text'; card.querySelector('.delivered-heading').textContent = heading;
            if (d.status) { var badge = document.createElement('span'); badge.className = 'badge ' + ({ done: 'positive', failed: 'danger', cancelled: 'warn', timeout: 'warn' }[d.status] || ''); badge.textContent = d.status; card.querySelector('.card-title').after(badge); }
            if (!decision) { var first = text.trim().split('\n').find(function (line) { return line.trim(); }) || ''; card.querySelector('.delivered-summary').textContent = first.length > 160 ? first.slice(0, 160) + '…' : first; }
            card.querySelector('.card-head').appendChild(time); li.appendChild(card);
            if (!decision) window.dinahChatText.draw({ text: text, el: card.querySelector('.delivered-text'), cwd: s.info.cwd });
            if (d.time) dinahRegional.stamp(time, new Date(d.time), 'clock');
          } else if (record.type === 'arriving') {
            var msg = record.message || {};
            li.className = 'activity-row arriving-row' + (msg.decisionAnswer === true ? ' decision-answer-row' : msg.kind === 'host_result' ? ' host-result-row' : ''); li.dataset.arriving = String(record.messageId);
            let card = document.createElement('section'); card.className = 'card arriving-card' + (msg.kind === 'host_result' && msg.decisionAnswer !== true ? ' host-result-card' : '');
            if (msg.decisionAnswer === true) card.classList.add('decision-answer-card');
            card.innerHTML = '<div class="card-head"><span class="badge" data-state="waiting" title="Waiting to be delivered" aria-label="Waiting to be delivered">Waiting</span><span class="card-title arriving-heading"></span></div><div class="card-body msg-text arriving-text"></div>';
            card.querySelector('.arriving-heading').textContent = 'Arriving: message from ' + speakerName(msg.from) + (msg.workspace ? ' (workspace ' + msg.workspace + ')' : '') + (msg.group ? ', in the group ' + msg.group : '');
            card.querySelector('.arriving-text').textContent = msg.text || ''; li.replaceChildren(card); li._arrivingMessage = msg;
          } else if (record.type === 'arriving-more') {
            li.className = 'activity-row arriving-row arriving-more'; let words = document.createElement('p'); words.className = 'activity-muted'; words.textContent = record.count === 1 ? 'One more message is waiting.' : record.count + ' more messages are waiting.'; li.replaceChildren(words);
          } else if (record.type === 'file') {
            li.classList.add('file-row'); let words = document.createElement('span'); words.textContent = (record.subagent ? 'The subagent "' + (record.subagent.name || 'Subagent') + '" wrote ' : 'Wrote ') + record.path + ' (' + record.bytes + ' characters)'; li.appendChild(words);
          } else if (record.type === 'subagent') {
            li.classList.add('subagent-row'); li.dataset.subagent = record.update.subagentSessionId;
            drawSubagentRow(li, s, subagentOf(s, record.update.subagentSessionId) || { id: record.update.subagentSessionId, name: record.update.name, task: record.update.task, state: 'running' });
          } else if (record.type === 'turn') {
            li.classList.add('turn-row'); let words = document.createElement('span'); words.className = 'activity-muted';
            var name = providerName(sessionProvider(s)), reasons = { end_turn: name + ' finished its turn.', cancelled: 'You stopped the turn.', steered: 'You stopped the step to steer ' + name + '.', max_tokens: name + ' stopped at its output limit.', max_turn_requests: name + ' stopped at its limit of steps for one turn.', refusal: name + ' declined to go on.' };
            words.textContent = record.error ? 'The turn ended with an error: ' + record.error : reasons[record.stopReason] || 'The turn ended (' + record.stopReason + ').'; li.appendChild(words);
            var meta = []; if (record.seconds != null) meta.push(duration(record.seconds));
            if (record.usage) meta.push(record.usage.used > record.usage.size ? 'context over its length' : 'context ' + contentPct(record.usage) + '% full');
            if (record.cost) meta.push(money(record.cost));
            if (meta.length) { var detail = document.createElement('span'); detail.className = 'turn-meta'; detail.textContent = meta.join(' · '); li.appendChild(detail); }
            if (!record.error && record.stopReason === 'max_turn_requests') { var button = document.createElement('button'); button.type = 'button'; button.className = 'btn btn-sm turn-continue'; button.textContent = 'Continue'; button.title = 'Ask ' + name + ' to keep going from where it stopped'; li.appendChild(button); }
          } else {
            li.className = record.type === 'provider-note' ? 'activity-row turn-row' : record.type === 'opening-note' ? 'activity-row turn-row opening-note' : 'activity-row turn-row status-row' + (record.kind === 'warning' ? ' status-warning' : '');
            let text = document.createElement('span'); text.className = 'activity-muted'; text.textContent = record.text || ''; li.appendChild(text);
          }
        }
        if (record.needsDraw) {
          var el = li.querySelector('.msg-text, .thought, .decision-answer-body');
          if (record.textPage) window.dinahBoundedText.restore(el, record.textPage);
          if (record.role === 'thought') window.dinahBoundedText.draw(el, record.text || '', function (text) { el.textContent = text; });
          else if (record.role !== 'decision-answer') {
            window.dinahChatText.draw({ el: el, text: record.text || '', done: record.done, kept: record.kept,
              foot: li.querySelector('.msg-foot'), cwd: s.info.cwd });
            if (record.images && record.images.length) {
              var prior = el.querySelector('.sent-images'); if (prior) prior.remove();
              el.appendChild(window.dinahChatText.gallery(record.images.filter(function (image) { return /^image\/(png|jpeg|gif|webp|bmp)$/i.test(image.mimeType || '') && (image.data || image.url); })
                .map(function (image) { return { name: image.name, src: image.url || 'data:' + image.mimeType + ';base64,' + image.data }; })));
            }
          }
        }
        li.dataset.retainedRow = record.id;
        if (record.foundationSeq) li.dataset.foundationSeq = record.foundationSeq;
        if (record.foundationPicturePart) li.dataset.foundationPicturePart = 'true';
        if (record.stamped || record.at) { var stamp = li.querySelector('.activity-time'); if (stamp) dinahRegional.stamp(stamp, record.at || '', 'clock'); }
        window.dinahChatViewMedia.prepare(li, record.backings);
        if (record.steerState) li.dataset.steer = record.steerState;
        if (record.steerId) li.dataset.steerId = record.steerId;
        if (record.type === 'tool') {
          li._tool = { text: record.text, name: record.title, status: record.status, kind: record.toolKind, command: record.command };
          li.querySelector('.tool-output').innerHTML = window.dinahTerminalText.html(record.text || '');
        }
        if (record.group) {
          var group = groups.get(record.group);
          if (!group) {
            var saved = groupState[record.group];
            group = saved && fromHTML(saved.html);
            if (!group) { group = document.createElement('li'); group.className = 'activity-row tool-group work-group'; group.innerHTML = '<div class="card disclosure tool-group-body"><div class="card-head"><button type="button" class="card-toggle" aria-expanded="false" aria-label="Show work"></button><span class="card-title work-title">Worked</span><span class="tool-group-words"></span><span class="card-summary tool-group-now"></span><time class="activity-time"></time></div><ol class="card-body tool-group-list"></ol></div>'; }
            group.dataset.retainedGroup = record.group; groups.set(record.group, group); log.appendChild(group);
          }
          group.querySelector('.tool-group-list').appendChild(li);
        } else log.appendChild(li);
        bindings.push({ record: record, li: li });
      });
      view.id('logs').appendChild(log); view.id('log-empty').hidden = !!log.children.length;
      var draft = retained.draft || retained.model.draft(), box = view.id('prompt'); box.value = draft.text || '';
      window.dinahChatSkillForm.prepare(function (id) { return view.id(id); }, prefix, draft.skillForm);
      window.dinahComposer.attachments({ host: view.id('attachments'), get: function () { return draft.attachments; } }).draw();
      window.dinahChatViewMedia.prepare(view.id('attachments'), retained.draftMedia);
      var host = context.window.querySelector('.dinah-applet');
      if (!host) throw new Error('The chat window has no applet surface.');
      var pending = host.querySelector('[data-applet-loading]'); if (pending && !s.startupHistoryNeeded) pending.remove();
      host.appendChild(root);
      var stage = { root: root, prefix: prefix, view: view, log: log, bindings: bindings, groups: groups, groupState: groupState, retained: retained, item: item };
      preparedChats.set(context.window, stage);
      if (retained.keptModel && s.loading) {
        var target = context.window.cloneNode(false), surface = document.createElement('div'); surface.className = 'dinah-applet'; target.appendChild(surface);
        prepareClosedChat({ key: context.key, window: target }, item, Object.assign({}, retained, { model: retained.keptModel, keptModel: null }));
        stage.kept = preparedChats.get(target); preparedChats.delete(target);
        view.id('logs').insertBefore(stage.kept.log, log); log.hidden = true; stage.kept.log.hidden = false;
        window.dinahChatViewMedia.detach(stage.kept.root); stage.kept.root.remove(); stage.kept.root = null; stage.kept.view = null;
      }
    }
    function makeChat(item, initialKey, prepared, buildReason) {
      var root = prepared ? prepared.root : document.createElement('div');
      noteDiagnosticBuild(root, buildReason);
      root.className = 'chat-instance';
      if (!prepared) document.getElementById('applet-storage').appendChild(root);
      var viewPrefix = prepared ? prepared.prefix : initialKey + '-view' + (++chatSerial);
      var view = prepared ? prepared.view : window.dinahWorkbench.mount(root, 'chat-editor', viewPrefix);
      if (prepared && item.kind === 'chat-session') { var restored = S(item.path); restored.log = prepared.log; restored.closedView = null; restored.retainedHistory = true; }
      else if (prepared) closedNewChat = null;
      var $ = function (id) { return view.id(id) || document.getElementById(id); };
      /* The composer's toolbar folds. It is marked
         here, in this chat's copy, because PUDL sets a folding toolbar up when
         it first enters the page, which a copy of the chat-editor template does
         when it is mounted. */
      view.query('.composer-toolbar').setAttribute('data-toolbar-fold', '');
      var composerLayout = window.dinahComposer.layout($('composer'));
      var active = item.kind === 'chat-session' ? item.path : null;
      var draftHandle = prepared && prepared.retained.draftHandle || {};
      var reopenPosition = prepared && prepared.retained.position;
      var workspace = item.workspace || '', key = initialKey, creating = null, switchingProvider = false;
      var chosenProvider = prepared && prepared.retained.provider || defaultProvider;
      function chatProvider() { return active ? sessionProvider(S(active)) : chosenProvider; }
      function agentName() { return providerName(chatProvider()); }
      function chatPins() { return chatProvider() === defaultProvider ? pinned : providerPins[chatProvider()] || []; }
      var listeners = [], deleted = false, cancelSwitchDialog = null, localSwitch = null, switchEpoch = 0, closingPosition = null;
      /* Last Read sits in the chat's top bar beside its team's controls
         (teams.js), not in a row of its own above the transcript. It keeps
         its place, and is disabled while there is nowhere to go back to. */
      var lastRead = document.createElement('button');
      lastRead.type = 'button'; lastRead.className = 'btn btn-sm chat-last-read'; window.dinahHelpers.toolbarLabel(lastRead, 'history', 'Last Read'); lastRead.title = 'Go to where you stopped reading'; lastRead.disabled = true;
      var teamPanel = window.dinahTeams.mount({ root: root, keepPlace: keepChatPlace, lastRead: lastRead,
        title: function () { return active ? title(sessions[active]) : 'New Chat'; },
        openChat: function (id) { return openSession(id); },
        changed: function () { if (window.pudlCommands) window.pudlCommands.changed(); }
      });
      var on = function (name, fn) {
        var stop = hostOn(name, function (data) {
          if (deleted || (data && data.sessionId && data.sessionId !== active)) return;
          fn(data);
        });
        listeners.push(stop);
        return stop;
      };
      function providerSwitchRow(s, text) {
        var li = row(s, 'turn-row');
        var words = document.createElement('span'); words.className = 'activity-muted';
        li._providerNote = text || '';
        window.dinahBoundedText.draw(words, text || '', function (value) { words.textContent = value; });
        li.appendChild(words);
      }
      function prependContinuation(history, record) {
        var s = record || active && sessions[active];
        if (!s) return;
        history.forEach(function (entry) {
          var restored = null;
          // A history imported before 18 November 2026 ends with a line saying
          // the chat moved here from another computer, which Paul asked to go.
          if (entry.role === 'provider_switch' && entry.kind === 'moved') return;
          if (entry.role === 'provider_switch') providerSwitchRow(s, entry.text);
          else if (entry.role === 'user' || entry.role === 'you') restored = message(s, 'you', entry.text, 'You');
          else if (entry.role === 'assistant' || entry.role === 'agent') restored = message(s, 'agent', entry.text, providerName(entry.provider));
          else if (entry.role === 'delivered') restored = deliveredCard(s, entry);
          else if (entry.role === 'sent') restored = teamSentCard(s, entry);
          else providerSwitchRow(s, entry.text);
          if (restored) dirty.add(restored);
          s.current = null;
        });
      }
      /* Waiting out a turn the person stopped from the confirmation: the
         wait ends with the turn or, at thirty seconds, with the wait itself,
         and the engine says whichever it then is. */
      function waitTurnEnd(id) {
        return new Promise(function (resolve) {
          // The drainer can replay a queued event while the handler registers,
          // so the release is taken only ever once, and only if it came back.
          var off = null, timer = null, done = false;
          function finish() { if (done) return; done = true; if (timer) clearTimeout(timer); if (typeof off === 'function') off(); resolve(); }
          off = on('agent:turn', function (t) { if (t.sessionId === id) finish(); });
          timer = setTimeout(finish, 30000);
        });
      }
      // Closing a confirmation ends ownership of its outstanding facts request.
      function confirmSwitchFacts(load, initial) {
        return new Promise(function (resolve) {
          var dlg = document.createElement('dialog'); dlg.className = 'dialog switch-confirm';
          var form = document.createElement('form'); form.method = 'dialog';
          var title = document.createElement('h2'); title.className = 'dialog-title';
          title.textContent = initial && initial.title || 'Continue this chat?';
          var body = document.createElement('div'); body.className = 'dialog-body vstack gap-3';
          var actions = document.createElement('div'); actions.className = 'dialog-actions';
          var cancel = document.createElement('button'); cancel.type = 'button'; cancel.className = 'btn'; cancel.textContent = 'Cancel';
          var go = document.createElement('button'); go.type = 'submit'; go.className = 'btn btn-primary'; go.textContent = 'Continue'; go.disabled = true;
          var done = false, current = null, decision = 'continue';
          function finish(answer) {
            if (done) return;
            done = true;
            if (cancelSwitchDialog === closeDialog) cancelSwitchDialog = null;
            if (dlg.open) dlg.close();
            dlg.remove();
            resolve({ answer: answer, preview: current });
          }
          function closeDialog() { finish('cancel'); }
          cancelSwitchDialog = closeDialog;
          cancel.addEventListener('click', closeDialog);
          dlg.addEventListener('cancel', function (event) { event.preventDefault(); closeDialog(); });
          dlg.addEventListener('close', closeDialog);
          form.addEventListener('submit', function (event) { event.preventDefault(); if (!go.disabled && current) finish(decision); });
          function para(words, cls) { var p = document.createElement('p'); p.className = cls || 'form-help'; p.textContent = words; body.appendChild(p); return p; }
          if (!app().FoundationChat) para('The conversation continues as a new chat, with older messages summarised when needed and recent turns carried in full. This chat stays linked to it.');
          var loading = para('Checking what will change…', 'form-help switch-facts-loading'); loading.setAttribute('role', 'status');
          actions.append(cancel, go); form.append(title, body, actions); dlg.appendChild(form);
          document.body.appendChild(dlg); dlg.showModal();
          Promise.resolve().then(function () { if (!done && !deleted) return typeof load === 'function' ? load() : load; }).then(function (preview) {
            if (done || deleted) return;
            current = preview;
            var facts = preview.facts || {}, h = facts.handoff, running = facts.running || {};
            var provider = facts.kind !== 'workspace', to = facts.to || {}, from = facts.from || {};
            var toName = provider ? to.providerName : (to.workspaceName || to.workspace);
            if (toName) title.textContent = provider ? 'Continue with ' + toName + '?' : 'Continue in ' + toName + '?';
            body.replaceChildren();
            if (app().FoundationChat && provider) {
              para('This chat continues with ' + (toName || initial && initial.providerName || 'the chosen provider') + (to.model ? ' (' + to.model + ')' : '') + '. Its saved history, window and identity stay in place.');
              para((toName || initial && initial.providerName || 'The chosen provider') + ' receives a file containing this chat’s captured history, plus a short brief.');
            } else {
            if (!provider) para('The chat continues as a new chat in ' + toName + '; its files, skills and applet actions are that workspace’s, and this one stays where it is, linked to it.');
            else para('The chat continues as a new chat with ' + (toName || initial && initial.providerName || 'the chosen provider') + (to.model ? ' (' + to.model + ')' : '') + ', and this one stays as it is, linked to it.');
            if (!h) para('The new chat carries the conversation, summarising older messages when needed and keeping recent turns in full. The handoff is prepared after you continue.');
            else if (!h.messages) para('The new chat starts with no earlier conversation.');
            else if (h.summarised) para('The new chat starts from ' + (h.judged ? 'a summary the judge wrote' : 'a summary the rule wrote') + ' of ' + num(h.summarised) + ' earlier messages, plus the ' + num(h.whole) + ' recent in full (' + num(h.chars) + ' characters against the ' + num(h.budget) + ' the handoff may take).');
            else para('The new chat starts from the whole conversation in full: ' + num(h.messages) + ' messages (' + num(h.chars) + ' characters against the ' + num(h.budget) + ' budget).');
            }
            if (facts.notCarried && facts.notCarried.length) {
              para(provider ? 'These stay with ' + (from.providerName || 'the current provider') + ':' : 'Settings that grant authority do not carry over and are set again there if wanted:');
              var list = document.createElement('ul'); list.className = 'form-help';
              facts.notCarried.forEach(function (option) { var li = document.createElement('li'); li.textContent = provider ? option.name + ': ' + option.value : option.name + ' (' + option.value + ')'; list.appendChild(li); });
              body.appendChild(list);
            }
            (preview.warnings || []).forEach(function (warning) { para('⚠ ' + warning, 'form-help switch-warning'); });
            if (preview.blocked) para(preview.blocked, 'form-help switch-blocked');
            decision = preview.blocked && running.turn && running.canStop ? 'stop' : 'continue';
            go.textContent = decision === 'stop' ? 'Stop the Turn and Continue' : 'Continue';
            go.disabled = decision !== 'stop' && (!preview.revision || !!preview.blocked);
          }, function (error) {
            if (done || deleted) return;
            body.replaceChildren(); para(String(error), 'form-help switch-facts-error');
          });
        });
      }
      function paintSwitchPreparation(before, kind, target) {
        localSwitch = { sessionId: before.id, kind: kind, to: target, stage: 'preparing', label: 'Preparing the conversation…' };
        drawSwitchState(before);
        // The second callback permits a progress frame to paint before the RPC.
        return new Promise(function (resolve) { requestAnimationFrame(function () { requestAnimationFrame(resolve); }); });
      }
      /* Recovering a chat that could not reopen continues its saved history in a new chat, with the provider
         and model the person chooses here; the next step reviews what moves, and nothing is sent until then.
         The list of agents is read again as the dialog opens, since a chat recovered at startup can come
         before Settings has looked for them; the dialog says whether it is still looking, found no agent
         ready, or could not look, and Review Recovery says why it cannot go on. The chat's own provider is
         chosen at the start only when it is ready; no other is chosen for the person. */
      var recoverySerial = 0;
      function chooseRecoveryDestination(provider, chat) {
        return new Promise(function (resolve) {
          var uid = 'recovery-' + (++recoverySerial);
          function el(tag, cls, text) { var n = document.createElement(tag); if (cls) n.className = cls; if (text != null) n.textContent = text; return n; }
          var dlg = el('dialog', 'dialog recovery-dialog'), form = el('form'); form.method = 'dialog';
          var heading = el('h2', 'dialog-title', 'Recover ' + (chat ? title(chat) : 'This Chat')); heading.id = uid + '-title';
          dlg.setAttribute('aria-labelledby', heading.id);
          var body = el('div', 'dialog-body');
          /* Several chats can share a title, so the chat is also known by its workspace, its provider and
             when it was started, as far as they are known. It is drawn again once the agents are listed,
             since a provider's name comes from that list. */
          var identity = el('p', 'recovery-chat');
          function drawIdentity() {
            var info = chat && chat.info || {}, own = sessionProvider(chat);
            var where = [info.cwd ? workspaceLabel(info.cwd) : '', own ? providerName(own) : '', chat && chat.recoveryStarted ? 'started ' + dinahRegional.format(new Date(chat.recoveryStarted), 'dateTime') : ''].filter(Boolean).join(' · ');
            identity.replaceChildren(el('strong', null, chat ? title(chat) : 'This chat'), document.createTextNode(where ? ' · ' + where : ''));
          }
          drawIdentity();
          var intro = el('p', 'form-help recovery-intro',(chat ? title(chat) : 'This chat') + ' could not be reopened. Its saved history continues in a new chat, using the provider and model you choose. The new chat takes this chat\'s place for any messages waiting for it; chats it shares a group with stay as they are. You review the change next, and nothing is sent before you confirm it.');
          var providerGroup = el('div', 'form-group'), providerLabel = el('label', 'form-label', 'Provider'), providerWrap = el('span', 'form-select-wrap');
          var providerSelect = el('select', 'form-select'); providerSelect.id = uid + '-provider'; providerLabel.htmlFor = providerSelect.id;
          var providerHelp = el('p', 'form-help'); providerHelp.id = uid + '-provider-help'; providerHelp.setAttribute('role', 'status');
          providerSelect.setAttribute('aria-describedby', providerHelp.id);
          providerWrap.appendChild(providerSelect); providerGroup.append(providerLabel, providerWrap, providerHelp);
          var modelGroup = el('div', 'form-group'), modelLabel = el('label', 'form-label', 'Model'), modelWrap = el('span', 'form-select-wrap');
          var modelSelect = el('select', 'form-select'); modelSelect.id = uid + '-model'; modelLabel.htmlFor = modelSelect.id;
          var modelHelp = el('p', 'form-help'); modelHelp.id = uid + '-model-help'; modelHelp.setAttribute('role', 'status');
          modelSelect.setAttribute('aria-describedby', modelHelp.id);
          modelWrap.appendChild(modelSelect); modelGroup.append(modelLabel, modelWrap, modelHelp);
          var problem = el('div', 'notice'); problem.hidden = true;
          var problemTitle = el('p', 'notice-title'), problemText = el('p', 'notice-body'), problemActions = el('div', 'notice-actions'), problemContent = el('div', 'notice-content');
          var retry = el('button', 'btn btn-sm', 'Look Again'); retry.type = 'button';
          problemActions.appendChild(retry); problemContent.append(problemTitle, problemText, problemActions); problem.appendChild(problemContent);
          body.append(identity, intro, providerGroup, modelGroup, problem);
          var actions = el('div', 'dialog-actions'), why = el('p', 'form-help recovery-why'); why.id = uid + '-why';
          var cancel = el('button', 'btn', 'Cancel'); cancel.type = 'button';
          var next = el('button', 'btn btn-primary', 'Review Recovery'); next.type = 'submit'; next.setAttribute('aria-describedby', why.id);
          actions.append(why, cancel, next);
          form.append(heading, body, actions); dlg.appendChild(form); document.body.appendChild(dlg);
          var listing = 0, modelling = 0, done = false, ready = [];
          function finish(value) { if (done) return; done = true; dlg.close(); dlg.remove(); resolve(value); }
          function settle(reason) { next.disabled = !!reason; why.textContent = reason || ''; why.hidden = !reason; }
          function showProblem(kind, heading, text) { problem.className = 'notice ' + kind; problemTitle.textContent = heading; problemText.textContent = text; problem.hidden = false; }
          function placeholder(select, words) { select.replaceChildren(new Option(words, '')); select.disabled = true; }
          async function listProviders() {
            var mine = ++listing; ++modelling;
            problem.hidden = true; dlg.setAttribute('aria-busy', 'true');
            placeholder(providerSelect, 'Looking for agents…'); placeholder(modelSelect, 'Choose a provider first');
            providerHelp.textContent = 'Looking for the agents installed on this computer.'; modelHelp.textContent = '';
            settle('Wait while the agents are listed.');
            var list;
            try { list = app().AgentProviders ? await app().AgentProviders() : providers; }
            catch (error) {
              if (done || mine !== listing) return;
              dlg.removeAttribute('aria-busy');
              placeholder(providerSelect, 'No agents listed');
              providerHelp.textContent = '';
              showProblem('danger', 'The Agents Could Not Be Listed', window.dinahHelpers.message(error, 'sentence') + ' Press Look Again to try once more.');
              settle('The agents could not be listed.');
              return;
            }
            if (done || mine !== listing) return;
            dlg.removeAttribute('aria-busy');
            if (Array.isArray(list) && list.length) { providers = list; refreshSkillGroups(); drawIdentity(); }
            // A chat whose provider is not known offers the agents as they are, with no entry for it.
            var choices = provider ? providerChoices(provider) : providers.map(function (p) { return { id: p.id, name: p.name || providerName(p.id), problem: p.installed ? '' : p.statusWords || 'Not Ready' }; });
            ready = choices.filter(function (p) { return !p.problem; });
            providerSelect.replaceChildren();
            if (!ready.length) {
              placeholder(providerSelect, 'No agent is ready');
              providerHelp.textContent = '';
              var notReady = choices.filter(function (p) { return p.problem; }).map(function (p) { return p.name + ': ' + p.problem; });
              showProblem('warn', 'No Agent Is Ready', (notReady.length ? notReady.join('. ') + '. ' : 'No agents were found. ') + 'Set one up under Settings, Agents, then press Look Again.');
              settle('No agent is ready to continue this chat.');
              return;
            }
            var own = ready.some(function (p) { return p.id === provider; });
            if (!own) providerSelect.add(new Option('Choose a provider', ''));
            choices.forEach(function (p) {
              var option = new Option(p.name + (p.problem ? ' (' + p.problem + ')' : ''), p.id);
              option.disabled = !!p.problem; providerSelect.add(option);
            });
            providerSelect.value = own ? provider : '';
            providerSelect.disabled = false;
            providerHelp.textContent = own ? 'This chat\'s own provider. Choose another to continue with it instead.'
              : provider ? providerName(provider) + ', this chat\'s provider, is not ready. Choose the provider the new chat uses.'
              : 'Choose the provider the new chat uses.';
            if (!dlg.contains(document.activeElement) || document.activeElement === dlg || document.activeElement === cancel) providerSelect.focus();
            listModels();
          }
          async function listModels() {
            var mine = ++modelling, id = providerSelect.value;
            if (!id) { placeholder(modelSelect, 'Choose a provider first'); modelHelp.textContent = ''; settle('Choose the provider the new chat uses.'); return; }
            placeholder(modelSelect, 'Listing models…'); modelHelp.textContent = 'Listing the models ' + providerName(id) + ' offers.';
            settle('Wait while the models are listed.');
            var failed = false;
            // A catalog cached empty is read again: it may have been cached before the provider was listed.
            try { if (!(providerCatalogs[id] || []).length && adapter.readProviderPreferences) await adapter.readProviderPreferences(id); } catch (_) { failed = true; }
            if (done || mine !== modelling) return;
            modelSelect.replaceChildren(new Option('The provider\'s configured default', ''));
            var model = byCat(providerCatalogs[id] || (id === defaultProvider ? catalog : []) || [], 'model');
            if (model) optValues(model).forEach(function (v) { modelSelect.add(new Option(v.name || v.value, v.value)); });
            modelSelect.disabled = false;
            modelHelp.textContent = failed ? 'The models ' + providerName(id) + ' offers could not be listed, so the new chat can use its configured default.'
              : model ? '' : providerName(id) + ' lists no models here, so the new chat uses its configured default.';
            settle('');
          }
          cancel.addEventListener('click', function () { finish(null); });
          dlg.addEventListener('cancel', function (event) { event.preventDefault(); finish(null); });
          retry.addEventListener('click', listProviders);
          providerSelect.addEventListener('change', listModels);
          form.addEventListener('submit', function (event) {
            event.preventDefault();
            if (!next.disabled && providerSelect.value) finish({ provider: providerSelect.value, model: modelSelect.value });
          });
          // Focus waits on Cancel while the agents are listed, then moves to Provider.
          dlg.showModal(); cancel.focus(); listProviders();
        });
      }
      /* The assistant switches a chat by the chat's own switch, with no
         dialog to answer: what the dialog would have refused is refused
         here with its reason, kept in quietWhy, and nothing is asked
         (assistant.js). */
      var quietWhy = '';
      function switchQuietly(provider) {
        var before = active && sessions[active];
        if (!before) return Promise.resolve({ why: 'it is not open' });
        if (before.working || before.loading || (before.queued || []).length) return Promise.resolve({ why: 'it is working' });
        if (provider === chatProvider()) return Promise.resolve({ why: 'it already uses that provider' });
        if (switchingProvider) return Promise.resolve({ why: 'it is being switched already' });
        quietWhy = '';
        return switchProvider(provider, false, true).then(function () {
          return active && (active !== before.id || app().FoundationChat && sessionProvider(before) === provider) ? { why: '', id: active } : { why: quietWhy || 'it could not be switched' };
        });
      }
      async function switchProvider(provider, recovery, quiet) {
        var before = active && sessions[active];
        var foundationRetry = !!(app().FoundationChat && recovery);
        recovery = !app().FoundationChat && !!(recovery || (before && before.failed));
        if (!before || switchingProvider || before.working || before.loading || (before.queued || []).length || (provider === chatProvider() && !recovery && !foundationRetry)) { renderComposerOptions(); return; }
        switchingProvider = true; var epoch = ++switchEpoch; renderComposerOptions(); typed();
        try {
          var recoveryModel = '';
          if (recovery && app().RecoverSessionModel) {
            var destination = await chooseRecoveryDestination(provider, before);
            if (!destination || deleted || epoch !== switchEpoch || active !== before.id) return;
            provider = destination.provider; recoveryModel = destination.model;
          }
          var review;
          if (quiet) {
            var facts = await app().PreviewSessionContinuation(before.id, provider);
            if (deleted || epoch !== switchEpoch || active !== before.id) return;
            if (!facts || facts.blocked || !facts.revision) { quietWhy = (facts && facts.blocked) || 'it cannot be switched now'; return; }
            review = { answer: 'continue', preview: facts };
          } else review = await confirmSwitchFacts(function () {
            if (recovery && app().PreviewSessionRecoveryModel) return app().PreviewSessionRecoveryModel(before.id, provider, recoveryModel);
            return recovery ? app().PreviewSessionRecovery(before.id, provider) : app().PreviewSessionContinuation(before.id, provider);
          }, { title: recovery ? 'Continue from Saved History?' : 'Continue with ' + providerName(provider) + '?', providerName: providerName(provider) });
          if (review.answer === 'cancel' || deleted || epoch !== switchEpoch || active !== before.id) return;
          var preview = review.preview;
          if (review.answer === 'stop') {
            await app().Cancel(before.id);
            await waitTurnEnd(before.id);
            if (deleted || epoch !== switchEpoch || active !== before.id) return;
            review = await confirmSwitchFacts(function () { return app().PreviewSessionContinuation(before.id, provider); }, { title: 'Continue with ' + providerName(provider) + '?' });
            if (review.answer !== 'continue' || deleted || epoch !== switchEpoch || active !== before.id) return;
            preview = review.preview;
          }
          await paintSwitchPreparation(before, 'provider', provider);
          if (deleted || epoch !== switchEpoch || active !== before.id) return;
          var result = await (recovery ? app().RecoverSessionModel ? app().RecoverSessionModel(before.id, provider, preview.revision, recoveryModel) : app().RecoverSession(before.id, provider, preview.revision) : app().ContinueSessionWithProvider(before.id, provider, preview.revision));
          if (deleted || epoch !== switchEpoch || active !== before.id) return;
          await applyContinuation(before, {
            result: result,
            provider: provider,
            recovery: recovery,
            note: recovery ? 'Continued from saved history with ' + providerName(provider) + '.' : 'Switched from ' + providerName(sessionProvider(before)) + ' to ' + providerName(provider) + '.'
          });
        } catch (error) {
          if (!deleted && epoch === switchEpoch && active === before.id) {
            localSwitch = { sessionId: before.id, kind: 'provider', to: provider, failed: String(error) };
            // A quiet switch gives its failure to whoever asked for it.
            drawSwitchState(before); if (quiet) quietWhy = window.dinahHelpers.message(error, 'sentence'); else fail(error);
          }
        }
        finally {
          if (localSwitch && !localSwitch.failed) localSwitch = null;
          switchingProvider = false;
          if (!deleted) { drawSwitchState(active && sessions[active]); renderComposerOptions(); typed(); }
        }
      }
      /* A continuation's answer is applied the same way for both kinds of
         switch: the old chat links to the new and stays as it was; the window
         in place takes the new chat. */
      async function applyContinuation(before, move) {
          var result = move.result, provider = move.provider;
          if (result.session && result.session.sessionId === before.id) {
            if (app().FoundationChat) {
              if (before.foundationTimes) before.foundationTimes.clear();
              before.foundationTerminalKey = null;
              before.foundationAttachment = null;
              var currentAttachment = await app().FoundationChat(before.id);
              if (!deleted && active === before.id && before.view === controller) before.foundationAttachment = currentAttachment.activeSessionId || null;
            }
            applySessionInfo(before, result.session);
            chosenProvider = before.info.provider || provider;
            before.saved = false; before.failed = ''; before.loading = false;
            if (move.note) providerSwitchRow(before, move.note);
            controller.refresh(); loadSkills(); refreshSessions();
            return;
          }
          if (move.workspace) workspace = move.workspace;
          var info = result.session, next = S(info.sessionId), oldKey = key;
          // Early provider events can create a view before the RPC returns.
          // Transfer its pending rendering and unsubscribe it before this
          // controller takes ownership of the continued session.
          if (next.view && next.view !== controller) {
            chatControllers.forEach(function (c, k) { if (c === next.view) chatControllers.delete(k); });
            next.view.transferRendering(controller);
            next.view.dispose();
          }
          var earlyRows = Array.from(next.log.childNodes);
          next.info = Object.assign({}, next.info, info);
          next.log.replaceChildren();
          while (before.log.firstChild) next.log.appendChild(before.log.firstChild);
          [dirty, dirtyTools, dirtyPlans].forEach(function (set) { set.forEach(function (entry) { if (entry.s === before) entry.s = next; }); });
          dirtyGroups.forEach(function (group) { if (group._session === before) group._session = next; });
          scheduleDraw();
          before.view = null;
          before.info.continuedBy = next.id;
          active = next.id; chosenProvider = info.provider || provider; pending = {};
          item = { kind: 'chat-session', workspace: workspace, path: next.id };
          key = chatKey(next.id, workspace);
          chatControllers.delete(oldKey); chatControllers.set(key, controller); next.view = controller;
          if (root.closest('[data-win]')) window.dinahWorkbench.rekey(oldKey, item);
          $('logs').replaceChildren(next.log); next.log.hidden = false;
          if (move.note) providerSwitchRow(next, move.note);
          earlyRows.forEach(function (row) { next.log.appendChild(row); });
          selectChat(next.id); controller.refresh(); loadSkills();
          refreshSessions();
      }
      /* The engine opened this chat's newest continuation in place of the
         session the window was opened for (a chat recovered or switched has
         a new provider session). The window follows it under the new key, as
         a switch does, so it keeps its place, size, dock and stack order
         (workbench.rekey); it is not closed and opened again.

         When the continuation already has a window of its own, PUDL cannot
         give this window that key. That window is the chat's: it is brought
         forward and this one closes, and nothing of either is disposed or
         moved first, so neither is left half-built.

         A window that follows a continuation shows the continuation's own
         saved copy and events, read as a window opened for it reads them
         (restoreChat, under the same condition as init). */
      /* The continuation has a window of its own, so this one gives way:
         its pinned button becomes the continuation's, that window is opened
         or brought forward, and this one closes. */
      function handOverTo(mine, target, next) {
        if (window.dinahTaskbarPins && window.dinahTaskbarPins.move) window.dinahTaskbarPins.move(mine, target);
        Promise.resolve().then(function () { return window.dinahWorkbench.open({ kind: 'chat-session', workspace: workspace, path: next.id }); })
          .catch(function () { /* The window that could not be opened says so itself. */ })
          .then(function () { window.pudlWindows.close(mine); });
      }
      function follow(next) {
        var target = chatKey(next.id, workspace), own = root.closest('[data-win]');
        /* The window's key is what PUDL has for it. This controller's own
           record of it can differ (a key worked out again from another
           spelling of the folder), and PUDL renames and closes a window only
           by the key it has. */
        if (own && own.dataset.win && own.dataset.win !== key) { chatControllers.delete(key); key = own.dataset.win; chatControllers.set(key, controller); }
        /* The continuation's window may be open, or be one the layout is
           still opening at the start, which PUDL does not list as open yet
           and will not give this window's key up for either. Both are known
           by the window's markup, which the workbench makes for every window
           of the layout before any opens. Asking only for an open window
           left this one half-followed at a start: its log emptied, and the
           rename refused (Paul, 12 November 2026). */
        if (own && target !== key && (window.pudlWindows.state().open.includes(target) || window.dinahWorkbench.known(target))) {
          handOverTo(key, target, next);
          return;
        }
        if (next.view && next.view !== controller) {
          chatControllers.forEach(function (c, k) { if (c === next.view) chatControllers.delete(k); });
          next.view.transferRendering(controller);
          next.view.dispose();
        }
        var before = active && sessions[active], old = key;
        if (before && before !== next) before.view = null;
        active = next.id;
        item = { kind: 'chat-session', workspace: workspace, path: next.id };
        key = chatKey(next.id, workspace);
        chatControllers.delete(old); chatControllers.set(key, controller); next.view = controller;
        $('logs').replaceChildren();
        if (own) {
          try { window.dinahWorkbench.rekey(old, item); }
          catch (err) {
            // The key is another window's after all: that window is the chat's.
            chatControllers.delete(key); chatControllers.set(old, controller); next.view = null;
            key = old;
            handOverTo(old, target, next);
            return;
          }
        }
        selectChat(next.id); controller.refresh(); loadSkills();
        refreshSessions();
        if (!next.info.open || (app().ReadChatDisplay && !next.loading) || (!next.saved && !next.loading && !next.log.firstChild)) Promise.resolve().then(function () { return restoreChat(next); }).catch(function () {});
      }
      /* Continue in Another Workspace (docs/plans/chat-workspaces-and-
         switching.md, item 2): a new chat with the same provider in the chosen
         workspace, carrying the summary and the recent turns; this one stays
         as it was, linked. It is not an edit of the old chat's folder. */
      function continueInWorkspace() {
        var s = active && sessions[active];
        if (!s || switchingProvider || !app().PreviewSessionWorkspaceMove) return;
        return Promise.resolve().then(function () { return app().State(); }).then(function (state) {
          var records = (state && state.workspaceRecords) || [];
          var home = s.info.cwd || workspace;
          var choices = records.filter(function (r) { return (r.executionPath || '') !== home; });
          if (!choices.length) { toast('There is one workspace.', 'warn'); return; }
          return askWorkspaceChoice(choices, home, {
            title: 'Continue in Another Workspace', yes: 'Continue', selectId: 'continue-workspace-select',
            help: 'The chat continues as a new chat in the chosen workspace, carrying a summary and the recent turns. This chat stays as it is, linked to the new one.'
          }).then(function (record) {
            if (!record) return;
            return moveToWorkspace(s.id, record);
          });
        }).catch(fail);
      }
      async function moveToWorkspace(id, record) {
        if (switchingProvider) return;
        switchingProvider = true; var epoch = ++switchEpoch; renderComposerOptions(); typed();
        try {
          var folder = record.executionPath;
          var before = sessions[id];
          var review = await confirmSwitchFacts(function () { return app().PreviewSessionWorkspaceMove(id, folder); }, { title: 'Continue in ' + (record.name || folder) + '?' });
          if (review.answer === 'cancel' || deleted || epoch !== switchEpoch || active !== id) return;
          if (review.answer === 'stop') {
            await app().Cancel(id);
            await waitTurnEnd(id);
            if (deleted || epoch !== switchEpoch || active !== id) return;
            review = await confirmSwitchFacts(function () { return app().PreviewSessionWorkspaceMove(id, folder); }, { title: 'Continue in ' + (record.name || folder) + '?' });
            if (review.answer !== 'continue' || deleted || epoch !== switchEpoch || active !== id) return;
          }
          var preview = review.preview;
          await paintSwitchPreparation(before, 'workspace', folder);
          if (deleted || epoch !== switchEpoch || active !== id) return;
          var result = await app().ContinueSessionInWorkspace(id, folder, preview.revision);
          if (deleted || epoch !== switchEpoch || active !== id) return;
          await applyContinuation(before, {
            result: result,
            provider: sessionProvider(before),
            workspace: folder,
            note: 'Continued in ' + (record.name || folder) + '.'
          });
          if (result.optionsNotCarried && result.optionsNotCarried.length) toast('The provider did not take: ' + result.optionsNotCarried.join(', ') + '.', 'warn', { keep: true });
        } catch (error) {
          if (!deleted && epoch === switchEpoch && active === id) {
            localSwitch = { sessionId: id, kind: 'workspace', to: folder, failed: String(error) };
            drawSwitchState(before); fail(error);
          }
        }
        finally {
          if (localSwitch && !localSwitch.failed) localSwitch = null;
          switchingProvider = false;
          if (!deleted) { drawSwitchState(active && sessions[active]); renderComposerOptions(); typed(); }
        }
      }
      function newSession() {
        if (creating) return creating;
        if (!workspace) return Promise.reject('Choose a workspace first.');
        var chosen = pending;
        pending = {};
        creating = (app().NewSessionWithProviderAt ? app().NewSessionWithProviderAt(workspace, chosenProvider) : app().NewSessionAt(workspace)).then(function (info) {
          var s = S(info.sessionId);
          applySessionInfo(s, info);
          rememberCatalog(s);
          /* The chat claims its session before anything else is awaited. The
             agent's first updates can arrive while the chosen options are
             applied, or even before this reply, and a chat made for them in
             the meantime would draw every update a second time, so it is
             closed here and this one takes the session. */
          if (s.view && s.view !== controller) {
            chatControllers.forEach(function (c, k) { if (c === s.view) chatControllers.delete(k); });
            s.view.transferRendering(controller);
            s.view.dispose();
          }
          var old = key;
          active = s.id;
          item = { kind: 'chat-session', workspace: workspace, path: s.id };
          key = chatKey(s.id, workspace);
          chatControllers.delete(old);
          chatControllers.set(key, controller);
          // Rekeying the window asks for the current chat at once, so the
          // session is this chat's before it.
          s.view = controller;
          $('logs').appendChild(s.log); s.log.hidden = false;
          if (root.closest('[data-win]')) window.dinahWorkbench.rekey(old, item);
          return Object.keys(chosen).reduce(function (promise, id) {
            return promise.then(function () { return setChatOption(info.sessionId, id, chosen[id]).then(function (options) { s.options = options || s.options; }); });
          }, Promise.resolve()).then(function () {
            selectChat(s.id);
            controller.refresh();
            return s;
          });
        }).catch(function (err) { pending = chosen; fail(err); throw err; }).finally(function () { creating = null; renderComposerOptions(); });
        return creating;
      }
    function show(id) {
      active = id;
      if (id) { var log = S(id).keptLog || S(id).log; if (log.parentNode !== $('logs')) $('logs').appendChild(log); log.hidden = false; }
      var s = id ? sessions[id] : null;
      showLiveWork(s);
      if (s) window.dinahFailures.sync(s);
      // A chat reconnecting quietly keeps its saved copy in sight (openResolvedSession).
      if (s && (s.loading || s.startupHistoryNeeded || s.startupDisplayPending)) s.log.hidden = true;
      $('replay').hidden = !(s && (s.restoring && !s.loading || s.loading && !s.quiet && !s.drawingSaved));
      if (s && s.restoring && !s.loading) $('replay').textContent = 'Reading the saved conversation…';
      if (s && s.loading && !s.quiet && !s.drawingSaved) replayProgress(s);
      $('log-empty').hidden = !!(s && (s.log.children.length || s.loading || s.restoring));
      $('log-empty').textContent = s ? 'Nothing has happened yet in this chat.' : 'Start a new chat, or open one from the list. Your first message starts a new chat with the provider and model shown below.';
      sessionNote();
      menuStates();
      requestAnimationFrame(pinCheck);
      drawNoticeCounts();
      renderComposerOptions();
      setWorking(!!(s && s.working));
      // A chat whose window opens after its last turn ended is asked for once.
      if (s && !s.working && !s.loading && !s.restoring && s.info.open && !s.suggestion) requestSuggestion(s);
      drawQueue();
      drawUsage();
      stateLine();
      drawApprovals();
    }

    function drawApprovals() {
      var host = $('chat-approvals');
      host.replaceChildren();
      permissions(active).forEach(function (entry) {
        host.appendChild(permissionCard(entry, true));
      });
      host.hidden = !host.children.length;
    }
    /* Stop asks the engine to end the turn, which can take a while when the agent
       is in the middle of a tool call, so the chat says it was asked for, and
       a failure to ask is reported rather than dropped. The turn's end clears it. */
    function stopping() { var s = active && sessions[active]; return !!(s && s.stopping && chatWorking(s)); }
    /* Stop can be pressed again while the chat says Stopping: an agent that does not
       end its turn at the first request is asked again, and a request repeated does no
       harm. Every way of stopping, the control, Escape and the Stop command, comes here. */
    function stopTurn() {
      var s = active && sessions[active];
      if (!s) return;
      var again = s.stopping;
      s.stopping = true;
      stateLine(); renderComposerOptions(); controller.refresh();
      Promise.resolve().then(function () { return app().Cancel(s.id); }).catch(function (err) {
        if (!again) s.stopping = false;
        stateLine(); renderComposerOptions(); controller.refresh(); fail(err);
      });
    }
    var stateDetail = '', stateContext = '';
    function syncWindowExecution(win, s) {
      // PUDL's window states are stuck, waiting, working and idle: background
      // work is its working state, with Dinah's words as the label.
      var execution = s && window.dinahChatState.describe(s.info, { reason: false }).pudl;
      win.dataset.winStatusRows = '2';
      // The chat's own title chip shows its state, so PUDL's generated title
      // mark and its Window status row are left out (data-win-state-title,
      // WINDOW-STATUS.md, 0.96.1). The taskbar, docks and stacks keep using
      // data-win-state.
      win.dataset.winStateTitle = 'none';
      if (execution) {
        win.dataset.winState = execution;
        // The short word, as the chips show it; the stack row's column has no
        // room for more, and the detail gives the rest in the tooltip.
        var spec = window.dinahChatState.describe(s.info, { reason: false });
        win.dataset.winStateLabel = spec.short;
        win.dataset.winStateDetail = spec.text !== spec.short ? spec.text + ' · ' + stateContext : stateContext;
        win.removeAttribute('data-win-lifecycle');
      }
      else {
        win.removeAttribute('data-win-state'); win.removeAttribute('data-win-state-label'); win.removeAttribute('data-win-state-detail');
        /* A chat with no execution state gives PUDL its lifecycle word
           (data-win-lifecycle, 0.96.5): Closed, Retired, Elsewhere or
           Unknown, the words its Chats list chip shows, so its stack row says
           it rather than showing nothing. */
        var life = s && window.dinahChatState.describe(s.info, { reason: false }).short;
        if (life) win.dataset.winLifecycle = life; else win.removeAttribute('data-win-lifecycle');
      }
      return execution;
    }
    function drawWindowLifecycle(chip, s, execution) {
      chip.setAttribute('role', 'img'); chip.replaceChildren(); chip.hidden = false;
      var concealed = !s && !workspace;
      chip.style.visibility = concealed ? 'hidden' : '';
      chip.setAttribute('aria-hidden', String(concealed));
      chip.title = stateDetail; chip.setAttribute('aria-label', stateDetail);
      if (concealed) return;
      var mark = s ? window.dinahChatState.badge(s.info, { reason: false, short: true }) : document.createElement('span');
      if (!s) { mark.className = 'chat-state chat-lifecycle'; mark.textContent = workspaceLabel(workspace); }
      mark.title = stateDetail; mark.setAttribute('aria-label', stateDetail); chip.appendChild(mark);
      // PUDL's folded status lists the full host-owned lifecycle text.
      var context = document.createElement('span'); context.className = 'visually-hidden chat-state-context'; context.setAttribute('aria-hidden', 'true');
      context.textContent = stateContext ? ' · ' + stateContext : ''; chip.appendChild(context);
    }
    function stateLine() {
      var s = active && sessions[active];
      var state = s && window.dinahChatState.read(s.info);
      var t = !s ? 'Start a new chat, or open one from the list.'
        : s.loading ? 'Reopening the session and its history…'
        : s.failed ? agentName() + ' could not open this session.'
        : s.stopping ? 'Stop was asked for. ' + agentName() + ' is finishing what it is doing.'
        : waitingApproval(s.id) ? 'Waiting for your approval.'
        : s.info.switch && s.info.switch.stage ? 'Switching to ' + switchTargetName(s.info.switch) + '. ' + (s.info.switch.label || '')
        : state.exec && state.exec.why ? state.exec.why
        : state.life === 'closed' || state.life === 'retired' ? 'This session has ended. Send a message to carry it on.'
        : '';
      // The agent waits on its background work rather than on the person
      // (Paul, 26 October 2026); the count says how much is running.
      // The engine's execution state counts the background work still
      // running (docs/design/background-activity.md). In Background work its
      // reason gives the counts, unless the line says something else first;
      // in any other state they are added here.
      var work = backgroundWork(s), described = s && window.dinahChatState.describe(s.info);
      var saidByReason = described && described.state === 'background' && state.exec && t === state.exec.why;
      if (described && described.background && !saidByReason) t += ' Background work continues: ' + described.background + '.';
      var stateWindow = root.closest('.win'), stateChip = stateWindow && stateWindow.querySelector('.chat-working-chip');
      var mark = s ? window.dinahChatState.describe(s.info, { reason: false }).text : 'New Chat';
      var destination = workspace ? workspaceLabel(workspace) : '';
      stateDetail = [mark, destination, t].filter(Boolean).join(' · ');
      stateContext = [s ? destination : 'New Chat', t].filter(Boolean).join(' · ');
      var execution = stateWindow && syncWindowExecution(stateWindow, s);
      if (stateChip) drawWindowLifecycle(stateChip, s, execution);
      drawBackground(s, work);
      drawSwitchState(s);
      teamPanel.update(s);
    }
      /* While a switch runs, the box and the pickers rest: where the box
         was, an indeterminate bar and the stage as the engine names it. A
         failure says why in the engine's words there, until dismissed; the
         chat comes back unchanged on its old provider or workspace
         (docs/plans/chat-workspaces-and-switching.md, While It Runs). */
      // The end a switch goes to, as the page names it from the record: a
      // provider by its display name, a workspace by its name or its folder.
      function switchTargetName(sw) {
        if (!sw || !sw.to) return '';
        if (sw.kind === 'provider') return providerName(sw.to);
        return workspaceLabel(sw.to) === sw.to ? sw.to : workspaceLabel(sw.to);
      }
      function drawSwitchState(s) {
        var prog = $('switch-progress');
        if (!prog) return;
        var composer = $('composer');
        var sw = s && s.info && s.info.switch;
        if (localSwitch && s && localSwitch.sessionId === s.id && (localSwitch.failed || !sw || !sw.stage)) sw = localSwitch;
        var running = !!(sw && sw.stage);
        var failed = !!(sw && sw.failed);
        prog.hidden = !running && !failed;
        composer.hidden = running;
        var row = prog.querySelector('.switch-running');
        var stageEl = prog.querySelector('.switch-stage');
        var notice = prog.querySelector('.switch-failure');
        var failTitle = prog.querySelector('.switch-failure-title');
        var failEl = prog.querySelector('.switch-failed');
        row.hidden = !running;
        if (running) stageEl.textContent = sw.label || '';
        notice.hidden = !failed;
        if (failed) {
          failTitle.textContent = 'The switch to ' + switchTargetName(sw) + ' failed';
          failEl.textContent = sw.failed;
        }
      }
    /* The chat's background tasks under its state line, each with what it is
       doing and a Stop button when the agent allows it. */
    function drawBackground(s, work) {
      var list = $('background-tasks');
      if (!list) return;
      list.hidden = !work.length;
      list.replaceChildren.apply(list, work.map(function (t) {
        var li = document.createElement('li'); li.className = 'background-task';
        var mark = document.createElement('span'); mark.className = 'glyph background-task-mark'; mark.setAttribute('aria-hidden', 'true');
        mark.style.setProperty('--glyph', 'var(--glyph-reload)');
        var words = document.createElement('span'); words.className = 'background-task-words';
        var name = document.createElement('strong'); name.textContent = t.name || 'Background task';
        words.appendChild(name);
        var more = t.summary || t.description;
        if (more) { var detail = document.createElement('span'); detail.className = 'background-task-detail'; detail.textContent = ' · ' + more; words.appendChild(detail); }
        li.append(mark, words);
        if (t.canStop) {
          var stop = document.createElement('button'); stop.type = 'button'; stop.className = 'btn btn-sm'; stop.textContent = 'Stop';
          stop.setAttribute('aria-label', 'Stop ' + (t.name || 'the background task'));
          stop.addEventListener('click', function () {
            stop.disabled = true;
            Promise.resolve().then(function () { return app().StopBackgroundTask(s.id, t.id); }).catch(function (err) { stop.disabled = false; fail(err); });
          });
          li.appendChild(stop);
        }
        return li;
      }));
    }


    function stampReplay(s) {
      if (app().FoundationChat) return;
      Promise.resolve().then(function () { return app().SessionTimes(s.id); }).then(function (entries) {
        if (s.closedModel) { s.closedModel.stampTimes(entries || []); return; }
        if (s.closedView) { s.closedView.model.stampTimes(entries || []); return; }
        if (deleted) { if (s.view) s.view.stampEntries(s, entries || []); return; }
        stampEntries(s, entries || []);
      }).catch(function () {});
    }
    function stampEntries(s, entries) {
        entries = entries || [];
        var rows = Array.from(activityRows(s, 'li.activity-row:not(.tool-group)'));
        var msgs = { you: [], agent: [] };
        rows.forEach(function (li) { var m = li._msg; if (m && (m.kind === 'you' || m.kind === 'agent')) msgs[m.kind].push(li); });
        var times = new Map();
        ['you', 'agent'].forEach(function (kind) {
          var list = entries.filter(function (e) { return e.kind === kind; });
          var lis = msgs[kind], skip = Math.max(0, lis.length - list.length), from = Math.max(0, list.length - lis.length);
          lis.forEach(function (li, n) { if (n >= skip) times.set(li, list[from + n - skip].at); });
        });
        var last = null;
        rows.forEach(function (li) {
          // A delivered message keeps the time it was sent (deliveredCard).
          if (li._delivered) return;
          var at = times.get(li);
          if (at) last = at;
          else if (!li._msg) at = last;
          var t = li._time || li.querySelector(':scope > time.activity-time');
          if (!t) return;
          dinahRegional.stamp(t, at || '', 'clock');
        });
        // The Earlier Subagents window reads when each subagent ran from its
        // row (subagents.js).
        document.dispatchEvent(new CustomEvent('dinah:chat-times', { detail: { sessionId: s.id } }));
    }

    function replayProgress(s) {
      if (s.id !== active || s.quiet || s.drawingSaved) return;
      var p = $('replay');
      p.hidden = false;
      var waiting = waitingCount(s);
      // The count is of what the agent has sent; until it sends something, the chat is only opening, which
      // is also all a chat reopened with session/resume ever does.
      p.textContent = (s.replayed ? 'Reopening the session. ' + agentName() + ' is sending its history: ' + s.replayed + ' parts so far.' : 'Reopening the session…')
        + (waiting ? ' ' + (waiting === 1 ? 'One message is' : waiting + ' messages are') + ' waiting for ' + agentName() + ' and will show when it is done.' : '');
      $('log-empty').hidden = true;
    }
    /* The replay is drawn, whether the agent sent it or it came from Dinah's
       saved copy: the progress line goes and the chat's log shows. */
    function replayDone(s) {
      finishWork(s);
      if (s.id !== active) return;
      if (s.startupDisplayPending) return;
      $('replay').hidden = true;
      s.log.hidden = false;
      $('log-empty').hidden = !!s.log.children.length;
    }

    /* The note over the prompt for a session that could not be opened. */
    /* A send held because the context is nearly full (the chat's information has a hold): the courses the engine
       offers, with setting the oldest turns aside marked as the default. Picking one runs it, releases the held
       message and is remembered for the chat; the card is only for a chat with no choice yet. */
    function drawHold(s) {
      var hold = s && s.info.hold && s.info.hold.kind === 'context' ? s.info.hold : null;
      $('context-hold').hidden = !hold;
      if (!hold) { $('context-hold-status').textContent = ''; return; }
      $('context-hold-body').textContent = hold.reason || (num(hold.used) + ' of ' + num(hold.size) + ' tokens are in use. Your next message waits until you choose. The choice is remembered for this chat, and Ask Me Again About a Full Context, in the chat\'s Actions menu, changes it.');
      $('hold-set-aside').hidden = (hold.actions || []).indexOf('set-aside') < 0;
      $('hold-compact').hidden = (hold.actions || []).indexOf('compact') < 0;
    }
    function resolveHold(action) {
      var s = active && sessions[active];
      if (!s || !app().ResolveHold) return;
      var id = s.id, buttons = ['hold-set-aside', 'hold-compact', 'hold-new'].map($);
      buttons.forEach(function (b) { b.disabled = true; });
      $('context-hold-status').textContent = 'Working…';
      Promise.resolve().then(function () { return app().ResolveHold(id, action); }).then(function (info) {
        $('context-hold-status').textContent = '';
        // A compaction moves the held message to a new chat, which is opened beside this one.
        if (info && info.sessionId && info.sessionId !== id) window.dinahWorkbench.open({ kind: 'chat-session', workspace: workspace, path: info.sessionId });
      }, function (error) {
        $('context-hold-status').textContent = 'That could not be done: ' + String(error).replace(/^Error:\s*/, '');
      }).finally(function () { buttons.forEach(function (b) { b.disabled = false; }); });
    }
    function sessionNote() {
      var s = active && sessions[active];
      drawHold(s);
      var historyWarning = $('history-warning');
      historyWarning.hidden = !(s && s.historyWarning);
      historyWarning.textContent = s && s.historyWarning || '';
      var saved = $('saved-note');
      var foundationSaved = !!(app().FoundationChat && s && s.boundedDisplay && s.saved && !s.info.open);
      saved.hidden = foundationSaved || !(s && s.saved && !s.info.open && !s.loading && !s.failed && !s.moved);
      if (!saved.hidden) $('saved-note-body').textContent = agentName() + ' reconnects by itself in a moment, or at once when you send a message, and then shows its thoughts and the details of its tools too.';
      var note = $('session-note');
      note.hidden = !(s && s.failed && !s.loading);
      if (note.hidden) { openWithShown = false; return; }
      var recoverable = s.historyAvailable && s.historyRecoverable !== false;
      if (s.notFound) {
        /* The provider no longer has the session, and the engine will not ask
           it again, so trying again cannot help. The one recovery is a fresh
           session from the saved history, or a new chat when there is none
           to continue; Save History… stays, since it only exports. */
        recoverable = recoverable && s.notFound.recoverable !== false;
        var unverified = s.notFound.kind === 'session-unverified';
        // An unverified session is not said to be lost: its first turn failed
        // before it was confirmed for reopening, so it is never resumed.
        $('session-note-title').textContent = unverified ? 'The first turn in this session could not finish.' : agentName() + ' no longer has this session.';
        $('session-note-body').textContent = (unverified ? 'This session was not confirmed for reopening, so trying again here would not help. ' : agentName() + ' could not find it to reopen it, so trying again would not help. ') +
          (recoverable ? 'Continue from Saved History carries on this chat in a fresh session with its saved history, shown above.' : 'Its saved history cannot be continued here. Start a new chat to carry on.') +
          (s.historyWarning ? ' ' + s.historyWarning : '');
      } else {
        $('session-note-title').textContent = s.recoveryReview ? 'Recover the original message recipient' : s.failedHistory ? 'This chat opened, but its current history could not be loaded.' : s.timedOut ? agentName() + ' did not finish opening this session.' : agentName() + ' could not open this session.';
        $('session-note-body').textContent = (s.recoveryReview || s.timedOut ? '' : s.failedHistory ? 'The history read failed: ' : agentName() + ' reported: ') + s.failed.replace(/^Error:\s*/, '') + (s.unoffered ? ' Open With lets you choose one of the values ' + agentName() + ' offers now.' : '') + (s.historyAvailable ? ' Your saved history is shown above. You can save it or continue it in a fresh chat.' : ' Try again to reconnect. No saved history is available here.') + (s.historyWarning ? ' ' + s.historyWarning : '');
      }
      /* The provider's advice for a failed open is a line of its own below the error, in the cases
         that offer Try Again, which the advice speaks of (agent_threads.go). */
      var advice = $('session-note-advice');
      advice.hidden = !(s.failedAdvice && !s.notFound && !s.failedHistory && !s.recoveryReview);
      advice.textContent = advice.hidden ? '' : s.failedAdvice;
      var retry = $('session-retry'), recover = $('session-recover'), fresh = $('session-new');
      retry.hidden = !!s.notFound;
      recover.hidden = !!s.notFound && !recoverable;
      fresh.hidden = !!s.notFound && recoverable;
      recover.disabled = !recoverable;
      recover.classList.toggle('btn-primary', !!s.notFound && recoverable);
      fresh.classList.toggle('btn-primary', !!s.notFound && !recoverable);
      $('session-save-history').disabled = !s.historyAvailable;
      $('session-save-history').hidden = !s.historyAvailable && !!s.notFound;
      drawOpenWith(s);
    }
    /* Open With… is offered when the chat was refused because the agent no
       longer offers its saved value of an option (option_substitutions.go).
       It lists the values the agent offers, a value whose name is the saved
       value's name or the saved value itself first, marked Suggested but
       never chosen for the person. Choosing one reopens the chat with it, and
       the chat keeps it as its own. With Always ticked, Dinah also stores the
       choice, and later reopenings of this provider's chats make it without
       asking while the saved value is not offered; Settings › Agents lists it
       with Remove. */
    var openWithShown = false;
    function drawOpenWith(s) {
      var u = s.unoffered, button = $('session-open-with'), panel = $('session-open-with-panel');
      button.hidden = !u;
      if (!u) openWithShown = false;
      panel.hidden = !openWithShown;
      button.setAttribute('aria-expanded', openWithShown ? 'true' : 'false');
      if (!u) return;
      var saved = valueWords(u.savedName, u.saved), option = (u.optionName || u.option).toLowerCase();
      $('session-open-with-help').textContent = 'The saved ' + option + ', ' + saved + ', is not offered. Choose what to open this chat with instead; the chat keeps your choice.';
      $('session-open-with-always-label').textContent = "Always Use This When '" + (u.savedName || valueText(u.saved)) + "' Isn't Offered";
      var list = $('session-open-with-list');
      list.replaceChildren.apply(list, u.offered.map(function (v) {
        var li = document.createElement('li'); li.className = 'hstack gap-3 align-center';
        var choose = document.createElement('button'); choose.type = 'button'; choose.className = 'btn btn-sm' + (v.suggested ? ' btn-primary' : '');
        choose.textContent = valueWords(v.name, v.value);
        choose.dataset.value = valueText(v.value);
        choose.addEventListener('click', function () {
          if (!active || sessions[active] !== s) return;
          s.openWith = { option: u.option, value: v.value, always: $('session-open-with-always').checked };
          s.failed = ''; s.unoffered = null; openWithShown = false;
          $('session-open-with-always').checked = false;
          openSession(active);
        });
        li.appendChild(choose);
        if (v.suggested) {
          var mark = document.createElement('span'); mark.className = 'form-help'; mark.textContent = 'Suggested, because its name matches the saved ' + option + '.';
          li.appendChild(mark);
        }
        return li;
      }));
    }
    $('session-open-with').addEventListener('click', function () {
      var s = active && sessions[active];
      if (!s || !s.unoffered) return;
      openWithShown = !openWithShown;
      drawOpenWith(s);
    });
    $('session-open-with-cancel').addEventListener('click', function () {
      var s = active && sessions[active];
      openWithShown = false;
      $('session-open-with-always').checked = false;
      if (s) drawOpenWith(s);
    });
    $('hold-set-aside').addEventListener('click', function () { resolveHold('set-aside'); });
    $('hold-compact').addEventListener('click', function () { resolveHold('compact'); });
    $('hold-new').addEventListener('click', function () { startNewChat(); });
    $('saved-reconnect').addEventListener('click', function () { if (active) reconnectChat(active, true).catch(function () {}); });
    $('session-retry').addEventListener('click', function () {
      // A session the provider refused as not found is never resumed again.
      if (active && !sessions[active].notFound) { sessions[active].failed = ''; reconnectChat(active, false); }
    });
    $('session-new').addEventListener('click', function () { startNewChat().catch(function () {}); });
    $('session-recover').addEventListener('click', function () { switchProvider(chatProvider(), true); });
    /* The failure of a switch is dismissed where it is said (switch.go). */
    (function () { var d = $('switch-progress').querySelector('.switch-dismiss'); d.addEventListener('click', function () {
      var sn = active && sessions[active];
      localSwitch = null; drawSwitchState(sn);
      if (sn && app().DismissSwitchFailure) Promise.resolve(app().DismissSwitchFailure(sn.id)).catch(fail);
    }); })();
    $('session-save-history').addEventListener('click', function () {
      var id = active;
      Promise.resolve().then(function () {
        if (app().SaveChatHistory) return app().SaveChatHistory(id);
        if (app().ReadChatDisplay && (!sessions[id] || sessions[id].boundedDisplay !== null)) throw new Error('Saved-history export is unavailable in this build.');
        return app().SavedConversation(id).then(function (saved) {
          if (!saved || !saved.available) throw new Error('No saved history is available for this chat.');
          var lines = ['# ' + title(S(id)), '', saved.warning || 'Saved conversation history', ''];
          // A delivered message is its sender's, never the person's.
          (saved.messages || []).forEach(function (m) { lines.push('## ' + (m.role === 'you' ? 'You' : m.role === 'agent' ? providerName(m.provider) : m.role === 'delivered' ? deliveredHeading(m.delivered) + deliveredWhen(m.delivered) : m.role), '', m.text || '', ''); });
          return app().SaveRun(lines.join('\n'));
        });
      }).then(function (path) { if (path) toast('Saved history to ' + path + '.'); }).catch(fail);
    });


    /* ---- The run log ------------------------------------------------------ */

    function row(s, cls, existing) {
      var li = existing || document.createElement('li');
      if (existing) li.replaceChildren();
      li.className = 'activity-row' + (cls ? ' ' + cls : '');
      var t = document.createElement('time');
      t.className = 'activity-time';
      // A row of a replayed history gets its time from the session's journal
      // when the replay ends; the time it is drawn at is not when it was said.
      if (!s.loading) dinahRegional.stamp(t, new Date(), 'clock');
      li.appendChild(t);
      li._time = t;
      if (cls === 'turn-row') finishWork(s);
      if (!existing) { s.log.appendChild(li); trimLog(s); }
      if (s.loading && !s.drawingSaved) { s.replayed = (s.replayed || 0) + 1; replayProgress(s); }
      else if (s.id === active) { $('log-empty').hidden = true; scheduleDraw(); }
      return li;
    }
    /* A row's time is at its top right, where a group chat puts a message's
       time (Paul, 10 November 2026). A row that is a card has it in the
       card's head, before the head's tools when it has them; any other row
       has it at its end (app.css). */
    function timeInHead(li, head, before) {
      if (li._time && head) head.insertBefore(li._time, before || null);
    }

    /* A chat keeps its latest rows on the page and lets the oldest go, so that
       a long chat, or many of them, do not fill the window's memory. A row
       at the top counts omitted entries and exports the full available saved
       history. Folded tool calls count toward the same retained-row limit. */
    var CHAT_MAX_ROWS = 200, CHAT_KEEP_ROWS = 160;
    function historyOverBudget(log) {
      if (log.querySelectorAll('*').length > 4000) return true;
      var bytes = new TextEncoder().encode(log.textContent || '').length;
      log.querySelectorAll('.activity-row').forEach(function(row){var m=row._msg;if(m){bytes+=new TextEncoder().encode(m.text||'').length;if(m.raw)bytes+=new TextEncoder().encode(m.raw).length;}});
      return bytes > 512 * 1024;
    }
    function trimNewerHistory(s, anchor) {
      var rows = Array.from(s.log.querySelectorAll('.activity-row'));
      while (rows.length > CHAT_MAX_ROWS || historyOverBudget(s.log)) {
        var row = rows[rows.length - 1];
        if (row === anchor || row.contains(anchor)) {
          var pictures = Array.from(row.querySelectorAll('.sent-images img'));
          var edge = $('activity').getBoundingClientRect().bottom;
          while (historyOverBudget(s.log) && pictures.length) {
            var picture = pictures.pop(), frame = picture.closest('.media-image-frame') || picture;
            if (frame === anchor || frame.contains(anchor) || frame.getBoundingClientRect().top <= edge) break;
            frame.remove(); s.boundedDisplay.tailMissing = true;
          }
          break;
        }
        forgetRow(s, row); row.remove(); rows.pop(); s.boundedDisplay.tailMissing = true;
      }
    }
    function trimLog(s) {
      var rows = activityRows(s, '.activity-row');
      if (rows.length <= CHAT_MAX_ROWS && !historyOverBudget(s.log)) return;
      if (s.boundedDisplay && !following) {
        var top = $('activity').getBoundingClientRect().top;
        trimNewerHistory(s, rows.find(function (row) { return row.getBoundingClientRect().bottom > top; }));
        return;
      }
      /* Letting rows go shrinks what is above the reader; while the reader
         has scrolled back, the view is held to the row they are at
         (chat-text.js, keepPlace), rather than left to the browser's
         anchoring, which can give it up (Paul, 30 October 2026). */
      keepChatPlace(function () {
        var marker = trimmedRow(s);
        var li = marker ? marker.nextElementSibling : s.log.firstElementChild;
        var drop = Math.max(1, rows.length - CHAT_KEEP_ROWS);
        while ((drop > 0 || historyOverBudget(s.log)) && li) {
          var next = li.nextElementSibling;
          var list = li.classList.contains('tool-group') && li._list;
          if (list && list.children.length >= drop) {
            // A long uninterrupted tool run must not bypass the row limit.
            while (drop > 0 && list.firstElementChild) {
              var child = list.firstElementChild;
              forgetRow(s, child); child.remove();
              s.trimmed = (s.trimmed || 0) + 1; drop--;
            }
            if (list.children.length) { dirtyGroups.add(li); break; }
            dirtyGroups.delete(li); li.remove(); drop--;
          } else {
            var count = list ? list.children.length : 1;
            forgetRow(s, li); li.remove();
            s.trimmed = (s.trimmed || 0) + count;
            drop -= count + (list ? 1 : 0);
          }
          li = next;
        }
        var live = s.workGroup;
        while (drop > 0 && live && !s.log.contains(live) && live._list.firstElementChild) {
          var liveChild = live._list.firstElementChild;
          forgetRow(s, liveChild); liveChild.remove(); s.trimmed = (s.trimmed || 0) + 1; drop--;
          dirtyGroups.add(live);
        }
        trimMarker(s);
      }, true);
      // Trimming changes the first visible boundary. Obtain a new signed
      // cursor with the bounded tail rather than reusing the removed edge.
      if (s.boundedDisplay && !s.displayOwner) sessionLifecycle.refreshDisplay(s, true).catch(fail);
    }
    function trimmedRow(s) {
      var first = s.log.firstElementChild;
      return first && first.classList.contains('trimmed-row') ? first : null;
    }
    /* The row at the top of a chat that says how many entries have left the
       page, or are not drawn, and opens the chat's log. */
    function trimMarker(s) {
      if (s.boundedDisplay) { var oldMarker = trimmedRow(s); if (oldMarker) oldMarker.remove(); return; }
      if (!s.trimmed) return;
      var marker = trimmedRow(s);
      if (!marker) {
        marker = document.createElement('li');
        marker.className = 'activity-row trimmed-row';
        marker.setAttribute('data-scroll-anchor-skip', '');
        marker.innerHTML = '<time class="activity-time"></time><span class="activity-muted trimmed-words"></span>';
        var open = document.createElement('button');
        open.type = 'button'; open.className = 'btn btn-sm'; open.textContent = 'Show Saved Chat History';
        open.title = 'Create a full saved-history snapshot and reveal its Markdown file in the file manager.';
        open.addEventListener('click', function () {
          Promise.resolve().then(function () { if (!app().ShowSavedChatHistory) throw new Error('Saved-history snapshots are unavailable in this build.'); return app().ShowSavedChatHistory(s.id); }).catch(function (err) { toast(String(err && err.message || err), 'warn', { keep: true }); });
        });
        marker.appendChild(open);
        s.log.insertBefore(marker, s.log.firstElementChild);
      }
      marker.querySelector('.trimmed-words').textContent = s.trimmed + (s.trimmed === 1 ? ' earlier entry of this chat is' : ' earlier entries of this chat are') +
        ' no longer shown here. Open the saved-history snapshot for available earlier content.';
    }
    function forgetRow(s, li) {
      var all = [li].concat(Array.prototype.slice.call(li.querySelectorAll('li')));
      all.forEach(function (x) {
        if (x.classList.contains('work-group')) { untrackWork(x); if (s.workGroup === x) s.workGroup = null; }
        if (x._tool) {
          Object.keys(s.rows).forEach(function (k) { if (s.rows[k] === x._tool) delete s.rows[k]; });
          dirtyTools.delete(x._tool);
        }
        dirtyGroups.delete(x);
        var item = x._msg || x._thought;
        if (item && item.textItemKey) textItemIndex(s).set(item.textItemKey, { retired: true });
        if (s.current && s.current.li === x) s.current = null;
        dirty.forEach(function (m) { if (m.li === x) dirty.delete(m); });
      });
    }

    /* What a message's buttons do. Edit puts a message of the person's back in
       the box, with its document, to change and send again; the new message
       goes at the end, since the protocol cannot yet rewind a session. Quote
       puts Devin's words in the box as a quotation. */
    function boxEnd() { var box = $('prompt'); box.focus(); box.setSelectionRange(box.value.length, box.value.length); typed(); }
    function messageAction(act, m) {
      var box = $('prompt');
      if (act === 'edit') {
        var t = m.raw != null ? m.raw : m.text.replace(/\n\n\*(Document|Attached): [^\n]*\*$/g, '').replace(/\n\n\*(Document|Attached): [^\n]*\*$/g, '');
        if (skillForm.isOpen()) closeForm(false);
        box.value = t;
        if (m.doc) setContext(m.doc);
        boxEnd();
      } else if (act === 'quote') {
        window.dinahChatText.quoteInto(box, m.text);
        typed();
      }
    }

    /* The last message the person sent stays pinned at the top of the run
       once it has scrolled out of sight: its first lines, with buttons to see
       it whole, copy it, or go back to it. */
    function pinCheck() {
      var s = active && sessions[active], pin = $('pin');
      var m = s && s.lastYou;
      // A row not laid out, in a log still being drawn behind its saved
      // copy, has no place on the screen and has not scrolled anywhere.
      // A covered window is not laid out, and measuring in it would lay it out; the pin is looked at again when the window shows.
      if (window.dinahCovered && window.dinahCovered.is(pin)) return;
      if (!m || !m.li.isConnected || s.loading || !m.li.getClientRects().length) { pin.hidden = true; return; }
      var body = $('activity'), top = body.getBoundingClientRect().top;
      var gone = m.li.getBoundingClientRect().bottom < top + 4;
      // The sticky pin occupies normal flow before the transcript. Its
      // visibility change must not add an extra scroll to the input that
      // exposed (or hid) the original prompt. Measure after that input and
      // compensate only for the layout change, preserving the reader's line.
      var changing = pin.hidden === gone, before = changing ? s.log.getBoundingClientRect().top - top : 0;
      if (gone && pin.dataset.text !== m.text) {
        pin.dataset.text = m.text;
        $('pin-text').textContent = m.text.trim();
        pin.classList.remove('open');
        $('pin-expand').setAttribute('aria-expanded', 'false');
      }
      pin.hidden = !gone;
      if (gone) $('pin-expand').hidden = $('pin-text').scrollHeight <= $('pin-text').clientHeight + 2 && !pin.classList.contains('open');
      if (changing) {
        var shift = s.log.getBoundingClientRect().top - body.getBoundingClientRect().top - before;
        if (shift) body.scrollTop += shift;
      }
    }
    $('activity').addEventListener('scroll', pinCheck, { passive: true });
    $('pin-expand').addEventListener('click', function () {
      var open = !$('pin').classList.contains('open');
      $('pin').classList.toggle('open', open);
      $('pin-expand').setAttribute('aria-expanded', String(open));
      $('pin-expand').title = open ? 'Show less' : 'Show the whole message';
    });
    $('pin-copy').addEventListener('click', function () { copyText($('pin').dataset.text.trim(), '', $('pin-copy')); });
    $('pin-go').addEventListener('click', function () {
      var s = active && sessions[active];
      if (s && s.lastYou) {
        navigation.navigate(s.lastYou.li);
      }
    });

    /* The run sticks to its end while the reader is at it, however much is
       added at once; force takes it there whatever. Whether the reader is at
       the end is decided by their own scrolling, not measured after new
       content arrives, since a long message would put the end out of reach of
       any threshold. Scrolling back into the history stops the following and
       shows Jump to the Latest; scrolling to the end, or the button, starts it
       again. */
    /* A scroll event is delivered a frame after the scroll, by which time more
       text may have arrived, so the event of the run's own move to the end is
       recognised by the position it left, and only a position the run did not
       set is the reader's. */
    var following = true;
    var navigation = window.dinahTranscript.mount({ root: root, log: $('activity'), content: $('logs'), jump: $('jump-end'), stopped: lastRead, stoppedChanged: function (shown) { lastRead.disabled = !shown; },
      ready: function () { var s = active && sessions[active]; return !s || !s.loading && !s.settling; },
      canTail: function () { var s = active && sessions[active]; return !deleted && (!s || !s.loading && !s.settling); },
      followingChanged: function (value) { following = value; syncAnchor(); },
      jumped: function () { var s = active && sessions[active]; if (s && s.boundedDisplay && s.boundedDisplay.tailMissing) sessionLifecycle.refreshDisplay(s, true).catch(fail); },
      tailMissing: function () { var s = active && sessions[active]; return !!(s && s.boundedDisplay && s.boundedDisplay.tailMissing); },
      scrolled: pinCheck,
      entries: function () {
        var s = active && sessions[active]; if (!s) return [];
        return Array.from(s.log.querySelectorAll('li.activity-row')).filter(function (row) { return !!row._msg; }).map(function (row) {
          var element = row;
          var work = row.closest('.tool-group');
          if (work && work.querySelector('.card-toggle').getAttribute('aria-expanded') !== 'true') element = work;
          if (row.classList.contains('team-traffic-original')) {
            var previous = row.previousElementSibling;
            while (previous && previous.classList.contains('team-traffic-original')) previous = previous.previousElementSibling;
            if (previous && previous.classList.contains('team-traffic-fold')) element = previous;
          }
          return { identity: row, element: element, eligible: row._msg.kind !== 'you' && row._msg.label !== 'You' };
        });
      }
    });
    var historyPages = window.dinahChatHistoryPages.mount({
      viewport: $('activity'), status: $('chat-history-status'), api: app,
      chat: function () { return active && sessions[active]; },
      reading: function () { return !following; },
      render: function (s, page) { return drawSavedCopy(s, page); },
      pause: function () { navigation.pause(); },
      position: function (top) { navigation.position({ following: false, top: top }); },
      admit: function (copy, added) {
        var owner = active && sessions[active], index = textItemIndex(owner);
        textItemIndex(copy).forEach(function (entry, key) { if (!index.has(key)) index.set(key, entry); });
        added.forEach(function (node) {
          [node].concat(Array.from(node.querySelectorAll('li'))).forEach(function (row) {
            if (row._msg) row._msg.s = owner;
            if (row._thought) row._thought.s = owner;
            if (row._tool) row._tool.s = owner;
            if (row._session) row._session = owner;
          });
        });
        navigation.admitHistory();
      },
      trim: trimNewerHistory,
      error: function (error) { toast(String(error && error.message || error), 'warn', { keep: true }); }
    });
    /* While the run follows its end the log does not let the browser anchor its view (CSS overflow-anchor,
       from the Scroll Anchoring specification), so the browser never moves the view as content above it
       changes size; the run keeps the end in view itself. A move away from the end is then the reader's,
       or a saved position being put back, and following stops. A reader who has scrolled away keeps the
       browser's anchoring, which holds their place while content above them changes or is trimmed. */
    /* While the browser's anchoring helps nobody once the page holds the
       place itself, it is off whether the run follows or the reader reads
       back; the page's own capture never gives the reader away (Paul, 30
       October 2026). And read-back keeps every row's real height under it,
       so a row the browser never painted yet estimates none of them away:
       the same preservation a reopened chat asks for holds while its reader
       is back (Dinah UI's suggestion 2, message 1070). */
    // The chat's following state stays authoritative while new rows arrive.
    // The strip and traffic folds share the same navigation choice.
    function keepChatPlace(run, deferTail) { return navigation.keep(function(){var result=run();var s=active&&sessions[active];if(s&&s.boundedDisplay&&!following){var top=$('activity').getBoundingClientRect().top;var anchor=Array.from(s.log.querySelectorAll('.activity-row')).find(function(row){return row.getBoundingClientRect().bottom>top;});trimNewerHistory(s,anchor);}return result;}, deferTail); }
    function syncAnchor() {
      $('activity').style.overflowAnchor = 'none';
      $('activity').toggleAttribute('data-preserve-scroll-layout', !following);
      // Once read back, this bounded log keeps its measured rows. Returning
      // to estimates during a jump changes the extent underneath its target.
      var s = active && sessions[active];
      if (!following && s) s.log.setAttribute('data-preserve-scroll-layout', '');
    }
    var appearanceAnchor = null;
    function captureAppearance() {
      var body = $('activity');
      if (deleted || !body.clientHeight) { appearanceAnchor = null; return; }
      var top = body.getBoundingClientRect().top;
      var first = Array.from(body.querySelectorAll('.msg-text p, .msg-text pre, .msg-text li')).find(function (row) { return row.getBoundingClientRect().height && row.getBoundingClientRect().bottom > top; });
      if (!first) first = Array.from(body.querySelectorAll('.activity-row')).find(function (row) { return row.getBoundingClientRect().height && row.getBoundingClientRect().bottom > top; });
      appearanceAnchor = { row: first, offset: first ? first.getBoundingClientRect().top - top : 0, following: following };
    }
    function restoreAppearance() {
      if (deleted) return;
      var body = $('activity'), anchor = appearanceAnchor;
      if (!body.clientHeight) return;
      if (anchor && !anchor.following && anchor.row && anchor.row.isConnected) {
        navigation.position({ following: false, top: body.scrollTop + anchor.row.getBoundingClientRect().top - body.getBoundingClientRect().top - anchor.offset });
      } else if (following) queueTail();
      scheduleDraw();
    }
    function cancelAppearanceAnchor() { appearanceAnchor = null; }
    document.addEventListener('dinah:appearance-before', captureAppearance);
    document.addEventListener('dinah:appearance-change', restoreAppearance);
    ['wheel', 'touchstart', 'keydown'].forEach(function (name) { $('activity').addEventListener(name, cancelAppearanceAnchor, { passive: true }); });

    function scroll(force) { navigation.scroll(force); }
    function queueTail() { navigation.queueTail(); }


    /* A message is the shared card (chat-text.js): the person's offers Edit
       and the agent's Quote, and both offer Copy. */
    function message(s, who, text, label) {
      if (who === 'you') finishWork(s);
      if (who === 'agent' && s.drawingSaved && s.workGroup) finishWork(s);
      var li = row(s, 'msg-row');
      var m = window.dinahChatText.card({ you: who === 'you', text: text, label: label || (who === 'you' ? 'You' : providerName(sessionProvider(s))), act: messageAction });
      li.appendChild(m.div);
      timeInHead(li, m.div.querySelector('.msg-head'), m.div.querySelector('.msg-head > .msg-tools'));
      m.kind = who; m.li = li; m.s = s; m.cwd = function () { return chatFolder(s); };
      dirty.add(m);
      if (!s.loading) scheduleDraw();
      li._msg = m;
      if (who === 'you') { s.lastYou = m; if (s.id === active) pinCheck(); }
      return m;
    }

    /* A message the bus delivered into the chat (a reply to its question,
       another agent's message, Paul's, a release notice or a verdict) is a
       card of its own, not one of the person's messages (delivered.go). Its
       head says what it is and who sent it, a result's status as a glyph and
       a word; its body is the message as Markdown, folded behind PUDL's
       disclosure when it is long. The row's time is when it was sent. A live
       delivery, the agent's replay and the saved copy all draw it here. */
    var DELIVERED_FOLD_CHARS = 1200, DELIVERED_FOLD_LINES = 16;
    var DELIVERED_STATUS = { done: 'positive', failed: 'danger', cancelled: 'warn', timeout: 'warn' };
    function deliveredWhen(d) {
      var at = d && d.time ? new Date(d.time) : null;
      return at && !isNaN(at) ? ', sent ' + dinahRegional.format(at, 'dateTime') : '';
    }
    function deliveredCard(s, entry) {
      var d = entry.delivered || {}, text = entry.text || '';
      s.current = null;
      var waiting = d.id != null && s.arriving && s.arriving[d.id];
      var decisionAnswer = window.dinahDecisionAnswerCard.valid(d.answerOrigin);
      var hostResult = !decisionAnswer && d.kind === 'host_result';
      // Keep the measured row and its scroll anchor while its contents change.
      var li = row(s, 'delivered-row' + (decisionAnswer ? ' decision-answer-row' : hostResult ? ' host-result-row' : ''), waiting);
      if (waiting) { delete li.dataset.arriving; delete s.arriving[d.id]; tidyArriving(s); }
      var at = d.time ? new Date(d.time) : null, t = li.querySelector('.activity-time');
      if (at && !isNaN(at)) dinahRegional.stamp(t, at, 'clock');
      var heading = deliveredHeading(d);
      var long = text.length > DELIVERED_FOLD_CHARS || text.split('\n').length > DELIVERED_FOLD_LINES;
      var card = decisionAnswer ? window.dinahDecisionAnswerCard.create(d.answerOrigin, heading) : document.createElement('section');
      if (!decisionAnswer) {
        card.className = 'card disclosure delivered-card' + (hostResult ? ' host-result-card' : '');
        card.innerHTML = '<div class="card-head"><button type="button" class="card-toggle" aria-expanded="' + !long + '"></button>' +
          '<span class="card-title delivered-heading"></span><span class="card-summary delivered-summary"></span></div><div class="card-body msg-text delivered-text"></div>';
      }
      card.dataset.kind = d.kind || 'text';
      card.querySelector('.delivered-heading').textContent = heading;
      if (d.status) {
        var badge = document.createElement('span');
        badge.className = 'badge ' + (DELIVERED_STATUS[d.status] || '');
        badge.textContent = d.status;
        card.querySelector('.card-title').after(badge);
      }
      var first = text.trim().split('\n').find(function (l) { return l.trim(); }) || '';
      if (!decisionAnswer) card.querySelector('.delivered-summary').textContent = first.length > 160 ? first.slice(0, 160) + '…' : first;
      li.appendChild(card);
      timeInHead(li, card.querySelector('.card-head'));
      var m = { kind: decisionAnswer ? 'decision-answer' : 'delivered', li: li, text: text, el: card.querySelector(decisionAnswer ? '.decision-answer-body' : '.delivered-text'), label: heading, s: s, cwd: function () { return chatFolder(s); } };
      li._msg = m; li._delivered = d;
      dirty.add(m);
      if (!s.loading) scheduleDraw();
      return m;
    }

    function teamSentCard(s, entry) {
      var m = deliveredCard(s, entry), d = entry.delivered || {};
      m.label = 'Sent to ' + (d.roomTitle || 'the team chat');
      m.li.querySelector('.delivered-heading').textContent = m.label;
      m.li._teamTraffic = d;
      return m;
    }

    /* A message waiting for a chat that is still restoring or replaying is shown at
       once as arriving: a card at the end of the transcript, where the delivered
       message will land and replace it. It is display, not part of the
       conversation, so it says Waiting in words and a badge and has a dashed edge
       (arriving.go announces each message once; only the first 400 characters
       come, and a count of the rest). While the replay hides the transcript, the
       progress line says how many are waiting. */
    function arrivingFrom(m) {
      return speakerName(m.from) + (m.workspace ? ' (workspace ' + m.workspace + ')' : '') + (m.group ? ', in the group ' + m.group : '');
    }
    function waitingCount(s) { return Object.keys(s.arriving || {}).length + (s.arrivingMore || 0); }
    function arrivingCard(s, msg) {
      s.arriving = s.arriving || {};
      if (s.arriving[msg.id]) return;
      var li = document.createElement('li');
      li.className = 'activity-row arriving-row' + (msg.decisionAnswer === true ? ' decision-answer-row' : msg.kind === 'host_result' ? ' host-result-row' : ''); li.dataset.arriving = String(msg.id);
      var card = document.createElement('section');
      card.className = 'card arriving-card' + (msg.kind === 'host_result' && msg.decisionAnswer !== true ? ' host-result-card' : '');
      if (msg.decisionAnswer === true) card.classList.add('decision-answer-card');
      card.innerHTML = '<div class="card-head"><span class="badge" data-state="waiting" title="Waiting to be delivered" aria-label="Waiting to be delivered">Waiting</span><span class="card-title arriving-heading"></span></div><div class="card-body msg-text arriving-text"></div>';
      card.querySelector('.arriving-heading').textContent = 'Arriving: message from ' + arrivingFrom(msg);
      card.querySelector('.arriving-text').textContent = msg.text || '';
      li.appendChild(card);
      s.log.appendChild(li);
      li._arrivingMessage = msg;
      s.arriving[msg.id] = li;
    }
    // The line after the cards that counts the waiting messages not described.
    function arrivingMore(s) {
      var li = s.arrivingMoreLi;
      if (!s.arrivingMore) {
        if (li) li.remove();
        s.arrivingMoreLi = null;
        return;
      }
      if (!li) {
        li = document.createElement('li');
        li.className = 'activity-row arriving-row arriving-more';
        var p = document.createElement('p'); p.className = 'activity-muted';
        li.appendChild(p); s.log.appendChild(li); s.arrivingMoreLi = li;
      }
      li.firstElementChild.textContent = s.arrivingMore === 1 ? 'One more message is waiting.' : s.arrivingMore + ' more messages are waiting.';
    }
    function tidyArriving(s) {
      if (!Object.keys(s.arriving || {}).length && s.arrivingMoreLi) { s.arrivingMoreLi.remove(); s.arrivingMoreLi = null; s.arrivingMore = 0; }
      if (s.loading) replayProgress(s);
    }
    on('agent:arriving', function (m) {
      var s = S(m.sessionId);
      (m.messages || []).forEach(function (msg) { arrivingCard(s, msg); });
      s.arrivingMore = m.more || 0;
      arrivingMore(s);
      if (s.loading) replayProgress(s);
      else if (s.id === active) { $('log-empty').hidden = true; scroll(); }
    });

    /* A message grows chunk by chunk. Drawing it again on every chunk costs
       time in proportion to its length, which made replaying a long session
       slow, so a message is drawn at most once a frame while live, and not at
       all while a session's history is being replayed. When replay ends,
       its dirty entries enter the shared frame queue. */
    var dirty = new Set(), dirtyTools = new Set(), dirtyGroups = new Set(), dirtyPlans = new Set(), renderKey = {}, renderReady = [], renderDetached = false;
    function scheduleDraw(detached) {
      // A later invalidation of this key must not park an explicit detached
      // completion behind visibility. Release the requirement when it drains.
      if (detached === true) renderDetached = true;
      /* The frame's work changes row heights under a scrolled-back reader as
         surely as a trim does; the page holds the place (Paul, 30 October
         2026), except following at the end, where nothing is held. */
      if (!deleted) window.dinahRender.enqueue(renderKey, renderDetached ? null : root, function (deadline) {
        return keepChatPlace(function () { return flush(deadline); }, true);
      }, function () {
        if (active && sessions[active] && !sessions[active].loading) scroll();
      }, 'chat output');
    }
    /* A thought is plain text. Any other message is drawn by the shared
       renderer (chat-text.js), which draws only the block still arriving
       while a message streams in and shows the foot once it is long. */
    function draw(m) {
      m.keepPlace = keepChatPlace;
      if (m.kind === 'decision-answer') return;
      if (m.kind === 'thought' && m.textSource && m.readText) window.dinahBoundedText.drawSource(m.el, m.text, m.textSource, m.readText, keepChatPlace, fail);
      else if (m.kind === 'thought') window.dinahBoundedText.draw(m.el, m.text, function (text, paged) { window.dinahChatText.drawMarkdown(m, text, paged); }, keepChatPlace);
      else window.dinahChatText.draw(m);
      drawMessageImages(m);
    }

    function savedRenderFailure(entry, phase, error) {
      var first = !entry.renderFailed; entry.renderFailed = true;
      var li = entry.li || entry, source = entry.savedRow || entry;
      li.classList.add('saved-render-error'); li.dataset.savedRenderError = phase;
      var label = document.createElement('p'), text = document.createElement('pre');
      label.className = 'activity-muted'; label.style.gridColumn = '1 / -1'; label.textContent = 'This saved row could not be formatted. Plain saved text follows.';
      if (source.toolTitle || entry.name) label.textContent += ' ' + (source.toolTitle || entry.name);
      text.className = 'msg-text saved-row-fallback'; text.style.cssText = 'white-space:pre-wrap;overflow-wrap:anywhere';
      if (entry._list) {
        // A failed group heading must leave its healthy child rows intact.
        var old = li.querySelector(':scope > .saved-group-error'); if (old) old.remove();
        label.classList.add('saved-group-error'); li.prepend(label);
      } else {
        li.style.display = 'block';
        li.replaceChildren(label, text); text.textContent = typeof entry.text === 'string' ? entry.text : source.text || '';
        if (entry.entries) text.textContent = entry.entries.map(function (item) { return item.content || ''; }).join('\n');
      }
      if (entry.textSource || source.textSource) {
        var ref = entry.textSource || source.textSource;
        var read = entry.readText || function (offset) { return app().ReadChatDisplayText({ chatId: entry.s.id, source: ref.token, offset: offset }); };
        window.dinahBoundedText.drawSource(text, text.textContent, ref, read, keepChatPlace, fail);
      }
      (entry.images || source.images || []).forEach(function (picture) {
        var image = document.createElement('img'); image.alt = 'Saved image'; image.loading = 'lazy'; image.style.maxWidth = '100%';
        if (picture.width) image.width = picture.width; if (picture.height) image.height = picture.height;
        image.src = picture.url || 'data:' + picture.mimeType + ';base64,' + picture.data; li.appendChild(image);
      });
      if (first && app().Log) {
        var name = error && ['Error', 'TypeError', 'RangeError', 'SyntaxError'].includes(error.name) ? error.name : 'Error';
        Promise.resolve().then(function () { return app().Log('ui', 'error', 'Saved chat row render failed during ' + phase + ' (' + name + '); plain fallback retained.'); }).catch(fail);
      }
    }
    function failedSavedRow(s, saved, error) {
      var li = document.createElement('li'); li.className = 'activity-row msg-row';
      if (saved.seq) li.dataset.foundationSeq = saved.seq;
      if (saved.toolCallId) li.dataset.toolCallId = saved.toolCallId;
      var entry = { s: s, li: li, kind: saved.role || 'context', text: saved.text || '', savedRow: saved, images: saved.images, textSource: saved.textSource };
      li._msg = entry; s.log.appendChild(li); savedRenderFailure(entry, 'saved batch', error);
      if (saved.role === 'you') s.lastYou = entry;
      return entry;
    }

    /* A redraw of a message whose pictures are unchanged keeps the drawn
       gallery, its picture elements and their sources, and puts it back if
       the text's redraw took it out, so the pictures do not reload. */
    function drawMessageImages(m) {
      if (!m.images || !m.images.length) return;
      var shown = m.images.filter(function (image) { return /^image\/(png|jpeg|gif|webp|bmp)$/i.test(image.mimeType || '') && (image.data || image.url); });
      var key = JSON.stringify(pictureIdentity(shown));
      if (m.gallery && m.galleryKey === key) {
        if (m.gallery.parentNode !== m.el) m.el.append(m.gallery);
        return;
      }
      var old = m.el.querySelector('.sent-images'); if (old) old.remove();
      m.gallery = window.dinahChatText.gallery(shown.map(function (image) { return { name: image.name, width: image.width, height: image.height, src: image.url || 'data:' + image.mimeType + ';base64,' + image.data }; }));
      m.galleryKey = key;
      m.el.append(m.gallery);
      if (window.dinahMediaViewer) dinahMediaViewer.enhance(m.el);
    }

    /* A path in a message is read from the chat's own workspace, both when
       the message is drawn and its paths are linked, and when a link is
       pressed. */
    function chatFolder(s) { return s && s.info && s.info.cwd || workspace; }
    window.dinahChatText.openLinks($('logs'), function () { return chatFolder(active && sessions[active]); });
    function flush(deadline) {
      var queues = [dirty, dirtyTools, dirtyGroups, dirtyPlans], didWork = false;
      for (var i = 0; i < queues.length; i++) {
        var entries = queues[i].values(), next;
        while (!(next = entries.next()).done) {
          var entry = next.value, s = entry.s || entry._session;
          var kept = s.keptLog && s.keptLog.contains(entry.li || entry);
          if (!containsActivity(s, entry.li || entry) && !kept) { queues[i].delete(entry); continue; }
          if (s.loading && !kept) continue;
          if (didWork && performance.now() >= deadline) return true;
          queues[i].delete(entry);
          try {
            if (entry.renderFailed) savedRenderFailure(entry, 'saved flush');
            else if (i === 0 || i === 1) {
              // An unchanged plain saved message already has a valid rendered row.
              // The staging copy can omit its Markdown draw until admission.
              var owner = s.reconcileSaved && s.displayOwner, key = owner && savedIdentity(entry.li);
              var oldRow = key && owner.log && Array.from(owner.log.querySelectorAll('[data-foundation-seq]')).find(function (row) { return savedIdentity(row) === key; });
              var old = savedEntry(oldRow);
              if (((i === 0 && plainSaved(entry) && plainSaved(old)) || (i === 1 && oldRow && oldRow._tool && !entry.textSource)) && sameSaved(old, entry) && !dirty.has(old) && !dirtyTools.has(old)) entry.skipSavedDraw = true;
              else if (i === 0) draw(entry); else drawTool(entry);
            }
            else if (i === 2) summarize(entry);
            else drawPlan(entry);
          } catch (error) {
            if (!s.drawingSaved) throw error;
            savedRenderFailure(entry, 'saved flush', error);
          }
          didWork = true;
        }
      }
      var ready = renderReady; renderReady = []; renderDetached = false;
      ready.forEach(function (fn) { fn(); });
      return false;
    }
    function drawTool(r) {
      var st = STATUS[r.status] || ['', r.status];
      var running = r.status === 'in_progress' || r.status === 'pending';
      var command = r.kind === 'execute' || !!r.command;
      r.title.textContent = command ? (running ? 'Running command' : 'Ran command') : (r.name || (running ? 'Running step' : 'Completed step'));
      r.badge.className = 'badge ' + st[0];
      r.badge.textContent = r.status === 'failed' ? 'error' : running ? 'running' : 'finished';
      r.outcome.textContent = 'Status: ' + st[1];
      r.commandText.textContent = r.command || r.name;
      r.detail.hidden = false;
      if (r.images && r.drawnImages !== r.images) {
        var gallery = r.detail.querySelector('.sent-images'); if (gallery) gallery.remove();
        if (r.images.length) r.detail.querySelector('.tool-inspector-body').appendChild(window.dinahChatText.gallery(r.images.map(function (image) { return { name: 'Attached image', src: image.url, width: image.width, height: image.height }; })));
        r.drawnImages = r.images;
      }
      if (r.textSource) {
        r.readText = function (offset) { return app().ReadChatDisplayText({ chatId: r.s.id, source: r.textSource.token, offset: offset }); };
        window.dinahBoundedText.drawSource(r.pre, r.text, r.textSource, r.readText, keepChatPlace, fail);
      } else if (r.drawnText !== r.text) {
        r.pre.innerHTML = window.dinahTerminalText.html(r.text);
        r.drawnText = r.text;
      }
    }
    function appendChunk(s, kind, text, update) {
      var key = textItemKey(s, kind, update), index = key && textItemIndex(s), entry = key && index.get(key);
      if (entry && (entry.retired || entry.complete && update.contentMode === 'append')) return;
      if (entry && !containsActivity(s, entry.message.li)) { index.set(key, { retired: true }); return; }
      if (entry) s.current = entry.message;
      if (!entry && (key || !s.current || s.current.kind !== kind || s.current.textItemKey)) {
        if (kind === 'agent') s.current = message(s, 'agent', '');
        else if (kind === 'you') s.current = message(s, 'you', '');
        else {
          /* A thought is a row of the transcript, where it arrived, with
             the word Thinking and its time, and it is shown when Show
             Thinking is on (app.css). Until 20 November 2026 it was a line
             inside the Working block, which starts closed, so with the
             setting on nobody saw one without opening the block; Paul
             approved the transcript on that day
             (docs/mockups/thinking-in-transcript). The Working block has
             the tool calls only, and a turn with none has no block. This is
             the same for every agent program. */
          var li = row(s, 'thought-row');
          var label = document.createElement('span');
          label.className = 'thought-label';
          label.textContent = 'Thinking';
          var span = document.createElement('div');
          span.className = 'thought msg-text';
          li.appendChild(label);
          li.appendChild(span);
          s.current = { kind: 'thought', li: li, text: '', el: span };
          li._thought = s.current;
        }
        s.current.s = s;
      }
      if (key && !entry) {
        s.current.textItemKey = key;
        entry = { message: s.current, complete: false }; index.set(key, entry);
      }
      if (s.current.textSource && !s.drawingSaved) {
        if (!following) {
          s.boundedDisplay = Object.assign({}, s.boundedDisplay, { tailMissing: true });
          var sourceLabel = s.current.el.querySelector('.bounded-text-controls > span');
          if (sourceLabel) sourceLabel.textContent = 'Message changed. Jump to the latest.';
          navigation.update(); return;
        }
        if (!update || update.contentMode !== 'snapshot') { sessionLifecycle.refreshDisplay(s).catch(fail); return; }
        delete s.current.textSource; delete s.current.readText;
      }
      if (key && update.contentMode === 'snapshot') { s.current.text = text; entry.complete = true; }
      else s.current.text += text;
      if (key) s.current.li.hidden = !s.current.text;
      dirty.add(s.current);
      if (s.loading) { if (!s.drawingSaved) { s.replayed = (s.replayed || 0) + 1; replayProgress(s); } return; }
      scheduleDraw();
    }
    function drawAll(s, ready, detached) { if (ready) renderReady.push(ready); scheduleDraw(detached); }

    var STATUS = {
      pending: ['', 'waiting'],
      in_progress: ['accent running', 'running'],
      completed: ['positive', 'done'],
      failed: ['danger', 'failed']
    };

    function contentText(content) {
      var parts = [];
      (content || []).forEach(function (c) {
        if (c.type === 'diff') parts.push('Changed ' + c.path);
        else if (c.type === 'content' && c.content) {
          if (c.content.type === 'text') parts.push(c.content.text);
          else if (c.content.type === 'resource' && c.content.resource && c.content.resource.text) parts.push(c.content.resource.text);
        } else if (c.type === 'terminal') parts.push('Terminal ' + c.terminalId);
      });
      return parts.join('\n');
    }

    var TOOL_TEXT_MAX = 32 * 1024;
    /* Whether an update gives a tool call anything a row could show: a title,
       a kind, output, a command, or a failure. An update for a call the chat
       has not seen that gives none of these draws no row until one that does
       arrives. The Claude adapter keeps the Agent tool call that starts a
       subagent out of the transcript, since the subagent's own row stands for
       it, but an update for that call with nothing in it still reached the
       chat and drew an empty row reading "waiting" under each subagent's row,
       which never changed (28 October 2026). */
    function toolShows(u, text) {
      return !!(u.title || u.kind || text || (u.rawInput && u.rawInput.command) || u.status === 'failed');
    }
    function toolRow(s, u) {
      var r = s.rows[u.toolCallId];
      if (!r && !toolShows(u, contentText(u.content))) return null;
      var groupChanged = !r;
      if (!r) {
        s.current = null;
        var li = row(s, 'tool-row');
        // Added after the row's time, so that the time the row keeps (row) is the one on the page.
        li.insertAdjacentHTML('beforeend', '<details class="tool-detail"><summary><span class="tree-toggle" aria-hidden="true"></span><span class="tool-title"></span><span class="badge"></span></summary><div class="tool-inspector"><div class="tool-inspector-head"><span class="tool-outcome"></span><button type="button" class="icon-btn msg-act tool-copy" aria-label="Copy the command and its output" title="Copy the command and its output"><span class="glyph" style="--glyph: var(--glyph-copy)" aria-hidden="true"></span></button></div><div class="tool-inspector-body"><pre class="tool-command"></pre><pre class="tool-output"></pre></div></div></details>');
        r = s.rows[u.toolCallId] = { s: s, li: li, title: li.querySelector('.tool-title'), name: '', badge: li.querySelector('.badge'), detail: li.querySelector('.tool-detail'), pre: li.querySelector('.tool-output'), commandText: li.querySelector('.tool-command'), outcome: li.querySelector('.tool-outcome'), text: '', kind: '', status: 'pending' };
        li._tool = r;
        li.querySelector('.tool-copy').addEventListener('click', async function (event) {
          var button = event.currentTarget;
          try { var text = await window.dinahChatText.completeText(r); window.dinahChatText.copy((r.command || r.name) + (text ? '\n\n' + text : ''), '', button); } catch (error) { fail(error); }
        });
        group(s, li, u);
      }
      if (u.kind && u.kind !== r.kind) { r.kind = u.kind; groupChanged = true; }
      if (u.title && u.title !== r.name) { r.name = u.title; groupChanged = true; }
      if (u.status && u.status !== r.status) {
        r.status = u.status;
        groupChanged = true;
        // A step that fails in a live turn is told when the turn ends; one
        // replayed from history is not news, and one the person rejected is
        // already known to them.
        if (u.status === 'failed' && !s.loading && !r.rejected && !r.told) {
          r.told = true;
          (s.failures = s.failures || []).push(r);
        }
      }
      if (groupChanged) dirtyTools.add(r);
      if (r.li._group && groupChanged) dirtyGroups.add(r.li._group);
      if (u.rawInput && typeof u.rawInput.command === 'string' && r.command !== u.rawInput.command) { r.command = u.rawInput.command; dirtyTools.add(r); }
      var t = contentText(u.content);
      if (u.foundationTextSource) { r.textSource = u.foundationTextSource; dirtyTools.add(r); }
      if (u.foundationImages) { r.images = u.foundationImages; dirtyTools.add(r); }
      if (t && !r.cut) {
        r.text = r.text ? r.text + '\n' + t : t;
        // A tool's output on the page is kept to its first part; the chat's
        // log has the rest.
        if (r.text.length > TOOL_TEXT_MAX) {
          r.text = r.text.slice(0, TOOL_TEXT_MAX) + '\n\n[The rest of this output is in the chat\'s log.]';
          r.cut = true;
        }
        dirtyTools.add(r);
      }
      // A replayed history is drawn once the replay ends; the log is hidden
      // until then, and keeping its end in view row by row would lay the
      // page out for every row.
      if (!s.loading && (dirtyTools.size || dirtyGroups.size || groupChanged)) scheduleDraw();
      return r;
    }

    /* A run of tool calls with nothing between them folds into one line that
       counts them by kind ("Read 6 files · Ran 2 commands") and,
       while the run is live, names the step in hand. Choosing the line shows
       the calls. The kinds are the protocol's tool kinds
       (https://agentclientprotocol.com/protocol/tool-calls). */
    var KIND_WORDS = {
      read: ['Read 1 file', 'Read {n} files'], edit: ['Edited 1 file', 'Edited {n} files'], 'delete': ['Deleted 1 file', 'Deleted {n} files'],
      move: ['Moved 1 file', 'Moved {n} files'], search: ['Searched once', 'Searched {n} times'], execute: ['Ran 1 command', 'Ran {n} commands'],
      think: ['Thought once', 'Thought {n} times'], fetch: ['Fetched 1 page', 'Fetched {n} pages'], other: ['1 other step', '{n} other steps'], generic: ['1 tool call', '{n} tool calls']
    };
    var workingGroups = new Set(), workClock = null;
    function containsActivity(s, el) {
      return s.log.contains(el) || !!(s.workGroup && s.workGroup.contains(el));
    }
    function activityRows(s, selector) {
      var rows = Array.from(s.log.querySelectorAll(selector));
      if (s.workGroup && !s.log.contains(s.workGroup)) rows = rows.concat(Array.from(s.workGroup.querySelectorAll(selector)));
      return rows;
    }
    function showLiveWork(s) {
      // A saved copy is rendered offscreen while its owner remains visible.
      // Only the admitted session may change the live work dock.
      if (s && s.displayOwner) return;
      var dock = $('live-work'), list = dock.querySelector('ol');
      var g = s && s.workGroup;
      var note = $('effort-note'), noted = !!(s && s.working && s.effortNote);
      var live = !!(g && !g._complete);
      if (!s || s.loading || (!live && !noted)) { list.replaceChildren(); note.hidden = true; note.textContent = ''; dock.hidden = true; return; }
      if (!live) list.replaceChildren(); else if (list.firstElementChild !== g) list.replaceChildren(g);
      note.textContent = s.effortNote || ''; note.hidden = !s.effortNote;
      dock.hidden = false;
    }
    function workHeading(g) {
      var words = g._complete ? 'Worked' : 'Working...';
      if (g._seconds != null) words += ' for ' + duration(g._seconds, 0);
      else if (!g._complete && Number.isFinite(g._started)) words += ' ' + duration(Math.max(0, Math.floor((performance.now() - g._started) / 1000)), 0);
      g.querySelector('.work-title').textContent = words;
    }
    function untrackWork(g) {
      workingGroups.delete(g);
      if (!workingGroups.size && workClock) { clearInterval(workClock); workClock = null; }
    }
    function trackWork(g) {
      workingGroups.add(g);
      if (!workClock) workClock = setInterval(function () {
        workingGroups.forEach(function (entry) { if (!containsActivity(entry._session, entry)) untrackWork(entry); else if (!entry._session.working) finishWork(entry._session); else workHeading(entry); });
      }, 1000);
    }
    function finishWork(s, seconds) {
      var g = s.workGroup;
      s.turnEffort = null; s.effortNote = null;
      if (!g) { if (s.id === active) showLiveWork(s); return; }
      g._complete = true;
      if (Number.isFinite(seconds)) {
        g._seconds = seconds;
        if (g._foundationTurnKey) {
          var owner = s.displayOwner || s;
          var times = owner.foundationTimes || (owner.foundationTimes = new Map());
          times.set(g._foundationTurnKey, seconds);
          while (times.size > 64) times.delete(times.keys().next().value);
        }
      }
      workHeading(g); g.querySelector('.tool-group-now').textContent = ''; untrackWork(g);
      if (!s.log.contains(g)) {
        // Provider text has no portable final-answer flag. Keep the trailing
        // response sequence after the completed work block. A thought is
        // part of that sequence, whether it is shown or not, so the block's
        // place does not depend on the Show Thinking setting.
        var before = null, tail = s.log.lastElementChild;
        while (tail && (tail._thought || (tail._msg && tail._msg.kind === 'agent'))) { before = tail; tail = tail.previousElementSibling; }
        s.log.insertBefore(g, before);
      }
      s.workGroup = null;
      if (s.id === active) showLiveWork(s);
    }
    function group(s, li, update) {
      var g = s.workGroup;
      if (g && (!containsActivity(s, g) || (g._complete && !s.loading && s.working))) { untrackWork(g); g = null; }
      if (!g) {
        g = document.createElement('li'); g.className = 'activity-row tool-group work-group';
        g.innerHTML = '<div class="card disclosure tool-group-body"><div class="card-head">' +
          '<button type="button" class="card-toggle" aria-expanded="false" aria-label="Show work"></button><span class="card-title work-title"></span>' +
          '<span class="tool-group-words"></span><span class="card-summary tool-group-now"></span><time class="activity-time"></time></div><ol class="card-body tool-group-list"></ol></div>';
        g._time = g.querySelector('.card-head > .activity-time');
        g._time.textContent = (li._time || li.querySelector('.activity-time')).textContent;
        g._list = g.querySelector('.tool-group-list'); g._session = s; g._started = performance.now(); g._complete = !!s.loading || !s.working;
        if (s.foundationTurnKey) {
          g._foundationTurnKey = s.foundationTurnKey;
          g._foundationGroupKey = JSON.stringify([s.foundationTurnKey, update.foundationItemSeq || update.toolCallId]);
          var times = (s.displayOwner || s).foundationTimes;
          if (times && times.has(s.foundationTurnKey)) g._seconds = times.get(s.foundationTurnKey);
        }
        g._open = function () { if (window.pudlDisclose) window.pudlDisclose.set(g.querySelector('.card'), true); };
        s.log.insertBefore(g, li); s.workGroup = g;
        if (!g._complete) trackWork(g);
      }
      g._list.appendChild(li); li._group = g; dirtyGroups.add(g); workHeading(g);
      if (!g._complete) { if (s.log.contains(g)) g.remove(); if (s.id === active) showLiveWork(s); }
      trimLog(s);
    }
    function summarize(g) {
      var counts = {}, order = [], live = null;
      Array.prototype.forEach.call(g._list.children, function (li) {
        var r = li._tool;
        if (!r) return;
        var k = KIND_WORDS[r.kind] ? r.kind : 'generic';
        if (!counts[k]) { counts[k] = 0; order.push(k); }
        counts[k]++;
        if (r.status === 'in_progress' || r.status === 'pending') live = r;
      });
      var words = order.map(function (k) { var w = KIND_WORDS[k]; return counts[k] === 1 ? w[0] : w[1].replace('{n}', counts[k]); });
      var el = g.querySelector('.tool-group-words');
      el.textContent = words.join(' · ');
      // The step in hand is the card's summary, shown while the card is closed.
      g.querySelector('.tool-group-now').textContent = live && !g._complete ? (live.kind === 'execute' || live.command ? 'Running command' : 'Running step') : '';
      workHeading(g);
    }

    function planRow(s, entries) {
      var r = s.rows.__plan;
      if (!r) {
        var li = row(s, 'plan-row');
        li.insertAdjacentHTML('beforeend', '<span><strong>Plan</strong><ol class="plan"></ol></span>');
        r = s.rows.__plan = { s: s, li: li, list: li.querySelector('.plan') };
      }
      r.entries = entries || [];
      dirtyPlans.add(r);
      if (!s.loading) scheduleDraw();
    }
    /* The agent handed work to a subagent: a row where it happened, kept
       current as the subagent runs and ends (drawSubagentRow). */
    function subagentRow(s, u) {
      if (!u.subagentSessionId) return;
      s.current = null;
      var li = row(s, 'subagent-row');
      li.dataset.subagent = u.subagentSessionId;
      drawSubagentRow(li, s, subagentOf(s, u.subagentSessionId) || { id: u.subagentSessionId, name: u.name, task: u.task, state: 'running' });
    }
    function drawPlan(r) {
      r.list.innerHTML = '';
      r.entries.forEach(function (e) {
        var item = document.createElement('li');
        var st = e.status === 'completed' ? 'done' : e.status === 'in_progress' ? 'now' : '';
        item.textContent = e.content + (st ? ' (' + st + ')' : '');
        r.list.appendChild(item);
      });
    }

    /* A replayed history arrives in batches, each update handled as if it
       had come alone (session.go, flushReplay). */
    on('agent:updates', function (m) {
      (m.updates || []).forEach(function (u) {
        var one = { sessionId: m.sessionId, update: u };
        events.dispatch('agent:update', one);
      });
    });
    function applyUpdate(s, u) {
      switch (u.sessionUpdate) {
        case 'agent_message_chunk': if (u.content && u.content.type === 'text') appendChunk(s, 'agent', u.content.text, u); break;
        case 'agent_thought_chunk': if (u.content && u.content.type === 'text') appendChunk(s, 'thought', u.content.text, u); break;
        // A user message arrives only when Devin replays a session's history.
        case 'user_message_chunk':
          if (u.content && u.content.type === 'text') appendChunk(s, 'you', u.content.text);
          else if (u.content && u.content.type === 'image') { if (!s.current || s.current.kind !== 'you') s.current = message(s, 'you', ''); (s.current.images || (s.current.images = [])).push(u.content); dirty.add(s.current); if (!s.loading) scheduleDraw(); }
          break;
        case 'tool_call':
        case 'tool_call_update': toolRow(s, u); break;
        // A message the bus delivered, from a replay Dinah recognised or from
        // the saved copy (delivered.go).
        case 'dinah_delivered': if (u.message) deliveredCard(s, u.message); break;
        case 'dinah_team_sent': if (u.message) teamSentCard(s, u.message); break;
        // What Dinah did that the chat should say: turns set aside, a window nearly full (dinah_status, numbered like
        // any other update, so it is drawn once whenever the page gets it).
        case 'dinah_status': if (u.text) statusRow(s, u.text, u.kind); break;
        case 'plan': planRow(s, u.entries); break;
        case 'subagent_spawned': subagentRow(s, u); break;
        case 'usage_update':
          s.usage = { used: u.used, size: u.size, sizeKind: u.sizeKind || '', windowKnown: u.windowKnown, cost: u.cost || null };
          if (s.id === active) window.dinahRender.enqueue(drawUsage, root, drawUsage);
          break;
      }
    }
    on('agent:update', function (m) {
      var s = S(m.sessionId);
      if (m.update && m.update.sessionUpdate === 'foundation_changed') {
        historyPages.changed(s);
        if (s.closedView) { s.startupHistoryNeeded = true; return; }
        if (s.boundedDisplay && !following) { s.boundedDisplay.tailMissing = true; navigation.update(); return; }
        sessionLifecycle.refreshDisplay(s, true).catch(fail); return;
      }
      if (!s.failedHistory) applyUpdate(s, m.update || {});
    });

    /* ---- Context and cost -------------------------------------------------
       Devin reports how much of the model's context a session uses, and may
       report what it has cost so far (ACP's usage_update, which is stable).
       The page shows the context as a small meter over the prompt, and each
       turn's length and cost on the line that ends it. The protocol's
       per-turn token counts are still a draft, so they are not used. */
    /* The price of the chat's model, under Usage, when Devin's command line
       lists one; the section is hidden otherwise. */
    function drawModelPriceUsage() {
      var model = byCat(barOptions(), 'model');
      var price = model && typeof model.currentValue === 'string' ? modelPrice(chatProvider(), model.currentValue) : null;
      var host = $('model-price');
      host.replaceChildren();
      host.hidden = $('model-price-title').hidden = !price;
      if (!price) return;
      [['Model', valueName(model, model.currentValue)], ['Price', price.costSummary]].forEach(function (pair) {
        var p = document.createElement('p');
        p.className = 'usage-line';
        p.innerHTML = '<span class="usage-label"></span><span class="usage-value"></span>';
        p.firstChild.textContent = pair[0];
        p.lastChild.textContent = pair[1];
        host.appendChild(p);
      });
      var more = [];
      if (typeof price.costTier === 'string' && price.costTier) more.push(price.costTier);
      if (contextWords(price.contextTokens)) more.push(contextWords(price.contextTokens) + ' context');
      var note = document.createElement('p'); note.className = 'usage-note';
      note.textContent = (more.length ? more.join(' · ') + '. ' : '') + 'Prices come from ' + providerName(chatProvider()) + '\'s command line.';
      host.appendChild(note);
    }
    function drawUsage() {
      var s = active && sessions[active], u = s && s.usage;
      $('usage-button').hidden = false;
      drawModelPriceUsage();
      var host = $('usage-detail');
      host.innerHTML = '';
      function line(label, value) {
        var p = document.createElement('p');
        p.className = 'usage-line';
        p.innerHTML = '<span class="usage-label"></span><span class="usage-value"></span>';
        p.firstChild.textContent = label;
        p.lastChild.textContent = value;
        host.appendChild(p);
      }
      if (!u || !finite(u.used) || !finite(u.size) || !(u.size > 0)) {
        $('usage-fill').style.width = '0%';
        $('usage-button').classList.remove('usage-high');
        $('usage-words').textContent = 'Usage';
        $('usage-button').title = 'Context has not been reported. Open account usage for ' + agentName() + '.';
        line('Context', 'Nothing reported yet'); return;
      }
      /* The engine says whether the window is known (windowKnown): a size the person chose is, and so is the model's
         own for a model whose default is its maximum. A size that is only the model's limit is not the length the
         server runs with, which the provider gives no way to read, and is said as that. Over is for a known window.
         Only an explicit false is unknown: Codex and Claude report a window they know and send no field. */
      var known = u.windowKnown !== false;
      var pct = contentPct(u), over = known && u.used > u.size, modelLimit = !known;
      var of = modelLimit ? 'the model\'s limit of ' + num(u.size) + ' tokens' : (u.sizeKind === 'model' ? 'the model\'s context window of ' : 'the context length of ') + num(u.size) + ' tokens';
      $('usage-fill').style.width = Math.min(100, pct) + '%';
      $('usage-button').classList.toggle('usage-high', pct >= 80);
      $('usage-words').textContent = over ? 'Over' : pct + '%';
      $('usage-button').title = (over ? 'The last request, ' + num(u.used) + ' tokens, was over ' + of : 'The session uses ' + pct + '% of ' + of) + (modelLimit ? '; the server\'s real size may be lower' : '') + '. Press for more.';
      line('Context', over ? num(u.used) + ' tokens, over the context length of ' + num(u.size) : num(u.used) + ' of ' + num(u.size) + ' tokens (' + pct + '%)');
      if (modelLimit) {
        var limitNote = document.createElement('p'); limitNote.className = 'usage-note';
        limitNote.textContent = 'The size is the model\'s own limit. The length the server runs with may be lower, and ' + providerName(chatProvider()) + ' does not say what it is.';
        host.appendChild(limitNote);
      }
      if (s.lastTurn != null) line('Last turn', duration(s.lastTurn));
      if (u.cost) {
        // A turn a subscription pays for costs nothing more; the agent's
        // figure is then what it would have cost at API prices.
        var plan = subscriptionOf(s);
        if (plan) {
          line('At API prices', money(u.cost));
          var note = document.createElement('p'); note.className = 'usage-note';
          note.textContent = 'Covered by your ' + plan + ' plan, so this chat has cost you nothing beyond it. The figure is what the same work would cost with an API key.';
          host.appendChild(note);
        } else line('Cost so far', money(u.cost));
      }
    }
    /* The plan a provider's account is on, when a subscription pays for its
       turns (provider_account.go), or ''. */
    var accounts = providerAccounts;
    function subscriptionOf(s) {
      return subscriptionFor(s);
    }
    function accountChanged(acct) {
      if (!acct || !acct.provider) return;
      accounts[acct.provider] = acct;
      if (active && sessions[active]) drawUsage();
    }
    on('agent:account', accountChanged);
    // Each chat window reads the accounts again after a resync, as it reads them at start.
    listeners.push(window.dinahHost.onResync(function () {
      if (deleted || !app().ProviderAccounts) return null;
      return Promise.resolve(app().ProviderAccounts()).then(function (list) { (list || []).forEach(function (acct) { if (window.dinahStateOrder.accept("agent:account", acct.provider, acct, true)) accountChanged(acct); }); });
    }));
    if (app() && app().ProviderAccounts) Promise.resolve(app().ProviderAccounts()).then(function (list) { (list || []).forEach(function (acct) { if (window.dinahStateOrder.accept("agent:account", acct.provider, acct, true)) accounts[acct.provider] = acct; }); }).catch(function () {});

    var usageRequest = 0;
    function usageLine(host, label, value) {
      var line = document.createElement('p'); line.className = 'usage-line';
      var name = document.createElement('span'); name.className = 'usage-label'; name.textContent = label;
      var data = document.createElement('span'); data.className = 'usage-value'; data.textContent = value;
      line.append(name, data); host.appendChild(line);
    }
    function finite(value) { return typeof value === 'number' && Number.isFinite(value); }
    function windowName(name, window) {
      var mins = window.windowDurationMins;
      return finite(mins) && mins > 0 ? (mins % 1440 === 0 ? num(mins / 1440) + ' Day' : mins % 60 === 0 ? num(mins / 60) + ' Hour' : num(mins) + ' Minute') + ' Window' : name + ' Window (Duration Not Reported)';
    }
    function quotaWindow(host, name, window) {
      if (!window) return;
      usageLine(host, windowName(name, window), finite(window.usedPercent) ? num(window.usedPercent) + '% used' : 'Usage not reported');
      var reset = finite(window.resetsAt) ? new Date(window.resetsAt * 1000) : null;
      usageLine(host, 'Resets', reset && !isNaN(reset.getTime()) ? dinahRegional.format(reset, 'dateTime') : 'Not reported');
    }
    function drawAccountUsage(info, provider) {
      var host = $('account-usage'); host.replaceChildren();
      $('account-usage-title').textContent = providerName(provider) + ' Account Usage';
      $('account-usage-link').hidden = !info.url;
      $('account-usage-link').querySelector('a').textContent = info.linkLabel || 'Open ' + providerName(provider) + ' Usage Page';
      var detail = document.createElement('p'); detail.className = 'form-help';
      detail.textContent = info.detail || (info.status === 'available' ? 'Reported by ' + providerName(provider) + '.' : 'Account usage is unavailable.');
      host.appendChild(detail);
      if (info.accountType) usageLine(host, 'Account', info.accountLabel || info.accountType);
      if (info.planType) usageLine(host, 'Plan', info.planType);
      (info.buckets || []).forEach(function (bucket) {
        var section = document.createElement('section'); section.className = 'usage-bucket';
        var title = document.createElement('h4'); title.textContent = bucket.name || bucket.id || 'Reported Limit'; section.appendChild(title);
        if (bucket.planType && bucket.planType !== info.planType) usageLine(section, 'Plan', bucket.planType);
        quotaWindow(section, 'Primary', bucket.primary); quotaWindow(section, 'Secondary', bucket.secondary);
        if (!bucket.primary && !bucket.secondary) usageLine(section, 'Windows', 'Not reported');
        host.appendChild(section);
      });
      if (info.status === 'available' && !(info.buckets || []).length) usageLine(host, 'Quota Windows', 'Not reported');
      if (finite(info.checkedAt)) {
        var checked = new Date(info.checkedAt * 1000);
        if (!isNaN(checked.getTime())) usageLine(host, 'Checked', dinahRegional.format(checked, 'time'));
      }
    }
    function loadAccountUsage() {
      var provider = chatProvider(), request = ++usageRequest;
      $('usage-menu').dataset.usageProvider = provider;
      $('account-usage-title').textContent = providerName(provider) + ' Account Usage';
      $('account-usage').textContent = 'Loading ' + providerName(provider) + ' account usage…';
      $('account-usage-link').hidden = true;
      Promise.resolve().then(function () {
        if (app().ProviderUsage) return app().ProviderUsage(provider);
        return { status: 'unavailable', detail: 'Account usage is unavailable.' };
      }).then(function (info) {
        if (deleted || request !== usageRequest || provider !== chatProvider() || !$('usage-menu').matches(':popover-open')) return;
        drawAccountUsage(info || { status: 'unavailable' }, provider);
      }).catch(function (error) {
        if (deleted || request !== usageRequest || provider !== chatProvider() || !$('usage-menu').matches(':popover-open')) return;
        drawAccountUsage({ status: 'unavailable', detail: 'Account usage could not be loaded. ' + String(error) }, provider);
      });
    }
    $('usage-menu').addEventListener('beforetoggle', function (event) {
      if (event.newState === 'open') {
        drawUsage();
        loadModelPrices(chatProvider());
        $('account-usage-title').textContent = agentName() + ' Account Usage';
        $('account-usage').textContent = 'Loading ' + agentName() + ' account usage…';
        $('account-usage-link').hidden = true;
      }
      else usageRequest++;
    });
    $('usage-menu').addEventListener('toggle', function (event) { if (event.newState === 'open') loadAccountUsage(); });
    $('account-usage-link').querySelector('a').addEventListener('click', function (event) {
      event.preventDefault(); event.stopPropagation();
      var provider = chatProvider();
      $('usage-menu').hidePopover();
      Promise.resolve().then(function () { return app().OpenProviderUsage ? app().OpenProviderUsage(provider) : Promise.reject('No usage page is available for this provider.'); }).catch(fail);
    });

    on('agent:file', function (f) {
      var s = S(f.sessionId);
      s.current = null;
      var r = row(s, 'file-row');
      r.insertAdjacentHTML('beforeend', '<span></span>');
      r.lastChild.textContent = (f.subagent ? 'The subagent "' + (f.subagent.name || 'Subagent') + '" wrote ' : 'Wrote ') + f.path + ' (' + f.bytes + ' characters)';
    });

    /* A turn that stopped at the round limit was told in the chat by the
       adapter ("The turn stopped at the limit of N rounds… that you set in
       Settings. Send a message to continue."), so its row says no more and
       offers only Continue, which sends a plain message through the chat's
       own send path: queueing, steering and the working lock all behave as
       they do for anything typed. */
    function roundLimitStopped(r, name) {
      var go = document.createElement('button');
      go.type = 'button'; go.className = 'btn btn-sm turn-continue'; go.textContent = 'Continue';
      go.title = 'Ask ' + name + ' to keep going from where it stopped';
      go.addEventListener('click', function () {
        if (teamPanel.isPending()) return;
        var box = $('prompt');
        if (!box) return;
        box.value = 'Keep going from where you stopped.';
        box.focus();
        send('auto');
      });
      r.appendChild(go);
    }

    on('agent:turn', function (t) {
      var s = S(t.sessionId);
      if (s.failedHistory) return;
      var turnKey = window.dinahChatViewModel.foundationTurnKey(t);
      var trustedTurn = turnKey && t.providerSessionId === s.foundationAttachment;
      if (trustedTurn) s.foundationTerminalKey = turnKey;
      // The terminal event can outrun an in-flight final projection read.
      // Coalesce a fresh read so rejecting that older checkpoint cannot
      // leave the reply truncated after the provider has stopped emitting.
      if (app().FoundationChat && trustedTurn) sessionLifecycle.refreshDisplay(s, true).catch(fail);
      if (trustedTurn && Number.isFinite(t.seconds) && t.seconds >= 0) {
        var times = s.foundationTimes || (s.foundationTimes = new Map());
        times.set(turnKey, t.seconds);
        while (times.size > 64) times.delete(times.keys().next().value);
        activityRows(s, '.work-group').forEach(function (g) { if (g._foundationTurnKey === turnKey) { g._seconds = t.seconds; workHeading(g); } });
      }
      if (app().FoundationChat && (!trustedTurn || s.workGroup && s.workGroup._foundationTurnKey !== turnKey)) return;
      s.current = null;
      s.stopping = false;
      if (!app().FoundationChat || trustedTurn && s.workGroup && s.workGroup._foundationTurnKey === turnKey) finishWork(s, t.seconds);
      var r = row(s, 'turn-row');
      r.insertAdjacentHTML('beforeend', '<span class="activity-muted"></span>');
      var name = providerName(sessionProvider(s));
      var words = { end_turn: name + ' finished its turn.', cancelled: 'You stopped the turn.', steered: 'You stopped the step to steer ' + name + '.', max_tokens: name + ' stopped at its output limit.', max_turn_requests: name + ' stopped at its limit of steps for one turn.', refusal: name + ' declined to go on.' };
      r.lastChild.textContent = t.error ? 'The turn ended with an error: ' + t.error : (words[t.stopReason] || 'The turn ended (' + t.stopReason + ').');
      // The turn's length, the context in use after it, and its cost when
      // Devin reports a cost.
      var meta = [];
      if (t.seconds != null) { meta.push(duration(t.seconds)); s.lastTurn = t.seconds; }
      if (s.usage) {
        meta.push(s.usage.used > s.usage.size ? 'context over its length' : 'context ' + contentPct(s.usage) + '% full');
        if (s.usage.cost) {
          var spent = s.usage.cost.amount - (s.costMark || 0);
          s.costMark = s.usage.cost.amount;
          // A subscription's turn shows no price; Usage has the API-price figure.
          if (spent > 0 && !subscriptionOf(s)) meta.push(money({ amount: spent, currency: s.usage.cost.currency }));
        }
      }
      if (meta.length) {
        r.insertAdjacentHTML('beforeend', '<span class="turn-meta"></span>');
        r.lastChild.textContent = meta.join(' · ');
      }
      // A turn that stopped at the round limit says whose limit, and offers to go on.
      if (!t.error && t.stopReason === 'max_turn_requests') roundLimitStopped(r, name);
      if (s.id === active) drawUsage();
      // A turn the person stopped or steered ends on purpose; its failures are
      // told all the same, its stopping is not.
      var failures = s.failures || [];
      s.failures = [];
      if (!s.loading) headsUp(s, failures, t.error || '');
      // A turn that ended of itself, in a chat that is not being read back,
      // is one the person may now answer. One they stopped or steered is not.
      if (!s.loading && !t.error && t.stopReason !== 'cancelled' && t.stopReason !== 'steered') { forgetSuggestion(s); requestSuggestion(s); }
      // For any other turn nothing is asked, by this or by the window's own asking when it shows the chat.
      else if (!s.loading) { forgetSuggestion(s); s.suggestionAsked = true; }
    });

    /* ---- Signing in to Devin -------------------------------------------------
       When Devin refuses a request until the person signs in, a notice over
       the prompt offers Sign In to Devin. Devin then opens the browser on the
       organisation's sign-in page and the app waits for it to report back.
       The provider status menu also offers sign-in. */
    var signing = false;
    /* outside is a provider that signs in with its own program: the note
       says how, and offers no sign-in of the window's own. */
    function signInNote(state, text, outside) {
      var note = $('signin-note'), go = $('signin-go');
      note.hidden = state === 'hidden';
      if (note.hidden) return;
      go.hidden = !!outside;
      $('signin-title').textContent = state === 'signing-in' ? 'Signing in to ' + agentName() + '…' : state === 'failed' ? 'The sign-in did not complete.' : agentName() + ' needs you to sign in.';
      $('signin-body').textContent = text;
      go.disabled = state === 'signing-in';
      go.textContent = state === 'signing-in' ? 'Waiting for the Browser…' : state === 'failed' ? 'Try Again' : 'Sign In to ' + agentName();
    }
    function signIn() {
      if ($('agent-menu').matches(':popover-open')) $('agent-menu').hidePopover();
      if (signing) return;
      signing = true;
      signInNote('signing-in', agentName() + ' is opening your browser on the sign-in page. Finish signing in there, then come back here.');
      (app().AgentSignIn ? app().AgentSignIn(chatProvider()) : app().SignIn()).then(function () {
        signing = false;
        signInNote('hidden');
        toast('Sign-in was requested. Test Connection in Settings checks whether it completed.', 'positive');
        refreshSessions();
      }).catch(function (err) {
        signing = false;
        signInNote('failed', String(err));
      });
    }
    $('signin-go').addEventListener('click', signIn);
    /* The person can always put the note away. It also goes by itself when
       the provider is signed in (agent:auth, signed-in). */
    $('signin-dismiss').addEventListener('click', function () { signInNote('hidden'); });
    on('agent:auth', function (m) {
      if (m.provider && m.provider !== chatProvider()) return;
      if (m.state === 'signed-in') { signInNote('hidden'); scanProviders(); return; }
      if (m.state === 'failed') { signInNote('failed', m.detail || m.error || 'Sign-in did not complete.'); return; }
      if (m.state === 'required' && !signing && m.outside) {
        signInNote('required', m.detail || agentName() + ' signs in with its own program. Sign in there, then send your message again.', true);
      } else if (m.state === 'required' && !signing) {
        signInNote('required', agentName() + ' requires sign-in before continuing. Sign in through the provider\'s browser page.' + (m.method ? ' Available method: ' + m.method + '.' : ''));
      }
    });

    on('agent:teamsent', function (m) { if (m.message) teamSentCard(S(m.sessionId), { delivered: m.message, text: m.text || '' }); });
    on('agent:sent', function (m) {
      var s = S(m.sessionId);
      if (s.failedHistory) return;
      if (m.stored && app().FoundationChat) {
        if (s.closedView) { s.startupHistoryNeeded = true; return; }
        if (s.boundedDisplay && !following) { s.boundedDisplay.tailMissing = true; navigation.update(); return; }
        sessionLifecycle.refreshDisplay(s, true).catch(fail); return;
      }
      s.current = null;
      if (m.kind === 'queued') message(s, 'you', m.text, 'You, sent when ' + agentName() + ' finished');
      if (m.kind === 'asked') message(s, 'you', m.text, m.label || 'Asked by another chat');
      if (m.kind === 'skill') message(s, 'you', m.text, m.label);
      // Messages the bus delivered are a card each, from their senders; an
      // event without them, from before they were kept, is drawn as before.
      if (m.kind === 'bus' && m.delivered && m.delivered.length) m.delivered.forEach(function (entry) { deliveredCard(s, entry); });
      else if (m.kind === 'bus') message(s, 'you', m.text, m.label || 'Messages from the bus');
    });
    /* A steer waiting for the agent's hooks shows as pending on its row, and
       as delivered once a hook hands it over, or as sent when the turn ended
       before any did and it went as the next message (steers.go). */
    on('agent:steer', function (e) {
      var s = S(e.sessionId);
      if (s.failedHistory) return;
      s.steerRows = s.steerRows || {};
      var m = s.steerRows[e.steer];
      if (!m && e.state === 'pending' && s.unreportedSteers && s.unreportedSteers.length) m = s.steerRows[e.steer] = s.unreportedSteers.shift();
      if (!m) { var li = s.log && s.log.querySelector('[data-steer-id="' + CSS.escape(String(e.steer)) + '"]'); m = li && li._msg; }
      if (!m) return;
      var label = m.li.querySelector('.msg-label');
      label.textContent = e.state === 'pending' && m.waitLabel ? m.waitLabel : e.state === 'pending' && runningSubagents(s) > 0 ? STEER_WAITS_FOR_SUBAGENT : STEER_LABELS[e.state] || label.textContent;
      m.li.dataset.steerId = String(e.steer);
      m.deliveryUnconfirmed = e.state === "failed";
      if (m.deliveryUnconfirmed && m.restorePayload) recoveryButton(m, m.restorePayload);
      m.li.dataset.steer = e.state;
      if (e.state !== 'pending' && e.state !== 'queued') delete s.steerRows[e.steer];
    });
    function titlesChanged(t) { setTitles(t); drawSessions(); controller.refresh(); }
    on('agent:titles', titlesChanged);
    listeners.push(window.dinahHost.onResync(function () {
      if (deleted || !app().State) return null;
      return Promise.resolve(app().State()).then(function (st) { titlesChanged(st.titles); });
    }));

    on('agent:queue', function (q) {
      var s = S(q.sessionId);
      s.queued = q.queued || [];
      if (q.sessionId === active) drawQueue();
    });

    function drawQueue() {
      var s = active && sessions[active], n = s ? s.queued.length : 0;
      $('queue').hidden = n === 0;
      if (n) $('queue-words').textContent = n === 1 ? 'One message waits to be sent when ' + agentName() + ' finishes: "' + s.queued[0] + '"' : n + ' messages wait to be sent when ' + agentName() + ' finishes.';
      renderComposerOptions();
    }


    /* ---- The composer -----------------------------------------------------
       Idle: Send. During active work, keyboard sends steer when the provider
       and model support it, and queue otherwise. The visible Queue and Steer
       controls always choose their named action. Steer adds guidance without cancelling active work.
       Provider adapters or hooks deliver it at their next supported boundary.
       Stop and Steer remains the explicit interruption command. Stop sits
       at the end of the bar. The typing buttons stay off while the box is empty. */
    // steerCarries is whether a steer can carry the box's message now, as
    // CanSteer last said for this chat, or null before it has said.
    var working = false, primaryRequest = 0, lastQueueDecision = '', steerCarries = null;
    function indicatePrimaryAction() {
      var request = ++primaryRequest, id = active;
      function record(can, failure, superseded) {
        if (!working || active !== id || !$('send').classList.contains('btn-primary')) return;
        var signature = JSON.stringify([id, can, failure, superseded]);
        if (signature === lastQueueDecision) return;
        lastQueueDecision = signature;
        if (!app().LogQueueDefault) return;
        try { Promise.resolve(app().LogQueueDefault(id, can, failure, superseded)).catch(function () {}); } catch (error) {}
      }
      function paint(steer, failure) {
        var superseded = request !== primaryRequest || active !== id;
        if (superseded) { record(steer, failure || '', true); return; }
        $('send').classList.toggle('btn-primary', !steer);
        $('steer-send').classList.toggle('btn-primary', steer);
        steerCarries = working && app().CanSteer ? steer : null;
        drawSteerChoice();
        if (steer || !working) lastQueueDecision = '';
        else record(steer, failure || '', false);
      }
      steerCarries = null;
      if (!working || !id || !app().CanSteer) { paint(false); return; }
      Promise.resolve().then(function () { return app().CanSteer(id, collectAttachments($('prompt').value)); }).then(function (can) { paint(!!can); }, function (error) { paint(false, String(error)); });
    }
    function setWorking(w) {
      if (!w && root.contains(document.activeElement) && document.activeElement.closest('[data-command="stop-turn"], [data-view-id="steer-send"]')) $('prompt').focus({ preventScroll: true });
      working = w;
      if (!w && active && sessions[active]) finishWork(sessions[active]);
      $('steer-send').style.visibility = w ? '' : 'hidden';
      $('steer-send').setAttribute('aria-hidden', String(!w));
      $('steer-send').toggleAttribute('inert', !w);
      var stopControl = root.querySelector('.composer-stop');
      stopControl.setAttribute('aria-hidden', String(!w));
      stopControl.toggleAttribute('inert', !w);
      $('send').querySelector('.composer-send-label').textContent = w ? 'Queue' : 'Send';
      $('send').title = w ? 'Queue explicitly. ' + sendKeyName() + ' steers when supported, otherwise queues.' : 'Send (' + sendKeyName() + ')';
      $('prompt').placeholder = promptWords();
      // A turn under way makes a suggested reply out of date.
      if (w && active && sessions[active]) forgetSuggestion(sessions[active]);
      typed();
      renderComposerOptions();
      // Stop appears and goes with the turn in the same frame, not at the
      // next gathered redraw of the page's commands (workbench.js).
      if (window.pudlCommands && window.pudlCommands.changed.now) window.pudlCommands.changed.now();
    }
    // The box grows with its text as every window's box does (composer.js).
    /* The box is sized to its text by composer.js's one listener for
       every textarea; sizing it here as well laid the page out twice a
       keystroke. */
    function typed() {
      var empty = !$('prompt').value.trim() && !skillForm.isOpen() && !(typeof attachments !== 'undefined' && attachments.length);
      $('send').disabled = empty || switchingProvider;
      $('steer-send').disabled = !working || empty || switchingProvider;
      drawSteerChoice();
      indicatePrimaryAction();
      saveDraft();
      drawSuggestion();
    }
    $('prompt').addEventListener('input', typed);
    /* Steer says when its message will wait, and Stop and Send in the bar's
       Turn group offers to stop the turn and send the message as the next
       prompt instead. A steer waits for the turn to end when it cannot carry
       the message, as with pictures and files the agent cannot take as
       steering (CanSteer, steering_io.go), and waits for the subagent while
       one runs, since the agent's hooks hand nothing over until its last
       subagent stops (internal/bus/subagents.go). */
    // Only a message in the box can wait, so an empty box offers nothing.
    function steerWaitsForTurn() { return working && steerCarries === false && !$('steer-send').disabled; }
    function steerWaitsForSubagent() { return working && runningSubagents(active && sessions[active]) > 0; }
    function stopAndSendOffered() { return steerWaitsForTurn() || steerWaitsForSubagent(); }
    var steerChoice = '';
    function drawSteerChoice() {
      // The bar is redrawn when Stop and Send appears, goes, or turns on or off.
      var offered = stopAndSendOffered(), choice = offered ? ($('steer-send').disabled ? 'off' : 'on') : '';
      // Steer is off while the box is empty, so the cannot-carry case only
      // arises with a message; a subagent's case shows Stop and Send off.
      if (choice !== steerChoice) { steerChoice = choice; if (window.pudlCommands) window.pudlCommands.changed(); }
      var files = typeof attachments !== 'undefined' ? attachments : [];
      // A steer carries only pictures, PDFs and text files, and only to an
      // agent documented to read them (steer_files.go).
      var steerable = function (a) { var t = String(a.mimeType || '').toLowerCase(); return a.kind === 'file' && (/^image\/(png|jpeg|gif|webp)$/.test(t) || t === 'application/pdf' || /^text\//.test(t) || t === 'application/json'); };
      var title = steerWaitsForTurn()
        ? (!files.length ? "Steering can't reach the agent now, so this message waits for the turn to end (Ctrl+Shift+Enter)."
          : files.every(steerable) ? "This agent can't take pictures or files as steering, so this message waits for the turn to end (Ctrl+Shift+Enter)."
          : "Only pictures, PDFs and text files can be sent as steering, so this message waits for the turn to end (Ctrl+Shift+Enter).")
        : steerWaitsForSubagent()
          ? 'Give the agent this message when its subagent finishes. It waits until then (Ctrl+Shift+Enter).'
          : 'Give the agent this message now, while it keeps working (Ctrl+Shift+Enter)';
      if ($('steer-send').title !== title) $('steer-send').title = title;
    }
    // A subagent starting or ending changes what Steer does, without typing.
    on('agent:subagent', function () { drawSteerChoice(); });

    /* ---- A suggested reply ------------------------------------------------
       When a turn ends in this chat, a judge may propose what the person
       says next (docs/plans/reply-suggestions.md, judge_reply.go). The
       suggestion is kept on the session and drawn over the empty box. It is
       never the box's text until Tab takes it: the box's text is the draft,
       the history, Send's state and what steering is checked with. Nothing
       moves when a suggestion arrives. Esc drops it, typing hides it, and a
       turn under way forgets it. A chat that reports to a lead gets none,
       since its lead answers it. */
    // A function, since the box's words are wanted before this line is reached.
    function promptWords() { return 'Say what you want the agent to do, or type / for a skill.'; }
    var suggestionBlanked = false;   // the box's placeholder was emptied for a suggestion
    function suggestionOf() { var s = active && sessions[active]; return s && s.suggestion && s.suggestion.text ? s.suggestion : null; }
    function suggestionShown() { return !!suggestionOf() && !working && !$('prompt').value && !skillForm.isOpen() && !teamPanel.isPending(); }
    function drawSuggestion() {
      var box = $('prompt'), ghost = $('reply-suggestion'), cap = $('reply-suggestion-key'), help = $('reply-suggestion-help');
      if (!ghost) return;
      var shown = suggestionShown(), text = shown ? suggestionOf().text : '';
      // Each is written only when it changes, since this runs at every keystroke.
      if (ghost.hidden === shown) ghost.hidden = !shown;
      if (cap.hidden === shown) cap.hidden = !shown;
      if (ghost.textContent !== text) ghost.textContent = text;
      var words = shown ? 'A reply is suggested. Press Tab to use it, or Escape to drop it. It reads: ' + text : '';
      if (help.textContent !== words) help.textContent = words;
      if (shown) {
        // The suggestion's words start where the box's own would.
        var cs = getComputedStyle(box), padding = cs.paddingTop + ' 4.2rem ' + cs.paddingBottom + ' ' + cs.paddingLeft;
        if (ghost.style.padding !== padding) ghost.style.padding = padding;
        if (ghost.style.lineHeight !== cs.lineHeight) ghost.style.lineHeight = cs.lineHeight;
        if (box.placeholder) { box.placeholder = ''; suggestionBlanked = true; }
      } else if (suggestionBlanked) {
        suggestionBlanked = false;
        // A skill's form may have given the box its own words meanwhile.
        if (!box.placeholder) box.placeholder = promptWords();
      }
    }
    function forgetSuggestion(s) {
      s.suggestion = null; s.suggestionAsked = false;
      s.suggestionTurn = (s.suggestionTurn || 0) + 1;   // an answer still on its way is for an earlier turn
    }
    function requestSuggestion(s) {
      if (!s || s.suggestionAsked || !app().SuggestReply || teamPanel.isMember()) return;
      s.suggestionAsked = true;
      var turn = s.suggestionTurn = (s.suggestionTurn || 0) + 1;
      Promise.resolve().then(function () { return app().SuggestReply(s.id); }).then(function (r) {
        if (deleted || s.suggestionTurn !== turn || s.working) return;
        s.suggestion = r && r.text ? { text: r.text, call: r.call } : null;
        if (s.id === active) drawSuggestion();
      }).catch(function () { /* A suggestion that could not be made is no suggestion. */ });
    }
    function suggestionOutcome(s, suggestion, outcome) {
      if (!app().ReplySuggestionOutcome || !suggestion.call) return;
      Promise.resolve().then(function () { return app().ReplySuggestionOutcome(s.id, suggestion.call, outcome); }).catch(function () { /* The record is for measuring; the reply is the person's either way. */ });
    }
    function takeSuggestion() {
      var s = sessions[active], suggestion = s.suggestion, box = $('prompt');
      s.suggestion = null;
      box.value = suggestion.text;
      typed();
      box.setSelectionRange(box.value.length, box.value.length);
      suggestionOutcome(s, suggestion, 'taken');
    }
    function dropSuggestion() {
      var s = sessions[active], suggestion = s.suggestion;
      s.suggestion = null;
      drawSuggestion();
      suggestionOutcome(s, suggestion, 'dropped');
    }

    var context = null;     // the document picked in the sidebar
    function ensureSession() {
      var s = active && sessions[active];
      if (s && s.info.open) return Promise.resolve(s);
      // A chat that is opening is in the engine as soon as it is announced, and the engine holds a message sent
      // to it while it loads; the page waits only for that announcement, not for the history.
      if (s && s.holding) return new Promise(function (resolve) {
        (function wait() { if (s.info.open || !s.holding) resolve(s); else setTimeout(wait, 50); })();
      });
      if (s && s.moved && !s.moved.providerMissing && !s.info.open) return continueMoved(s);
      if (s && !s.info.open) return openSession(active);
      return newSession();
    }
    /* continueMoved continues a chat moved here from another computer as
       its first message here is sent: a new session with its provider and
       model, briefed from its saved history, takes its place in this window
       as a switch's does (applyContinuation). The history already shows the
       line saying the chat moved, so no line is added, and nothing moves. */
    async function continueMoved(before) {
      if (!app().ContinueMovedChat) return null;
      switchingProvider = true; renderComposerOptions(); typed();
      try {
        var result = await app().ContinueMovedChat(before.id);
        if (deleted || active !== before.id) return null;
        before.moved = null;
        await applyContinuation(before, { result: result, provider: (result.session && result.session.provider) || sessionProvider(before), recovery: true, note: '' });
        return sessions[active];
      } finally {
        switchingProvider = false;
        if (!deleted) { renderComposerOptions(); typed(); }
      }
    }

    function restoreSubmission(keep) {
      if (keep.document && context && context !== keep.document) {
        toast('Clear the current document before restoring this submission.', 'warn'); return false;
      }
      var box = $('prompt');
      box.value += (box.value.trim() ? '\n\n' : '') + keep.text;
      attachments = attachments.concat(keep.files || []);
      mentionPicker.setSelected(mentionPicker.selected().concat(keep.mentions || []));
      if (keep.document) setContext(keep.document);
      drawAttachments(); typed(); box.focus(); return true;
    }
    function recoveryButton(m, keep) {
      if (m.recoveryAttached) return;
      m.recoveryAttached = true;
      m.restorePayload = keep;
      var button = document.createElement('button');
      button.type = 'button'; button.className = 'btn btn-sm steer-recover';
      button.textContent = 'Copy to Draft';
      button.addEventListener('click', function () { restoreSubmission(keep); });
      m.li.appendChild(button);
    }
    function bindSteeringDismiss(li, id, button, s) {
      button.addEventListener('click', function () {
        app().DismissSteering(s.id, id).then(function () {
          if (s.closedView) {
            var row = s.closedView.model.rows().find(function (entry) { return String(entry.steeringRecovery) === String(id); });
            if (row) s.closedView.model.remove(row.id);
          } else li.remove();
        }).catch(fail);
      });
    }
    async function recoverSteering() {
      if (!active || !app().RecoverSteering) return;
      var s = S(active);
      if (s.working || s.loading) return;
      try {
        var records = await app().RecoverSteering(s.id);
        if (deleted || s.view !== controller || s.closedView) return;
        for (var record of records || []) {
          if (s.log.querySelector('[data-steering-recovery="' + CSS.escape(String(record.id)) + '"]')) continue;
          var payload = JSON.parse(record.payload);
          var m = message(s, 'you', payload.text, record.state === 'queued' ? 'You, recovered follow-up (not resent)' : 'You, recovered steering (delivery unconfirmed; not resent)');
          m.li.dataset.steeringRecovery = record.id;
          recoveryButton(m, { text: payload.text, files: payload.attachments || [], document: payload.document });
          var dismiss = document.createElement('button');
          dismiss.type = 'button'; dismiss.className = 'btn btn-sm steer-dismiss'; dismiss.textContent = 'Dismiss';
          bindSteeringDismiss(m.li, record.id, dismiss, s);
          m.li.appendChild(dismiss);
        }
      } catch (err) { fail(err); }
    }
    /* While the chat's history loads behind the saved copy, the window says so in its title bar, since its
       controls are those of the chat as it was and change when the load ends. It is drawn on its own, since
       drawing the whole window again also moves the logs. */
    /* Loading stands just before the chat's status chip, whichever of the
       two an update drew first; it is moved only when it is out of place. */
    function orderLoadingChip(group) {
      var loading = group.querySelector(':scope > .chat-loading-chip'), status = group.querySelector(':scope > .chat-working-chip');
      if (loading && status && loading.nextElementSibling !== status) group.insertBefore(loading, status);
    }
    function drawLoadingChip() {
      var win = root.closest('[data-win]'), group = win && win.querySelector('.win-head > .win-statuses');
      if (!group) return;
      var s = active && sessions[active], el = group.querySelector('.chat-loading-chip');
      if (!el) { el = document.createElement('span'); el.className = 'win-status chat-loading-chip'; group.appendChild(el); }
      orderLoadingChip(group);
      if (!el.firstChild) { el.innerHTML = '<span class="spinner" aria-hidden="true"></span><span>Loading</span>'; el.setAttribute('role', 'status'); }
      el.title = 'The rest of this chat is still loading in the background. Its controls may change when it finishes.';
      el.hidden = !(s && (s.loading || s.restoring));
    }
    function send(how) {
      if (teamPanel.isPending()) return;
      if (switchingProvider) return;
      var pickedSkill = skillForm.skill() || selectedSkill;
      var text = $('prompt').value.trim();
      if (skillForm.isOpen()) {
        text = assemble(true);
        if (!text) { toast('Fill in the fields marked in red, or press Esc to type the command by hand.', 'warn'); return; }
        skillForm.clear();
        setWorking(working);
      }
      var atts = collectAttachments(text);
      if (!text && !atts.length) return;
      if (window.dinahUIState) window.dinahUIState.releaseScroll($('activity'));
      var doc = context;
      var names = atts.map(function (a) { return a.name; });
      var shown = text + (doc ? '\n\n*Document: ' + doc.title + (doc.selection ? ', the selected passage' : '') + '*' : '') + (names.length ? '\n\n*Attached: ' + names.join(', ') + '*' : '');
      var keep = { text: text, files: attachments.slice(), mentions: mentionPicker.selected().slice(), document: doc };
      var submittedRow = null, submittedSession = null;
      $('prompt').value = '';
      attachments = [];
      mentionPicker.setSelected([]);
      drawAttachments();
      typed();
      recall.push(text);
      ensureSession().then(async function (s) {
        await drainAgentEvents();
        submittedSession = s;
        if (!s) { $('prompt').value = keep.text; attachments = keep.files; mentionPicker.setSelected(keep.mentions); drawAttachments(); typed(); return; }
        if (pickedSkill && pickedSkill.id && text.split(/\s/,1)[0] === '/' + pickedSkill.name && app().PrepareSkill) {
          try {
            text = app().PrepareChatSkill
              ? await app().PrepareChatSkill(pickedSkill.id, pickedSkill.revision || '', s.info.cwd || workspace, chatProvider(), text)
              : await app().PrepareSkill(pickedSkill.id, pickedSkill.revision || '', s.info.cwd || workspace, text);
          } catch (err) {
            $('prompt').value = keep.text; attachments = keep.files; mentionPicker.setSelected(keep.mentions);
            drawAttachments(); typed(); throw err;
          }
        }
        selectedSkill = null;
        /* A chat mentioned for asking whose window was restored with the
           layout is not connected to its agent yet; it is connected now, as
           Reconnect Now would, so that the agent can ask it. */
        for (const at of atts) {
          var target = at.kind === 'chat' && sessions[at.sessionId];
          if (!target || target.info.open) continue;
          if (!(await openResolvedSession(at.sessionId, false, true))) {
            $('prompt').value = keep.text; attachments = keep.files; mentionPicker.setSelected(keep.mentions);
            drawAttachments(); typed();
            throw new Error('"' + at.name + '" could not be reconnected to its agent, so it cannot be asked: ' + (target.failed || 'the agent did not open it'));
          }
        }
        if (how === 'auto' && s.working) {
          var canSteer = false;
          try { canSteer = !!(app().CanSteer && await app().CanSteer(s.id, atts)); } catch (_) {}
          how = canSteer ? 'steer' : 'queue';
        }
        s.current = null;
        var call, m;
        // A chat still loading its history holds the message in the engine's queue, which shows it as waiting
        // and sends it when the load ends; the page draws it then, where it belongs after the history.
        if (s.holding) call = app().Send(s.id, text, doc, atts);
        else if (!s.working) { m = message(s, 'you', shown); call = app().Send(s.id, text, doc, atts); }
        else if (how === 'queue') call = app().Queue(s.id, text, doc, atts);
        else if (how === 'stop-steer') { m = message(s, 'you', shown, 'You, stopping the step to steer'); call = app().StopAndSteer(s.id, text, doc, atts); }
        else {
          // The row says at once when the steer will wait, and for what.
          var carries = true;
          try { carries = !app().CanSteer || !!(await app().CanSteer(s.id, atts)); } catch (_) { carries = false; }
          var waitLabel = !carries ? STEER_WAITS_FOR_TURN : runningSubagents(s) > 0 ? STEER_WAITS_FOR_SUBAGENT : '';
          m = message(s, 'you', shown, waitLabel || 'You, steering');
          m.waitLabel = waitLabel;
          m.li.dataset.steerSubmission = String(++steerSubmissionSerial);
          m.restorePayload = keep;
          // A steer the agent's hooks will hand over is reported as pending,
          // then delivered (agent:steer); the oldest unreported one is its row.
          (s.unreportedSteers = s.unreportedSteers || []).push(m);
          call = app().Steer(s.id, text, doc, atts);
        }
        if (m) { m.raw = text; m.doc = doc; m.images = atts.filter(function (at) { return /^image\/(png|jpeg|gif|webp|bmp)$/i.test(at.mimeType || '') && at.data; }); dirty.add(m); scheduleDraw(); scroll(true); }
        submittedRow = m;
        return call;
      }).catch(async function (err) {
        await drainAgentEvents();
        var submission = submittedRow && submittedRow.li.dataset.steerSubmission;
        if (submission && submittedSession && submittedSession.closedView) {
          var retained = submittedSession.closedView;
          var stored = retained.model.rows().find(function (row) { return row.submissionId === submission; });
          if (stored) {
            stored.restorePayload = keep;
            if (!stored.deliveryUnconfirmed) { stored.label = 'You (not sent)'; stored.steerState = 'rejected'; }
            stored.deliveryUnconfirmed = true; stored.presentation = null;
            retained.unreportedSteers = retained.unreportedSteers.filter(function (id) { return id !== stored.id; });
          }
          fail(err); return;
        }
        if (submission && submittedSession && submittedSession.log) {
          var current = submittedSession.log.querySelector('[data-steer-submission="' + CSS.escape(submission) + '"]');
          if (current && current._msg) submittedRow = current._msg;
        }
        if (submittedSession && submittedRow && !submittedRow.deliveryUnconfirmed) {
          submittedSession.unreportedSteers = (submittedSession.unreportedSteers || []).filter(function (row) { return row !== submittedRow; });
        }
        if (submittedRow && submittedRow.deliveryUnconfirmed) {
          recoveryButton(submittedRow, keep);
        } else {
          var restored = !$('prompt').value.trim() && !attachments.length && !mentionPicker.selected().length && restoreSubmission(keep);
          if (restored) {
            if (submittedRow) submittedRow.li.querySelector('.msg-label').textContent = 'You (not sent; restored to draft)';
          } else {
              var retainedRow = submittedRow;
              if (!retainedRow && submittedSession) retainedRow = message(submittedSession, 'you', keep.text, 'You (not sent)');
              if (!retainedRow) {
              var note = document.createElement('div'); note.textContent = 'Unsent message: ' + keep.text;
                $('activity').appendChild(note); retainedRow = { li: note };
            }
              recoveryButton(retainedRow, keep);
          }
        }
        fail(err);
      });
    }
    /* ---- Skills -----------------------------------------------------------
       The skills menu lists the workspace's skills first (read from its
       .devin/skills folder, so it works before Devin starts), then Devin's own
       commands and the skills Devin imports from other tools, as Devin last
       offered them. The same list pops up over the prompt when a "/" starts a
       word there; "\/" or a slash inside a word stays plain text. */
    var skills = [], selectedSkill = null, skillProblems = [], skillLoad = 0, skillsRequested = false;
    function requestSkills(force) {
      if (skillsRequested && force !== true) return Promise.resolve();
      skillsRequested = true; return loadSkills();
    }
    $('prompt').addEventListener('focus', function () {
      if (!document.body.hasAttribute('aria-busy')) requestSkills();
    });
    $('prompt').addEventListener('pointerdown', function () { requestSkills(); });
    $('prompt').addEventListener('input', function () { if ($('prompt').value.includes('/')) requestSkills(); });
    var GROUPS = [['mine', 'My Skills'], ['workspace', 'Workspace Skills'], ['personal', 'My Agent Skills'], ['', 'Agent Commands'], ['imported', 'From Other Tools']];
    /* The group of the commands an agent offers is the one of the provider whose facts say it has commands of its
       own, under that provider's name; the skills it lists have that provider's id as their source. */
    function updateSkillGroups() {
      var own = providers.filter(function (p) { return p.facts && p.facts.ownCommands; })[0];
      GROUPS[3][0] = own ? own.id : ''; GROUPS[3][1] = own && own.name ? own.name : 'Agent Commands';
    }
    skillGroupUpdates.add(updateSkillGroups);
    listeners.push(function () { skillGroupUpdates.delete(updateSkillGroups); });
    updateSkillGroups();
    function loadSkills() {
      if (!(active && sessions[active] && sessions[active].info.open) && !skillsRequested) return Promise.resolve();
      var requestedProvider = chatProvider(), requestedWorkspace = workspace, request = ++skillLoad;
      return (app().SkillCatalog ? dinahSkills.forChat(workspace, requestedProvider) : app().SkillsForProviderAt ? app().SkillsForProviderAt(workspace, requestedProvider) : app().SkillsAt(workspace)).then(function (l) {
        if (request !== skillLoad || chatProvider() !== requestedProvider || workspace !== requestedWorkspace) return;
        skills = l || []; skillProblems = skills.problems || []; skillsChanged();
      }).catch(function (err) {
        if (request !== skillLoad) return;
        skills = []; skillProblems = [String(err && err.message || err)]; skillsChanged();
      });
    }
    on('agent:commands', function () { loadSkills(); });
    listeners.push(window.dinahHost.onResync(function () { return deleted ? null : loadSkills(); }));

    function skillRows(host, list, onPick, selected) {
      GROUPS.forEach(function (g) {
        var mine = list.filter(function (s) { return s.source === g[0]; });
        if (!mine.length) return;
        var h = document.createElement('div');
        h.className = 'md-section-label';
        h.textContent = g[1];
        host.appendChild(h);
        mine.forEach(function (s) {
          var r = document.createElement('div');
          r.className = 'md-row skill-row';
          r.setAttribute('role', 'option');
          r.innerHTML = '<a class="md-item" href="#"><span class="skill-name"></span><span class="md-meta"></span></a>';
          r.querySelector('.skill-name').textContent = '/' + s.name + (s.hint ? ' ' + s.hint : '');
          r.querySelector('.md-meta').textContent = (s.description || '').trim() + (s.origin ? ' · ' + s.origin : '');
          r.dataset.skill = s.name;
          if (selected === (s.id || s.name)) r.setAttribute('aria-selected', 'true');
          r.firstChild.addEventListener('mousedown', function (e) { e.preventDefault(); });
          r.firstChild.addEventListener('click', function (e) { e.preventDefault(); onPick(s.id || s.name); });
          host.appendChild(r);
        });
      });
    }

    /* The Skills menu's rows, as the toolbar's Skills command gives them: the
       templates and the skills under their groups' headings, each with its
       description as the row's second line, then the templates'
       own commands. The "/" pop-up over the box offers the same list,
       narrowed as the person types. */
    function skillItems() {
      var out = [];
      if (skillProblems.length) out.push({ id: 'skills-error', label: 'Skills could not be fully loaded', disabled: true, reason: skillProblems.join('\n') });
      out.push({ id: 'skills-refresh', label: 'Refresh Skills', run: function () { return requestSkills(true); } });
      if (templates.length) out.push({ heading: 'My Templates' });
      templates.forEach(function (t) {
        out.push({ id: 'template-' + t.name, label: t.name, detail: t.text.split('\n')[0], run: function () { insertTemplate(t.name, null); } });
      });
      if (!skills.length) out.push({ id: 'skills-none', label: 'No Skills Yet', disabled: true, reason: 'No skills were found in this workspace.' });
      GROUPS.forEach(function (g) {
        var mine = skills.filter(function (s) { return s.source === g[0]; });
        if (!mine.length) return;
        out.push({ heading: g[1] });
        mine.forEach(function (s) {
          var about = (s.description || '').trim() + (s.origin ? ' · ' + s.origin : '');
          out.push({ id: 'skill-' + (s.id || s.name), label: '/' + s.name + (s.hint ? ' ' + s.hint : ''), detail: about || undefined, run: function () { insertSkill(s.id || s.name, null); } });
        });
      });
      out.push('-',
        { id: 'save-template', label: 'Save the Prompt as a Template…', run: function () { openTemplates($('prompt').value); } },
        'my-templates');
      return out;
    }
    function skillsChanged() { if (window.pudlCommands) window.pudlCommands.changed(); mentionPicker.refreshSkills(); }

    const templateEditor = window.dinahChatTemplates.create({
      app, element: $, hidePop: () => hidePop(), typed, skillsChanged, toast, fail,
      templates: () => templates, setTemplates: value => { templates = value; }
    });
    const { templateRows, insertTemplate, openTemplates } = templateEditor;

    const skillForm = window.dinahChatSkillForm.create({
      element: $, viewPrefix, typed, send,
      refreshWorking: () => setWorking(working)
    });
    const { openForm, closeForm, assemble } = skillForm;

    // Puts "/name " in the box: in place of the "/word" being typed, or at
    // the start of what is there. A skill with an argument-hint opens its form
    // instead, when the box has nothing else in it.
    function insertSkill(name, tok) {
      var sk = skills.find(function (s) { return s.id === name; }) || skills.find(function (s) { return s.name === name; });
      selectedSkill = sk || null;
      name = sk ? sk.name : name;
      var box = $('prompt'), v = box.value, ins = '/' + name + ' ';
      var rest = tok ? (v.slice(0, tok.start) + v.slice(tok.end)).trim() : v.replace(/^\/\S*\s*/, '').trim();
      if (sk && sk.hint && !rest) {
        hidePop();
        box.value = '';
        typed();
        if (openForm(sk)) return;
      }
      if (tok) {
        box.value = v.slice(0, tok.start) + ins + v.slice(tok.end);
        box.setSelectionRange(tok.start + ins.length, tok.start + ins.length);
      } else {
        // The words after the slash command, untrimmed, follow the skill.
        var after = v.replace(/^\/\S*\s*/, '');
        box.value = ins + after;
        box.setSelectionRange(box.value.length, box.value.length);
      }
      hidePop();
      typed();
      box.focus();
    }

    const mentionPicker = window.dinahChatMentions.create({
      app, element: $, productName, sessions, normalizedWorkspace, title, workspaceLabel,
      typed, GROUPS, templateRows, insertTemplate, skillRows, insertSkill, skillForm, closeForm,
      active: () => active, workspace: () => workspace, deleted: () => deleted,
      skills: () => skills, skillProblems: () => skillProblems, templates: () => templates
    });
    const { refreshMentions, loadAppletMentions, showMentions, wordToken, hidePop } = mentionPicker;

    /* ---- Paste and drop ---------------------------------------------------
       A screenshot pasted into the box, or files dropped on the chat, go with
       the next message. The Go side sends an image as an image, a text file
       embedded, and anything else saved into the workspace and linked, by
       what Devin says it takes. */
    var attachments = [];   // { kind: 'file', name, mimeType, data, size, thumb } or { kind: 'resource', name, ref }
    /* The chips are the shared box's (composer.js, attachments), which a
       group chat's box uses too. Drawing them saves the draft. */
    var chips = window.dinahComposer.attachments({
      host: $('attachments'),
      get: function () { return attachments; },
      set: function (list) { attachments = list; },
      changed: function () { typed(); },
      drawn: function () { saveDraft(); },
      alive: function () { return !deleted; },
      toast: function (text) { toast(text, 'warn'); },
      // The chat's provider's limit on the files in one message.
      limit: function () { var l = fileLimits[chatProvider()]; return l && l.limit > 0 ? { max: l.limit, reason: l.reason } : null; },
      // The engine says whether the chat's model can read pictures, from what the provider documents (ChatImageInput:
      // yes, no or unknown). Only a model that cannot is warned about, and no provider or model is named.
      note: function (list) {
        var s = active && sessions[active];
        if (!s || s.imageInput !== 'no' || !list.some(function (a) { return a.thumb; })) return '';
        return { text: 'This chat\'s model can\'t read pictures. Choose one that can, or remove the picture.', warn: true };
      }
    });
    // Asked when a picture is attached and when the chat's information changes, since the model can change.
    function askImageInput() {
      var s = active && sessions[active];
      if (!s || !app().ChatImageInput || !attachments.some(function (a) { return a.thumb; })) return;
      var id = s.id;
      Promise.resolve(app().ChatImageInput(id)).then(function (answer) {
        if (sessions[id] !== s || s.imageInput === answer) return;
        s.imageInput = answer; chips.draw();
      }).catch(function () {});
    }
    function addFiles(list) { chips.add(list); askImageInput(); }
    function drawAttachments() { chips.draw(); }
    function paste(e) {
      var target = e.target && e.target.closest ? e.target : null;
      var win = root.closest('[data-win]'), owner = target && target.closest('[data-win]');
      var dialog = target && target.closest('dialog, [role="dialog"]');
      if (!win || (owner && owner !== win) || (dialog && dialog !== win)) return;
      var field = target && target.closest('input, textarea, [contenteditable="true"]');
      if (field && field !== $('prompt')) return;
      var cd = e.clipboardData;
      if (!cd) return;
      var files = chips.clipboardFiles(cd);
      if (!files.length) return;
      // Keep text's native insertion in the composer when the clipboard has
      // both text and a picture. The picture must not be silently discarded.
      if (field !== $('prompt') || !cd.getData('text/plain')) e.preventDefault();
      addFiles(files);
    }
    chips.dropOn(root.querySelector('.chat-pane'), function () { $('prompt').focus(); });
    // The box's Edit menu, whose Paste attaches a copied picture as Ctrl+V does (composer.js).
    window.dinahComposer.editMenu($('prompt'), { attach: addFiles });
    // The Add button: files from the computer through the system's file
    // dialog, or anything the @ pop-up offers, which it opens in the box.
    $('file-pick').addEventListener('change', function () {
      addFiles($('file-pick').files);
      $('file-pick').value = '';
      $('prompt').focus();
    });
    function pickComputerFiles() {
      return chips.pick($('file-pick')).then(function () { if (!deleted) $('prompt').focus(); });
    }
    /* Add › Browse the Workspace…: the Open dialog, from which anything in
       Dinah's workspaces goes with the message by its place there,
       and From Your Computer… adds files as Files From This Computer… does. */
    function browseToAttach() {
      dinahFilePicker.pick({ mode: 'open', any: true, title: 'Attach', okLabel: 'Attach',
        commit: function (choice) {
          if (choice.computer) return pickComputerFiles().then(function () { return true; });
          if (choice.node && choice.node.ref) {
            var ref = choice.node.ref;
            if (!attachments.some(function (a) { return a.kind === 'resource' && a.ref.sourceId === ref.sourceId && a.ref.path === ref.path && a.ref.workspaceId === ref.workspaceId; })) {
              attachments.push({ kind: 'resource', name: choice.node.title || choice.node.name || ref.path, ref: ref });
            }
            drawAttachments();
            typed();
            $('prompt').focus();
            return true;
          }
          throw new Error('Choose a document or a file in the list, or From Your Computer… for a file on this computer.');
        }
      }).catch(fail);
    }
    /* Add › Search… and Add › Applets…: an "@" typed at the caret, with the
       list it offers. */
    function addMention(what) {
      var box = $('prompt'), v = box.value, at = box.selectionStart;
      var gap = at > 0 && !/\s/.test(v[at - 1]) ? ' ' : '';
      box.value = v.slice(0, at) + gap + '@' + v.slice(box.selectionEnd);
      var c = at + gap.length + 1;
      box.focus();
      box.setSelectionRange(c, c);
      typed();
      if (what === 'applets') {
        if (mentionPicker.catalogFailed()) loadAppletMentions();
        showMentions(wordToken('@'), 'applets');
      } else showMentions(wordToken('@'), 'all');
    }
    // The Add menu's rows, with what each adds as their second line.
    function addItems() {
      return dinahComposer.addItems({ full: chips.full, fullReason: chips.fullReason,
        files: function () { return pickComputerFiles().catch(fail); }, browse: browseToAttach, mention: addMention });
    }

    // A file dropped anywhere else in the window is not opened as a page.

    // What goes with the message: the files, and the mentions still named in
    // its text.
    function collectAttachments(text) {
      return attachments.map(function (a) {
        return a.kind === 'resource' ? { kind: 'resource', name: a.name, ref: a.ref } : { kind: 'file', name: a.name, mimeType: a.mimeType, data: a.data };
      })
        .concat(mentionPicker.selected().filter(function (m) {
          if (m.att.kind !== 'applet' && m.att.kind !== 'window' && m.att.kind !== 'chat') return text.indexOf(m.ins) >= 0;
          var token = m.ins.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
          return new RegExp('(^|\\s)' + token + '(?=$|[\\s.,!?;:)\\]}])').test(text);
        }).map(function (m) { return m.att; }));
    }

    $('composer').addEventListener('submit', function (e) { e.preventDefault(); send(e.submitter && e.submitter === $('send') ? 'queue' : 'auto'); });
    $('steer-send').addEventListener('click', function () { send('steer'); });

    /* Prompt history. Up in the box, with the caret on its first line, brings
       back this chat's previous prompt; Down, from the last line, goes forward
       again, back to what was being typed. A line that wraps counts as the
       lines it shows. The history outlasts a restart, and a chat continued
       from another keeps the earlier chat's prompts. A new chat starts with
       none. The keys are the shared box's (composer.js); a chat's entries
       are the texts of its prompts. */
    var recall = window.dinahComposer.history(function () { return $('prompt').value; }, function (text) { $('prompt').value = text; typed(); });
    if (app().FoundationChat) {
      recall = window.dinahComposer.remoteHistory({
        chat: function () { return active; }, read: function () { return $('prompt').value; },
        write: function (text) { $('prompt').value = text; typed(); }, error: fail,
        references: function (id, cursor, newer) { return app().ReadChatDisplayPrompts(id, cursor, newer); },
        range: function (id, source, offset) { return app().ReadChatDisplayText({ chatId: id, source: source, offset: offset }); }
      });
      $('prompt').addEventListener('input', function () { recall.input(); });
    }

    /* The chat's unsent draft is kept across a restart (composer.js,
       keeper), by the chat's session, or as "new" for a chat that has none
       yet. The draft is the box's text, or the text Up set aside while an
       earlier prompt is in the box, with the mentions chosen for it and the
       workspace documents attached to it. Files attached from the computer
       or pasted are not kept: their contents, up to 25 MB each, are held only
       in memory, and the saved UI state is bounded at 32 MiB in all. Sending
       empties the box, which drops the draft. */
    var draftKeeper = null;
    function draftKey() { return 'chat:' + (active || 'new'); }
    function saveDraft() {
      // A chat closed for good, such as an early view of a session that
      // another chat took, saves nothing over the chat that has the session.
      if (!draftKeeper || deleted) return;
      draftKeeper.rekey(draftKey());
      var text = recall.draft($('prompt').value) || '';
      var resources = attachments.filter(function (a) { return a.kind === 'resource'; }).map(function (a) { return { kind: 'resource', name: a.name, ref: a.ref }; });
      var used = mentionPicker.selected().filter(function (m) { return text.indexOf(m.ins) >= 0; });
      draftKeeper.save(text.trim() || resources.length ? { text: text, mentions: used, resources: resources } : null);
    }
    // A draft saved before a restart comes back into an empty box.
    function restoreDraft(value) {
      if ($('prompt').value || attachments.length) { saveDraft(); return; }
      $('prompt').value = String(value.text || '');
      mentionPicker.setSelected(Array.isArray(value.mentions) ? value.mentions : []);
      attachments = Array.isArray(value.resources) ? value.resources : [];
      drawAttachments(); typed();
    }
    /* Closing a page keeps the complete in-memory draft, including file
       bytes that the restart keeper intentionally does not persist. */
    function draftState() {
      var box = $('prompt');
      return { text: box.value, attachments: attachments, mentions: structuredClone(mentionPicker.selected()),
        document: context && structuredClone(context), skillForm: skillForm.snapshot(), selectedSkill: selectedSkill && structuredClone(selectedSkill), selectionStart: box.selectionStart, selectionEnd: box.selectionEnd,
        selectionDirection: box.selectionDirection, scrollTop: box.scrollTop,
        recall: { entries: recall.entries.slice(), at: recall.at, typing: recall.typing } };
    }
    function restoreDraftState(value) {
      var box = $('prompt'), history = value.recall || {};
      attachments = value.attachments || [];
      mentionPicker.setSelected(value.mentions || []);
      recall.entries = history.entries || []; recall.at = history.at == null ? -1 : history.at; recall.typing = history.typing == null ? null : history.typing;
      box.value = value.text || '';
      selectedSkill = value.selectedSkill || null; skillForm.restore(value.skillForm);
      setContext(value.document || null);
      drawAttachments(); typed();
      box.setSelectionRange(value.selectionStart || 0, value.selectionEnd || 0, value.selectionDirection || 'none');
      box.scrollTop = value.scrollTop || 0;
    }
    function loadRecall() {
      var id = active;
      if (app().FoundationChat) return id ? recall.load().catch(fail) : Promise.resolve([]);
      if (!id || !app().ChatHistory) return Promise.resolve(recall.entries);
      return app().ChatHistory(id).then(function (texts) {
        if (active === id) recall.set(texts);
        return recall.entries;
      });
    }
    // The prompt's keys, for Help › Keyboard Shortcuts.
    if (window.dinahCommands && window.dinahCommands.addHelp) {
      window.dinahCommands.addHelp('Chat', [
        { label: 'Send', key: 'Ctrl+Enter' },
        { label: 'Send, When Settings › Chat Says Enter Sends', key: 'Enter' },
        { label: 'A New Line, When Enter Sends', key: 'Shift+Enter' },
        { label: 'Steer the Turn Under Way', key: 'Ctrl+Shift+Enter' },
        { label: 'Stop the Turn Under Way', key: 'Esc' },
        { label: 'An Earlier or Later Prompt, From the First or Last Line', key: 'Up / Down' },
        { where: 'Rename Box', label: 'Keep or Drop the New Name', key: 'Enter / Esc' },
        { where: 'Skills and @ List', label: 'Choose', key: 'Up / Down, then Enter or Tab' },
        { where: 'Skills and @ List', label: 'Close the List', key: 'Esc' },
        { where: 'Skill Form', label: 'Close the Form', key: 'Esc' },
        { where: 'Suggested Reply', label: 'Use the Suggestion', key: 'Tab' },
        { where: 'Suggested Reply', label: 'Drop the Suggestion', key: 'Esc' }]);
    }
    // Ctrl+Shift+Enter steers while a turn runs.
    window.dinahComposer.bind($('prompt'), { history: recall, send: function (e) { send(e.shiftKey && working ? 'steer' : 'auto'); } });
    $('prompt').addEventListener('keydown', function (e) {
      // Tab takes a suggested reply and Esc drops it. With the list of skills
      // or of mentions open the box has text, so no suggestion shows and Tab
      // is the list's. Shift+Tab moves back as it always does.
      if (suggestionShown() && !window.dinahHelpers.composing(e)) {
        if (e.key === 'Tab' && !e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) { e.preventDefault(); takeSuggestion(); return; }
        if (e.key === 'Escape') { e.preventDefault(); dropSuggestion(); return; }
      }
      // Escape while composing cancels the composition, not the turn.
      if (e.key === 'Escape' && working && !window.dinahHelpers.composing(e)) { e.preventDefault(); stopTurn(); }
    });

    /* ---- Agent options: mode and model ------------------------------------
       Devin offers them per session. The window's MODES, optValues, byCat
       and valueName read them, as Settings does. */

    /* The options the bar over the prompt shows. For an open session, its
       own. With no session in front, what the next session will start with:
       Devin's list from the last session seen, with the defaults and any
       choice made here since; such a choice is applied when the session
       starts. For a past session that is not open, none: nothing can be
       changed until it is. */
    var pending = prepared ? structuredClone(prepared.retained.options || {}) : {};
    function barOptions() {
      var s = active && sessions[active];
      if (s) return s.info.open ? (s.options || []).map(function (option) {
        return Object.prototype.hasOwnProperty.call(s.pendingOptions || {}, option.id) ? Object.assign({}, option, { currentValue: s.pendingOptions[option.id], pendingChoice: true, activeValue: option.currentValue }) : option;
      }) : [];
      return (providerCatalogs[chosenProvider] || (chosenProvider === defaultProvider ? catalog : [])).map(function (o) {
        var v = pending[o.id] !== undefined ? pending[o.id] : chosenProvider === defaultProvider ? defaults[o.id] : (providerDefaults[chosenProvider] || {})[o.id];
        return v !== undefined ? Object.assign({}, o, { currentValue: v }) : o;
      });
    }

    /* The provider, the mode and the model are drawn by the toolbar from the
       chat's commands (providerCommand, modeCommand, modelCommand); a change
       to what they read is drawn again here. */
    function renderComposerOptions() {
      if (window.pudlCommands) window.pudlCommands.changed();
      if ($('usage-menu').matches(':popover-open') && $('usage-menu').dataset.usageProvider !== chatProvider()) loadAccountUsage();
      menuStates();
    }

    // Why the provider cannot be changed now, or null when it can.
    function providerLocked() {
      var session = active && sessions[active];
      if (creating || switchingProvider) return 'The chat is being set up.';
      if (session && (session.working || session.loading || (session.queued || []).length)) return 'Not while the agent is working or messages wait.';
      return null;
    }
    function chooseProviderId(id) {
      if (providerLocked() || id === chatProvider()) return;
      if (active) { switchProvider(id); return; }
      chosenProvider = id;
      pending = {};
      renderComposerOptions();
      loadSkills();
      drawAgentState();
      // A provider whose catalog the page has not been given (only the default's is) is read
      // from what the engine has cached, so its Model control shows before the chat starts.
      if (!providerCatalogs[id]) {
        Promise.resolve(adapter.readProviderPreferences(id)).then(function () {
          if (!active && chosenProvider === id) renderComposerOptions();
        }).catch(function () {});
      }
    }
    /* A saved chat not yet reopened is reopened as one of the toolbar's
       menus opens, so the model and the skills it lists are its own.
       Toggle events do not bubble, so the toolbar listens as they pass. */
    $('composer').querySelector('.composer-toolbar').addEventListener('beforetoggle', function (e) {
      if (e.newState === 'open' && e.target.classList.contains('menu-panel')) reconnectSaved();
      if (e.newState !== 'open') return;
      var menu = e.target.parentElement, group = e.target.closest('.toolbar-fold');
      if ((menu && menu.querySelector(':scope > [data-command="skills"]')) ||
          (group && group.parentElement.querySelector('[data-command="skills"]')) ||
          (e.target.closest('.toolbar-more') && e.currentTarget.querySelector('[data-toolbar-stage="5"] [data-command="skills"]'))) requestSkills();
    }, true);
    /* The provider, the mode and the model each have a glyph, so that a
       narrowing toolbar first shows them as glyphs alone, as it does the
       other controls, before it folds the Agent group into a menu. The one in
       effect is the control's detail as well as its words, so the tooltip and
       the accessible name still say it when only the glyph shows. PUDL has no
       glyph for a provider, a mode or a model as such: app is the program
       that answers the chat, shield is what it may do without asking, and
       tag is the name of the model in use. */
    function providerCommand() {
      var current = providerName(chatProvider());
      return { id: 'provider', label: 'Provider', glyph: 'app', current: current, detail: current,
        disabled: !!providerLocked(), reason: providerLocked(),
        items: providerChoices(chatProvider()).map(function (p) {
          return { id: 'provider-' + p.id, label: p.name, choice: 'chat-provider', value: p.id, checked: p.id === chatProvider(),
            disabled: !!p.problem, reason: p.problem, run: function () { chooseProviderId(p.id); } };
        }) };
    }
    function modeCommand() {
      var mode = byCat(barOptions(), 'mode'), current = mode ? valueName(mode, mode.currentValue) + (mode.pendingChoice ? ' (next turn)' : '') : '';
      return { id: 'mode', label: 'Mode', glyph: 'shield', hidden: !mode, current: current, detail: current || undefined,
        items: mode ? optValues(mode).map(function (v) {
          return { id: 'mode-' + v.value, label: v.name + (mode.pendingChoice && v.value === mode.currentValue ? ' (next turn)' : ''), detail: v.description || undefined, choice: 'chat-mode', value: v.value, checked: v.value === mode.currentValue,
            run: function () { return setSessionOption(mode.id, v.value); } };
        }) : [] };
    }
    /* The model: the favorites, and the one in effect when it is not among
       them, then All Models…. */
    function modelCommand() {
      var model = byCat(barOptions(), 'model');
      function row(v, words) {
        var price = modelPrice(chatProvider(), v.value);
        return { id: 'model-' + v.value, label: words + (model.pendingChoice && v.value === model.currentValue ? ' (next turn)' : ''), choice: 'chat-model', value: v.value, checked: v.value === model.currentValue,
          detail: price ? price.costSummary : undefined,
          run: function () { return setSessionOption(model.id, v.value); } };
      }
      var items = [];
      if (model) {
        var favs = optValues(model).filter(function (v) { return chatPins().indexOf(v.value) >= 0; });
        if (model.currentValue && chatPins().indexOf(model.currentValue) < 0) {
          items.push(row({ value: model.currentValue }, valueName(model, model.currentValue) + (active ? ' (This Session)' : ' (the Default)')));
        }
        items.push({ heading: 'Favorite Models' });
        if (!favs.length) items.push({ id: 'model-no-favorites', label: 'No Favorites Yet', disabled: true, reason: 'Pick them in Settings, or pin them under All Models.' });
        favs.forEach(function (v) { items.push(row(v, v.name)); });
        items.push('-', { id: 'all-models', label: 'All Models…', run: openModels });
      }
      var current = model ? valueName(model, model.currentValue) + (model.pendingChoice ? ' (next turn)' : '') : '';
      return { id: 'model', label: 'Model', glyph: 'tag', hidden: !model,
        current: current, detail: current || undefined, items: items };
    }

    /* Effort (docs/design/effort-control.md): the agent's thought-level
       options. The button always says "Effort" and shows the level as a mark
       of one fixed width, one cell for each level the chat offers, filled up
       to the level in effect, so a change of level never resizes it. It
       opens a panel holding only the word "Effort" and the levels as a PUDL
       segmented control, in the order and with the names the agent reports;
       one press chooses and closes it. A chat whose agent offers no thought
       level shows no button. */
    function effortOptions() {
      return barOptions().filter(function (option) { return option.category === 'thought_level' && option.type === 'select'; });
    }
    function effortLevel(option) {
      var values = optValues(option), at = values.findIndex(function (v) { return v.value === option.currentValue; });
      return { values: values, at: at, name: valueName(option, option.currentValue) };
    }
    /* The mark follows the first thought-level option; an agent that offers
       more than one gets one segmented control for each in the panel. */
    function drawEffortMark() {
      var btn = $('composer').querySelector('[data-command="effort"]'), mark = btn && btn.querySelector('.effort-mark');
      if (!mark) return;
      var first = effortOptions()[0], lv = first ? effortLevel(first) : { values: [], at: -1 };
      var sig = lv.values.length + ':' + lv.at;
      if (mark.dataset.sig === sig) return;
      mark.dataset.sig = sig;
      mark.replaceChildren.apply(mark, lv.values.map(function (v, i) { var cell = document.createElement('i'); if (i <= lv.at) cell.setAttribute('data-on', ''); return cell; }));
    }
    function effortPanel(container) {
      var offered = effortOptions();
      var panel = document.createElement('div');
      panel.className = 'effort-panel';
      if (offered.length === 1) panel.setAttribute('data-single', '');
      offered.forEach(function (option) {
        var label = document.createElement('div');
        label.className = 'md-section-label';
        label.textContent = (offered.length > 1 ? option.name : 'Effort') + (option.pendingChoice ? ' (next turn)' : '');
        var seg = document.createElement('div');
        seg.className = 'seg sm effort-seg';
        seg.setAttribute('role', 'group');
        seg.setAttribute('aria-label', offered.length > 1 ? option.name : 'Effort');
        optValues(option).forEach(function (v) {
          var b = document.createElement('button');
          b.type = 'button'; b.textContent = v.name; b.title = v.name;
          b.dataset.level = v.value;
          b.setAttribute('aria-pressed', String(v.value === option.currentValue));
          seg.appendChild(b);
        });
        seg.addEventListener('keydown', function (e) {
          var all = Array.prototype.slice.call(seg.children), i = all.indexOf(document.activeElement), to = -1;
          if (e.key === 'ArrowRight' || e.key === 'ArrowDown') to = Math.min(all.length - 1, i + 1);
          else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') to = Math.max(0, i - 1);
          else if (e.key === 'Home') to = 0; else if (e.key === 'End') to = all.length - 1;
          if (to < 0) return;
          e.preventDefault(); e.stopPropagation(); all[to].focus();
        });
        seg.addEventListener('click', function (e) {
          var b = e.target.closest('[data-level]'); if (!b) return;
          var pop = container.closest('[popover]');
          if (pop && pop.matches(':popover-open')) pop.hidePopover();
          focusEffort();
          chooseEffort(option, b.dataset.level);
        });
        panel.append(label, seg);
      });
      container.appendChild(panel);
      /* Opened from the button, the panel opens with focus on the level in
         effect, after the menu script has placed its own focus. */
      if (container.hasAttribute('popover')) container.addEventListener('toggle', function (e) {
        if (e.newState !== 'open') return;
        setTimeout(function () { var p = panel.querySelector('[aria-pressed="true"]'); if (p && container.matches(':popover-open')) p.focus(); }, 0);
      }, { once: true });
    }
    function focusEffort() {
      var bar = $('composer').querySelector('.composer-toolbar'), btn = bar && bar.querySelector('[data-command="effort"]');
      if (btn && btn.getClientRects().length) { btn.focus(); return; }
      var fold = bar && Array.prototype.find.call(bar.querySelectorAll('.menu-btn'), function (b) { return b.getClientRects().length && b.getAttribute('aria-label') === 'Agent'; });
      if (fold) fold.focus();
    }
    /* A change while a turn runs: the working line says what the agent
       program documents about it, and no more (providers.Row.EffortChange). */
    /* The chat and its program are taken when the level is chosen, so an
       answer that arrives after another chat came to the front still belongs
       to this one. The note is written only when the engine's answer shows
       the new level in effect; a refused change says nothing about timing. */
    function chooseEffort(option, value) {
      if (value === option.currentValue) return;
      var s = active && sessions[active], provider = chatProvider(), before = option.currentValue;
      return Promise.resolve(setSessionOption(option.id, value)).then(function () {
        if (!s || !s.working) return;
        var now = (s.options || []).filter(function (o) { return o.id === option.id; })[0];
        if (!now || now.currentValue !== value) return;
        if (s.turnEffort == null) s.turnEffort = before;
        s.effortNote = effortChangeWords(now, s.turnEffort, value, provider);
        if (s.id === active) showLiveWork(s);
      });
    }
    function effortChangeWords(option, started, now, provider) {
      var timing = providerFact(provider, 'effortChange') || '', who = providerName(provider);
      var was = valueName(option, started), to = valueName(option, now);
      if (timing === 'next-turn') return 'The turn already running keeps ' + was + '; ' + to + ' applies from the next turn.';
      if (timing === 'next-request') return who + ' uses ' + to + ' from its next request to the model, which may come before this turn ends.';
      return who + ' doesn’t say whether ' + to + ' applies to the turn already running.';
    }
    function effortCommand() {
      var offered = effortOptions(), first = offered[0], lv = first ? effortLevel(first) : null;
      drawEffortMark();
      /* The button's words never change, so what a screen reader hears of
         the level is its badge, which own content keeps off the screen. */
      return { id: 'effort', label: 'Effort', glyph: 'gear', hidden: !offered.length, panel: effortPanel,
        detail: offered.map(function (o) { return valueName(o, o.currentValue) + (o.pendingChoice ? ' (next turn)' : ''); }).join(', ') || undefined,
        badge: lv && lv.at >= 0 ? lv.name + (first.pendingChoice ? ' (next turn)' : '') + ', level ' + (lv.at + 1) + ' of ' + lv.values.length : undefined };
    }

    /* Menu entries that can do nothing at the moment are greyed out. */
    function commandEnabled(id) {
      const session = active && sessions[active];
      if (teamPanel.isPending() && ['send', 'steer', 'stop-and-steer', 'stop-and-send', 'add', 'skills', 'prompt-history', 'my-templates'].includes(id)) return false;
      if (id === 'all-models') return !!byCat(barOptions(), 'model');
      if (id === 'cancel') return !!session?.working;
      if (id === 'save-run') return !!session?.log.children.length;
      if (id === 'rename-session' || id === 'remove-session') return !!session;
      if (id === 'unhide-sessions') return hiddenCount() > 0;
      return true;
    }
    function menuStates() {
      if (currentChat() === controller) window.dinahCommands.changed();
    }

    on('agent:options', function (m) {
      var s = S(m.sessionId);
      s.options = m.options || [];
      rememberCatalog(s);
      if (m.sessionId === active) renderComposerOptions();
      if ($('models').open) drawModelsDialog();
    });

    function setSessionOption(id, value) {
      if (!active) {
        pending[id] = value;
        renderComposerOptions();
        if ($('models').open) drawModelsDialog();
        return Promise.resolve();
      }
      /* The chat the change was asked for keeps the answer, even if another
         chat is in front by the time it arrives. */
      var owner = active;
      return setChatOption(owner, id, value).then(async function (opts) {
        if (sessions[owner] && app().SessionOptionState) await refreshSessionOptions(sessions[owner]);
        else if (sessions[owner]) sessions[owner].options = opts || sessions[owner].options;
        if (owner === active) { renderComposerOptions(); if ($('models').open) drawModelsDialog(); }
      }).catch(fail);
    }

    /* The full list of models, for this session: the window's list
       (modelRows) with this chat's provider, its favorites and its pin. */
    function sessionModelRows(host, o, opts) {
      return modelRows(host, o, Object.assign({ pinned: chatPins(), pin: toggleProviderPin, provider: chatProvider() }, opts));
    }
    /* Makes a model a favorite of this chat's provider, or not. */
    function toggleProviderPin(value, on) {
      var id = chatProvider();
      return (app().SetPinnedForProvider ? app().SetPinnedForProvider(id, value, on) : app().SetPinned(value, on)).then(function (p) {
        providerPins[id] = p || [];
        if (id === defaultProvider) pinned = p || [];
        drawDefaults();
      });
    }

    function drawModelsDialog() {
      var model = byCat(barOptions(), 'model');
      $('models-help').textContent = active
        ? 'Every model ' + agentName() + ' offers. The choice applies to this session; the pin makes a model a favorite.'
        : 'Every model ' + agentName() + ' offers. The choice applies to the session your next message starts; the pin makes a model a favorite.';
      if (!model) { $('models-list').innerHTML = '<p class="form-help menu-note">Available models are not known yet. Test Connection in Settings.</p>'; return; }
      sessionModelRows($('models-list'), model, {
        filter: $('models-filter').value, current: model.currentValue,
        choose: function (v) { setSessionOption(model.id, v).then(function () { $('models').close(); }); },
        redraw: drawModelsDialog
      });
    }
    function openModels() {
      if (!byCat(barOptions(), 'model')) return;
      $('models-filter').value = '';
      drawModelsDialog();
      if (!$('models').open) $('models').showModal();
      $('models-filter').focus();
      // The list is drawn at once; Devin's prices, when read now, draw it
      // again as they arrive.
      loadModelPrices(chatProvider());
    }
    function pricesChanged() {
      renderComposerOptions();
      if ($('models').open && currentChat() === controller) drawModelsDialog();
      if ($('usage-menu').matches(':popover-open') && currentChat() === controller) drawUsage();
    }
    $('models-filter').addEventListener('input', drawModelsDialog);


    /* ---- History and saving ----------------------------------------------- */
    var historyEntries = [];
    function drawHistory() {
      var list = $('history-list'), f = $('history-filter').value.trim().toLowerCase();
      list.innerHTML = '';
      var kinds = { send: '', steer: 'steering', queue: 'queued' };
      var shown = 0;
      for (var i = historyEntries.length - 1; i >= 0; i--) {
        var e = historyEntries[i];
        if (f && e.text.toLowerCase().indexOf(f) < 0) continue;
        var li = document.createElement('li');
        li.innerHTML = '<button type="button" class="history-item"><span class="history-meta"></span><span class="history-text"></span></button>';
        li.querySelector('.history-meta').textContent = when(e.time) + (kinds[e.kind] ? ', ' + kinds[e.kind] : '') + (e.doc ? ', ' + e.doc.title : '');
        li.querySelector('.history-text').textContent = e.text;
        (function (entry) {
          li.firstChild.addEventListener('click', function () {
            $('prompt').value = entry.text;
            if (entry.doc) setContext(entry.doc);
            typed();
            $('history').close();
            $('prompt').focus();
          });
        })(e);
        list.appendChild(li);
        if (++shown >= 300) break;
      }
      $('history-empty').hidden = shown > 0;
    }
    function openHistory() {
      app().History().then(function (h) {
        historyEntries = h || [];
        $('history-filter').value = '';
        drawHistory();
        if (!$('history').open) $('history').showModal();
        $('history-filter').focus();
      });
    }
    $('history-filter').addEventListener('input', drawHistory);
    $('history-save').addEventListener('click', function () {
      app().SaveHistory().then(function (p) { if (p) toast('Saved the history to ' + p + '.', 'positive'); }).catch(fail);
    });
    $('history-clear').addEventListener('click', function () {
      ask('Forget the Prompt History?', 'Every prompt in the history is forgotten. This cannot be undone.', 'Forget Them', true).then(function (go) {
        if (go) app().ClearHistory().then(function () { recall.clear(); historyEntries = []; drawHistory(); });
      });
    });

    /* Save the Session writes the session in front as Markdown: the messages
       in full, and a line for each tool call, file and turn. */
    function runMarkdown(s) {
      var out = ['# ' + title(s), '', productName() + ' session, saved ' + dinahRegional.format(new Date(), 'dateTime') + '.', ''];
      activityRows(s, 'li.activity-row:not(.tool-group)').forEach(function (li) {
        var time = (li.querySelector('.activity-time') || {}).textContent || '';
        if (li._msg) {
          out.push('## ' + li._msg.label + ', ' + time, '', li._msg.text.trim(), '');
        } else if (li.classList.contains('thought-row')) {
          out.push('*' + time + ', thinking:* ' + (li._thought ? li._thought.text : li.textContent.replace(time, '').trim()), '');
        } else if (li._tool) {
          var t = li._tool;
          out.push('- ' + time + ' ' + t.name + ' (' + (STATUS[t.status] || ['', t.status])[1] + ')');
          if (t.text) out.push('', '  ```text', t.text.split('\n').map(function (l) { return '  ' + l; }).join('\n'), '  ```', '');
        } else {
          out.push('- ' + time + ' ' + li.textContent.replace(time, '').trim());
        }
      });
      return out.join('\n') + '\n';
    }
    function saveRun() {
      var s = active && sessions[active];
      if (!s || !s.log.children.length) { toast('The session is empty.'); return; }
      app().SaveRun(runMarkdown(s)).then(function (p) { if (p) toast('Saved the session to ' + p + '.', 'positive'); }).catch(fail);
    }


    function setContext(doc) {
      context = doc;
      $('context').hidden = !doc;
      if (doc) $('context-chip').textContent = 'Document: ' + doc.title + (doc.selection ? ', selection' : '');
      $('context-clear').title = $('context-clear').ariaLabel = 'Clear the document';
    }

      $('context-clear').addEventListener('click', function () {
        var was = context;
        setContext(null);
        // A cleared document stays cleared until its window comes forward again.
        if (was && was.draftId) document.dispatchEvent(new CustomEvent('dinah:context-cleared', { detail: { draftId: was.draftId } }));
      });
      /* The chat's commands, declared once for PUDL's commands
         (pudl-commands.js): the window's menu names them by id, and an agent
         lists and runs them as pressing them would. The composer's own
         (Send, Steer, Drop the Queue, Clear the Document) read their state
         from the composer's controls, which keep it. */
      var unregisterCommands = null;
      /* Subagents is a menu button in the composer's Turn group and a submenu
         of the window's Actions menu, there only while the chat has
         subagents. Its count and its rows are this run's subagents, those the
         tree shows, running or ended. Its menu lists each one in the tree's
         order, a subagent's own after it, with its state as a glyph and a
         word, and choosing one opens its window as the row's Open in the chat
         does. Show All Subagents opens the tree, and Earlier Subagents…, at
         the foot and only while the chat has subagents from earlier runs,
         opens the archive of those. */
      function chatSubagents() { return active ? currentSubagents(sessions[active]) : []; }
      function chatEarlierSubagents() { return active ? earlierSubagents(sessions[active]) : []; }
      function subagentsCommand() {
        var list = chatSubagents(), earlier = chatEarlierSubagents().length, running = runningSubagents(sessions[active]);
        return { id: 'subagents', label: 'Subagents', glyph: 'subagents', badge: list.length ? String(list.length) : null, hidden: !(list.length || earlier) || !window.dinahSubagents,
          detail: list.length ? (list.length === 1 ? '1 subagent' : list.length + ' subagents') + (running ? ', ' + running + ' running' : '')
            : earlier === 1 ? '1 from an earlier run' : earlier + ' from earlier runs',
          items: function () {
            var rows = subagentItems();
            if (rows.length) rows = rows.concat(['-', 'show-subagents']);
            if (chatEarlierSubagents().length) rows = rows.concat(rows.length ? ['-', 'earlier-subagents'] : ['earlier-subagents']);
            return rows;
          } };
      }
      function subagentItems() {
        var id = active, list = chatSubagents(), ws = id && sessions[id].info.cwd || workspace;
        if (!id || !window.dinahSubagents) return [];
        var children = window.dinahSubagents.tree(list, id), names = {}, out = [];
        list.forEach(function (sub) { names[sub.id] = sub.name || 'Subagent'; });
        (function walk(parent) {
          (children[parent] || []).forEach(function (sub) {
            var st = window.dinahSubagents.state(sub), under = parent !== id ? ', under ' + names[parent] : '';
            out.push({ id: 'open-subagent:' + sub.id, label: sub.name || 'Subagent', glyph: st.glyph, tone: st.tone || null,
              detail: st.word + under + (sub.task ? ': ' + sub.task : ''),
              run: function () { return window.dinahSubagents.open(id, sub.id, ws, sub.name).catch(fail); } });
            out[out.length - 1].rank = sub.state === 'running' ? 0 : 1;
            walk(sub.id);
          });
        })(id);
        /* Paul asked on 28 October 2026 for the running subagents at the top,
           since they are the ones he is most likely to open. The menu lists
           those first, then those that ended in this run, each in the tree's
           order; a nested one still says which subagent it is under. Those
           from earlier runs are in the archive. */
        return out.map(function (row, i) { return { row: row, i: i }; })
          .sort(function (a, b) { return (a.row.rank - b.row.rank) || (a.i - b.i); })
          .map(function (x) { delete x.row.rank; return x.row; });
      }
      function chatCommandTable() {
        var pin = active && sameWs(workspace) && window.dinahPins && window.dinahPins.command(chatPin(active));
        return [
          { id: 'new-chat', actions: true, label: 'New Chat', run: startNewChat, disabled: !workspace, reason: workspace ? null : 'Open a workspace first.' },
          // F2 is the key of the host's Chat menu row for this command (commands.js).
          { id: 'rename-chat', actions: true, label: 'Rename Chat…', run: function () { if (active) startRename(active, 'head'); }, disabled: !active },
          // A continuation into another workspace (switch.go): confirmed first,
          // visibly in progress while it runs, unchanged where it fails.
          { id: 'continue-workspace', actions: true, label: 'Continue in Another Workspace…', detail: 'A new chat with the same provider in the workspace you choose; this one stays as it is', disabled: !active || !app().ContinueSessionInWorkspace, reason: 'The chat starts with its first message.', run: continueInWorkspace },
          // A chat of the open workspace can be pinned to it.
          pin ? Object.assign({}, pin, { id: 'pin-chat', actions: true }) : { id: 'pin-chat', actions: true, label: 'Pin to Workspace', run: function () {}, disabled: true, reason: 'Only a chat of the open workspace can be pinned to it.' },
          // Group chats (bus-applets.js): this chat and others the person
          // chooses, or this chat put in a group the person already has.
          { id: 'start-group', actions: true, label: 'Start a Group Chat…', detail: 'With this chat and others you choose', disabled: !active || !window.dinahBus,
            reason: 'The chat starts with its first message.', run: function () { if (active) return window.dinahBus.startGroup(active); } },
          { id: 'add-to-group', actions: true, label: 'Add to a Group Chat…', detail: 'Put this chat in a group you already have', disabled: !active || !window.dinahBus,
            reason: 'The chat starts with its first message.', items: function () { return active && window.dinahBus ? window.dinahBus.addItems(active) : []; } },
          { id: 'remove-chat', actions: true, label: 'Delete Chat…', run: function () { if (active) openRemove(active); }, disabled: !active, danger: true },
          { id: 'clean-up-chats', actions: true, label: 'Clean Up Chats', run: function () { return window.dinahChatCleanup.open(); } },
          Object.assign(providerCommand(), { actions: true }), Object.assign(modeCommand(), { actions: true }), modelCommand(), effortCommand(),
          { id: 'choose-model', actions: true, label: 'Choose the Model…', run: openModels, disabled: !byCat(barOptions(), 'model') },
          { id: 'add', label: 'Add', glyph: 'clip', items: addItems },
          { id: 'skills', label: 'Skills', glyph: 'slash', items: skillItems },
          { id: 'prompt-history', actions: true, label: 'Prompt History…', run: openHistory },
          { id: 'my-templates', actions: true, label: 'My Templates…', run: function () { openTemplates(null); } },
          { id: 'export-chat', actions: true, label: 'Export Chat…', run: saveRun, disabled: !active },
          { id: 'failure-summaries', actions: true, label: 'Show Failed Command Summaries', checked: !!active && window.dinahFailures.enabled(active), disabled: !active,
            run: function () { if (active) window.dinahFailures.setEnabled(sessions[active], !window.dinahFailures.enabled(active)); } },
          // The current session's operational log is separate from saved history.
          { id: 'show-chat-log', actions: true, label: 'Show the Chat Log', run: function () { var id = active; Promise.resolve().then(function () { return app().ShowChatLog(id); }).catch(fail); }, disabled: !active },
          // The chat's subagents, and the tree of them (subagents.js), are
          // absent until the agent starts one.
          Object.assign(subagentsCommand(), { actions: true }),
          { id: 'show-subagents', label: 'Show All Subagents', run: function () { if (active && window.dinahSubagents) return window.dinahSubagents.openTree(active, sessions[active].info.cwd || workspace).catch(fail); },
            hidden: !chatSubagents().length },
          { id: 'earlier-subagents', label: 'Earlier Subagents…',
            run: function () { if (active && window.dinahSubagents) return window.dinahSubagents.openArchive(active, sessions[active].info.cwd || workspace).catch(fail); },
            hidden: !chatEarlierSubagents().length || !window.dinahSubagents },
          // A chat reopened without the agent replaying its history can ask for the whole of it.
          // A chat that remembered what to do when its context fills can be asked again.
          { id: 'forget-context-choice', actions: true, label: 'Ask Me Again About a Full Context', glyph: 'reload', run: function () { if (active) return Promise.resolve(app().ForgetContextChoice(active)).catch(fail); },
            hidden: !(active && sessions[active].info.choice) },
          { id: 'load-full-history', actions: true, label: 'Load Full History', glyph: 'reload', run: function () { if (active) return loadFullHistory(active).catch(fail); },
            hidden: !(active && sessions[active].info.resumed && sessions[active].info.open), disabled: working, reason: working ? 'The chat is working. Load Full History is available when it has finished.' : null },
          // Stop keeps a separate slot beside the folding toolbar while idle.
          // While the chat says Stopping, the control stays pressable: pressing it asks again.
          { id: 'stop-turn', actions: true, label: stopping() ? 'Stopping…' : 'Stop', glyph: 'square', danger: true, run: stopTurn, hidden: !working,
            detail: stopping() ? 'Stop was asked for. Press again to ask again.' : undefined },
          { id: 'send', label: working ? 'Queue' : 'Send', disabled: $('send').disabled, reason: $('send').disabled ? 'The message is empty.' : null, run: function () { send('queue'); } },
          { id: 'steer', label: 'Steer', hidden: !working, disabled: $('steer-send').disabled, run: function () { send('steer'); } },
          // Steer gives a Claude chat the message at its next step; this stops
          // the step first, for when the agent should drop what it is doing.
          { id: 'stop-and-steer', label: 'Stop and Steer', hidden: !working, disabled: $('steer-send').disabled, run: function () { send('stop-steer'); } },
          // While a subagent runs a steer waits for it; this stops the turn
          // and sends the message as the next prompt instead.
          { id: 'stop-and-send', actions: true, label: 'Stop and Send', glyph: 'stop-send', hidden: !stopAndSendOffered(), disabled: $('steer-send').disabled,
            reason: $('steer-send').disabled ? 'The message is empty.' : null, run: function () { send('stop-steer'); } },
          { id: 'drop-queue', actions: true, label: 'Drop the Queued Messages', glyph: 'close', hidden: $('queue').hidden, run: function () { if (active) app().Unqueue(active); } },
          { id: 'clear-document', label: 'Clear the Document', hidden: $('context').hidden, run: function () { $('context-clear').click(); } }
        ].map(function (command) {
          if (teamPanel.isPending() && ['send', 'steer', 'stop-and-steer', 'stop-and-send', 'add', 'skills', 'prompt-history', 'my-templates', 'clear-document'].indexOf(command.id) >= 0) return Object.assign({}, command, { hidden: true });
          return command;
        }).concat(teamPanel.commands().map(function (command) { return Object.assign({}, command, { actions: true }); }));
      }
      function captureViewState(s) {
        var records = [], groups = {}, identities = new Map(), serial = 0;
        var toolIds = new Map();
        Object.keys(s.rows).forEach(function (id) { toolIds.set(s.rows[id], id); });
        function capture(li, groupId) {
          if (li.classList.contains('trimmed-row')) return;
          if (li.classList.contains('work-group')) {
            const groupId = 'group-' + (++serial), shell = li.cloneNode(true);
            shell.querySelector('.tool-group-list').replaceChildren();
            groups[groupId] = { html: shell.outerHTML, complete: !!li._complete, seconds: li._seconds, started: li._started, foundationTurnKey: li._foundationTurnKey, foundationGroupKey: li._foundationGroupKey };
            Array.from(li._list.children).forEach(function (child) { capture(child, groupId); });
            if (s.workGroup === li) groups.current = groupId;
            return;
          }
          var shell = li.cloneNode(true), drawings = [];
          var backings = window.dinahChatViewMedia.capture(li, shell);
          shell.querySelectorAll('svg').forEach(function (svg) {
            var placeholder = document.createElement('span'); placeholder.dataset.retainedSvg = String(drawings.length);
            drawings.push(new XMLSerializer().serializeToString(svg)); svg.replaceWith(placeholder);
          });
          var stamp = li._time || li.querySelector('.activity-time');
          var r = { id: 'row-' + (++serial), type: 'static', presentation: shell.outerHTML, drawings: drawings, backings: backings, group: groupId || null, at: stamp && stamp.getAttribute('datetime'), steeringRecovery: li.dataset.steeringRecovery };
          if (li.dataset.foundationSeq) r.foundationSeq = li.dataset.foundationSeq;
          if (li.dataset.foundationPicturePart) r.foundationPicturePart = true;
          var m = li._msg || li._thought;
          if (m) {
            r.type = 'message'; r.role = m.kind;
            r.needsDraw = dirty.has(m);
            ['text', 'label', 'raw', 'doc', 'images', 'restorePayload', 'deliveryUnconfirmed', 'done', 'kept'].forEach(function (name) {
              if (m[name] !== undefined) r[name] = structuredClone(m[name]);
            });
            if (m.textItemKey) {
              var parts = JSON.parse(m.textItemKey);
              r.turnId = parts[2]; r.itemId = parts[3]; r.itemKey = JSON.stringify([parts[1], parts[2], parts[3]]);
              var entry = textItemIndex(s).get(m.textItemKey); r.complete = !!(entry && entry.complete);
            }
            if (li._delivered) { r.type = li._teamTraffic ? 'sent' : 'delivered'; r.message = { delivered: structuredClone(li._delivered), text: m.text }; }
            if (window.dinahBoundedText.state) r.textPage = window.dinahBoundedText.state(m.el);
            if (m.textSource) r.textSource = m.textSource;
            if (li.dataset.steer) { r.steerId = li.dataset.steerId; r.steerState = li.dataset.steer; r.label = li.querySelector('.msg-label')?.textContent || r.label; }
            if (li.dataset.steerSubmission) r.submissionId = li.dataset.steerSubmission;
            window.dinahRender.cancel(m.el);
            identities.set(m, r.id);
          } else if (li._tool) {
            var tool = li._tool;
            r.type = 'tool'; r.toolCallId = toolIds.get(tool) || 'retained-' + r.id; r.title = tool.name; r.toolKind = tool.kind;
            ['status', 'text', 'textSource', 'images', 'cut', 'command', 'rejected', 'told'].forEach(function (name) { if (tool[name] !== undefined) r[name] = tool[name]; });
            identities.set(tool, r.id);
          } else if (li.dataset.subagent) { r.type = 'subagent'; r.update = { subagentSessionId: li.dataset.subagent }; }
          else if (li.classList.contains('plan-row')) { r.type = 'plan'; r.entries = structuredClone(s.rows.__plan && s.rows.__plan.entries || []); if (dirtyPlans.has(s.rows.__plan)) r.presentation = null; }
          else if (li._providerNote !== undefined) { r.type = 'provider-note'; r.text = li._providerNote; r.textPage = window.dinahBoundedText.state(li.querySelector('.activity-muted')); }
          if (li.dataset.arriving) { r.type = 'arriving'; r.messageId = li.dataset.arriving; r.message = structuredClone(li._arrivingMessage || {}); }
          else if (li.classList.contains('arriving-more')) { r.type = 'arriving-more'; r.count = s.arrivingMore; }
          records.push(r);
        }
        Array.from(s.log.children).forEach(function (li) { capture(li); });
        if (s.workGroup && !s.log.contains(s.workGroup)) capture(s.workGroup);
        var retired = [];
        textItemIndex(s).forEach(function (entry, key) { if (entry.retired) { var parts = JSON.parse(key); retired.push(JSON.stringify([parts[1], parts[2], parts[3]])); } });
        var draft = draftState();
        return { draft: draft, draftHandle: draftHandle, model: window.dinahChatViewModel.create({ rows: records, omitted: s.trimmed || 0,
          current: identities.get(s.current), lastYou: identities.get(s.lastYou), group: groups.current || null, groups: groups, working: s.working, loading: s.loading, serial: serial, draft: draft, usage: s.usage, retiredItems: retired }),
          groups: groups, position: closingPosition || navigation.position(), draftMedia: window.dinahChatViewMedia.capture($('attachments'), $('attachments').cloneNode(true)), logAttributes: Array.from(s.log.attributes).map(function (a) { return [a.name, a.value]; }),
          lastYou: identities.get(s.lastYou), failures: (s.failures || []).map(function (r) { return identities.get(r); }).filter(Boolean),
          failureDetails: (s.failures || []).map(function (r) { return { row: identities.get(r), name: r.name, command: r.command, text: r.text }; }),
          steerRows: Object.fromEntries(Object.entries(s.steerRows || {}).map(function (entry) { return [entry[0], identities.get(entry[1])]; })),
          unreportedSteers: (s.unreportedSteers || []).map(function (r) { return identities.get(r); }) };
      }
      function retainView(s) {
        window.dinahFailures.release(s);
        s.closedView = captureViewState(s);
        var draft = s.closedView.model.draft(), kept = s.historyKept;
        if (kept && kept.log) {
          var state = captureViewState(Object.assign({}, s, kept));
          kept.closedModel = state.model;
          if (s.loading) s.closedView.keptModel = state.model;
          kept.log.replaceChildren(); kept.log.remove(); kept.log = null; kept.rows = {}; kept.current = null; kept.lastYou = null; kept.workGroup = null;
        }
        (s.displayCopies || []).forEach(function (copy) {
          copy.closedModel = window.dinahChatViewModel.fromSaved(copy.savedMessages || []);
          copy.closedModel.setDraft(draft);
          if (copy.log) { copy.log.replaceChildren(); copy.log.remove(); }
          copy.log = null; copy.view = null; copy.rows = {}; copy.current = null; copy.workGroup = null; copy.lastYou = null;
          if (copy.savedDraw && copy.savedDraw.finishDraw) copy.savedDraw.finishDraw();
        });
        if (s.savedDraw && s.savedDraw.finishDraw) s.savedDraw.finishDraw();
        chips.retain(retainedAttachmentOwner(s, draft, draftHandle));
        controller.dispose();
        chatControllers.forEach(function (value, at) { if (value === controller) chatControllers.delete(at); });
        s.view = null; s.log = null; s.keptLog = null; s.current = null; s.lastYou = null; s.workGroup = null;
        s.rows = {}; s.arriving = {}; s.arrivingMoreLi = null; s.steerRows = {}; s.unreportedSteers = []; s.failures = [];
      }
      function adoptPrepared(s, keptOnly) {
        if (!keptOnly && prepared.kept) {
          var main = prepared, copy = Object.assign({}, s, { log: prepared.kept.log, rows: {}, current: null, workGroup: null, lastYou: null });
          prepared = main.kept; adoptPrepared(copy, true); prepared = main;
          s.keptLog = copy.log;
          if (s.historyKept) Object.assign(s.historyKept, { log: copy.log, rows: copy.rows, trimmed: copy.trimmed, current: copy.current, workGroup: copy.workGroup, lastYou: copy.lastYou, closedModel: null });
        }
        var retained = prepared.retained, state = retained.model.snapshot(), rows = new Map();
        s.rows = {}; s.current = null; s.workGroup = null; s.lastYou = null; s.trimmed = state.omitted;
        prepared.groups.forEach(function (g, id) {
          var saved = prepared.groupState[id] || {};
          g._list = g.querySelector('.tool-group-list'); g._time = g.querySelector('.activity-time'); g._session = s;
          g._started = saved.started || performance.now(); g._complete = saved.complete !== false; g._seconds = saved.seconds;
          g._foundationTurnKey = saved.foundationTurnKey;
          g._foundationGroupKey = saved.foundationGroupKey;
          g._open = function () { if (window.pudlDisclose) window.pudlDisclose.set(g.querySelector('.card'), true); };
          if (!g._complete && !keptOnly) trackWork(g);
          if (state.group === id) s.workGroup = g;
        });
        prepared.bindings.forEach(function (binding) {
          var r = binding.record, li = binding.li, m;
          if (r.submissionId) li.dataset.steerSubmission = r.submissionId;
          li._time = li.querySelector('.activity-time');
          if (r.type === 'tool') {
            m = Object.assign({}, li._tool, { s: s, li: li, title: li.querySelector('.tool-title'), badge: li.querySelector('.badge'), detail: li.querySelector('.tool-detail'),
              pre: li.querySelector('.tool-output'), commandText: li.querySelector('.tool-command'), outcome: li.querySelector('.tool-outcome'), textSource: r.textSource, images: r.images, cut: r.cut, rejected: r.rejected, told: r.told });
            li._tool = m; li._group = r.group && prepared.groups.get(r.group); s.rows[r.toolCallId] = m;
            li.querySelector('.tool-copy').addEventListener('click', async function (event) { var button = event.currentTarget; try { var text = await window.dinahChatText.completeText(m); window.dinahChatText.copy((m.command || m.name) + (text ? '\n\n' + text : ''), '', button); } catch (error) { fail(error); } });
            drawTool(m);
          } else if (r.type === 'message' || r.type === 'thought' || r.type === 'delivered' || r.type === 'sent') {
            m = { s: s, li: li, kind: r.role || r.type, text: r.message ? r.message.text || '' : r.text || '', label: r.label || '', el: li.querySelector('.msg-text, .thought, .decision-answer-body'), done: r.done, kept: r.kept,
              div: li.querySelector('.msg'), foot: li.querySelector('.msg-foot'), cwd: function () { return chatFolder(s); }, raw: r.raw, doc: r.doc, images: r.images, restorePayload: r.restorePayload, deliveryUnconfirmed: r.deliveryUnconfirmed };
            if (r.type === 'thought' || r.role === 'thought') li._thought = m; else li._msg = m;
            if (r.message && r.message.delivered) { li._delivered = r.message.delivered; if (r.type === 'sent') li._teamTraffic = r.message.delivered; }
            li.querySelectorAll('.msg-copy').forEach(function (button) { button.addEventListener('click', async function () { try { copyText((await window.dinahChatText.completeText(m)).trim(), '', button); } catch (error) { fail(error); } }); });
            li.querySelectorAll('[data-act]').forEach(function (button) { button.addEventListener('click', async function () { try { messageAction(button.dataset.act, Object.assign({}, m, { text: await window.dinahChatText.completeText(m) })); } catch (error) { fail(error); } }); });
            if (r.textSource) { m.textSource = r.textSource; m.readText = function (source) { return function (offset) { return app().ReadChatDisplayText({ chatId: s.id, source: source.token, offset: offset }); }; }(r.textSource); draw(m); }
            if (r.textPage) { window.dinahBoundedText.restore(m.el, r.textPage); draw(m); window.dinahChatViewMedia.prepare(li, r.backings); }
            if (r.itemKey) { m.textItemKey = JSON.stringify([s.id, r.role, r.turnId, r.itemId]); textItemIndex(s).set(m.textItemKey, { message: m, complete: !!r.complete }); }
          } else if (r.type === 'provider-note') {
            li._providerNote = r.text;
            var words = li.querySelector('.activity-muted');
            window.dinahBoundedText.restore(words, r.textPage);
            window.dinahBoundedText.draw(words, r.text || '', function (value) { words.textContent = value; });
          } else if (r.type === 'plan') { m = { s: s, li: li, list: li.querySelector('.plan'), entries: r.entries }; s.rows.__plan = m; }
          else if (r.type === 'subagent') { li.querySelectorAll('.subagent-row-body, .subagent-open').forEach(function (element) { element.remove(); }); drawSubagentRow(li, s, subagentOf(s, r.update.subagentSessionId) || { id: r.update.subagentSessionId, state: 'running' }); }
          var next = li.querySelector('.turn-continue');
          if (next) next.addEventListener('click', function () { if (teamPanel.isPending()) return; $('prompt').value = 'Keep going from where you stopped.'; $('prompt').focus(); send('auto'); });
          if (r.restorePayload) {
            var recovery = li.querySelector('.steer-recover');
            if (recovery) { m.recoveryAttached = true; recovery.addEventListener('click', function () { restoreSubmission(r.restorePayload); }); }
            else if (r.deliveryUnconfirmed) recoveryButton(m, r.restorePayload);
          }
          if (r.steeringRecovery && li.querySelector('.steer-dismiss')) bindSteeringDismiss(li, r.steeringRecovery, li.querySelector('.steer-dismiss'), s);
          if (m) rows.set(r.id, m);
          if (r.type === 'arriving') s.arriving[r.messageId] = li;
          else if (r.type === 'arriving-more') { s.arrivingMoreLi = li; s.arrivingMore = r.count; }
          r.presentation = null; r.drawings = null; r.backings = null;
        });
        (state.retiredItems || []).forEach(function (key) { var parts = JSON.parse(key); textItemIndex(s).set(JSON.stringify([s.id, parts[0], parts[1], parts[2]]), { retired: true }); });
        s.current = rows.get(state.current) || null; s.lastYou = rows.get(state.lastYou) || null;
        s.failures = (retained.failureDetails || retained.failures.map(function (id) { return { row: id }; })).map(function (entry) { return rows.get(entry.row) || entry; });
        s.steerRows = Object.fromEntries(Object.entries(retained.steerRows).map(function (entry) { return [entry[0], rows.get(entry[1])]; }).filter(function (entry) { return entry[1]; }));
        s.unreportedSteers = retained.unreportedSteers.map(function (id) { return rows.get(id); }).filter(Boolean);
        prepared.groups.forEach(function (group) { summarize(group); });
        trimMarker(s); restoreDraftState(retained.draft || state.draft);
        window.dinahChatViewMedia.prepare($('attachments'), retained.draftMedia);
        if (window.dinahDiagrams.enhance) window.dinahDiagrams.enhance(root);
        if (window.dinahMediaViewer) window.dinahMediaViewer.enhance(root);
        window.dinahChatViewMedia.adopt(root);
        navigation.position(retained.position);
        retained = null; state = null; rows.clear();
      }
      function materializeHistory(model, owner) {
        if (deleted || owner.id !== active) throw new Error('The chat display changed while its history was being read.');
        var target = document.createElement('div'), surface = document.createElement('div'); surface.className = 'dinah-applet'; target.appendChild(surface); target.dataset.win = key;
        var draft = draftState(), retained = { model: model, draft: draft, draftMedia: [], groups: {}, position: navigation.position(), failures: [], steerRows: {}, unreportedSteers: [],
          logAttributes: [['class', 'activity run-log'], ['data-ui-scroll-ignore', ''], ['aria-live', 'polite']] };
        prepareClosedChat({ key: key, window: target }, item, retained);
        var stage = preparedChats.get(target); preparedChats.delete(target);
        var prior = prepared; prepared = stage;
        var copy = Object.assign({}, owner, { log: stage.log, rows: {}, current: null, workGroup: null, lastYou: null, view: controller });
        adoptPrepared(copy, true); prepared = prior;
        copy.log.remove(); window.dinahChatViewMedia.detach(stage.root); stage.root.remove();
        return copy;
      }
      var controller = {
        diagnosticRoot: function () { return deleted ? null : root; },
        draftHandle: draftHandle, attachmentValues: function () { return attachments; },
        materializeHistory: materializeHistory,
        beforeClose: function () {
          closingPosition = navigation.position();
          var s = active && sessions[active];
          if (s) { if (s.foundationTimes) s.foundationTimes.clear(); s.foundationTerminalKey = null; s.foundationAttachment = null; }
        },
        commandEnabled,
        restoreFoundationMessage: function (s, m) {
          if (window.dinahChatViewModel.emptyFoundationMessage(m)) return null;
          var turn = window.dinahChatViewModel.foundationTurnKey(m);
          if (turn && turn !== s.foundationTurnKey) { finishWork(s); s.current = null; s.foundationTurnKey = turn; }
          if (m.role === 'delivered') return deliveredCard(s, m);
          if (m.role === 'sent') return teamSentCard(s, m);
          if (m.role === 'tool') return toolRow(s, window.dinahChatViewModel.foundationToolUpdate(m));
          if (m.role === 'status') {
            s.current = null;
            if (!m.kind && /^Turn ended: /.test(m.text || '')) return null;
            statusRow(s, m.text || '', m.kind); return null;
          }
          if (m.role === 'thought') {
            // A ranged fragment keeps its own complete-source controls.
            if (m.isolatedItem || m.textSource || s.current && s.current.textSource) s.current = null;
            appendChunk(s, 'thought', m.text || '', m);
            if (s.current && m.contentMode === 'snapshot') s.current.textSource = null;
            return s.current;
          }
          if (m.role === 'you' && m.steerId) {
            var steered = message(s, 'you', m.text || '', STEER_LABELS[m.steerState] || 'You, steering');
            steered.li.dataset.steerId = m.steerId; steered.li.dataset.steer = m.steerState || 'delivered';
            return steered;
          }
          if (m.role === 'agent' && m.turnId && m.itemId && m.contentMode) {
            appendChunk(s, 'agent', m.text || '', m);
            if (s.current && m.contentMode === 'snapshot') s.current.textSource = null;
            return s.current;
          }
          return message(s, m.role, m.text || '', m.role === 'you' ? 'You' : m.role === 'context' ? 'Saved context' : m.role === 'tool' ? 'Tool' : m.role === 'agent' ? providerName(m.provider) : m.role);
        },
        restoreFoundationWork: function (s, work) {
          var key = window.dinahChatViewModel.foundationTurnKey(work);
          if (!work.active || !key || work.providerSessionId !== s.foundationAttachment || !s.working || s.foundationTerminalKey === key || s.foundationTimes && s.foundationTimes.has(key)) return;
          var g = activityRows(s, '.work-group').filter(function (group) { return group._foundationTurnKey === key; }).slice(-1)[0];
          if (!g) return;
          for (var later = g.nextElementSibling; later; later = later.nextElementSibling) { if (later._msg && later._msg.kind === 'agent') return; }
          g._complete = false; g._started = null; g._seconds = null;
          s.workGroup = g;
          trackWork(g); workHeading(g);
          if (s.log.contains(g)) g.remove();
          if (s.id === active) showLiveWork(s);
        },
        failedSavedRow: failedSavedRow,
        finishSkippedSavedRow: function (entry) { entry.skipSavedDraw = false; try { if (entry.li._tool === entry) drawTool(entry); else draw(entry); } catch (error) { savedRenderFailure(entry, 'saved admission', error); } },
        restoreMessageImages: function (message, images) {
          message.images = images;
          if (message.li && message.li._tool === message) dirtyTools.add(message);
          else dirty.add(message);
        },
        // A provider's limit on the files in one message changed in Settings.
        redrawAttachments: function () { drawAttachments(); },
        switchQuietly: switchQuietly,
        applySkillCatalog: function (catalog) {
          if (!app().SkillCatalog) return;
          skills=catalog.skills.filter(function (skill) {return (skill.scope!=='workspace'||skill.workspace===workspace)&&(skill.scope!=='provider'||providerFact(chatProvider(),'ownCommands'));}); skillsChanged();
        },
        skillTarget: function () { if (teamPanel.isPending()) return null; var targetWorkspace=workspace, targetProvider=chatProvider(); return {title: active ? title(sessions[active]) : 'New Chat', workspace: targetWorkspace, provider: targetProvider, put: function (text) {
          if(workspace!==targetWorkspace||chatProvider()!==targetProvider)return Promise.reject(new Error('The chat changed workspace or provider. Choose it again.'));
          return dinahWorkbench.open(active ? {kind:'chat-session',workspace:workspace,path:active} : 'chat').then(function () {
            closeForm(true); var box=$('prompt'); box.value += (box.value.trim() ? '\n\n' : '') + text; typed(); box.focus();
          });
        }}; },
        id: view.id, recoverSteering: recoverSteering, row: row, drawAll: drawAll, stampReplay: stampReplay, stampEntries: stampEntries, trimLog: trimLog, trimMarker: trimMarker, replayProgress: replayProgress, replayDone: replayDone, scroll: scroll,
        prepareHistoryLayout: function (log, position) { teamPanel.prepareTraffic(log); navigation.resetMessages(); var saved = window.dinahUIState && dinahUIState.get('dinah-scroll:' + key + ':activity'); log.toggleAttribute('data-preserve-scroll-layout', !!(position ? !position.following : saved && !saved.end)); },
        historyPosition: function (position) { return navigation.position(position); },
        historyTailMissing: function () { navigation.update(); },
        scrollReady: function () { if (window.dinahUIState) window.dinahUIState.scrollReady($('activity')); },
        sessionNote: sessionNote, stateLine: stateLine, setWorking: setWorking, drawQueue: drawQueue, drawApprovals: drawApprovals,
        renderComposerOptions: renderComposerOptions, menuStates: menuStates, loadSkills: loadSkills,
        provider: chatProvider, paste: paste,
        acceptRendering: function (messages, tools, groups, plans, ready, detached) {
          messages.forEach(function (m) { dirty.add(m); });
          tools.forEach(function (r) { dirtyTools.add(r); });
          groups.forEach(function (g) { dirtyGroups.add(g); });
          plans.forEach(function (r) { dirtyPlans.add(r); });
          renderReady = renderReady.concat(ready);
          scheduleDraw(detached);
        },
        transferRendering: function (next) { next.acceptRendering(dirty, dirtyTools, dirtyGroups, dirtyPlans, renderReady, renderDetached); },
        restoreSavedUpdate: applyUpdate, prependContinuation: prependContinuation, refreshMentions: refreshMentions,
        updateDefaultProvider: function () { if (!active) { chosenProvider = defaultProvider; pending = {}; renderComposerOptions(); loadSkills(); } drawAgentState(); },
        loadRecall: loadRecall, draftState: draftState, restoreDraftState: restoreDraftState, retainDraftAttachments: chips.retain,
        forgetDraft: function () { if (draftKeeper) { draftKeeper.rekey(draftKey()); draftKeeper.forget(); } }, signIn: signIn, openModels: openModels, pricesChanged: pricesChanged, openHistory: openHistory,
        openTemplates: openTemplates, saveRun: saveRun, typed: typed, setContext: setContext,
        stopTurn: stopTurn, drawLoadingChip: drawLoadingChip, follow: follow,
        refresh: function () {
          show(active);
          drawSwitchState(active && sessions[active]);
          askImageInput(); // the note beside a picture depends on what the engine says of the chat's model
          var win = root.closest('[data-win]');
          if (win && window.pudlWindows) {
            var s = active && sessions[active];
            var titleEl = win.querySelector('.win-title'), was = titleEl && titleEl.textContent.trim();
            var known = s && ((adapter.hasKnownTitle && adapter.hasKnownTitle(s.id)) || s.titleKnown && (!s.loading && !s.restoring || !!s.info.title));
            var named = !s ? 'New Chat' : known ? title(s) : was ? was : 'Loading chat…';
            // A retitle redraws the docks and the window rows, so the title
            // is set only when it changed.
            if (was !== named) window.dinahWorkbench.retitle(key, named);
            var execution = syncWindowExecution(win, s);
            // The chat's own chip shows its execution state and lifecycle in
            // the title (syncWindowExecution). It is the title's one state
            // chip, always: background work and subagents are counted in its
            // tooltip and the state line, not in chips of their own, which
            // would come and go and shift the title (Paul's ruling, 2
            // November 2026).
            // The group is in the window's markup from the start
            // (workbench.js, statuses); PUDL draws the chips, folds them into
            // its Window status control when the bar is narrow, and keeps its
            // own button in the group, so only the chat's spans are changed.
            var group = win.querySelector('.win-head > .win-statuses');
            if (group) {
              var chip = function (cls, strong) {
                var el = group.querySelector('.' + cls);
                if (!el) { el = document.createElement('span'); el.className = 'win-status ' + cls + (strong ? ' strong' : ''); group.appendChild(el); orderLoadingChip(group); }
                return el;
              };
              drawWindowLifecycle(chip('chat-working-chip'), s, execution);
              drawLoadingChip();
            }
            win.dataset.winAttention = String(active ? needsCount(active) : 0);
          }
        },
        setWorkspace: function (ws) {
          if (active) return;
          workspace = ws;
          loadSkills();
          stateLine();
        },
        attach: function (host) {
          host.appendChild(root);
          // The chat's commands belong to the window it is shown in.
          if (unregisterCommands) unregisterCommands();
          unregisterCommands = window.pudlCommands ? window.pudlCommands.register(host, chatCommandTable) : null;
          markCurrentChat();
          controller.refresh();
          if (reopenPosition) navigation.position(reopenPosition);
        },
        focus: function () { if (teamPanel.isPending()) teamPanel.focus(); else $('prompt').focus(); },
        /* A chat's window adds no menu of its own: its commands are the rows
           of the host's Chat menu (commands.js), which finds them here by
           their ids while this chat is in front. The level of effort is a
           panel in the chat's own bar and a list of rows in the menu. */
        commands: function () { return []; },
        menuCommands: function () {
          return chatCommandTable().map(function (command) {
            if (command.id !== 'effort') return command;
            var offered = effortOptions(), items = [];
            offered.forEach(function (option) {
              if (offered.length > 1) items.push({ heading: option.name });
              optValues(option).forEach(function (v) {
                items.push({ id: 'effort-' + option.id + '-' + v.value, label: v.name, checked: v.value === option.currentValue, run: function () { return chooseEffort(option, v.value); } });
              });
            });
            return Object.assign({}, command, { items: items });
          });
        },
        destroy: function () {
          switchEpoch++;
          if (cancelSwitchDialog) cancelSwitchDialog();
          if (unregisterCommands) { unregisterCommands(); unregisterCommands = null; }
          if (deleted) root.remove();
          else if (active) retainView(S(active));
          else {
            var draft = draftState();
            closedNewChat = { draft: draft, draftHandle: draftHandle, model: window.dinahChatViewModel.create({ draft: draft }), groups: {}, position: navigation.position(),
              workspace: workspace, provider: chosenProvider, options: structuredClone(pending), draftMedia: window.dinahChatViewMedia.capture($('attachments'), $('attachments').cloneNode(true)), logAttributes: [['class', 'activity run-log']] };
            chips.retain(retainedAttachmentOwner(null, draft, draftHandle)); controller.dispose(); chatControllers.delete(key);
          }
        },
        dispose: function () {
          if (deleted) return;
          var s = active && sessions[active];
          if (s) { if (s.foundationTimes) s.foundationTimes.clear(); s.foundationTerminalKey = null; s.foundationAttachment = null; }
          deleted = true;
          if (workClock) clearInterval(workClock);
          workingGroups.clear(); switchEpoch++;
          if (cancelSwitchDialog) cancelSwitchDialog();
          if (draftKeeper) draftKeeper.dispose();
          composerLayout.destroy(); teamPanel.destroy(); historyPages.destroy(); navigation.destroy();
          window.dinahChatText.releasePlace($('activity'));
          if (window.dinahMediaViewer) window.dinahMediaViewer.releaseRoot(root);
          document.removeEventListener('dinah:appearance-before', captureAppearance);
          document.removeEventListener('dinah:appearance-change', restoreAppearance);
          ['wheel', 'touchstart', 'keydown'].forEach(function (name) { $('activity').removeEventListener(name, cancelAppearanceAnchor); });
          window.dinahRender.cancel(renderKey); window.dinahRender.cancel(drawUsage);
          dirty.clear(); dirtyTools.clear(); dirtyGroups.clear(); dirtyPlans.clear(); renderReady = []; renderDetached = false;
          if (unregisterCommands) { unregisterCommands(); unregisterCommands = null; }
          listeners.forEach(function (stop) { if (stop) stop(); }); listeners = [];
          window.dinahChatViewMedia.detach(root);
          root.remove();
        }
      };
      if (prepared && active) adoptPrepared(S(active));
      else if (prepared) { workspace = prepared.retained.workspace; restoreDraftState(prepared.retained.model.draft()); window.dinahChatViewMedia.prepare($('attachments'), prepared.retained.draftMedia); window.dinahChatViewMedia.adopt(root); }
      prepared = null;
      chatControllers.set(key, controller);
      if (active) { var s = S(active); s.view = controller; $('logs').appendChild(s.log); }
      draftKeeper = window.dinahComposer.keeper(draftKey(), restoreDraft);
      loadSkills(); loadRecall(); loadAppletMentions();
      show(active);
      if (reopenPosition) navigation.position(reopenPosition);
      return controller;
    }
    function markCurrentChat() {
      window.dinahHelpers.windows().forEach(function (win) {
        if (win.dataset.winKind !== 'chat' && win.dataset.winKind !== 'chat-session') return;
        var item = window.dinahWorkbench.item(win.dataset.win);
        win.toggleAttribute('data-chat-current', active ? !!item && item.path === active : win.dataset.win === 'chat');
      });
    }
    function selectChat(id) { active = id; markCurrentChat(); currentChat()?.menuStates(); drawSessions(); drawAgentState(); }
    /* New Chat asks which workspace the chat belongs to (docs/plans/
       chat-workspaces-and-switching.md): the one in front is the default, and
       nothing is asked when only one is configured. The answer switches the
       workspace in front, since a chat is made in the window's workspace and
       the page follows a switch the way the pane's own choice is followed. */
    /* Choosing a workspace: New Chat at its start, and a chat continued into
       another one (docs/plans/chat-workspaces-and-switching.md). o: title,
       help, yes. Answers the record, or null when cancelled. */
    function askWorkspaceChoice(records, currentPath, o) {
      return new Promise(function (resolve) {
        var dlg = document.createElement('dialog');
        dlg.className = 'dialog dinah-new-chat-workspace';
        var form = document.createElement('form');
        form.method = 'dialog';
        var title = document.createElement('h2'); title.className = 'dialog-title'; title.textContent = o.title;
        var body = document.createElement('div'); body.className = 'dialog-body';
        var group = document.createElement('div'); group.className = 'form-group';
        var label = document.createElement('label'); label.className = 'form-label'; label.textContent = 'Workspace';
        var wrap = document.createElement('span'); wrap.className = 'form-select-wrap';
        var select = document.createElement('select'); select.className = 'form-select'; select.id = o.selectId || 'new-chat-workspace';
        label.htmlFor = select.id;
        records.forEach(function (record, i) {
          var name = record.name || record.executionPath || record.id || '';
          var path = record.executionPath || '';
          select.appendChild(new Option(name + (path ? ' (' + path + ')' : ''), String(i), false, (record.executionPath || '') === currentPath));
        });
        var help = document.createElement('p'); help.className = 'form-help';
        help.textContent = o.help;
        group.append(label, wrap);
        wrap.appendChild(select);
        body.append(group, help);
        var actions = document.createElement('div'); actions.className = 'dialog-actions';
        var cancel = document.createElement('button'); cancel.type = 'button'; cancel.className = 'btn'; cancel.textContent = 'Cancel';
        var yes = document.createElement('button'); yes.type = 'submit'; yes.className = 'btn btn-primary'; yes.textContent = o.yes || 'Continue';
        actions.append(cancel, yes);
        form.append(title, body, actions);
        dlg.appendChild(form);
        var done = false;
        function finish(record) { if (done) return; done = true; if (dlg.open) dlg.close(); dlg.remove(); resolve(record); }
        dlg.addEventListener('close', function () { finish(null); });
        cancel.addEventListener('click', function () { finish(null); });
        form.addEventListener('submit', function (event) { event.preventDefault(); finish(records[Number(select.value)] || null); });
        document.body.appendChild(dlg);
        dlg.showModal();
        select.focus();
      });
    }
    function askNewChatWorkspace(records, currentPath) {
      return askWorkspaceChoice(records, currentPath, {
        title: 'New Chat', yes: 'New Chat', selectId: 'new-chat-workspace',
        help: 'The chat belongs to that workspace: its agent works in its folder, and its skills, files and permissions are the workspace’s own.'
      });
    }
    function startNewChat() {
      if (!adapter.workspace()) { noWorkspaceYet(); return Promise.resolve(); }
      return Promise.resolve().then(function () { return app().State(); }).then(function (state) {
        var records = (state && state.workspaceRecords) || [];
        if (records.length < 2) return false;
        return askNewChatWorkspace(records, adapter.workspace());
      }).then(function (record) {
        if (record === null) return false; // cancelled
        var start = function () { show(null); return showChat(); };
        if (!record || !record.executionPath || (record.executionPath || '') === adapter.workspace()) return start();
        /* The pane stays where the person has it: the draft chat belongs to
           the chosen workspace, whose folder its session takes when it starts
           (NewSessionAt, or NewSessionWithProviderAt with the provider then
           chosen), and nothing else moves (Paul's stacking decision). If the
           call fails at then, no chat is made. */
        return start().then(function () {
          setDraftWorkspace(record.executionPath);
        });
      }).catch(fail);
    }
    var startupRestores = new Map(), startupPreparing = true;
    var startupWorkAsked = false;
    function reconnectStartupWork() {
      if (startupWorkAsked) return;
      startupWorkAsked = true;
      var layout = new URLSearchParams(window.dinahUIState.startupLayout());
      (layout.get('open') || '').split(',').forEach(function (key) {
        var item = window.dinahWorkbench.item(key);
        if (item && item.kind === 'chat-session') restoredStartupItems.set(item.path, item);
      });
      var ids = Array.from(restoredStartupItems.keys());
      if (!app().StartupChatWork) return;
      Promise.resolve(app().StartupChatWork(ids)).then(function (pending) {
        setTimeout(function () {
          (pending || []).forEach(function (id) {
            if (!restoredStartupItems.has(id)) return;
            var s = S(id); retainUnbuilt(s);
            sessionLifecycle.connect({ sessionId: id });
          });
        }, 0);
      }).catch(fail);
    }
    window.dinahUIState.ready.then(reconnectStartupWork).catch(fail);
    function finishStartup() { startupPreparing = false; startupRestores.clear(); }
    function exposedChat(key) {
      var item = window.dinahWorkbench.item(key);
      if (!item || item.kind !== 'chat-session') return false;
      var exposure = window.pudlWindows.visibility(key);
      return exposure.ready && exposure.visible;
    }
    function startupReady() {
      var keys = [];
      return window.pudlWindowsReady.then(function (outcome) {
        if (outcome.status !== 'ready') return;
        keys = window.pudlWindows.state().open.filter(exposedChat);
        return Promise.all(keys.map(function (key) {
          return window.pudlApplets.start(key).then(function () { return startupRestores.get(key); });
        }));
      }).then(function () {
        return Promise.all(keys.map(function (key) {
          var win = document.querySelector('.win[data-win="' + CSS.escape(key) + '"]');
          return win ? window.dinahRender.idle(win) : Promise.resolve();
        }));
      }).then(function () {
        var windows = keys.map(function (key) { return document.querySelector('.win[data-win="' + CSS.escape(key) + '"]'); }).filter(Boolean);
        return window.dinahStartupPictures.wait(windows, function (pending) {
          if (app().Log) Promise.resolve().then(function () { return app().Log('ui', 'warn', 'Startup picture wait expired: ' + JSON.stringify(pending)); }).catch(function () {});
        });
      }).finally(finishStartup);
    }
    function setupChatWindows() {
      // Subscribe before initial restoration. Re-query rather than consume a
      // stale event tail after another listener changes the arrangement.
      document.addEventListener('pudl:window-visibility', function (event) {
        var key = event.detail && event.detail.key;
        if (key && exposedChat(key)) window.pudlApplets.start(key).catch(fail);
      });
      function init(root, opts, item) {
        var s = item.kind === 'chat-session' ? S(item.path) : null;
        // A chat is drawn in one window. A second window for it, such as one
        // a layout kept from opening the chat under another workspace, closes
        // and the first is brought forward; left open it would stay blank.
        var own = root.closest('[data-win]') && root.closest('[data-win]').dataset.win;
        var other = s && chatWindowsFor(s.id).filter(function (key) { return key !== own && window.pudlApplets.started && window.pudlApplets.started(key); })[0];
        if (other) {
          setTimeout(function () { window.pudlWindows.close(own); window.pudlWindows.raise(other); }, 0);
          return { ready: Promise.resolve(), destroy: function () {} };
        }
        if (s && !s.info.cwd) s.info.cwd = item.workspace;
        if (s && s.closedView && app().ReadChatDisplay) s.startupHistoryNeeded = true;
        var needsHistory = !!(s && s.startupHistoryNeeded);
        if (needsHistory) s.restoring = true;
        if (s && !s.info.open && !s.loading && !s.closedView) s.restoring = true;
        var win = root.closest('[data-win]');
        if (s && s.closedView && !preparedChats.has(win)) prepareClosedChat({ key: own, window: win, diagnosticReason: startupPreparing ? 'initial-visible' : 'user-exposure' }, item);
        var controller = activatePreparedChat(root.closest('[data-win]')) || ensureChat(s, startupPreparing ? 'initial-visible' : 'user-exposure');
        controller.attach(root, opts);
        if (needsHistory) s.log.hidden = true;
        /* The window is ready once the chat is attached and drawn. Restoring
           the chat, which may reconnect to the agent and replay its history,
           goes on behind its own progress line; it must not hold up the
           windows PUDL starts after the ones in sight. */
        var restored = s && (s.startupHistoryNeeded || !s.info.open || (!s.saved && !s.loading && !s.log.firstChild))
          ? Promise.resolve().then(function () {
            Promise.resolve(restoreChat(s)).catch(function () {});
            return s.savedDisplayReady;
          }) : Promise.resolve();
        if (startupPreparing) startupRestores.set(own, restored);
        restored.catch(function () {});
        controller.ready = needsHistory ? restored : Promise.resolve();
        return controller;
      }
      // New Chat starts its chat in the workspace chosen in the Workspace
      // pane (setDraftWorkspace), so its window is that workspace's.
      window.dinahWorkbench.register('chat', { applet: { id: 'dinah.chat', title: 'Chats', glyph: 'comments', workspace: true }, singleton: true, title: 'New Chat', glyph: 'comments', statuses: true, prepare: prepareClosedChat, init: init, workspaceOf: function () { return window.dinahHost.workspaceId(); } });
      /* A chat is its session in its folder, however the folder is spelled:
         a small or a capital drive letter, or either slash, is the same
         folder, and two spellings gave one chat two windows and a pinned
         button that never found its own (workbench.js, canonical). A chat
         continued into another workspace has another folder, and is not
         the same window. */
      function chatIdentity(item) { return JSON.stringify([item.path, String(item.workspace || '').split(String.fromCharCode(92)).join('/').replace(/[/]+$/, '').toLowerCase()]); }
      // Restored windows defer their views until exposure. Windows created
      // after startup retain the existing idle policy.
      window.dinahWorkbench.register('chat-session', { applet: { id: 'dinah.chat', title: 'Chats', glyph: 'comments', workspace: true }, identity: chatIdentity, title: 'Loading chat…', loadingText: 'Loading the saved conversation…', titleOf: function (item) { var s = S(item.path); return (adapter.hasKnownTitle && adapter.hasKnownTitle(s.id)) || s.titleKnown && !s.loading && !s.restoring ? title(s) : ''; }, glyph: 'comments', start: 'idle', startupStart: 'seen', statuses: true, prepare: prepareClosedChat, init: init });
      document.addEventListener('pudl:window-open', function (event) {
        activatePreparedChat(event.target);
      });
      /* A pinned button of a chat is the chat's, and a chat continued under
         a new session (a change of provider) is the same chat. A button
         pinned before the change kept the old session: it was not tied to
         the chat's window, and pressing it opened a window for the old
         session first. At the start each pinned chat is asked for its
         newest session, and the button is given that one (Paul, 12 November
         2026). A session that cannot be resolved keeps its button as it
         is. */
      function movePinnedChats() {
        if (!app().ResolveSessionContinuation || !window.dinahTaskbarPins || !window.dinahTaskbarPins.move || !window.pudlWindows.taskbarState) return;
        (window.pudlWindows.taskbarState().pins || []).forEach(function (id) {
          var pinned = window.dinahWorkbench.item(id);
          if (!pinned || pinned.kind !== 'chat-session' || !pinned.path) return;
          Promise.resolve().then(function () { return app().ResolveSessionContinuation(pinned.path); }).then(function (head) {
            if (!head || typeof head !== 'string' || head === pinned.path) return;
            window.dinahTaskbarPins.move(id, window.dinahWorkbench.key({ kind: 'chat-session', workspace: pinned.workspace, path: head }));
          }).catch(function () { /* The button stays with the session it has. */ });
        });
      }
      function movePinnedChatsSoon() { setTimeout(movePinnedChats, 1000); }
      if (document.documentElement.dataset.uiStateReady === 'true') movePinnedChatsSoon();
      else document.addEventListener('dinah:ui-state-restored', movePinnedChatsSoon, { once: true });
      document.addEventListener('pudl:windows-change', function () {
        var key = window.pudlWindows.state().top, item = key ? window.dinahWorkbench.item(key) : null;
        if (key === 'chat') selectChat(null);
        else if (item && item.kind === 'chat-session') selectChat(item.path);
        else drawAgentState();
      });
    }

    function pickDocument(doc) {
      pickedDocument = doc;
      var chat = currentChat();
      if (chat) chat.setContext(doc);
    }

    /* ---- Document windows ------------------------------------------------ */
    /* The Editor in front tells the chat about its document, which the chat
       sends with its next messages until the person clears it. */
    var clearedDraft = '';
    document.addEventListener('dinah:context-cleared', function (e) { clearedDraft = e.detail.draftId; });
    document.addEventListener('dinah:item-context', function (e) {
      var doc = e.detail;
      if (doc && doc.draftId) {
        if (doc.draftId === clearedDraft && !doc.raised) return;
        clearedDraft = '';
      }
      pickDocument(doc);
    });
    document.addEventListener('pudl:window-close', function (e) {
      var item = window.dinahWorkbench.item(e.detail.key);
      if (!item || !pickedDocument) return;
      if (item.kind === 'editor' || /^content-/.test(item.kind) ? pickedDocument.draftId === item.path : item.workspace === pickedDocument.workspace && item.path === pickedDocument.path) pickDocument(null);
    });
    document.addEventListener('pudl:window-closing', function (event) {
      var item = window.dinahWorkbench.item(event.detail.key), session = item && item.kind === 'chat-session' && sessions[item.path];
      if (session && session.view) session.view.beforeClose();
    });
    function showChat() {
      var s = active && sessions[active];
      // A chat already in a window is shown there, whichever workspace its
      // window was opened under; a chat has one window.
      var existing = s ? chatWindowsFor(s.id)[0] : null;
      if (existing) { window.pudlWindows.raise(existing); return Promise.resolve().then(function () { currentChat().focus(); }); }
      var item = s ? { kind: 'chat-session', workspace: s.info.cwd || adapter.workspace(), path: s.id } : 'chat';
      return window.dinahWorkbench.open(item).then(function () { currentChat().focus(); });
    }
    // The open windows that show a chat.
    function chatWindowsFor(id) {
      if (typeof window.pudlWindows?.state !== 'function') return [];
      return window.pudlWindows.state().open.filter(function (key) {
        var item = window.dinahWorkbench.item(key);
        return item && item.kind === 'chat-session' && item.path === id;
      });
    }


    function disposeChat(session) {
      if (!session) return;
      if (!session.view) { session.closedView = null; return; }
      var controller = session.view;
      const key = chatKey(session.id, session.info.cwd);
      window.pudlWindows.close(key);
      controller.dispose();
      session.view = null; session.closedView = null;
      chatControllers.delete(key);
    }
    function setDraftWorkspace(path) {
      const chat = chatControllers.get('chat');
      if (chat) chat.setWorkspace(path);
      else if (closedNewChat) closedNewChat.workspace = path;
    }
    function restorePreferences(state) {
      catalog = state.catalog || [];
      defaultProvider = state.defaultProvider || '';
      drawAgentState();
      providerCatalogs[defaultProvider] = catalog;
      defaults = state.defaults || {};
      pinned = state.pinned || [];
      providerDefaults[defaultProvider] = defaults;
      providerPins[defaultProvider] = pinned;
    }
    function restoreView() {
      const frontItem = typeof window.pudlWindows?.state === 'function' && window.dinahWorkbench.item(window.pudlWindows.state().top);
      show(frontItem && frontItem.kind === 'chat-session' ? frontItem.path : null);
      setDraftWorkspace(adapter.workspace());
      chatControllers.forEach(chat => chat.updateDefaultProvider());
      currentChat()?.loadRecall();
      currentChat()?.loadSkills();
    }
    function chatDiagnostics(args) {
      var result = { state: 'measured', utc: new Date().toISOString(), schemaVersion: 1, truncated: false, chats: [] };
      var layer = document.querySelector('[data-win-layer]');
      if (!layer) { result.state = 'unavailable'; return result; }
      var deadline = Math.min(args.expiresAt, Date.now() + 150), remaining = 20000, scanned = 0;
      for (var win = layer.firstElementChild; win; win = win.nextElementSibling) {
        if (++scanned > 1024 || result.chats.length >= args.maxChats || Date.now() >= deadline) {
          result.truncated = true; result.state = 'partial'; break;
        }
        if (!win.classList.contains('win')) continue;
        var key = win.getAttribute('data-win');
        if (!key || key.length > 8192) { result.truncated = true; result.state = 'partial'; continue; }
        var item = window.dinahWorkbench.item(key);
        if (!item || item.kind !== 'chat-session') continue;
        if (typeof item.path !== 'string' || !item.path || item.path.length > 512) {
          result.truncated = true; result.state = 'partial'; continue;
        }
        var s = sessions[item.path], prepared = preparedChats.get(win);
        var root = prepared && prepared.root || s && s.view && s.view.diagnosticRoot && s.view.diagnosticRoot();
        var meta = root && diagnosticBuilds.get(root), visible = null;
        if (window.pudlWindows && typeof window.pudlWindows.visibility === 'function') {
          var exposure = window.pudlWindows.visibility(key);
          if (exposure && exposure.ready) visible = !!exposure.visible;
        }
        if (visible === null) result.state = 'partial';
        var row = { sessionId: item.path, built: !!root, currentlyVisible: visible,
          buildReason: meta ? meta.reason : 'unknown', builtAtUTC: meta ? meta.utc : '',
          connectedRows: 0, connectedToolRows: 0, elements: 0 };
        if (root && root.isConnected) {
          var walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT), node = root, count = 0;
          do {
            if (++count > 10000 || --remaining < 0 || (count % 32 === 0 && Date.now() >= deadline)) {
              row.connectedRows = row.connectedToolRows = row.elements = null;
              result.state = 'partial'; break;
            }
            row.elements++;
            if (node.classList.contains('activity-row')) row.connectedRows++;
            if (node.classList.contains('tool-row')) row.connectedToolRows++;
          } while ((node = walker.nextNode()));
        }
        result.chats.push(row);
      }
      return result;
    }
    return {
      diagnostics: chatDiagnostics,
      commandEnabled: id => !!currentChat()?.commandEnabled(id),
      ensure: ensureChat, reduceClosed: reduceClosed, current: currentChat, active: () => active,
      // The chat whose window is in front and not minimized, for the Chat menu.
      front: () => { const st = typeof window.pudlWindows?.state === 'function' && window.pudlWindows.state(); return st && st.top && !st.min[st.top] ? frontChat() || null : null; },
      providerName, frontProvider, defaultProvider: () => defaultProvider,
      chatWorking, backgroundWork, earlierSubagents,
      show, showChat, openSession, openSavedRecovery, reconnectChat, startNewChat, restartAgent, signIn: signInChatInFront,
      setContext: pickDocument, disposeChat, setDraftWorkspace, restorePreferences, restoreView, setupChatWindows, startupReady, finishStartup,
      setTemplates: value => { templates = value; },
      refreshChatTitles: () => chatControllers.forEach(chat => chat.stateLine()),
      /* The chats whose state changed draw themselves again; without a
         list, every chat does, as after a resync. */
      refreshStates: ids => {
        if (!ids) { chatControllers.forEach(chat => chat.refresh()); return; }
        ids.forEach(id => { const s = sessions[id]; if (s && s.view && s.view.refresh) s.view.refresh(); });
      },
      settings: {
        app, on, toast, fail, ask, productName, providerName, providerOptions,
        optValues, byCat, valueWords, modelRows, loadModelPrices, drawAgentState,
        catalog: () => catalog, defaults: () => defaults, pinned: () => pinned,
        providers: () => providers, defaultProvider: () => defaultProvider,
        providerCatalogs: () => providerCatalogs, providerDefaults: () => providerDefaults,
        providerPins: () => providerPins, fileLimits: () => fileLimits,
        optionSubstitutions: () => optionSubstitutions,
        setDefaults: value => { defaults = value; },
        setCatalog: value => { catalog = value; },
        setProviders: value => { providers = value; refreshSkillGroups(); loadModelPrices(); },
        replaceProvider: result => { providers = providers.map(entry => entry.id === result.id ? result : entry); refreshSkillGroups(); },
        setProviderCatalog: (id, value) => { providerCatalogs[id] = value; },
        setProviderDefaults: (id, value) => { providerDefaults[id] = value; },
        setProviderPins: (id, value) => { providerPins[id] = value; },
        setFileLimits: value => { fileLimits = value; },
        setOptionSubstitutions: value => { optionSubstitutions = value; },
        selectPreferences: id => {
          catalog = providerCatalogs[id]; defaults = providerDefaults[id]; pinned = providerPins[id];
        },
        applyDefaultProvider: state => {
          defaultProvider = state.defaultProvider;
          catalog = state.catalog || []; defaults = state.defaults || {}; pinned = state.pinned || [];
          providerCatalogs[defaultProvider] = catalog; providerPins[defaultProvider] = pinned; providerDefaults[defaultProvider] = defaults;
        },
        refreshComposerOptions: () => chatControllers.forEach(chat => chat.renderComposerOptions()),
        redrawAttachments: () => chatControllers.forEach(chat => { if (chat.redrawAttachments) chat.redrawAttachments(); }),
        updateDefaultProvider: () => chatControllers.forEach(chat => chat.updateDefaultProvider())
      }
    };

  }

  window.dinahChat = { create };
})();
