(function () {
  'use strict';
  /* Restart to Update (update.go). When a newer build is installed, the
     tray shows Update, and its menu and the Dinah menu restart into it:
     either once the running turns end, holding new ones meanwhile, or at
     once, after a question, ending the turns still running. */
  const app = window.dinahHelpers.app;
  function host() { return window.dinahHost; }
  var state = { ready: false, pending: false, working: 0, writing: 0, pausing: false, blockers: [] };

  function turns(n) { return n === 1 ? '1 chat is' : n + ' chats are'; }
  function writes(n) { return n === 1 ? 'the document being written is' : 'the ' + n + ' documents being written are'; }
  function draw() {
    var item = document.getElementById('status-update');
    if (!item) return;
    item.hidden = !state.ready && !state.pending;
    var name = window.dinahProduct.name;
    var note = state.pending ? name + ' restarts when the running turns end' + (state.writing ? ' and ' + writes(state.writing) + ' saved or published' : '') + '. ' + turns(state.working) + ' still working; new messages wait until after the restart, and so does saving or publishing a document.'
      : 'A newer build of ' + name + ' is installed. Restarting reopens your chats, and their messages wait for them.';
    /* A waiting restart says which chats it waits for, so that one that
       does not stop is seen by its name. */
    var waiting = (state.blockers || []);
    if (state.pending && state.pausing) note = name + ' asked the working chats to pause, and restarts when they have. They are told to carry on after the restart.' + (state.writing ? ' ' + writes(state.writing).replace(/^t/, 'T') + ' saved or published first.' : '');
    if (state.pending && waiting.length) note += ' Still working: ' + waiting.slice(0, 6).join(', ') + (waiting.length > 6 ? ' and ' + (waiting.length - 6) + ' more' : '') + '.';
    var label = state.pending ? name + ' restarts when the running turns end' : 'A newer build of ' + name + ' is installed';
    item.setAttribute('aria-label', label); item.title = label;
    item.querySelector('.status-words').textContent = state.pending ? 'Restarting' : 'Update';
    document.getElementById('update-note').textContent = note;
    document.getElementById('update-restart').hidden = state.pending;
    document.getElementById('update-pause').hidden = state.pending && state.pausing;
    document.getElementById('update-cancel').hidden = !state.pending;
    window.dinahCommands.changed();
  }
  /* When a newer build arrives, a toast says so and leaves on the ordinary
     toast timer, and Notifications keeps the lasting card (Paul, 7 December
     2026). A toast with an action would stay in the corner until dismissed
     (PUDL 0.90.0), so the toast has none. The card's first step is Pause
     Chats and Restart, which lets the working chats stop and carry on after
     the restart, and its second is Restart Now, which asks first and ends
     any turn still running. Both go when the newer build is no longer
     waiting. */
  var toast = null;
  function announce(was) {
    var notices = host().notices, name = window.dinahProduct.name;
    if (state.ready && !was) {
      var words = 'A newer build of ' + name + ' is installed. Notifications has the ways to restart into it.';
      if (window.pudlToast) toast = window.pudlToast(words);
      if (notices) notices.add({ id: 'dinah-update', type: 'info', glyph: 'reload', title: 'A newer build of ' + name + ' is installed.', description: 'A newer build of ' + name + ' is installed.',
        body: 'Pause Chats and Restart asks the working chats to pause, restarts ' + name + ' into the new build when they have, and tells them to carry on afterwards. Restart Now restarts at once and ends any turn still running. Your chats reopen either way.',
        actions: [{ label: 'Pause Chats and Restart', primary: true, run: function () { return pause(); } }, { label: 'Restart Now…', run: function () { return restart(true); } }], dismissible: true, announced: true, className: 'dinah-update' });
    } else if (!state.ready && was) {
      if (toast && toast.isConnected) { var close = toast.querySelector('.toast-close'); if (close) close.click(); }
      toast = null;
      if (notices) notices.remove('dinah-update');
    }
  }
  // A reread of the state is applied unless an event has already given a newer one (state-order.js).
  function read(s) { if (window.dinahStateOrder.accept('update:state', '', s, true)) set(s); }
  /* Chats asked to pause that are still working after two minutes are put
     to the person as a card that stays: who they are, and the choice to
     restart anyway or to cancel. It goes when the restart no longer waits
     for them. */
  function overdue() {
    var notices = host().notices; if (!notices) return;
    var waiting = state.blockers || [], name = window.dinahProduct.name;
    if (!(state.pending && state.overdue && waiting.length)) { notices.remove('dinah-pause-overdue'); return; }
    var who = waiting.slice(0, 8).join(', ') + (waiting.length > 8 ? ' and ' + (waiting.length - 8) + ' more' : '');
    notices.add({ id: 'dinah-pause-overdue', type: 'warning', glyph: 'pause', title: (waiting.length === 1 ? '1 chat has' : waiting.length + ' chats have') + ' not paused for the restart.',
      description: 'Still working: ' + who + '.',
      body: 'Still working: ' + who + '. ' + name + ' keeps waiting for them. Restart Now ends their turns unfinished, and they are told after the restart that their turn was cut short. Cancel the Restart lets every chat carry on.',
      actions: [{ label: 'Restart Now…', run: function () { return restart(true); } }, { label: 'Cancel the Restart', primary: true, run: function () { return Promise.resolve(app().CancelRestart()); } }],
      dismissible: true, announced: true, className: 'dinah-update' });
  }
  function set(s) { var was = state.ready; state = s || state; if (!state.blockers) state.blockers = []; draw(); announce(was); overdue(); }

  function restart(now) {
    if (!now) return Promise.resolve(app().RestartToUpdate(false)).catch(host().fail);
    /* The count the question gives is read now: the page's copy is only as new as the last time
       the engine sent it, and chats may have finished since (the engine sends it when the update
       arrives and while a restart waits). A failed read leaves the copy the page has. */
    var fresh = app().UpdateState ? Promise.resolve(app().UpdateState()).then(read).catch(function () {}) : Promise.resolve();
    return fresh.then(function () {
      var words = state.working ? turns(state.working) + ' still working, and ' + (state.working === 1 ? 'its turn ends' : 'their turns end') + ' unfinished.' : 'No chat is working.';
      if (state.writing) words += ' ' + (state.writing === 1 ? 'A document is' : state.writing + ' documents are') + ' being saved or published, and whether that reaches its source will not be known.';
      return host().ask('Restart Now?', words + ' The chats reopen after the restart.', 'Restart Now', state.working > 0 || state.writing > 0);
    }).then(function (yes) {
      if (yes) return app().RestartToUpdate(true);
    }).catch(host().fail);
  }

  function pause() { return Promise.resolve(app().PauseAndRestart()).catch(host().fail); }
  /* The restart commands belong to the program as a whole, so they are
     buttons in the launcher's header, which opens from the product's name
     at the start of the bar (docs/design/menus.md, rule 15). They were
     registered for a Dinah menu the bar no longer draws, and Paul could not
     find them (7 December 2026). */
  window.dinahCommands.register({ id: 'pause-and-restart', menu: 'launcher', mnemonic: 'P', glyph: 'pause', label: 'Pause Chats and Restart',
    visible: function () { return !(state.pending && state.pausing); }, run: pause });
  window.dinahCommands.register({ id: 'restart-to-update', menu: 'launcher', mnemonic: 'U', glyph: 'reload', label: function () { return state.pending ? 'Cancel the Restart' : 'Restart When Chats Finish'; },
    visible: function () { return state.ready || state.pending; },
    run: function () { return state.pending ? Promise.resolve(app().CancelRestart()) : restart(false); } });
  /* Restart Now as a PUDL command for the page, which the toast's action
     runs. Its label ends in an ellipsis because it asks first; PUDL drops
     the ellipsis on the toast's button. */
  if (window.pudlCommands) window.pudlCommands.register(document.body, function () {
    return [{ id: 'restart-now', label: 'Restart Now…', glyph: 'reload', hidden: function () { return !state.ready && !state.pending; }, run: function () { return restart(true); } }];
  });

  document.addEventListener('DOMContentLoaded', function () {
    document.getElementById('update-restart').addEventListener('click', function () { restart(false); });
    document.getElementById('update-pause').addEventListener('click', function () { pause(); });
    document.getElementById('update-now').addEventListener('click', function () { restart(true); });
    document.getElementById('update-cancel').addEventListener('click', function () { Promise.resolve(app().CancelRestart()).catch(host().fail); });
    host().on('update:state', set);
    host().onResync(function () { return app() && app().UpdateState ? Promise.resolve(app().UpdateState()).then(read) : null; });
    if (app() && app().UpdateState) Promise.resolve(app().UpdateState()).then(read).catch(function () {});
  });
  window.dinahUpdate = { state: function () { return Object.assign({}, state); } };
})();
