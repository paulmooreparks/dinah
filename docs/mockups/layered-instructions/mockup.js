/* Standing instructions mockup. The team, its chats and every instruction
   are invented; nothing leaves the page. */
(function () {
  'use strict';

  function fresh() {
    return {
      every: 'Answer in British English. Keep replies short.',
      team: 'Post results in the team group.\nAsk the lead before changing a file another chat is working on.'
    };
  }
  var saved = fresh();
  var $ = function (id) { return document.getElementById(id); };
  var every = $('set-every-chat-text'), teamText = $('mock-team-text');
  var dialog = $('mock-dialog'), backdrop = $('mock-backdrop'), save = $('mock-save');

  function shown(text) { return text ? text.replace(/\n/g, ' / ') : 'None'; }
  function drawSaved() {
    $('mock-saved-every').textContent = shown(saved.every);
    $('mock-saved-team').textContent = shown(saved.team);
  }

  /* Settings › Chat saves a field when the person leaves it, as Your Name
     does (settings-applet.js, set-person-name): the change event, with the
     text trimmed. There is no Save button on the tab. */
  every.addEventListener('change', function () {
    saved.every = every.value.trim();
    drawSaved();
  });

  /* Team Instructions… opens a dialog as Team Allowances… does
     (teams.js, editBudget), with Cancel and Save. Save is on only while the
     text differs from what is saved. */
  function dirty() { return teamText.value.trim() !== saved.team; }
  function drawSave() { save.disabled = !dirty(); }
  function openDialog() {
    teamText.value = saved.team;
    drawSave();
    backdrop.hidden = false;
    dialog.show();
    teamText.focus();
    teamText.setSelectionRange(teamText.value.length, teamText.value.length);
  }
  function closeDialog() {
    if (!dialog.open) return;
    dialog.close();
    backdrop.hidden = true;
    $('mock-team-instructions').focus({ preventScroll: true });
  }
  $('mock-team-instructions').addEventListener('click', openDialog);
  teamText.addEventListener('input', drawSave);
  $('mock-cancel').addEventListener('click', closeDialog);
  dialog.addEventListener('keydown', function (e) { if (e.key === 'Escape') { e.preventDefault(); closeDialog(); } });
  $('mock-dialog-form').addEventListener('submit', function (e) {
    e.preventDefault();
    if (!dirty()) return;
    saved.team = teamText.value.trim();
    drawSaved();
    closeDialog();
  });

  /* The review bar. */
  function sizeAll(size) { document.querySelectorAll('.mock-window').forEach(function (w) { w.dataset.size = size; }); }
  $('mock-which').addEventListener('change', function (e) {
    if (e.target.value !== 'team') closeDialog();
    document.querySelectorAll('.mock-window').forEach(function (w) { w.hidden = w.dataset.window !== e.target.value; });
  });
  $('mock-size').addEventListener('change', function (e) { sizeAll(e.target.value); });
  $('mock-theme').addEventListener('click', function (e) {
    var dark = document.documentElement.dataset.theme !== 'dark';
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    e.target.textContent = dark ? 'Light' : 'Dark';
  });
  $('mock-reset').addEventListener('click', function () {
    closeDialog();
    saved = fresh();
    every.value = saved.every;
    teamText.value = saved.team;
    drawSaved();
  });

  sizeAll($('mock-size').value);
  every.value = saved.every;
  drawSaved();
})();
