/* Session opening and reconnects share the page's existing records. The
   shell supplies window operations and the chat's rendering callbacks. */
(function () {
  'use strict';

  var restoreLimit = 256, restoreSerial = 0, omittedRestores = 0, restores = new Map(), restorePage = '';
  try {
    var nonce = new Uint32Array(4);
    window.crypto.getRandomValues(nonce);
    restorePage = Array.from(nonce, function (n) { return n.toString(16).padStart(8, '0'); }).join('');
  } catch (_) { /* Restoration does not depend on diagnostic availability. */ }
  function beginRestore(s) {
    var prior = restores.get(s.id);
    s.restoreAttemptCount = Math.min(Number.MAX_SAFE_INTEGER, Math.max(s.restoreAttemptCount || 0, prior ? prior.attemptCount : 0) + 1);
    if (!restorePage) return null;
    if (restoreSerial === Number.MAX_SAFE_INTEGER || typeof s.id !== 'string' || !s.id.length || s.id.length > 256 || !prior && restores.size === restoreLimit) {
      if (prior) restores.delete(s.id);
      omittedRestores = Math.min(Number.MAX_SAFE_INTEGER, omittedRestores + 1);
      return null;
    }
    var attempt = { sessionId: s.id, attemptId: restorePage + ':' + (++restoreSerial), attemptCount: s.restoreAttemptCount };
    restores.set(s.id, attempt);
    return attempt;
  }
  function restorePhase(attempt, phase) {
    if (!attempt || restores.get(attempt.sessionId) !== attempt) return;
    attempt.phase = phase;
    attempt.enteredUtc = new Date().toISOString();
    attempt.enteredMonoMs = performance.now();
  }
  function finishRestore(attempt) {
    if (attempt && restores.get(attempt.sessionId) === attempt) restores.delete(attempt.sessionId);
  }
  window.dinahRestoreProgress = { snapshot: function (chatId) {
    var entries = chatId === undefined ? Array.from(restores.values()) : restores.has(chatId) ? [restores.get(chatId)] : [];
    return { state: restorePage ? 'measured' : 'unavailable', truncated: omittedRestores > 0, omittedAttempts: omittedRestores,
      entries: entries.map(function (entry) { return Object.assign({}, entry); }) };
  } };

  function create(adapter) {
    const { store, app, workspace, active, chatKey, isWindowOpen, closeWindow,
      onWindowsChange, offWindowsChange, openChatIds, chatWindowsFor,
      fail, toast, providerName, title, show, showChat, drawSaved, drawSavedCopy,
      replayProgress, sessionNote, stateLine, drainAgentEvents,
      rememberCatalog, drawAgentState, openingNote, stampReplay, drawAll, resetMessageItems,
      presentHistory, noWorkspaceYet, startLog, catchUpLog } = adapter;
    const sessions = store.records, S = store.get;
    /* Each opening below is started with a call that returns at once, and its result arrives as an
       event, so no call to the engine is held open while an agent loads a chat (helpers.js, chatOpen). */
    const chatOpen = window.dinahHelpers.chatOpen;
    const applySessionInfo = store.applyInfo, sessionProvider = store.provider;

    /* Opening a session from the list reopens it in Devin, which replays the
       whole conversation before it answers. Meanwhile the log is hidden and a
       line counts what has arrived; when Devin answers, the history is drawn
       once and the view is left at its end. If Devin cannot open the session,
       the reason and what to do stay in sight above the prompt, and whatever
       history arrived stays readable. */
    // The windows of a chat that has gone to the Recycle Bin close, and nothing is reported.
    function closeRemovedChatWindows(id) {
      if (typeof window.pudlWindows?.state === 'function' && typeof window.pudlWindows.close === 'function' && window.dinahWorkbench) window.pudlWindows.state().open.forEach(function (key) {
        var item = window.dinahWorkbench.item(key);
        if (item && item.kind === 'chat-session' && item.path === id) window.pudlWindows.close(key);
      });
    }
    function openSession(id, reveal) {
      if (app().ResolveSessionContinuation) return app().ResolveSessionContinuation(id).then(function (head) {
        if (head && head !== id && reveal === false) {
          var old = S(id), oldKey = chatKey(id, old.info.cwd || workspace());
          return new Promise(function (resolve) {
            function redirect() {
              if (!isWindowOpen(oldKey)) return;
              offWindowsChange(redirect);
              /* The window follows the continuation under its new key, so it
                 keeps its place, size, dock and stack order; it is neither
                 closed nor brought forward (chat-applet.js, follow). */
              if (old.view && old.view.follow) { old.view.follow(S(head)); openResolvedSession(head, false, true).then(resolve); return; }
              openResolvedSession(head).then(function (s) { closeWindow(oldKey); resolve(s); });
            }
            onWindowsChange(redirect);
            redirect();
          });
        }
        return openResolvedSession(head || id, reveal);
      }).catch(function (error) {
        /* A window of the saved layout can be of a chat that has since gone
           to the Recycle Bin: one saved under another spelling of its folder
           was not closed with the chat, and every start tried to open it and
           reported "this chat was removed". The host says whether the chat is
           gone; its windows then close and nothing is reported. */
        return Promise.resolve(app().ChatRemoved ? app().ChatRemoved(id) : false).then(function (gone) {
          if (!gone) { fail(error); return null; }
          closeRemovedChatWindows(id);
          return null;
        }, function () { fail(error); return null; });
      });
      return openResolvedSession(id, reveal);
    }
    function readDisplay(s) { return window.dinahChatHistoryPages.read(app(), s); }
    // Recovery reviews this recipient's saved history without following a
    // conflicting continuation or contacting its unavailable provider.
    /* meta is what the recovery card knows of the original chat, its title and provider, which a chat
       the page has not listed has nowhere else. */
    async function openSavedRecovery(id, cwd, meta) {
      var s = S(id);
      if (s.info.open || s.loading) throw new Error('Finish the current chat operation before recovering it.');
      s.info.cwd = cwd || s.info.cwd || workspace();
      var saved = await readDisplay(s);
      if (!saved || !saved.available) throw new Error('No saved history is available for this recipient.');
      s.historyWarning = saved.warning || '';
      s.historyComplete = saved.complete !== false;
      s.historyRecoverable = saved.recoverable !== undefined ? !!saved.recoverable : s.historyComplete;
      s.recoveryReview = true;
      s.titleKnown = true; s.restoring = false;
      meta = meta || {};
      if (!s.info.provider && meta.provider) s.info.provider = meta.provider;
      if (meta.started) s.recoveryStarted = meta.started;
      s.info.title = s.info.title || meta.title || 'The original chat';
      s.failed = 'The original recipient has waiting messages. Choose a provider using Continue from Saved History. Its separate continuation keeps its own history and messages.';
      show(id); await showChat();
      await drawSaved(s, saved.messages || []);
      drawAgentState();
      if (s.view) { s.view.sessionNote(); s.view.stateLine(); }
      return s;
    }
    /* A chat window restored with the layout shows Dinah's saved copy
       of the chat at once, and then reconnects to its agent behind it, one
       chat at a time, so that every chat in the layout is live again, and
       answers the bus, without the person touching it (23 October 2026).
       Each reconnect makes the agent replay the whole conversation, so doing
       them all at once made starting slow; the saved copy stays in sight
       while the agent replays, and the replay takes its place when it ends.
       Sending a message, the Skills or model menu, or Reconnect Now reconnect
       a chat at once. A chat with no complete saved copy, or one continued in
       another chat, reopens as before. */
    async function restoreFoundation(s, reopen) {
      if (s.restorePromise) {
        if (!reopen) return s.restorePromise;
        await s.restorePromise;
        if (sessions[s.id] !== s) throw new Error('The chat changed while its model choice was waiting.');
        if (!s.info.open || s.loading || s.working) throw new Error('Wait for this chat to finish its turn, then make the choice again.');
        return restoreFoundation(s, reopen);
      }
      s.restoring = true;
      var attempt = beginRestore(s);
      /* A refused opening is recorded on the chat, as openResolvedSession does for a chat
         without the foundation, and the note over the prompt says so (sessionNote). Where the
         failure happened decides what is said: before the opening call nothing was asked of
         the provider and the failure stays an error notice; a failure of the call is the
         provider's refusal; after the call returned, the chat opened and its current history
         could not be read. advice is the one sentence the provider sent with a refusal. */
      var advice = '', stage = 'before';
      function outcome(o) { advice = (o && o.error && o.advice) || ''; }
      if (!reopen) { s.failed = ''; s.failedAdvice = ''; s.failedHistory = false; s.unoffered = null; s.notFound = null; s.timedOut = false; s.moved = null; }
      return s.restorePromise = (async function () {
        restorePhase(attempt, 'metadata-read');
        var chat = await app().FoundationChat(s.id);
        if (s.foundationAttachment !== chat.activeSessionId) { if (s.foundationTimes) s.foundationTimes.clear(); s.foundationTerminalKey = null; }
        s.foundationAttachment = chat.activeSessionId || null;
        s.info.cwd = chat.workspace; s.info.title = chat.title; s.info.provider = chat.provider || s.info.provider; s.titleKnown = true;
        restorePhase(attempt, 'display-read');
        var saved = await readDisplay(s);
        if (saved.streamGen) startLog(s.id,saved.streamGen,saved.streamThrough || 0);
        restorePhase(attempt, 'draw');
        var copy = await drawSavedCopy(s, saved);
        if (sessions[s.id] !== s) return s;
        var kept = { log: s.log };
        adoptCopy(s, copy);
        if (saved.streamGen) { restorePhase(attempt, 'catch-up'); await catchUpLog(s.id); }
        s.saved = true; s.retainedHistory = false; s.startupHistoryNeeded = false; s.startupDisplayPending = false;
        presentHistory(s, kept);
        if (s.view && saved.work) s.view.restoreFoundationWork(s, saved.work);
        // The bounded display restores history without a provider replay. An
        // exposed chat still reconnects and reads its current composer options.
        if (reopen || !s.info.open) {
          restorePhase(attempt, reopen ? 'ReopenSessionWith' : 'OpenSessionAt');
          // Open With… opens the chat with the value the person chose in place of its saved
          // one (option_substitutions.go); OpenSessionWith is the route for a chat that failed to open.
          var openWith = reopen ? null : s.openWith; s.openWith = null;
          stage = 'opening';
          var info = reopen
            ? await chatOpen('ReopenSessionWith', [s.info.cwd || workspace(), s.id, reopen.option, reopen.value])
            : openWith
              ? await chatOpen('OpenSessionWith', [s.info.cwd || workspace(), s.id, openWith.option, openWith.value, openWith.always], outcome)
              : await chatOpen('OpenSessionAt', [s.info.cwd || workspace(), s.id], outcome);
          stage = 'opened';
          s.loadFull = false;
          restorePhase(attempt, 'event-drain');
          await drainAgentEvents();
          if (sessions[s.id] !== s) return s;
          applySessionInfo(s, info);
          restorePhase(attempt, 'metadata-read');
          chat = await app().FoundationChat(s.id);
          if (s.foundationAttachment !== chat.activeSessionId) { if (s.foundationTimes) s.foundationTimes.clear(); s.foundationTerminalKey = null; }
          s.foundationAttachment = chat.activeSessionId || null;
        }
        if (adapter.refreshOptions) { restorePhase(attempt, 'option-refresh'); await adapter.refreshOptions(s); }
        s.openFailed = false;
        return s;
      })().catch(function (error) {
        // The window joins no opening by itself after this one failed (chat-applet.js, applySessionEvent).
        s.openFailed = true;
        if (reopen) throw error;
        function report(e) { if (stage === 'before') fail(e); else recordOpenFailure(s, e, stage === 'opened', advice); }
        /* A window of the saved layout can be of a chat that has since gone to the
           Recycle Bin, as openSession says; the host says whether it is gone, and
           then its windows close and nothing is reported. */
        return Promise.resolve().then(function () {
          return app().ChatRemoved ? app().ChatRemoved(s.id) : false;
        }).then(function (gone) {
          if (gone) closeRemovedChatWindows(s.id); else report(error);
          return s;
        }, function () { report(error); return s; });
      }).finally(function () {
        finishRestore(attempt);
        s.restoring = false; s.restorePromise = null;
        if (s.view) s.view.refresh();
      });
    }
    /* A failed opening is the chat's own state and not a notice: its failure text, the values the
       provider offers in place of a saved one it no longer offers (for Open With…), and the other
       refusals the note knows how to say are kept on the chat, and the note over the prompt draws
       them. opened says the opening call returned, so the chat opened but its current history
       could not be read. */
    function recordOpenFailure(s, error, opened, advice) {
      if (sessions[s.id] !== s) return;
      var detail = !opened && error && error.detail;
      s.failed = String(error); s.failedHistory = !!opened; s.failedAdvice = opened ? '' : advice || '';
      s.unoffered = detail && detail.kind === 'unoffered-option' && (detail.offered || []).length ? detail : null;
      s.notFound = detail && (detail.kind === 'session-not-found' || detail.kind === 'session-unverified') ? detail : null;
      s.timedOut = !!(detail && detail.kind === 'open-timeout');
      s.moved = detail && detail.kind === 'moved-chat' ? detail : null;
      if (s.moved && !s.moved.providerMissing) s.failed = '';
      sessionNote();
      if (s.view) { s.view.stateLine(); s.view.sessionNote(); }
    }
    function restoreChat(s) {
      if (app().FoundationChat) return restoreFoundation(s);
      if (s.restorePromise) return s.restorePromise;
      var displayReady;
      s.savedDisplayReady = new Promise(function (resolve) { displayReady = resolve; });
      if (s.recoveryReview) { s.restoring = false; displayReady(); return Promise.resolve(s); }
      /* A window that starts marks its chat as restoring before it calls
         this (chat-applet.js, init), so that its first drawing says so. Only
         the restore below takes that mark off again, so each way out that
         does not start one takes it off here; the opening it joins shows its
         own progress (s.loading). Left on, the mark kept the window at
         Loading, with its team membership unread and no message box, for as
         long as the window stayed open (17 November 2026). */
      if (s.loading) { s.restoring = false; Promise.resolve(s.displayBuild).then(displayReady, displayReady); return s.displayBuild ? s.displayBuild.then(function () { return s; }) : Promise.resolve(s); }
      // A bus wake can admit the engine's open before this window mounts.
      // Join that operation so its replay stays behind the saved display.
      if (s.info.historyLoading) {
        s.restoring = false;
        displayReady();
        var joined = reconnectChat(s.id, false);
        if (s.view) s.view.refresh();
        return joined;
      }
      if (s.retainedHistory && !s.startupHistoryNeeded && !app().ReadChatDisplay) {
        s.retainedHistory = false; s.restoring = false;
        displayReady();
        if (!s.info.open) { s.saved = true; connectBehind(s); }
        if (s.view) s.view.refresh();
        return Promise.resolve(s);
      }
      // A retained live model may contain only traffic received while hidden.
      // Read its earlier saved history before revealing any transcript rows.
      if (s.startupHistoryNeeded) s.retainedHistory = false;
      var startupDisplay = !!s.startupHistoryNeeded;
      var id = s.id;
      s.restoring = true; if (s.view) s.view.refresh();
      var attempt = beginRestore(s);
      restorePhase(attempt, 'metadata-read');
      var continuation;
      try { continuation = app().ResolveSessionContinuation ? app().ResolveSessionContinuation(id) : id; }
      catch (error) { finishRestore(attempt); throw error; }
      return s.restorePromise = Promise.resolve(continuation).then(function (head) {
        if (sessions[id] !== s) { displayReady(); return s; }
        if ((head && head !== id) || (!app().ReadChatDisplay && !app().SavedConversation)) { displayReady(); restorePhase(attempt, 'OpenSessionAt'); return openSession(id, false); }
        restorePhase(attempt, 'display-read');
        s.savedRead = Promise.resolve(readDisplay(s));
        return s.savedRead.then(function (saved) {
          /* A chat that is live in the engine has no replay to wait for: the
             saved copy says which log entry it holds, and the log supplies the
             turn in progress after it. A live chat without that number stays
             as it is. */
          var live = s.info.open && !!saved && !!saved.streamGen;
          if (sessions[id] !== s || s.loading) { displayReady(); return s; }
          if (s.info.historyLoading) { displayReady(); restorePhase(attempt, 'OpenSessionAt'); return reconnectChat(id, false); }
          if (s.info.open && !live) { displayReady(); return s; }
          if (!saved || !saved.available) { s.savedRead = null; displayReady(); if (!s.info.open) restorePhase(attempt, 'OpenSessionAt'); return s.info.open ? s : openSession(id, false); }
          s.historyWarning = saved.warning || ''; s.historyComplete = saved.complete !== false; s.historyRecoverable = saved.recoverable !== undefined ? !!saved.recoverable : s.historyComplete;
          s.savedCursor = saved.streamGen ? { gen: saved.streamGen, through: saved.streamThrough || 0 } : null;
          if (startupDisplay) s.startupDisplayPending = true;
          if (live) startLog(id, saved.streamGen, saved.streamThrough);
          restorePhase(attempt, 'draw');
          return drawSaved(s, saved.messages || []).then(function () {
            if (startupDisplay) {
              var catchUpTimer;
              if (live) restorePhase(attempt, 'catch-up');
              var caughtUp = live ? Promise.race([catchUpLog(id), new Promise(function (resolve) {
                catchUpTimer = setTimeout(function () {
                  if (app() && app().Log) {
                    Promise.resolve().then(function () { return app().Log('ui', 'warn', 'Startup chat catch-up wait expired'); }).catch(function () {});
                  }
                  resolve();
                }, 10000);
              })]).finally(function () { clearTimeout(catchUpTimer); }) : Promise.resolve();
              return caughtUp.then(function () {
                restorePhase(attempt, 'draw');
                return new Promise(function (resolve) { drawAll(s, resolve, true); });
              }).then(function () {
                s.startupDisplayPending = false;
                if (sessions[id] === s) presentHistory(s);
                displayReady();
                if (!live) connectBehind(s);
                return s;
              });
            }
            displayReady();
            if (live) { restorePhase(attempt, 'catch-up'); return catchUpLog(id).then(function () { return s; }); }
            connectBehind(s);
            return s;
          });
        });
      }).catch(function (error) {
        s.startupDisplayPending = false; displayReady();
        if (app().ReadChatDisplay && s.boundedDisplay !== null) { fail(error); return s; }
        if (sessions[id] === s) restorePhase(attempt, 'OpenSessionAt');
        return sessions[id] === s ? openSession(id, false) : s;
      }).finally(function () {
        displayReady();
        finishRestore(attempt);
        s.restoring = false; s.restorePromise = null; s.savedRead = null;
        if (sessions[id] === s && s.view) s.view.refresh();
      });
    }
    /* The chats restored with the layout reconnect one after another. One
       whose agent takes long to replay, or never replies, delays the next
       by BEHIND_PATIENCE at most, so a single chat cannot leave every other
       window waiting at the prompt to reconnect (28 October 2026); it goes
       on reconnecting while the next one starts. */
    var behindQueue = Promise.resolve(), BEHIND_PATIENCE = 60000;
    function connectBehind(s) {
      behindQueue = behindQueue.then(function () { return new Promise(function (r) { setTimeout(r, 250); }); }).then(function () {
        if (sessions[s.id] !== s || !s.saved || s.info.open || s.loading) return;
        return Promise.race([reconnectChat(s.id, false), new Promise(function (r) { setTimeout(r, BEHIND_PATIENCE); })]);
      }).catch(function () {});
    }
    /* reconnectChat is how a chat waiting at the prompt to reconnect, or a
       closed chat, is connected to its agent. Reconnect Now calls it with
       front, which brings the chat forward as choosing it does; the
       restored chats reconnecting by themselves, and a message on the bus
       that wakes a chat (chat:connect), call it without, which leaves the
       window where it is and keeps the saved copy in sight while the agent
       replays. A failure is reported in the chat's window above the prompt
       either way (sessionNote). */
    function reconnectChat(id, front) {
      if (front) return openSession(id);
      var s = S(id);
      // What the chat already shows stays in sight while the agent replays, and the replay takes its place.
      return openResolvedSession(id, false, true, !!(s.saved || (s.closedView ? s.closedView.model.rows().length : s.log.firstChild)));
    }
    function connect(m) {
      var s = S(m.sessionId);
      if (!s.info.cwd && m.cwd) s.info.cwd = m.cwd;
      if (m.provider) s.info.provider = m.provider;
      if (m.title) s.info.title = m.title;
      if (s.info.open || s.loading || s.savedBuild) return;
      if (m.deliveryAttempt) s.deliveryOpening = { origin: m.deliveryOrigin, attempt: m.deliveryAttempt };
      reconnectChat(s.id, false).then(function (r) {
        if (m.deliveryAttempt) return; // The durable waiting-delivery card owns this diagnostic.
        // A moved chat waits for the person's message, and its messages wait with it.
        if (r || sessions[s.id] !== s || chatWindowsFor(s.id).length || s.moved) return;
        var agent = providerName(sessionProvider(s));
        toast(agent + ' reported: ' + String(s.failed || 'the agent did not open it').replace(/^Error:\s*/, '') + ' The messages waiting for it keep waiting.', 'danger', { title: agent + ' could not open "' + title(s) + '".' });
      }).catch(function () {});
    }
    var reportedWindows = null;
    function reportChatWindows() {
      if (!app() || !app().ChatWindows) return;
      var ids = openChatIds();
      if (!ids) return;
      ids.sort();
      var now = JSON.stringify(ids);
      if (now === reportedWindows) return;
      reportedWindows = now;
      Promise.resolve(app().ChatWindows(ids)).catch(function () { reportedWindows = null; });
    }
    // The chat in front reconnects when its agent's live values are needed.
    function reconnectSaved() {
      var id = active(), s = id && sessions[id];
      if (s && s.recoveryReview) return;
      if (s && s.saved && !s.info.open && !s.loading) openSession(id).catch(function () {});
    }
    /* behind reconnects the chat without making it the current chat, for a
       chat another chat is about to ask. quiet keeps a saved copy in sight
       while the agent replays into a log of its own, which takes the saved
       copy's place when the replay ends; if the reconnect fails, the saved
       copy stays. */
    function openResolvedSession(id, reveal, behind, quiet, drawnFirst) {
      var s = S(id);
      if (app().ReadChatDisplay && s.closedView) s.startupHistoryNeeded = true;
      quiet = !!(quiet || s.closedView || s.retainedHistory);
      if (!behind) show(id);
      if (reveal !== false && !behind) showChat();
      if (app().FoundationChat) return restoreFoundation(s);
      if (s.savedBuild) return s.savedBuild.then(function () { return sessions[id] === s ? openResolvedSession(id, reveal, behind, quiet) : s; });
      if (s.loading) return s.loadingPromise || Promise.resolve(s);
      if (s.info.open && !s.info.historyLoading && !s.failedHistory) return Promise.resolve(s);
      var providerOpened = false; s.failedHistory = false;
      var fullHistory = !!s.loadFull;
      var kept = quiet && (s.saved || (s.closedView ? s.closedView.model.rows().length : s.log.firstChild))
        ? s.closedView ? { closedModel: s.closedView.model } : { log: s.log, rows: s.rows, trimmed: s.trimmed, workGroup: s.workGroup, current: s.current, lastYou: s.lastYou } : null;
      s.historyKept = kept;
      if (s.closedView) {
        var state = s.closedView.model.snapshot();
        s.closedView.keptModel = kept && kept.closedModel;
        state.rows = []; state.current = null; state.group = null; state.groups = {}; state.retiredItems = []; state.omitted = 0; state.loading = true;
        s.closedView.model = window.dinahChatViewModel.create(state);
      } else if (kept) s.log = kept.log.cloneNode(false);
      s.keptLog = kept && kept.log;
      s.quiet = !!kept;
      s.saved = false;
      resetMessageItems(s); if (s.log) s.log.innerHTML = ''; s.rows = {}; s.current = null; s.trimmed = 0; s.arriving = {}; s.arrivingMore = 0; s.arrivingMoreLi = null;
      s.settling = true;
      s.loading = true; s.replayed = 0; s.failed = ''; s.failedAdvice = ''; s.unoffered = null; s.notFound = null; s.timedOut = false;
      if (s.view) s.view.drawLoadingChip(); // the window's title bar says it is loading
      // The commands that read the chat's loading, such as the provider menu,
      // are drawn again now, also when the saved copy stays on screen and the
      // lines below are skipped (docs/backlog/reconnect-provider-command-audit.md).
      if (s.view && s.view.menuStates) s.view.menuStates();
      s.info.resumed = false; // omitted from an opening that replayed, so a stale true would stay
      if (s.log) s.log.hidden = true;
      if (!kept) {
        replayProgress(s);
        sessionNote();
        stateLine();
      }
      var continuation = null;
      function parentHistory() {
        if (!continuation) continuation = Promise.resolve().then(function () { return app().SessionContinuation ? app().SessionContinuation(id) : null; });
        return continuation;
      }
      function savedFacts(saved) {
        s.historyWarning = saved.warning || '';
        s.historyComplete = saved.complete !== false;
        s.historyRecoverable = saved.recoverable !== undefined ? !!saved.recoverable : s.historyComplete;
      }
      // This copy is display evidence only. Opening the provider never waits
      // for its JSON response or its bounded local rendering.
      var display = kept ? Promise.resolve() : Promise.resolve().then(function () {
        return s.savedRead || (app().ReadChatDisplay || app().SavedConversation ? readDisplay(s) : null);
      }).then(function (saved) {
        if (sessions[id] !== s || !s.loading) return;
        if (saved && saved.available) return saved;
        return parentHistory().then(function (v) {
          return v && v.history && v.history.length ? { available: true, complete: false,
            warning: 'Only earlier conversation history is available while this chat opens.', messages: v.history } : null;
        });
      }).then(function (saved) {
        if (!saved || sessions[id] !== s || !s.loading) return;
        savedFacts(saved);
        return drawSavedCopy(s, saved).then(function (copy) {
          if (sessions[id] !== s || !s.loading) return;
          if (s.closedView && copy.closedModel) {
            kept = { closedModel: copy.closedModel };
            s.historyKept = kept;
            s.closedView.keptModel = copy.closedModel; s.quiet = true; s.historyAvailable = true;
            return;
          }
          kept = { log: copy.log, rows: copy.rows, trimmed: copy.trimmed };
          s.historyKept = kept;
          s.keptLog = copy.log; s.quiet = true; s.historyAvailable = true;
          s.log.remove(); // Only the saved display is attached while replay builds separately.
          presentHistory(copy);
          if (s.view) { s.view.refresh(); s.view.sessionNote(); }
        });
      }).catch(function (error) {
        if (sessions[id] === s) { s.historyWarning = 'The saved copy could not be read. ' + String(error); if (s.view) s.view.sessionNote(); }
      });
      s.displayBuild = display;
      // A failed open can come with one sentence of advice from the chat's provider, which the note
      // shows below the error (sessionNote).
      var advice = '';
      function outcome(o) { advice = (o && o.error && o.advice) || ''; }
      return s.loadingPromise = Promise.resolve().then(function () {
        if (sessions[id] !== s) return null;
        var delivery = s.deliveryOpening; s.deliveryOpening = null;
        if (delivery && app().OpenWaitingSession) return chatOpen('OpenWaitingSession', [delivery.origin, delivery.attempt], outcome);
        // Open With… reopens the chat with the value the person chose in
        // place of its saved one (option_substitutions.go).
        var openWith = s.openWith; s.openWith = null;
        // The engine holds a message sent to the chat from here until its history is loaded (s.holding).
        s.holding = true;
        if (openWith) return chatOpen('OpenSessionWith', [s.info.cwd || workspace(), id, openWith.option, openWith.value, openWith.always], outcome);
        // Load Full History: the agent replays the whole conversation, as a chat closed and opened again.
        // A choice the agent takes only when a session is made closes and opens the chat in the same way,
        // with that choice (reopenWith).
        if (s.loadFull) {
          s.loadFull = false;
          var again = s.reopenWith; s.reopenWith = null;
          return again ? chatOpen('ReopenSessionWith', [s.info.cwd || workspace(), id, again.option, again.value], outcome) : chatOpen('LoadFullHistory', [s.info.cwd || workspace(), id], outcome);
        }
        return chatOpen('OpenSessionAt', [s.info.cwd || workspace(), id], outcome);
      }).then(async function (info) {
        s.holding = false;
        await drainAgentEvents();
        if (sessions[id] !== s) return null;
        // The engine opens the newest continuation of a chat that was continued and returns that chat's
        // information, with another id than the one asked for. Its window takes that id, which the layout
        // then saves, so that the next start asks for it directly.
        if (info && info.sessionId && info.sessionId !== id) return handOver(s, info);
        providerOpened = true;
        s.openingNotes = (info && info.notes) || [];
        applySessionInfo(s, info);
        if (adapter.openedProvider) adapter.openedProvider(info);
        rememberCatalog(s);
        if (s.view) s.view.loadSkills();
        drawAgentState();
        await display;
        // Ordinary window openings use the saved copy's checkpoint for a new
        // or existing session. Only Load Full History deliberately draws a replay.
        s.checkpointDraw = !!(info && !fullHistory && (info.streamGen || info.resumed));
        if (s.checkpointDraw) await drawSnapshot(s, info, kept, parentHistory);
        else await prependParent(s, parentHistory);
        return s;
      }).catch(async function (err) {
        s.holding = false;
        await drainAgentEvents();
        if (sessions[id] !== s) return null;
        await display;
        s.failed = String(err); s.failedHistory = providerOpened; s.failedAdvice = providerOpened ? '' : advice;
        // A refusal for a saved value the agent no longer offers lists the
        // values it offers instead, for Open With… (sessionNote).
        var detail = err && err.detail;
        s.unoffered = detail && detail.kind === 'unoffered-option' && (detail.offered || []).length ? detail : null;
        // The provider refused to resume this session as not found, or its
        // first turn failed before the session was confirmed for reopening
        // (docs/plans/recurring-chat-faults.md). The engine records either
        // and never resumes it, so the note offers no Try Again (sessionNote).
        s.notFound = detail && (detail.kind === 'session-not-found' || detail.kind === 'session-unverified') ? detail : null;
        // The agent did not answer the load within the engine's limit, so nothing was reported by it (sessionNote).
        s.timedOut = !!(detail && detail.kind === 'open-timeout');
        /* A chat moved here from another computer is never opened by its
           provider (moved_chats.go). It shows its saved history, which ends
           with the line saying it moved, and its next message continues it
           (ensureSession). That is no failure, unless its provider is not on
           this computer, when the note offers Continue from Saved History. */
        s.moved = detail && detail.kind === 'moved-chat' ? detail : null;
        if (s.moved && !s.moved.providerMissing) s.failed = '';
        if (!kept && (app().ReadChatDisplay || app().SavedConversation)) {
          try {
            var saved = await readDisplay(s);
            if (sessions[id] === s && saved && saved.available) {
              s.loading = false;
              s.historyWarning = saved.warning || ''; s.historyComplete = saved.complete !== false; s.historyRecoverable = saved.recoverable !== undefined ? !!saved.recoverable : s.historyComplete;
              resetMessageItems(s); if (s.log) s.log.replaceChildren(); s.rows = {}; s.current = null;
              await drawSaved(s, saved.messages || []);
            }
          } catch (_) { /* Preserve the provider error when the local copy is unavailable. */ }
        }
        return null;
      }).then(function (r) {
        if (sessions[id] !== s) return null;
        s.loading = false; s.quiet = false; s.displayBuild = null;
        if (kept && !r) {
          if (s.closedView && kept.closedModel) {
            s.closedView.model = kept.closedModel; s.closedView.keptModel = null; s.historyKept = null; s.saved = true; s.settling = false;
            s.closedView.model.event('history-end');
            return r;
          }
          // The reconnect failed: the saved copy stays, as it was.
          s.log = kept.log; s.keptLog = null; s.rows = kept.rows; s.trimmed = kept.trimmed; s.current = null; s.saved = true; s.settling = false;
          s.historyKept = null;
          sessionNote();
          if (s.view) { s.view.drawLoadingChip(); s.view.stateLine(); s.view.sessionNote(); }
          return r;
        }
        // A line the opening returned, such as a stored substitution it made,
        // follows the chat's history.
        if (r) (s.openingNotes || []).forEach(function (text) { openingNote(s, text); });
        s.openingNotes = null;
        var checkpointDraw = r && s.checkpointDraw; s.checkpointDraw = false;
        if (!checkpointDraw) {
          stampReplay(s);
          drawAll(s, function () {
            if (sessions[id] !== s) return;
            presentHistory(s, kept);
          });
        } else catchUpLog(id);
        sessionNote();
        // The chat's own window says it is open now, in front or not.
        if (s.view) { s.view.drawLoadingChip(); s.view.stateLine(); s.view.sessionNote(); s.view.recoverSteering(); }
        return r;
      });
    }

    function handOver(s, info) {
      var head = S(info.sessionId), oldKey = chatKey(s.id, s.info.cwd || workspace());
      if (!head.info.cwd && info.cwd) head.info.cwd = info.cwd;
      applySessionInfo(head, info);
      if (adapter.openedProvider) adapter.openedProvider(info);
      rememberCatalog(head);
      drawAgentState();
      if (isWindowOpen(oldKey)) {
        // The window follows the continuation in place (chat-applet.js, follow).
        if (s.view && s.view.follow) s.view.follow(head);
        else {
          window.dinahWorkbench.open({ kind: 'chat-session', workspace: head.info.cwd || workspace(), path: head.id });
          closeWindow(oldKey);
        }
      }
      return s;
    }
    function adoptCopy(s, copy) {
      if (s.closedView && copy.closedModel) {
        var retained = s.closedView, next = copy.closedModel.snapshot();
        var unreported = new Set(retained.unreportedSteers || []);
        var referenced = new Set(Object.values(retained.steerRows || {}));
        var remap = new Map();
        retained.model.rows().forEach(function (row) {
          if (!unreported.has(row.id) && !referenced.has(row.id) && !['pending', 'queued', 'failed', 'rejected'].includes(row.steerState)) return;
          var replacement = row.steerId && next.rows.find(function (entry) { return entry.steerId === row.steerId; });
          if (!replacement) { replacement = Object.assign({}, row, { id: 'row-' + (++next.serial) }); next.rows.push(replacement); }
          else { if (row.submissionId) replacement.submissionId = row.submissionId; if (row.restorePayload) replacement.restorePayload = row.restorePayload; }
          if (replacement.role === 'you') next.lastYou = replacement.id;
          remap.set(row.id, replacement.id);
        });
        copy.closedModel = window.dinahChatViewModel.create(next);
        var liveRows = new Set(copy.closedModel.rows().map(function (row) { return row.id; }));
        retained.steerRows = Object.fromEntries(Object.entries(retained.steerRows || {}).map(function (entry) { return [entry[0], remap.get(entry[1])]; }).filter(function (entry) { return liveRows.has(entry[1]); }));
        retained.unreportedSteers = Array.from(unreported).map(function (id) { return remap.get(id); }).filter(function (id) { return liveRows.has(id); });
        retained.model = copy.closedModel; retained.keptModel = null; s.current = null; s.historyAvailable = true; s.saved = false; return;
      }
      // An unconfirmed or refused submission has no stored prompt row yet.
      // Retain its local receipt until normal row retention retires it.
      var local = new Set((s.unreportedSteers || []).concat(Object.values(s.steerRows || {})).map(function (message) { return message.li; }));
      if (s.log) s.log.querySelectorAll('.activity-row[data-steer-id]').forEach(function (row) { if (['pending', 'queued', 'failed', 'rejected'].includes(row.dataset.steer)) local.add(row); });
      var replacements = new Map();
      local.forEach(function (row) {
        var replacement = row.dataset.steerId && copy.log.querySelector('[data-steer-id="' + CSS.escape(row.dataset.steerId) + '"]');
        if (!replacement) { copy.log.appendChild(row); replacement = row; }
        if (row.dataset.steerSubmission) replacement.dataset.steerSubmission = row.dataset.steerSubmission;
        if (replacement !== row && row._msg && replacement._msg) replacement._msg.restorePayload = row._msg.restorePayload;
        if (row._msg && replacement._msg) replacements.set(row._msg, replacement._msg);
        if (replacement._msg && replacement._msg.kind === 'you') copy.lastYou = replacement._msg;
      });
      s.steerRows = Object.fromEntries(Object.entries(s.steerRows || {}).map(function (entry) { return [entry[0], replacements.get(entry[1]) || entry[1]]; }));
      s.unreportedSteers = (s.unreportedSteers || []).map(function (message) { return replacements.get(message) || message; });
      // Capture at admission, since the person can toggle a card while the
      // replacement is being read or rendered. Keep only state for this swap.
      var expanded = new Map();
      function visit(owner, apply) {
        var groups = new Set(owner.log.querySelectorAll('.work-group'));
        if (owner.workGroup) groups.add(owner.workGroup);
        function card(key, element, tool) {
          var details = tool && element && element.querySelector(':scope > details');
          if (details) {
            if (!apply) expanded.set('details:' + key, details.open);
            else if (expanded.has('details:' + key)) details.open = expanded.get('details:' + key);
          }
          var toggle = element && element.querySelector('.card-toggle');
          if (!toggle) return;
          if (!apply) expanded.set(key, toggle.getAttribute('aria-expanded') === 'true');
          else if (expanded.has(key) && window.pudlDisclose) window.pudlDisclose.set(toggle.closest('.card'), expanded.get(key));
        }
        groups.forEach(function (g) { if (g._foundationGroupKey) card('group:' + g._foundationGroupKey, g, false); });
        Object.keys(owner.rows || {}).forEach(function (id) { card('tool:' + id, owner.rows[id].li, true); });
      }
      visit(s, false); visit(copy, true);
      if (adapter.reconcileDisplay) adapter.reconcileDisplay(s, copy);
      s.log = copy.log; s.rows = copy.rows; s.trimmed = copy.trimmed;
      s.workGroup = copy.workGroup; s.lastYou = copy.lastYou;
      s.current = null; s.historyAvailable = true; s.saved = false;
    }
    async function prependParent(s, read) {
      var view = await read(), history = view && view.history || [];
      if (!history.length || sessions[s.id] !== s) return;
      // The saved display window and its omitted-entry marker are shared with
      // the fallback. Show Saved Chat History exports the full saved sequence.
      var copy = await drawSavedCopy(s, { messages: history });
      if (sessions[s.id] !== s) return;
      if (s.closedView && copy.closedModel) {
        var before = copy.closedModel.snapshot(), after = s.closedView.model.snapshot(), serial = after.serial;
        var groups = new Map();
        before.rows.forEach(function (row) {
          row.id = 'row-' + (++serial); row.itemKey = null;
          if (row.type === 'tool') row.toolCallId = 'parent-' + row.id;
          if (row.group) {
            if (!groups.has(row.group)) { var next = 'parent-group-' + (++serial); groups.set(row.group, next); after.groups[next] = before.groups[row.group]; }
            row.group = groups.get(row.group);
          }
        });
        after.rows = before.rows.concat(after.rows); after.omitted += before.omitted; after.serial = serial;
        s.closedView.model = window.dinahChatViewModel.create(after);
        return;
      }
      var nodes = Array.from(copy.log.children).filter(function (li) { return !li.classList.contains('trimmed-row'); });
      var fragment = document.createDocumentFragment();
      nodes.forEach(function (li) { fragment.appendChild(li); });
      s.log.insertBefore(fragment, s.log.firstChild);
      copy.log = s.log;
      s.trimmed = (s.trimmed || 0) + (copy.trimmed || 0);
      if (s.view) { s.view.trimLog(s); s.view.trimMarker(s); }
    }
    async function drawSnapshot(s, info, kept, readParent) {
      // An opening can create a new generation. Only a fresh copy may establish
      // the journal position, even when an older saved display is already visible.
      var saved = await Promise.resolve(app().ReadChatDisplay || app().SavedConversation ? readDisplay(s) : null);
      if (sessions[s.id] !== s) return;
      var through = saved && saved.streamThrough === undefined ? 0 : saved && saved.streamThrough;
      var current = s.info.streamGen || info.streamGen;
      var valid = saved && saved.available && current && saved.streamGen === current && Number.isSafeInteger(through) && through >= 0;
      if (valid) {
        startLog(s.id, current, through);
        var copy = await drawSavedCopy(s, saved);
        if (sessions[s.id] !== s) return;
        // The generation may have changed while the copy was being rendered.
        if ((s.info.streamGen || info.streamGen) !== current) return drawSnapshot(s, s.info, kept, readParent);
        s.savedCursor = { gen: current, through: through };
        s.historyWarning = saved.warning || ''; s.historyComplete = saved.complete !== false;
        s.historyRecoverable = saved.recoverable !== undefined ? !!saved.recoverable : s.historyComplete;
        adoptCopy(s, copy);
        s.loading = false;
        presentHistory(s, kept);
        return;
      }
      // A pre-open copy without a matching checkpoint cannot skip journal
      // entries. Rebuild the current generation from zero behind that display.
      if (current) {
        if (s.closedView) { var state = s.closedView.model.snapshot(); state.rows = []; state.current = null; state.group = null; state.omitted = 0; s.closedView.model = window.dinahChatViewModel.create(state); }
        else s.log = s.log.cloneNode(false);
        s.rows = {}; s.current = null; s.trimmed = 0;
        startLog(s.id, current, 0);
        await catchUpLog(s.id);
        if (sessions[s.id] !== s) return;
        if ((s.info.streamGen || info.streamGen) !== current) return drawSnapshot(s, s.info, kept, readParent);
        if (!(s.closedView ? s.closedView.model.rows().length : s.log.children.length) && saved && saved.available) throw new Error('The current journal checkpoint could not be verified. The saved copy remains available.');
      }
      await prependParent(s, readParent);
      if (sessions[s.id] !== s) return;
      if ((s.info.streamGen || info.streamGen) !== current) return drawSnapshot(s, s.info, kept, readParent);
      s.checkpointDraw = false;
    }
    /* Load Full History asks the agent for the whole conversation, which makes the chat a closed and
       reopened one: the page clears what it drew and draws the replay as it arrives. */
    function loadFullHistory(id) {
      var s = S(id);
      if (!s.info.open || s.loading || s.working) return Promise.resolve(s);
      // What is drawn stays in sight while the agent replays, and the replay takes its place when it ends.
      s.loadFull = true; s.info.open = false; s.info.resumed = false; s.saved = true;
      return openResolvedSession(id, false, false, true, true);
    }

    /* A choice an agent takes only when a session is made cannot be given to a chat that is open, so the
       chat is closed and opened again with it, as Load Full History closes and opens one. The host says
       which choices these are (SessionOptionNeedsReopen): today, a model that rejects the request for
       thinking summaries a chat made when it was opened. */
    function reopenWith(id, option, value) {
      var s = S(id);
      if (!s.info.open || s.loading || s.working) return Promise.reject('Wait for this chat to finish its turn, then make the choice again. The chat has to be opened again for it.');
      if (app().FoundationChat) return restoreFoundation(s, { option: option, value: value });
      s.loadFull = true; s.reopenWith = { option: option, value: value }; s.info.open = false; s.info.resumed = false; s.saved = true;
      return openResolvedSession(id, false, false, true, true);
    }
    /* Sets a chat's option, opening the chat again where the choice needs it, and gives the chat's
       options as they are afterwards. */
    function setOption(id, option, value) {
      var needs = app().SessionOptionNeedsReopen ? app().SessionOptionNeedsReopen(id, option, value) : false;
      return Promise.resolve(needs).then(function (again) {
        if (!again) return app().SetSessionOption(id, option, value);
        return reopenWith(id, option, value).then(function (opened) { return opened && opened.options; });
      });
    }

    function newSession() {
      if (!workspace()) { noWorkspaceYet(); return Promise.reject('no workspace'); }
      return app().NewSessionAt(workspace()).then(function (info) {
        var s = S(info.sessionId);
        applySessionInfo(s, info);
        show(s.id);
        return showChat().then(function () { return s; });
      }).catch(function (err) { fail(err); throw err; });
    }


    function refreshDisplay(s, latest) {
      if (s.boundedRefresh) { s.refreshAgain = true; return s.boundedRefresh; }
      return s.boundedRefresh = (async function () {
        var saved = await window.dinahChatHistoryPages.read(app(), s, true);
        if (sessions[s.id] !== s || !saved || !saved.available) return;
        // Keep the visible transcript while derived history is catching up.
        // Its live event head cannot establish coverage of missing rows.
        if (saved.complete === false) return;
        function reading() {
          if (!s.closedView && s.view && !s.view.historyPosition().following) {
            if (s.boundedDisplay) s.boundedDisplay.tailMissing = true;
            if (s.view.historyTailMissing) s.view.historyTailMissing();
            return true;
          }
          return false;
        }
        if (reading()) return;
        var gen = saved.streamGen, paused = false;
        try {
          var copy = await drawSavedCopy(s, saved, true);
          if (sessions[s.id] !== s) return;
          if (reading()) return;
          if (gen && s.info.streamGen && s.info.streamGen !== gen) throw new Error('The chat changed while its history was loading.');
          // Rendering yields between batches. Check at admission so output
          // received during either the read or the draw keeps its place.
          var position = adapter.logPosition && adapter.logPosition(s.id);
          if (gen && position && (position.gen !== gen || position.last > (saved.streamThrough || 0))) return;
          paused = gen && startLog(s.id, gen, saved.streamThrough || 0);
          var kept = { log: s.log };
          window.dinahChatHistoryPages.admit(s, saved);
          adoptCopy(s, copy); presentHistory(s, kept);
          if (s.view && saved.work) s.view.restoreFoundationWork(s, saved.work);
          if (s.view) s.view.trimLog(s);
        } finally { if (paused) await catchUpLog(s.id); }
      })().finally(function () {
        s.boundedRefresh = null;
        if (s.refreshAgain) {
          s.refreshAgain = false;
          if (!s.closedView && s.view && !s.view.historyPosition().following) {
            if (s.boundedDisplay) s.boundedDisplay.tailMissing = true;
            if (s.view.historyTailMissing) s.view.historyTailMissing();
          } else refreshDisplay(s, latest).catch(fail);
        }
      });
    }
    return { refreshDisplay, openSession, openSavedRecovery, restoreChat, reconnectChat, connect, reportChatWindows,
      reconnectSaved, openResolvedSession, newSession, loadFullHistory, setOption };
  }

  window.dinahSessionLifecycle = { create };
}());
