/* The page shell wires applets to host services and starts the saved layout. */
(function () {
  'use strict';

  const $ = id => document.getElementById(id);
  const app = window.dinahHelpers.app;
  // The product's name as people see it (product.js).
  function productName() { return window.dinahProduct ? window.dinahProduct.name : ''; }

  const on = window.dinahHost.on;
  const events = window.dinahHelpers.events;
  events.route(function (name, data) {
    if (name.indexOf('agent:') === 0) queueAgentEvent(name, data);
    else dispatchEvent(name, data);
  });
  // A resync rereads state only after the agent events queued before it are applied.
  events.drainer(function () { return drainAgentEvents(); });
  var agentEvents = [], agentEventHead = 0, agentEventKey = {}, agentEventBytes = 0, drainingAgentEvents = false;
  var AGENT_EVENT_LIMIT = 256, AGENT_EVENT_BYTES = 1024 * 1024;
  /* A numbered chat event goes through the sequencer (chat-sequence.js), which
     applies each chat's events in order, once; everything else is delivered. */
  // The events that say the whole of some state are applied only if no newer
  // snapshot of it has been (state-order.js). agent:session is ordered where its
  // information is applied, since that has other readers than the event.
  const STATE_OWNER = { 'agent:queue': d => d.sessionId, 'agent:options': d => d.sessionId, 'agent:state': d => d.provider, 'agent:account': d => d.provider, 'settings:changed': () => '', 'update:state': () => '' };
  function dispatchEvent(name, data) {
    if (STATE_OWNER[name] && data && !window.dinahStateOrder.accept(name, STATE_OWNER[name](data), data)) return;
    if (data && data.gen !== undefined && data.n !== undefined && data.sessionId) sequence.receive(name, data);
    else deliverEvent(name, data);
  }
  function deliverEvent(name, data) {
      var retained = chats.reduceClosed(name, data);
      if (!retained && data && data.sessionId && ['agent:update', 'agent:updates', 'agent:file', 'agent:turn', 'agent:sent', 'agent:teamsent', 'agent:arriving'].includes(name)) chats.ensure(S(data.sessionId));
    events.dispatch(name, data);
  }
  function queueAgentEvent(name, data, done) {
    var bytes = data ? new TextEncoder().encode(JSON.stringify(data)).byteLength : 0;
    if (!drainingAgentEvents && (agentEvents.length - agentEventHead >= AGENT_EVENT_LIMIT || agentEventBytes + bytes > AGENT_EVENT_BYTES)) flushAgentEvents();
    agentEvents.push({ name: name, data: data, done: done, index: 0, bytes: bytes });
    agentEventBytes += bytes;
    if (drainingAgentEvents) return;
    if (document.hidden || bytes > AGENT_EVENT_BYTES) { flushAgentEvents(); return; }
    window.dinahRender.enqueue(agentEventKey, null, pumpAgentEvents, null, 'provider events');
  }
  function pumpAgentEvents(deadline) {
    var wasDraining = drainingAgentEvents; drainingAgentEvents = true;
    try {
      var count = 0, last = '';
      /* Visible events are applied a frame's budget at a time, at least one a
         frame. Chats' session states that arrive together are applied in
         the same frame, past the budget, so the taskbar, stacks and title
         chips never show some chats in their new state and others in their
         old one for a frame. */
      function together() { var next = agentEvents[agentEventHead]; return last === 'agent:session' && !!next && next.name === 'agent:session'; }
      while (agentEventHead < agentEvents.length && count++ < 128 && (count === 1 || performance.now() < deadline || together())) {
        var event = agentEvents[agentEventHead], complete = true;
        try {
          if (event.done) event.done();
          else if (event.name === 'agent:updates') {
            var updates = event.data.updates || [], ns = event.data.ns || [];
            // Each update of a batch carries its own number in the chat's log.
            if (event.index < updates.length) {
              var one = { sessionId: event.data.sessionId, update: updates[event.index] };
              if (event.data.gen !== undefined) { one.gen = event.data.gen; one.n = ns[event.index]; }
              event.index++;
              dispatchEvent('agent:update', one);
            }
            complete = event.index >= updates.length;
          } else dispatchEvent(event.name, event.data);
        } catch (error) { setTimeout(function (e) { return function () { throw e; }; }(error), 0); }
        if (complete) { agentEventBytes -= event.bytes; agentEvents[agentEventHead++] = null; }
        last = event.done ? '' : event.name;
      }
      if (agentEventHead < agentEvents.length) {
        agentEvents = agentEvents.slice(agentEventHead); agentEventHead = 0;
        return true;
      }
      agentEvents = []; agentEventHead = 0; agentEventBytes = 0;
      return false;
    } finally { drainingAgentEvents = wasDraining; }
  }
  function flushAgentEvents() {
    if (drainingAgentEvents) return;
    drainingAgentEvents = true;
    window.dinahRender.cancel(agentEventKey);
    try { while (pumpAgentEvents(Infinity)) { /* Apply the admitted batch without waiting for a frame. */ } }
    finally { drainingAgentEvents = false; }
  }
  document.addEventListener('visibilitychange', function () { if (document.hidden) flushAgentEvents(); });
  function drainAgentEvents() {
    if (agentEventHead === agentEvents.length) return Promise.resolve();
    return new Promise(function (resolve) { queueAgentEvent('', null, resolve); });
  }
  /* An error is shown as a toast and kept under Notifications, always
     both, so an error the person missed can be found again. Any other toast
     passes and is not kept, unless keep says it reports something the
     person may have missed and needs to find again. A toast that only
     confirms what the person can already see is not made at all (see
     docs/design/notifications.md). options may give the draft the error
     is about, which its card reopens, and a title for the card; noted says
     the caller has made the card itself. */
  function toast(msg, kind, options) {
    options = options || {};
    var element = window.pudlToast && window.pudlToast(options.title ? options.title + ' ' + msg : msg, { kind: kind || 'info' });
    var error = kind === 'danger' || kind === 'error';
    if (!options.noted && (error || options.keep)) noteEntry(String(msg), kind || 'info', options);
    // What the page shows as an error or a warning is in the log too.
    var level = kind === 'danger' || kind === 'error' ? 'error' : kind === 'warn' || kind === 'warning' ? 'warning' : 'info';
    if (app() && app().Log) Promise.resolve().then(function () { return app().Log('ui', level, (options.title ? options.title + ' ' : '') + String(msg)); }).catch(function () {});
    return element;
  }
  function fail(err) { toast(String(err), 'danger'); }
  const notifications = window.dinahNotifications.create({
    app: app, on: on, element: function (id) { return document.getElementById(id); },
    session: function (id) { return S(id); }, getSession: function (id) { return sessions[id]; },
    sessionProvider: function (s) { return sessionProvider(s); }, workspace: function () { return workspace; },
    title: session => title(session), openSession: function (id) { return openSession(id); }, row: (session, cls) => chats.ensure(session).row(session, cls),
    openSavedRecovery: function (id, cwd, meta) { return chats.openSavedRecovery(id, cwd, meta); },
    openRemove: function (id, local) { return chatBrowser.openRemove(id, local); },
    now: () => dinahRegional.format(new Date(), 'clock'), drawSessions: () => drawSessions(), toast: toast, fail: fail
  });
  const { notices, ask, noteEntry, needsCount, drawNoticeCounts,
    flushNotifications, restoreNotifications, waitingApproval, permissionCard,
    headsUp, showNotifications, nextNotification, clearNotifications } = notifications;

  /* Host services for applets kept in their own files, so that each uses the
     page's one question dialog, its toasts and its one subscription per Wails
     event rather than keeping its own. */
  /* Find and Open asks each registered source for its items as it draws,
     so an applet adds what it holds (the Editor its drafts) without this
     page knowing about it. A source returns {title, detail, glyph?, open}. */
  Object.assign(window.dinahHost, { ask: ask, toast: toast, fail: fail, on: on, copy: window.dinahChatText.copy, workspaceId: function () { return workspaces.currentId(); },
    /* A document that could not be saved or published: a toast, and a card
       under Notifications that reopens it. */
    documentFailed: function (draftId, title, message) { toast(message, 'danger', { draftId: draftId, title: title }); },
    /* The notifications, for another module to add its entries to. */
    notices: notices,
    /* A chat's title as the lists show it. */
    chatTitle: function (id) { return title(S(id)); },
    findSource: function (fn) { return finder.addSource(fn); },
    /* A workspace's name as the panes show it. */
    workspaceLabel: function (path) { return workspaceLabel(path); } });

  /* ---- Sessions ---------------------------------------------------------
     Each session the page knows has its log (an <ol> under #logs), its tool
     rows, the message being streamed, its options and whether it works. */
  const sessionStore = window.dinahSessionStore.create({
    createLog: function () {
      var ol = document.createElement('ol');
      ol.className = 'activity run-log';
      ol.dataset.uiScrollIgnore = '';
      ol.hidden = true;
      ol.setAttribute('aria-live', 'polite');
      document.getElementById('applet-storage').appendChild(ol);
      return ol;
    },
    subagentsChanged: function (earlierChanged) {
      if (earlierChanged) drawSessions();
      if (window.pudlCommands) window.pudlCommands.changed();
    }
  });
  const sessions = sessionStore.records;
  const S = sessionStore.get, sessionProvider = sessionStore.provider;
  let workspace = '';
  const chats = window.dinahChat.create({
    store: sessionStore, toast, fail, ask, productName, drainAgentEvents, noWorkspaceYet,
    workspace: () => workspace,
    title: session => chatBrowser.title(session), hasKnownTitle: id => chatBrowser.hasKnownTitle(id),
    drawSessions: () => chatBrowser.drawSessions(), refreshSessions: () => chatBrowser.refreshSessions(), listedSessions: () => chatBrowser.listed(),
    startRename: (...args) => chatBrowser.startRename(...args), openRemove: (id, local) => chatBrowser.openRemove(id, local),
    chatPin: id => chatBrowser.chatPin(id), sameWs: path => chatBrowser.sameWs(path),
    normalizedWorkspace: path => chatBrowser.normalizedWorkspace(path), when: time => chatBrowser.when(time),
    workspaceLabel: path => workspaces.workspaceLabel(path),
    drawDefaults: () => settings.drawDefaults(), drawPrefs: () => settings.drawPrefs(),
    scanProviders: () => settings.scanProviders(), sendKeyName: () => settings.sendKeyName(),
    readProviderPreferences: id => settings.readProviderPreferences(id),
    startLog: (id, gen, through) => sequence.startAt(id, gen, through), catchUpLog: id => sequence.catchUp(id),
    logPosition: id => sequence.state(id),
    needsCount, waitingApproval, drawNoticeCounts, permissionCard, headsUp,
    providerStopped: notifications.providerStopped, permissions: notifications.permissions,
    setTitles: value => chatBrowser.setTitles(value), hiddenCount: () => chatBrowser.hiddenCount()
  });
  const { providerName, chatWorking, backgroundWork, earlierSubagents,
    show, showChat, openSession, startNewChat, restartAgent, frontProvider, signIn, setContext } = chats;
  window.dinahHost.chatDiagnostics = chats.diagnostics;
  // A window that names a chat by id, such as a judgement's record of where
  // its decision went, opens it through the same path as the chat list.
  window.dinahOpenChat = id => openSession(id);

  const chatBrowser = window.dinahChatBrowser.create({
    app, fail, toast, productName, sessionProvider, providerName, notices, sessions, S, applyInfo: sessionStore.applyInfo, removeSession: sessionStore.remove, restoreSession: sessionStore.restore, beginRestore: sessionStore.beginRestore, isRemoved: sessionStore.isRemoved,
    show, showChat, openSession: id => openSession(id),
    workspaceLabel: path => workspaceLabel(path), chatWorking, needsCount, waitingApproval,
    backgroundWork, earlierSubagents, browserSection: (...args) => browserSection(...args),
    active: () => chats.active(), workspace: () => workspace, openPaths: () => workspaces.openPaths(),
    disposeChat: chats.disposeChat,
    showSavedChat: session => {
      show(session.id); showChat();
      const chat = chats.current();
      chat.sessionNote(); chat.stateLine();
    }
  });
  const { title, startRename, openRemove, refreshSessions, drawSessions } = chatBrowser;
  window.dinahChatState.connect({ fail: fail, changed: function (snapshot, changedIds) {
    // Only the chats whose state changed are drawn again; a snapshot that
    // changed nothing draws nothing.
    if (changedIds === null) return;
    drawSessions(); chats.refreshStates(changedIds);
  } });

  const sequence = window.dinahChatSequence.create({
    app,
    deliver: deliverEvent,
    loading: id => !!(sessions[id] && sessions[id].loading),
    /* A chat the engine opened again: the page opens it again too, which draws
       its replay in a log cleared first, when a window shows it; otherwise it
       is marked closed and replays when it is next opened. */
    reset: id => {
      const s = sessions[id];
      if (!s) return;
      s.info.open = false;
      if (s.view) chats.reconnectChat(id, false).catch(() => {});
    },
    loss: id => {
      const s = sessions[id];
      if (!window.dinahHost.notices) return;
      window.dinahHost.notices.add({ id: 'lost-activity-' + id, type: 'warning', title: 'Part of "' + (s ? title(s) : id) + '" may be missing.',
        description: 'Some of what this chat did while the page was not receiving events could not be read back, so its text may have a gap.',
        dismissible: true, className: 'lost-activity' });
    }
  });
  sessionStore.onInfo(sequence.info);

  const settings = window.dinahSettings.create({
    ...chats.settings, setWorkspaceRecords: records => workspaces.setRecords(records)
  });
  const { openSettings, setWindowModeControl, drawWindowKindModes,
    setFileLimits, setOptionSubstitutions,
    setThinking, saveThinking, setNotifyNeeded, reportFocus, setSendKey, setBackgroundChatLimitControl,
    setPersonName, setEveryChatInstructions, setEveryTeamLeadInstructions, setDocumentViews, settingsStatus } = settings;

  const workspaces = window.dinahWorkspaces.create({
    app, ask, toast, fail, productName, drawSessions, setContext, show, refreshSessions,
    drawGoTo: () => finder.drawGoTo(),
    workspace: () => workspace,
    setWorkspace: path => { workspace = path; },
    setPackageSources: count => packages.setSources(count),
    refreshChatTitles: chats.refreshChatTitles,
    setDraftWorkspace: chats.setDraftWorkspace
  });
  const { workspaceLabel, browserSection, drawWorkspaces, removeWorkspace,
    exportWorkspace, importWorkspace, createWorkspace, openWorkspaceRename } = workspaces;

  const packages = window.dinahPackages.create({
    app, on, toast, fail, productName, workspaceLabel, providerName, frontProvider, restartAgent, notices,
    workspace: () => workspace,
    hasWorkingChat: () => Object.keys(sessions).some(id => sessions[id].working)
  });
  const { installPackages } = packages;
  window.dinahPackageUpdates = Object.freeze({ install: packages.installUpdate });

  const finder = window.dinahFind.create({
    fail, nextNotification, showChat,
    chatRows: () => chatBrowser.listed().map(info => ({
      title: title(sessions[info.sessionId]), detail: 'Chat · ' + workspaceLabel(info.cwd),
      open: () => openSession(info.sessionId)
    }))
  });
  const { openGoTo } = finder;

  window.dinahCommands.installHost({
    app, chats, chatBrowser, notices, productName, toast, fail, showChat, showNotifications,
    openGoTo, openWorkspaceRename, removeWorkspace, exportWorkspace, importWorkspace,
    installPackages, startNewChat, createWorkspace, clearNotifications, drawWorkspaces,
    refreshSessions, openSettings, startRename, openRemove, signIn, frontProvider,
    restartAgent, saveThinking, flushNotifications,
    workspaceCommands: workspaces.commandEnabled, chatCommands: chats.commandEnabled,
    thinking: settings.thinkingState
  });
  document.addEventListener('dinah:menu-error', event => fail(event.detail));
  document.addEventListener('click', event => {
    const control = event.target.closest('[data-theme-choice]');
    if (!control || control.disabled || control.getAttribute('aria-disabled') === 'true') return;
    window.pudlSetTheme(control.dataset.themeChoice); themeTicks();
  });

  function themeTicks() {
    var pref = window.pudlThemePreference ? window.pudlThemePreference() : null;
    document.querySelectorAll('[data-theme-choice]').forEach(function (b) {
      var checked = b.getAttribute('data-theme-choice') === pref;
      b.setAttribute('aria-checked', String(checked));
      if (b.getAttribute('role') === 'radio') b.tabIndex = checked ? 0 : -1;
    });
  }
  document.addEventListener('pudl:theme-change', themeTicks);
  document.addEventListener('pudl:theme-change', function (event) { if (window.dinahUIState) window.dinahUIState.set('pudl-theme', event.detail.preference); });
  document.addEventListener('dinah:ui-state-error', function (event) {
    var message = 'Your window layout could not be saved or restored. Please try again.';
    settingsStatus('ui-settings-status', message, true, true);
    if (app() && app().Log) Promise.resolve().then(function () { return app().Log('ui', 'error', 'UI state save or restore failed: ' + String(event.detail)); }).catch(function () {});
    fail(message);
  });
  on('dinah:ui-state-flush', function (request) {
    Promise.resolve().then(function () { return Promise.all([flushNotifications(), window.dinahUIState ? window.dinahUIState.flush() : null]); }).then(function () {
      return app().AckUIStateFlush(request.id, true);
    }).catch(function (error) {
      fail(error);
      Promise.resolve(app().AckUIStateFlush(request.id, false)).catch(fail);
    });
  });
  on('dinah:ui-state-flush-timeout', function (request) { fail(request.detail || 'The window stayed open because UI state could not be saved in time.'); });

  var nativeStartupPhases=null;
  function nativePhase(name){if(nativeStartupPhases)nativeStartupPhases[name]=performance.now();}
  function sendNativeStartup(viewsSettled){
    if(!nativeStartupPhases)return;
    var nav=performance.getEntriesByType("navigation")[0]||{};
    return app().ReportNativeStartup({uiStateReady:document.documentElement.dataset.uiStateReady==='true'&&!(window.dinahUIState&&window.dinahUIState.initializationError()),layoutSettled:!!viewsSettled,shellDirectoryReady:document.documentElement.dataset.shellDirectoryReady==='true',directoryReady:document.documentElement.dataset.directoryReady==='true',startScreenHidden:!$('start-screen')||$('start-screen').hidden,visibility:document.visibilityState,timeOriginMs:performance.timeOrigin,navigationMs:nav.responseEnd||0,domContentLoadedMs:nav.domContentLoadedEventEnd||0,frontendPhases:nativeStartupPhases});
  }
  function reportNativeStartup(viewsReady){
    if(!nativeStartupPhases)return;
    Promise.all([viewsReady,pageShown]).then(function(){return sendNativeStartup(true);}).catch(function(){});
  }
  function paintShell(directoryReady) {
    return Promise.all([directoryReady,window.pudlWindowsReady,window.dinahUIState.restoreLayout()]).then(function(){
      nativePhase('directoryReturned');
      return Promise.all([window.dinahRender.idle($('sessions')),window.dinahRender.idle($('workspace-chats'))]);
    }).then(function(){
      document.documentElement.dataset.directoryReady='true';
      nativePhase('directoryReady');
      return window.dinahUIState.shellLayoutReady();
    }).then(function(){
      return new Promise(function(resolve){requestAnimationFrame(function(){
        showPage();setStarted();
        document.documentElement.dataset.shellDirectoryReady='true';
        nativePhase('shellDirectoryReady');
        Promise.resolve(sendNativeStartup(false)).catch(function(){});
        setTimeout(function(){window.dinahShellStartup.shown();Promise.resolve(app().CompleteShellStartup()).catch(fail);resolve();},0);
      });});
    });
  }
  function ready() {
    if (!app()) { setTimeout(ready, 50); return; }
    if(typeof app().ReportNativeStartup==='function'){nativeStartupPhases={};nativePhase('bridgeReady');}
    var earlyShell=window.dinahShellStartup&&window.dinahShellStartup.active();
    themeTicks();
    // The saved layout and the app's state are read together; neither needs
    // the other.
    var stateRead = Promise.resolve().then(function () { return app().State(); });
    Promise.all([Promise.resolve(window.dinahUIState ? window.dinahUIState.initialize() : null), stateRead]).then(function (both) {
      if (window.dinahUIState && window.dinahUIState.initializationError()) fail(window.dinahUIState.initializationError());
      if (window.dinahWorkbench && window.dinahWorkbench.applySavedTitles) window.dinahWorkbench.applySavedTitles();
      return both[1];
    }).then(function (st) {
      nativePhase('stateReady');
      // The page shows the product's name from here on (product.js).
      if (window.dinahProduct) window.dinahProduct.apply(st.product);
      var mode = st.newWindowMode === 'maximized' ? 'maximized' : 'floating';
      setWindowModeControl(mode);
      drawWindowKindModes(st.windowModes, st.windowModesShipped);
      setNotifyNeeded(st.notifyWhenNeeded !== false);
      reportFocus();
      setSendKey(st.promptSendKey || 'enter');
      setBackgroundChatLimitControl(st.backgroundChatLimit);
      setPersonName(st.personName || '', st.accountName || '', st.busHandle || '');
      setEveryChatInstructions(st.instructionsForEveryChat || '');
      setEveryTeamLeadInstructions(st.instructionsForEveryTeamLead || '');
      setDocumentViews(st.documentViews);
      window.dinahProviderSettings.apply(st);
      setFileLimits(st.fileLimits || {});
      setOptionSubstitutions(st.optionSubstitutions || {});
      if (window.dinahUIState) {
        window.dinahUIState.setNewWindowMode(mode);
        var theme = window.dinahUIState.get('pudl-theme', 'light');
        if (window.pudlSetTheme) window.pudlSetTheme(['light', 'dark', 'system'].includes(theme) ? theme : 'light');
        window.dinahUIState.restoreLayout();
        // Visible restored chats finish behind the existing startup cover.
        var startupTimer;
        var startupLimit = new Promise(function (resolve) {
          startupTimer = setTimeout(function () {
            Promise.resolve().then(function () { return app().Log('ui', 'warn', 'Startup view wait expired'); }).catch(function () {});
            resolve();
          }, 10000);
        });
        var restoreReady=earlyShell?window.dinahShellStartup.afterPaint().then(function(){window.dinahUIState.restoreLayout();chats.restoreView();}):Promise.resolve();
        var viewsReady=restoreReady.then(function(){return window.dinahUIState.layoutSettled();}).then(function(){nativePhase('layoutSettled');return chats.startupReady();}).then(function(){nativePhase('chatsReady');return window.dinahUIState.settleStartupViews();}).then(function(){nativePhase('viewsSettled');});
        reportNativeStartup(viewsReady);
        Promise.race([startupLimit, viewsReady])
          .then(function(){if(!earlyShell)showPage();}, function (error) { fail(error); if(!earlyShell)showPage(); })
          .finally(function () { clearTimeout(startupTimer); chats.finishStartup(); });
      } else showPage();
      drawWorkspaces(st);
      chatBrowser.setTitles(st.titles);
      restoreNotifications().catch(fail);
      chatBrowser.setHiddenCount(st.hiddenCount);
      chats.restorePreferences(st);
      setThinking(!!st.showThinking);
      chats.setTemplates(st.templates || []);
      $('about-version').textContent = st.version || '';
      if(!earlyShell)chats.restoreView();
      var directoryReady=refreshSessions();
      if(earlyShell)return paintShell(directoryReady).then(function(){
        Promise.resolve(app().State()).then(function(full){setPersonName(full.personName||'',full.accountName||'',full.busHandle||'');drawWorkspaces(full);}).catch(fail);
        return settings.declaredProviders();
      });
      return settings.declaredProviders();
    }).catch(function (error) { fail(error); showPage(); if(earlyShell){window.dinahShellStartup.shown();Promise.resolve(app().CompleteShellStartup()).catch(fail);} }).then(function () {
      /* Start-up has ended once the agent programs are found and the page
         has been shown. The page is shown first when the programs take
         long, and last when they are quick; either way the page no longer
         counts as starting while the start screen is still in front of it. */
      return pageShown;
    }).then(function () { setStarted(); });
  }
  /* Until the layout and the app's state have been read, the status area
     says Dinah is starting, and commands that need the workspace say
     so rather than that there is no workspace.

     The start screen is in front of the page for a shorter time: until
     the saved layout has been drawn, so that the page is first seen where
     that layout has it (app.css, .start-screen). It does not wait for the
     agent programs to be found, which can take long and which the page is
     usable without; it did for an hour on 17 November 2026, and a scan
     that had not answered kept the screen in front of everything. A page
     whose state could not be read is shown as it is, with the reason. */
  var started = false;
  /* The status bar's own Starting line goes with the start screen, while
     the screen still covers it: taken away later, when the agent programs
     have been found, it made the tray beside it shrink in plain sight. */
  var markShown, pageShown = new Promise(function (resolve) { markShown = resolve; });
  function showPage() {
    var line = $('status-starting'), screen = $('start-screen');
    if (line) line.hidden = true;
    if (screen) screen.hidden = true;
    nativePhase('pageShown');
    markShown();
  }
  // The start screen says which part of starting is under way; its line keeps its place and height.
  document.addEventListener('dinah:ui-state-restored', function () {
    var words = $('start-screen-words');
    if (words && !started) words.textContent = 'Opening your windows…';
  }, { once: true });
  function setStarted() {
    started = true;
    var s = $('status-starting');
    if (s) s.hidden = true;
    document.body.removeAttribute('aria-busy');
  }
  function noWorkspaceYet() {
    toast(started ? 'Choose a workspace first.' : productName() + ' is still starting; try again in a moment.', 'warn');
  }
  chats.setupChatWindows();
  ready();
})();
