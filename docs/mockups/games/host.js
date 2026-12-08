/* What Dinah draws around every game's window, shared by the Hold 'Em and
   Spades mockups so a change to one is a change to both: the launcher, a
   table window's Table menu, the toast the first time an extension asks a
   model, the placing of a line of talk, and the mockup's review bar. Load
   it before a game's own script. */
(function () {
  'use strict';
  function $(id) { return document.getElementById(id); }
  function esc(s) { return String(s == null ? '' : s).replace(/[&<>"]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; }); }
  function glyph(n) { return '<span class="glyph" style="--glyph: var(--glyph-' + n + ')" aria-hidden="true"></span>'; }

  /* The launcher, as Dinah's lists it: a category list and its entries.
     Each game is an extension of its own, found under Games. */
  var PAGES = { 'Hold \'Em': 'index.html', 'Spades': 'spades.html', 'Bridge': 'bridge.html' };
  var LAUNCH = [
    ['documents', 'Diagrams', 'branch'], ['documents', 'Docs', 'document'], ['documents', 'Editor', 'file'], ['documents', 'Files', 'folder'], ['documents', 'Slides', 'image'],
    ['chats', 'Org Chart', 'branch'], ['terminals', 'Terminal', 'terminal'], ['tools', 'Git', 'commit'],
    ['games', 'Hold \'Em', 'diamond'], ['games', 'Spades', 'diamond'], ['games', 'Bridge', 'diamond'], ['settings', 'Settings', 'gear']
  ];
  var CATS = [['', 'All'], ['documents', 'Documents'], ['chats', 'Chats'], ['terminals', 'Terminals'], ['tools', 'Tools'], ['games', 'Games'], ['settings', 'Settings']];
  var launchCat = 'games';
  function drawLauncher() {
    var find = $('gm-launcher-find').value.trim().toLowerCase();
    $('gm-launcher-cats').innerHTML = CATS.map(function (c) {
      var n = LAUNCH.filter(function (e) { return !c[0] || e[0] === c[0]; }).length;
      return '<li class="md-row"><button type="button" class="start-category" data-cat="' + c[0] + '" aria-current="' + (c[0] === launchCat) + '"><span>' + c[1] + '</span><span class="gm-tab-count">' + n + '</span></button></li>';
    }).join('');
    $('gm-launcher-items').innerHTML = LAUNCH.filter(function (e) { return (!launchCat || e[0] === launchCat) && (!find || e[1].toLowerCase().indexOf(find) >= 0); })
      .sort(function (a, b) { return a[1].localeCompare(b[1]); }).map(function (e) {
        return '<li class="md-row"><button type="button" class="menu-action md-item start-item" data-launch="' + esc(e[1]) + '">' + glyph(e[2]) + '<span class="start-name">' + esc(e[1]) + '</span></button></li>';
      }).join('');
  }
  /* own is the name of the game this page shows; launching it calls open,
     and launching the other game opens its page with the same theme and size. */
  function launcher(own, open) {
    $('gm-launcher').addEventListener('beforetoggle', function (e) {
      if (e.newState !== 'open') return;
      drawLauncher();
      var r = $('gm-launcher-btn').getBoundingClientRect();
      this.style.left = Math.max(8, r.left) + 'px'; this.style.top = (r.bottom + 4) + 'px';
    });
    $('gm-launcher-find').addEventListener('input', drawLauncher);
    $('gm-launcher').addEventListener('click', function (e) {
      var c = e.target.closest('[data-cat]'); if (c) { launchCat = c.getAttribute('data-cat'); drawLauncher(); return; }
      var l = e.target.closest('[data-launch]'); if (!l) return;
      var name = l.getAttribute('data-launch');
      $('gm-launcher').hidePopover();
      if (name === own) open();
      else if (PAGES[name]) location.href = PAGES[name];
    });
  }

  /* A table window's own Table menu, in Dinah's bar while it is open; rows
     gives the menu's rows each time it opens. */
  function tableMenu(rows) {
    var menu = $('gm-table-menu'), btn = $('gm-table-menu-btn');
    menu.addEventListener('beforetoggle', function (e) {
      if (e.newState !== 'open') return;
      this.innerHTML = rows(function (cmd, words, g, off) { return '<button type="button" class="menu-action" data-cmd="' + cmd + '"' + (off ? ' disabled' : '') + '>' + glyph(g) + esc(words) + '</button>'; });
      btn.setAttribute('aria-expanded', 'true');
      var r = btn.getBoundingClientRect();
      this.style.position = 'fixed'; this.style.margin = '0'; this.style.inset = 'auto';
      this.style.left = Math.max(8, Math.min(r.left, innerWidth - 240)) + 'px'; this.style.top = (r.bottom + 4) + 'px';
    });
    menu.addEventListener('toggle', function (e) { if (e.newState === 'closed') btn.setAttribute('aria-expanded', 'false'); });
    menu.addEventListener('click', function (e) { if (e.target.closest('[data-cmd]')) this.hidePopover(); });
  }

  /* The first time in a run of Dinah that an extension asks a model, Dinah
     says which extension and which providers, once. It is the host's own
     toast, in the host window, and it waits until it is dismissed. */
  var asked = {}, quiet = {};
  function firstAsk(ext, provs) {
    if (asked[ext] || quiet[ext] || !provs.length) return;
    asked[ext] = true;
    var words = provs.length > 1 ? provs.slice(0, -1).join(', ') + ' and ' + provs[provs.length - 1] : provs[0];
    var toast = document.createElement('div');
    toast.className = 'toast'; toast.setAttribute('role', 'status'); toast.dataset.toastSticky = '';
    toast.innerHTML = '<div class="toast-text"><strong>' + esc(ext) + ' is using your models</strong>Its players\' moves count toward your ' + esc(words) + ' usage.' +
      '<label class="check"><input type="checkbox" data-quiet> Don\'t show this again</label></div>' +
      '<button type="button" class="toast-close" aria-label="Dismiss" title="Dismiss"></button>';
    toast.querySelector('.toast-close').addEventListener('click', function () { if (toast.querySelector('[data-quiet]').checked) quiet[ext] = true; toast.remove(); });
    $('gm-toasts').appendChild(toast);
  }

  /* A line of talk goes on the free side of its own seat: above it, below
     it, then beside it, the first place that touches no plate, card, bet,
     the board, the pot, the moves or the score and stays in view. If none
     fits it shortens to one line, and if that does not fit either it is not
     drawn on the felt; the whole line is always in Moves and the seat's
     details. */
  function placeTalk(wrap) {
    var area = wrap.getBoundingClientRect();
    var blocks = Array.prototype.map.call(wrap.querySelectorAll('.pk-plate, .pk-card, .pk-bet, .pk-board, .pk-pot, .pk-controls:not([hidden]), .gm-side-toggle, .sp-score, .sp-reveal, .sp-hand, .sp-who, .br-strip, .br-dummy'), function (e) { return e.getBoundingClientRect(); })
      .filter(function (r) { return r.width && r.height; });
    function meet(a, b) { return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom; }
    wrap.querySelectorAll('.pk-say').forEach(function (say) {
      var seat = say.parentElement, sr = seat.getBoundingClientRect();
      function tryPlace() {
        say.style.left = '0px'; say.style.top = '0px'; say.style.right = 'auto'; say.style.bottom = 'auto'; say.style.transform = 'none'; say.style.margin = '0';
        /* Its width is measured once and then fixed, since a bubble's width
           would otherwise depend on where it is placed. */
        /* Measured as a plain block, so no line is clamped away, and fixed
           at its full size, so it cannot grow after it is placed. */
        say.style.display = 'block';
        say.style.width = 'max-content'; say.style.height = 'auto';
        var w = Math.ceil(say.getBoundingClientRect().width) + 2; say.style.width = w + 'px';
        var h = Math.ceil(say.scrollHeight + 2); say.style.height = h + 'px';
        var mid = sr.left + sr.width / 2;
        var spots = [[mid - w / 2, sr.top - h - 4], [mid - w / 2, sr.bottom + 4], [sr.left - w - 4, sr.bottom - h - 4], [sr.right + 4, sr.bottom - h - 4], [sr.left - w - 4, sr.top], [sr.right + 4, sr.top]];
        for (var n = 0; n < spots.length; n++) {
          var x = Math.max(area.left + 4, Math.min(spots[n][0], area.right - w - 4)), y = spots[n][1];
          var box = { left: x - 2, right: x + w + 2, top: y - 2, bottom: y + h + 2 };
          if (y < area.top + 2 || y + h > area.bottom - 2) continue;
          if (blocks.some(function (b) { return meet(box, b); })) continue;
          say.style.left = (x - sr.left) + 'px'; say.style.top = (y - sr.top) + 'px';
          /* Where it really landed is measured again before it is kept. */
          var got = say.getBoundingClientRect(), real = { left: got.left - 2, right: got.right + 2, top: got.top - 2, bottom: got.bottom + 2 };
          if (got.left < area.left || got.right > area.right || got.top < area.top || got.bottom > area.bottom) continue;
          if (blocks.some(function (b) { return meet(real, b); })) continue;
          return true;
        }
        return false;
      }
      say.hidden = false;
      if (tryPlace()) return;
      say.classList.add('is-short');
      if (tryPlace()) return;
      say.hidden = true; say.style.display = 'none';
    });
  }

  /* The review bar belongs to the mockup: the theme and the window's size,
     kept while moving between the two games' pages. */
  function reviewBar() {
    var theme = sessionStorage.getItem('gm-theme') || 'light', size = sessionStorage.getItem('gm-size') || 'max';
    function setTheme(t) { document.documentElement.dataset.theme = t; $('gm-theme').textContent = t === 'dark' ? 'Light' : 'Dark'; sessionStorage.setItem('gm-theme', t); }
    function setSize(s) { $('gm-desk').dataset.size = s; $('gm-size').value = s; sessionStorage.setItem('gm-size', s); }
    setTheme(theme); setSize(size);
    $('gm-theme').addEventListener('click', function () { setTheme(document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark'); });
    $('gm-size').addEventListener('change', function () { setSize(this.value); });
  }

  /* Text is measured to place talk, the trick and the dummy, so a table is
     laid out again when a font finishes loading and widens its text. */
  function onFonts(fn) {
    if (!document.fonts) return;
    document.fonts.ready.then(fn);
    document.fonts.addEventListener('loadingdone', fn);
  }

  window.gmHost = { esc: esc, glyph: glyph, launcher: launcher, tableMenu: tableMenu, firstAsk: firstAsk, placeTalk: placeTalk, reviewBar: reviewBar, onFonts: onFonts };
})();
