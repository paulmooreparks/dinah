/* Games mockup. Everything here is invented: the players, their bios and
   their usage. A small betting engine plays the model seats at random so
   that a table moves as a real one would; nothing calls a provider.
   Addresses: no hash is the Games section, #new is a new table and
   #t=<id> is a table. */
(function () {
  'use strict';

  var PROVIDERS = [
    { id: 'claude', name: 'Claude', unit: 'tokens', models: ['Fable 5.2', 'Opus 5.5', 'Sonnet 5.5', 'Haiku 5.5'] },
    { id: 'codex', name: 'Codex', unit: 'tokens', models: ['Default'] },
    { id: 'ollama', name: 'Ollama', unit: 'tokens', models: ['qwen3:32b', 'gemma3:27b'] },
    { id: 'devin', name: 'Devin', unit: 'ACU', models: ['Default'] }
  ];
  var PACES = [[400, 'Quick'], [1100, 'Steady'], [2500, 'Slow']];
  var SUITS = { s: ['♠', 'spades'], h: ['♥', 'hearts'], d: ['♦', 'diamonds'], c: ['♣', 'clubs'] };
  var RANKS = { A: 'ace', K: 'king', Q: 'queen', J: 'jack', T: 'ten', '9': 'nine', '8': 'eight', '7': 'seven', '6': 'six', '5': 'five', '4': 'four', '3': 'three', '2': 'two' };
  var HAND_NAMES = ['Pair of jacks', 'Two pair, nines and fours', 'Three sevens', 'Straight to the ten', 'Flush, king high', 'Pair of aces', 'Two pair, queens and threes', 'Ace high'];
  var TALK = [
    'I have been card dead since Tuesday.', 'That bet smells of fear.', 'Call me sentimental.', 'You will regret that, in a minute or so.',
    'Fold, and I will say nice things about you.', 'My bio was a lie. This bet is not.', 'I read your last three hands. Weak.',
    'Patience is a strategy too.', 'Bold. Let us see the paper.', 'Nobody believes a quiet table.'
  ];
  var REASONS = ['Top pair on a dry board; a half-pot bet charges the draws.', 'Facing a raise with a weak kicker; the price is wrong.',
    'They have bet every street when weak; calling down.', 'Blocker to the nut flush; a bluff here is cheap.', 'Short stack behind; keep the pot small.'];

  function $(id) { return document.getElementById(id); }
  function esc(s) { return String(s == null ? '' : s).replace(/[&<>"]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; }); }
  function glyph(n) { return '<span class="glyph" style="--glyph: var(--glyph-' + n + ')" aria-hidden="true"></span>'; }
  function num(n) { return Number(n || 0).toLocaleString('en-US'); }
  function pick(a) { return a[Math.floor(Math.random() * a.length)]; }
  function provider(id) { return PROVIDERS.filter(function (p) { return p.id === id; })[0]; }
  function usageWords(s) { if (s.kind === 'person') return ''; return s.unit === 'ACU' ? s.usage.toFixed(2) + ' ACU' : num(s.usage) + ' tokens'; }

  function seat(kind, name, prov, model, stack, usage, bio) {
    var p = provider(prov) || {};
    return { kind: kind, name: name, provider: p.name || '', model: model || '', unit: p.unit || 'tokens', stack: stack, buyIn: 1500, usage: usage || 0,
      bio: bio || '', moves: 0, seconds: 0, faults: 0, bet: 0, folded: false, cards: null, leaving: false, left: false, say: null };
  }

  /* === The tables ======================================================= */
  var tables = {
    t1: {
      id: 't1', title: 'Friday Night', game: "Hold 'Em", sb: 10, bb: 20, start: 1500, pace: 1100, turn: 120, cap: null, talk: true,
      status: 'playing', pausing: false, ending: false, reveal: false, hands: 13, history: [],
      seats: [
        seat('person', 'You', null, null, 1480, 0, 'Plays tight, talks loose.'),
        seat('model', 'Marlowe Vance', 'claude', 'Opus 5.5', 2210, 184220, 'Retired riverboat dealer. Counts every chip twice and forgives nothing.'),
        seat('model', 'Juniper Okafor', 'codex', 'Default', 1340, 96410, 'Mathematician on sabbatical. Believes in ranges, not people.'),
        seat('model', 'Silas Thorne', 'ollama', 'qwen3:32b', 1120, 141900, 'Says he has never lost a coin toss. Has lost several hands tonight.'),
        seat('model', 'Pip Hargrove', 'claude', 'Haiku 5.5', 1350, 52300, 'Speaks only in short poems. Bets the same way.')
      ]
    },
    t2: {
      id: 't2', title: 'Model Night', game: "Hold 'Em", sb: 25, bb: 50, start: 3000, pace: 1100, turn: 120, cap: 2000000, talk: true,
      status: 'paused', pausing: false, ending: false, reveal: false, hands: 40, history: [],
      seats: [
        seat('model', 'Rosalind Kite', 'claude', 'Fable 5.2', 4120, 402110, 'Former lighthouse keeper. Watches for the one light that is wrong.'),
        seat('model', 'Teodor Blum', 'codex', 'Default', 2380, 188450, 'Folds a lot. Mentions it often.'),
        seat('model', 'Wren Castellan', 'ollama', 'gemma3:27b', 3310, 233900, 'Plays every ace like it owes her money.'),
        seat('model', 'Ines Marrow', 'claude', 'Sonnet 5.5', 2905, 251040, 'Collects tells the way others collect stamps.'),
        seat('model', 'Bram Okonkwo', 'devin', 'Default', 2115, 0.84, 'Builds a plan for every hand, then changes it.'),
        seat('model', 'Hollis Fenn', 'ollama', 'qwen3:32b', 3170, 139380, 'Claims to be bluffing. Usually is not.')
      ]
    },
    t3: {
      id: 't3', title: 'Heads Up', game: "Hold 'Em", sb: 10, bb: 20, start: 1500, pace: 1100, turn: 120, cap: null, talk: false,
      status: 'finished', pausing: false, ending: false, reveal: false, hands: 63, history: [],
      seats: [
        seat('model', 'Marlowe Vance', 'claude', 'Opus 5.5', 2840, 512330, 'Retired riverboat dealer. Counts every chip twice and forgives nothing.'),
        seat('model', 'Rosalind Kite', 'claude', 'Fable 5.2', 160, 498020, 'Former lighthouse keeper. Watches for the one light that is wrong.')
      ]
    }
  };
  tables.t3.seats.forEach(function (s, i) { s.hands = 63; s.net = s.stack - 1500; });
  Object.keys(tables).forEach(function (id) {
    var t = tables[id];
    for (var n = Math.max(1, t.hands - 11); n <= t.hands; n++) {
      var w = t.seats[n % t.seats.length];
      t.history.unshift({ number: n, summary: w.name + ' won ' + num(t.bb * (3 + (n * 7) % 20)) + (n % 3 ? ' with ' + HAND_NAMES[n % HAND_NAMES.length].toLowerCase() : ', uncontested') });
    }
  });

  /* === The engine ======================================================= */
  var DECK = []; 'AKQJT98765432'.split('').forEach(function (r) { 'shdc'.split('').forEach(function (s) { DECK.push(r + s); }); });
  function shuffled() { var d = DECK.slice(); for (var i = d.length - 1; i > 0; i--) { var j = Math.floor(Math.random() * (i + 1)); var x = d[i]; d[i] = d[j]; d[j] = x; } return d; }
  function live(t) { return t.seats.filter(function (s) { return !s.left && s.stack + s.bet > 0; }); }
  function inHand(t) { return t.seats.filter(function (s) { return s.cards && !s.folded; }); }
  function idx(t, s) { return t.seats.indexOf(s); }
  function after(t, from, test) { var n = t.seats.length; for (var k = 1; k <= n; k++) { var i = (from + k) % n; if (test(t.seats[i])) return i; } return -1; }
  function dealtIn(s) { return s.cards && !s.folded; }
  function canAct(s) { return dealtIn(s) && s.stack > 0; }

  function legal(t, s) {
    var h = t.hand, toCall = h.currentBet - s.bet, l = { fold: toCall > 0, check: toCall === 0, call: toCall > 0 ? Math.min(toCall, s.stack) : null };
    if (s.stack > toCall) { l.maxTo = s.bet + s.stack; l.minTo = Math.min(l.maxTo, h.currentBet + Math.max(h.lastRaise, t.bb)); l.bet = h.currentBet === 0; }
    return l;
  }

  function newHand(t) {
    t.seats.forEach(function (s) { if (s.leaving) { s.left = true; s.leaving = false; } s.bet = 0; s.folded = false; s.cards = null; s.say = null; s.handName = null; });
    var players = live(t);
    if (players.length < 2) { finish(t); return; }
    t.hands += 1;
    var prev = t.hand ? t.hand.button : -1, deck = shuffled();
    var button = after(t, prev, function (s) { return !s.left && s.stack > 0; });
    t.seats.forEach(function (s) { if (!s.left && s.stack > 0) s.cards = [deck.pop(), deck.pop()]; });
    var heads = players.length === 2;
    var sbi = heads ? button : after(t, button, function (s) { return !!s.cards; });
    var bbi = after(t, sbi, function (s) { return !!s.cards; });
    t.hand = { number: t.hands, deck: deck, board: [], pot: 0, street: 'preflop', currentBet: 0, lastRaise: t.bb, acting: null, actions: [], over: false, pots: null, button: button, sb: sbi, bbs: bbi, raises: 0 };
    post(t, sbi, t.sb, 'small-blind'); post(t, bbi, t.bb, 'big-blind');
    t.hand.currentBet = t.bb;
    t.queue = order(t, bbi);
    t.seats.forEach(function (s) { s.hands = (s.hands || 0) + (s.cards ? 1 : 0); });
  }
  function post(t, i, amt, kind) { var s = t.seats[i]; amt = Math.min(amt, s.stack); s.stack -= amt; s.bet += amt; t.hand.actions.push({ seat: i, kind: kind, amount: amt, street: 'preflop' }); }
  /* The seats left to act, in order, after seat i. */
  function order(t, i) { var q = [], n = t.seats.length; for (var k = 1; k <= n; k++) { var j = (i + k) % n; if (canAct(t.seats[j])) q.push(j); } return q; }

  function apply(t, i, m) {
    var h = t.hand, s = t.seats[i], a = { seat: i, kind: m.kind, street: h.street, say: m.say || null, reasoning: m.reasoning || null, seconds: m.seconds };
    if (m.kind === 'fold') s.folded = true;
    else if (m.kind === 'call') { var c = Math.min(h.currentBet - s.bet, s.stack); s.stack -= c; s.bet += c; a.amount = c; }
    else if (m.kind === 'raise') {
      var to = Math.min(m.to, s.bet + s.stack), wasBet = h.currentBet === 0;
      s.stack -= to - s.bet; s.bet = to; h.lastRaise = Math.max(h.lastRaise, to - h.currentBet); h.currentBet = to; h.raises += 1;
      a.kind = wasBet ? 'bet' : 'raise'; a.to = to;
    }
    if (m.say) { m.say = m.say.slice(0, 200); a.say = h.actions.filter(function (x) { return x.say; }).length < 50 ? m.say : null; s.say = a.say || s.say; }
    if (s.kind === 'model') { s.usage += s.unit === 'ACU' ? 0.01 : 1400 + Math.floor(Math.random() * 1400); s.moves += 1; s.seconds += m.seconds || 0; }
    h.actions.push(a);
    t.queue.shift();
    if (m.kind === 'raise') t.queue = order(t, i);
    h.acting = null;
    if (inHand(t).length === 1) { award(t, [idx(t, inHand(t)[0])], null); return; }
  }

  function collect(t) { var h = t.hand; t.seats.forEach(function (s) { h.pot += s.bet; s.bet = 0; }); h.currentBet = 0; h.lastRaise = t.bb; h.raises = 0; }
  function nextStreet(t) {
    var h = t.hand; collect(t);
    var add = { preflop: ['flop', 3], flop: ['turn', 1], turn: ['river', 1] }[h.street];
    if (!add) { showdown(t); return; }
    h.street = add[0]; for (var k = 0; k < add[1]; k++) h.board.push(h.deck.pop());
    t.queue = order(t, h.button);
    if (t.queue.length < 2) t.queue = [];
  }
  function showdown(t) {
    var left = inHand(t), w = pick(left);
    left.forEach(function (s) { s.handName = pick(HAND_NAMES); s.shown = true; });
    award(t, [idx(t, w)], w.handName);
  }
  function award(t, winners, handName) {
    var h = t.hand; collect(t);
    var each = Math.floor(h.pot / winners.length);
    winners.forEach(function (i) { t.seats[i].stack += each; });
    h.pots = [{ winners: winners, amount: h.pot, hand: handName }];
    h.over = true; h.acting = null; t.queue = [];
    var names = winners.map(function (i) { return t.seats[i].name; }).join(' and ');
    t.history.unshift({ number: h.number, summary: names + ' won ' + num(h.pot) + (handName ? ' with ' + handName.toLowerCase() : ', uncontested') });
    if (t.cap && totalTokens(t) >= t.cap) t.pausing = true;
  }
  function finish(t) {
    t.status = 'finished'; t.ending = false; t.pausing = false; t.hand = null;
    t.seats.forEach(function (s) { s.net = s.stack - s.buyIn; });
  }

  /* A model's move: random, and only ever one of the legal ones. */
  function decide(t, i) {
    var s = t.seats[i], l = legal(t, s), r = Math.random(), m;
    if (l.fold && r < 0.25) m = { kind: 'fold' };
    else if (l.minTo != null && t.hand.raises < 2 && r > 0.78) m = { kind: 'raise', to: Math.min(l.maxTo, l.minTo + t.bb * Math.floor(Math.random() * 4)) };
    else if (l.check) m = { kind: 'check' };
    else m = { kind: 'call' };
    if (t.talk && Math.random() < 0.35) m.say = pick(TALK);
    m.reasoning = pick(REASONS);
    m.seconds = 2 + Math.floor(Math.random() * 9);
    return m;
  }

  /* One step of play: the next seat to act, the next street, or the next
     hand. A person's turn stops here until they press a move. */
  var timers = {};
  function later(t, ms) { clearTimeout(timers[t.id]); timers[t.id] = setTimeout(function () { step(t); }, ms); }
  function running(t) { return t.status === 'playing'; }
  /* A table plays only while its window shows it (Paul, 9 December). */
  function shown(t) { return !closed && route.view === 'table' && route.id === t.id; }
  function step(t) {
    if (!running(t) || !shown(t)) return;
    var h = t.hand;
    if (!h || h.over) {
      if (t.ending) { finish(t); draw(); return; }
      if (t.pausing) { t.status = 'paused'; t.pausing = false; draw(); return; }
      newHand(t); draw(); if (running(t)) later(t, t.pace); return;
    }
    while (t.queue.length && !canAct(t.seats[t.queue[0]])) t.queue.shift();
    if (!t.queue.length) {
      nextStreet(t); draw(); later(t, h.over ? Math.max(4 * t.pace, 3500) : t.pace); return;
    }
    var i = t.queue[0], s = t.seats[i];
    if (h.acting !== i) { h.acting = i; h.actingFrom = Date.now(); draw(); }
    if (s.kind === 'person') return;
    clearTimeout(timers[t.id]);
    timers[t.id] = setTimeout(function () {
      if (!running(t) || !shown(t) || t.hand !== h || h.acting !== i) return;
      firstAsk(t);
      apply(t, i, decide(t, i)); draw(); later(t, h.over ? Math.max(4 * t.pace, 3500) : t.pace / 2);
    }, t.pace);
  }

  /* Friday Night opens on the person's turn: Pip has raised to 60. */
  (function () {
    var t = tables.t1; t.hand = null; t.hands = 13; t.seats[1].stack += 0;
    newHand(t);
    var h = t.hand;
    h.button = 1;
    t.seats.forEach(function (s) { s.stack += s.bet; s.bet = 0; });
    h.actions = []; h.currentBet = 0;
    h.deck = h.deck.filter(function (c) { return c !== 'Ah' && c !== 'Qd'; });
    t.seats.forEach(function (s) { s.cards = s.cards.map(function (c) { return c === 'Ah' || c === 'Qd' ? h.deck.pop() : c; }); });
    t.seats[0].cards = ['Ah', 'Qd'];
    post(t, 2, 10, 'small-blind'); post(t, 3, 20, 'big-blind'); h.currentBet = 20; h.sb = 2; h.bbs = 3;
    t.queue = [4, 0, 1, 2, 3];
    apply(t, 4, { kind: 'raise', to: 60, say: 'Sixty. A short poem: you fold.', seconds: 4 });
    h.acting = 0; h.actingFrom = Date.now();
  })();
  /* Model Night opens on the flop, Ines to act. */
  (function () {
    var t = tables.t2; t.hand = null; newHand(t);
    var h = t.hand;
    t.queue.slice().forEach(function () { var i = t.queue[0]; apply(t, i, i === 1 ? { kind: 'fold', say: 'Folding. I would like that noted.', seconds: 3 } : { kind: legal(t, t.seats[i]).check ? 'check' : 'call', seconds: 5 }); });
    nextStreet(t);
  })();

  /* === Drawing ========================================================== */
  var route = { view: 'home', id: null }, closed = false, popSeat = null, tab = 'moves';
  var lastToolbar = '';

  function totalTokens(t) { return t.seats.reduce(function (n, s) { return n + (s.unit === 'tokens' && s.kind === 'model' ? s.usage : 0); }, 0); }
  function totalAcu(t) { return t.seats.reduce(function (n, s) { return n + (s.unit === 'ACU' ? s.usage : 0); }, 0); }
  function stateOf(t) {
    if (t.status === 'finished') return ['Finished', 'muted', 'flag'];
    if (t.ending) return ['Ending after hand', 'warn', 'flag'];
    if (t.pausing) return ['Pausing after hand', 'warn', 'pause'];
    if (t.status === 'paused') return ['Paused', 'muted', 'pause'];
    return ['Playing', 'positive', 'play'];
  }

  function tb(cmd, words, g, opts) {
    opts = opts || {};
    return '<button type="button" class="btn btn-sm' + (opts.primary ? ' btn-primary' : '') + '" data-cmd="' + cmd + '"' + (opts.pressed != null ? ' aria-pressed="' + opts.pressed + '"' : '') +
      (opts.disabled ? ' disabled' : '') + ' title="' + esc(opts.title || words) + '" aria-label="' + esc(words) + '">' + (g ? glyph(g) : '') + '<span class="toolbar-words">' + esc(words) + '</span></button>';
  }
  function drawToolbar() {
    var html;
    if (route.view === 'home') {
      html = '<div class="toolbar-group gm-end" role="group" aria-label="Tables">' + tb('new', 'New Table', 'plus', { primary: true }) + '</div>';
    } else if (route.view === 'new') {
      html = '<div class="toolbar-group" role="group" aria-label="Go">' + tb('home', 'Tables', 'back') + '</div>' +
        '<div class="toolbar-group gm-end" role="group" aria-label="Table">' + tb('create', 'Open Table', 'play', { primary: true }) + '</div>';
    } else {
      var t = tables[route.id], st = stateOf(t), over = t.status === 'finished', person = t.seats.some(function (s) { return s.kind === 'person' && !s.left; });
      var playing = t.status === 'playing';
      html = '<div class="toolbar-group" role="group" aria-label="Go">' + tb('home', 'Tables', 'back') + '</div>' +
        '<span class="gm-state" data-tone="' + st[1] + '" title="' + st[0] + '">' + glyph(st[2]) + '<span class="gm-state-word">' + st[0] + '</span></span>' +
        '<span class="gm-meta" data-role="meta"></span>';
      if (over) html += '<div class="toolbar-group gm-end" role="group" aria-label="Table">' + tb('delete', 'Delete', 'bin') + '</div>';
      else html += '<div class="toolbar-group gm-end" role="group" aria-label="Table">' +
        tb('reveal', 'Show Every Hand', 'eye', { pressed: !!t.reveal, disabled: person, title: person ? 'You are seated, so no seat\'s cards are shown' : 'Show Every Hand' }) +
        tb('add', 'Add Player', 'plus', { disabled: live(t).length >= 6 || t.seats.length >= 24, title: live(t).length >= 6 ? 'The table has six players' : t.seats.length >= 24 ? 'The table has had 24 players' : 'Add Player' }) +
        tb('settings', 'Settings', 'gear') +
        tb('end', t.ending ? 'Keep Playing' : 'End Game', t.ending ? 'triangle' : 'flag') +
        tb('play', playing ? 'Pause' : 'Play', playing ? 'pause' : 'play', { primary: !playing, disabled: t.pausing || t.ending, title: t.ending ? 'The game ends after this hand' : t.pausing ? 'Pausing after this hand' : null }) +
        '</div>';
    }
    if (html !== lastToolbar) { $('gm-toolbar').innerHTML = html; lastToolbar = html; }
    var meta = $('gm-toolbar').querySelector('[data-role="meta"]');
    if (meta) { var t2 = tables[route.id]; meta.textContent = (t2.hand ? 'Hand ' + t2.hand.number + ' · ' : num(t2.hands) + ' hands · ') + 'Blinds ' + num(t2.sb) + '/' + num(t2.bb); }
  }

  function card(c, small) {
    var cls = 'pk-card' + (small ? ' pk-card-sm' : '');
    if (!c) return '<span class="' + cls + ' pk-card-back" role="img" aria-label="a card face down"></span>';
    var r = c.charAt(0), s = SUITS[c.charAt(1)];
    return '<span class="' + cls + (c.charAt(1) === 'h' || c.charAt(1) === 'd' ? ' pk-red' : '') + '" role="img" aria-label="' + RANKS[r] + ' of ' + s[1] + '"><span class="pk-rank" aria-hidden="true">' + (r === 'T' ? '10' : r) + '</span><span class="pk-suit" aria-hidden="true">' + s[0] + '</span></span>';
  }
  function moveWords(a, name) {
    switch (a.kind) {
      case 'small-blind': return name + ' posts the small blind, ' + num(a.amount);
      case 'big-blind': return name + ' posts the big blind, ' + num(a.amount);
      case 'fold': return name + ' folds';
      case 'check': return name + ' checks';
      case 'call': return name + ' calls ' + num(a.amount);
      case 'bet': return name + ' bets ' + num(a.to);
      case 'raise': return name + ' raises to ' + num(a.to);
    }
    return name + ' ' + a.kind;
  }

  var lastHome = '';
  function drawHome() {
    var rows = Object.keys(tables).map(function (id) {
      var t = tables[id], st = stateOf(t);
      return '<tr><td><a href="#t=' + id + '" class="pk-table-title">' + esc(t.title) + '</a></td>' +
        '<td class="gm-players">' + esc(t.seats.filter(function (s) { return !s.left; }).map(function (s) { return s.name; }).join(', ')) + '</td>' +
        '<td class="pk-num">' + num(t.hands) + '</td><td class="pk-num">' + num(totalTokens(t)) + '</td>' +
        '<td><span class="gm-state" data-tone="' + st[1] + '">' + glyph(st[2]) + '<span class="gm-state-word">' + st[0] + '</span></span></td>' +
        '<td><button type="button" class="icon-btn danger" data-delete="' + id + '" aria-label="Delete ' + esc(t.title) + '" title="Delete">' + glyph('bin') + '</button></td></tr>';
    }).join('');
    var html =
      '<div class="gm-home">' +
        '<section class="gm-tables" aria-labelledby="gm-tables-h"><h3 id="gm-tables-h">Tables</h3>' +
          (rows ? '<div class="data-table-wrap"><table class="data-table gm-table-grid"><thead><tr><th scope="col">Table</th><th scope="col">Players</th><th scope="col" class="pk-num">Hands</th><th scope="col" class="pk-num">Tokens</th><th scope="col">State</th><th scope="col"><span class="visually-hidden">Delete</span></th></tr></thead><tbody>' + rows + '</tbody></table></div>'
            : '<p class="pk-empty">No tables.</p>') +
        '</section>' +
      '</div>';
    if (html !== lastHome || !$('gm-view').querySelector('.gm-home')) { $('gm-view').innerHTML = html; lastHome = html; }
  }

  /* === A new table ======================================================= */
  function providerOptions(sel) { return PROVIDERS.map(function (p) { return '<option value="' + p.id + '"' + (p.id === sel ? ' selected' : '') + '>' + p.name + '</option>'; }).join(''); }
  function modelOptions(pid, sel) { return (provider(pid) || PROVIDERS[0]).models.map(function (m) { return '<option' + (m === sel ? ' selected' : '') + '>' + esc(m) + '</option>'; }).join(''); }
  function seatRow(kind, prov, model, noPerson) {
    var row = document.createElement('div');
    row.className = 'pk-seat-row';
    row.innerHTML = '<span class="pk-seat-no"></span>' +
      '<label class="form-label">Player<span class="form-select-wrap"><select class="form-select" data-f="kind"><option value="model">Model</option>' + (noPerson ? '' : '<option value="person">You</option>') + '</select></span></label>' +
      '<label class="form-label" data-model-only>Provider<span class="form-select-wrap"><select class="form-select" data-f="provider">' + providerOptions(prov) + '</select></span></label>' +
      '<label class="form-label" data-model-only>Model<span class="form-select-wrap"><select class="form-select" data-f="model">' + modelOptions(prov, model) + '</select></span></label>' +
      '<label class="check" data-model-only><input type="checkbox" data-f="thinking"> Thinking</label>' +
      '<label class="form-label pk-name-field">Name<input class="form-input" data-f="name" maxlength="24"></label>' +
      '<label class="form-label pk-bio-field">Bio<textarea class="form-textarea" rows="1" maxlength="400" data-f="bio"></textarea></label>' +
      '<button type="button" class="icon-btn" data-act="remove-seat" aria-label="Remove seat" title="Remove seat">' + glyph('close') + '</button>';
    var k = row.querySelector('[data-f="kind"]'); k.value = kind;
    function byKind() {
      var person = k.value === 'person';
      row.querySelectorAll('[data-model-only]').forEach(function (e) { e.style.visibility = person ? 'hidden' : ''; });
      row.querySelector('[data-f="name"]').placeholder = person ? 'You' : 'Model chooses';
      row.querySelector('[data-f="bio"]').placeholder = person ? 'Optional' : 'Model writes it';
    }
    k.addEventListener('change', function () {
      if (k.value === 'person') document.querySelectorAll('#gm-seat-rows [data-f="kind"]').forEach(function (o) { if (o !== k && o.value === 'person') { o.value = 'model'; o.dispatchEvent(new Event('change')); } });
      byKind();
    });
    row.querySelector('[data-f="provider"]').addEventListener('change', function () { row.querySelector('[data-f="model"]').innerHTML = modelOptions(this.value, null); });
    byKind();
    return row;
  }
  function numberSeats() {
    var rows = document.querySelectorAll('#gm-seat-rows .pk-seat-row');
    rows.forEach(function (r, i) { r.querySelector('.pk-seat-no').textContent = 'Seat ' + (i + 1); r.querySelector('[data-act="remove-seat"]').disabled = rows.length <= 2; });
    var add = document.querySelector('[data-act="add-seat"]'); if (add) add.disabled = rows.length >= 6;
    drawStatus();
  }
  function talkSwitch(on, id) {
    return '<button type="button" class="switch" role="switch" id="' + id + '" aria-checked="' + on + '"><span class="switch-track"><span class="switch-thumb"></span></span>Talk between hands</button>';
  }
  function settingsFields(t, prefix) {
    return '<label class="form-label">Pace<span class="form-select-wrap"><select class="form-select" data-f="pace">' + PACES.map(function (p) { return '<option value="' + p[0] + '"' + (p[0] === t.pace ? ' selected' : '') + '>' + p[1] + '</option>'; }).join('') + '</select></span></label>' +
      '<label class="form-label">Seconds to move<span class="number-field"><input class="form-input" type="number" min="15" max="900" data-f="turn" value="' + t.turn + '"></span></label>' +
      '<label class="form-label">Usage cap (tokens)<span class="number-field"><input class="form-input" type="number" min="0" step="100000" data-f="cap" placeholder="None" value="' + (t.cap || '') + '"></span></label>' +
      '<div class="gm-switch-cell">' + talkSwitch(!!t.talk, prefix + '-talk') + '</div>';
  }
  function drawNew() {
    $('gm-view').innerHTML =
      '<div class="gm-new">' +
        '<div class="gm-grid">' +
          '<label class="form-label">Title<input class="form-input" data-f="title" placeholder="Saturday Night"></label>' +
          '<label class="form-label">Game<span class="form-select-wrap"><select class="form-select" data-f="game"><option>Hold \'Em</option><option disabled>Spades</option><option disabled>Bridge</option></select></span></label>' +
        '</div>' +
        '<section aria-labelledby="gm-seats-h"><h3 id="gm-seats-h">Seats</h3><div class="gm-seats pk-seat-rows" id="gm-seat-rows"></div>' +
          '<p class="pk-add"><button type="button" class="btn btn-sm" data-act="add-seat">' + glyph('plus') + 'Add Seat</button></p></section>' +
        '<section aria-labelledby="gm-table-h"><h3 id="gm-table-h">Table</h3><div class="gm-grid" id="gm-new-settings">' +
          '<label class="form-label">Starting chips<span class="number-field"><input class="form-input" type="number" min="100" max="2000" step="100" data-f="stack" value="1500"></span></label>' +
          '<label class="form-label">Small blind<span class="number-field"><input class="form-input" type="number" min="1" data-f="sb" value="10"></span></label>' +
          '<label class="form-label">Big blind<span class="number-field"><input class="form-input" type="number" min="2" data-f="bb" value="20"></span></label>' +
          settingsFields({ pace: 1100, turn: 120, cap: null, talk: true }, 'gm-new') +
        '</div></section>' +
      '</div>';
    var rows = $('gm-seat-rows');
    rows.appendChild(seatRow('person', 'claude', 'Fable 5.2'));
    rows.appendChild(seatRow('model', 'claude', 'Opus 5.5'));
    rows.appendChild(seatRow('model', 'ollama', 'qwen3:32b'));
    numberSeats();
  }
  document.addEventListener('input', function (e) {
    if (!e.target.matches('.gm-new [data-f="bb"]')) return;
    var stack = document.querySelector('.gm-new [data-f="stack"]'), max = 100 * (+e.target.value || 20);
    stack.max = max; if (+stack.value > max) stack.value = max;
    if (window.pudlFields) window.pudlFields.refresh(stack);
  });
  var NEW_NAMES = ['Odile Varga', 'Cass Ferrante', 'Lutz Amberley', 'Nell Quist', 'Rafe Dunmore', 'Ysolde Brant'];
  var NEW_BIOS = ['Learned the game on a night train. Still plays like the train is late.', 'Raises when bored. Gets bored quickly.', 'Keeps a notebook on every opponent and reads it aloud.',
    'Tells everyone the truth, which nobody believes.', 'Plays the player, never the cards.', 'Retired from chess for being too aggressive.'];
  function create() {
    var f = function (k) { return document.querySelector('.gm-new [data-f="' + k + '"]').value; };
    var id = 't' + (Object.keys(tables).length + 1 + Math.floor(Math.random() * 1000));
    var start = Math.min(+f('stack') || 1500, 100 * (+f('bb') || 20));
    var t = { id: id, title: f('title').trim() || 'Saturday Night', game: "Hold 'Em", sb: +f('sb') || 10, bb: +f('bb') || 20, start: start, pace: +f('pace'), turn: +f('turn') || 120,
      cap: +f('cap') || null, talk: $('gm-new-talk').getAttribute('aria-checked') === 'true', status: 'playing', pausing: false, ending: false, reveal: false, hands: 0, history: [], seats: [] };
    document.querySelectorAll('#gm-seat-rows .pk-seat-row').forEach(function (r, i) {
      var v = function (k) { return r.querySelector('[data-f="' + k + '"]').value.trim(); };
      var s = v('kind') === 'person' ? seat('person', v('name') || 'You', null, null, start, 0, v('bio'))
        : seat('model', v('name') || NEW_NAMES[i], v('provider'), v('model'), start, 0, v('bio') || NEW_BIOS[i]);
      if (s.kind === 'model') s.usage = s.unit === 'ACU' ? 0.02 : 900 + i * 37;
      s.buyIn = start; t.seats.push(s);
    });
    tables[id] = t;
    location.hash = 't=' + id;
    later(t, 600);
  }

  /* === A table =========================================================== */
  function drawTable() {
    var t = tables[route.id];
    $('gm-view').innerHTML =
      '<div class="pk-main">' +
        '<div class="pk-felt-wrap"><button type="button" class="icon-btn gm-side-toggle" data-cmd="side" aria-label="Moves, Hands and Players" title="Moves, Hands and Players" aria-pressed="false">' + glyph('list') + '</button><div class="pk-felt" data-role="felt"><div class="pk-center"><div class="pk-pot" data-role="pot"></div><div class="pk-board" data-role="board"></div>' +
          '<div class="pk-outcome" data-role="outcome" role="status" aria-live="polite" hidden></div></div></div>' +
          '<div class="pk-controls" data-role="controls" hidden>' +
            '<button type="button" class="btn" data-move="fold">Fold</button><button type="button" class="btn" data-move="check">Check</button><button type="button" class="btn" data-move="call"></button>' +
            '<span class="pk-raise" data-role="raise"><input type="range" class="form-range pk-range" data-role="range" aria-label="Raise to">' +
              '<span class="number-field pk-amount"><input type="number" class="form-input" data-role="amount" aria-label="Raise to"></span>' +
              '<button type="button" class="btn btn-sm" data-size="min">Min</button><button type="button" class="btn btn-sm" data-size="half">½ Pot</button><button type="button" class="btn btn-sm" data-size="pot">Pot</button><button type="button" class="btn btn-sm" data-size="all">All In</button>' +
              '<button type="button" class="btn btn-primary" data-move="raise"></button></span>' +
          '</div></div>' +
        '<aside class="pk-side">' +
          '<div class="tablist pk-tabs" role="tablist" aria-label="Beside the table">' +
            ['moves', 'hands', 'players'].map(function (k) { return '<button type="button" role="tab" data-tab="' + k + '" aria-selected="' + (tab === k) + '"' + (tab === k ? '' : ' tabindex="-1"') + '>' + { moves: 'Moves', hands: 'Hands', players: 'Players' }[k] + '</button>'; }).join('') +
          '</div>' +
          '<div class="pk-tab-panel" data-panel="moves"' + (tab === 'moves' ? '' : ' hidden') + '><ol class="pk-log" data-role="log"></ol></div>' +
          '<div class="pk-tab-panel" data-panel="hands"' + (tab === 'hands' ? '' : ' hidden') + '><ol class="pk-history" data-role="history"></ol></div>' +
          '<div class="pk-tab-panel" data-panel="players"' + (tab === 'players' ? '' : ' hidden') + '><div class="pk-players-head"><button type="button" class="btn btn-sm" data-cmd="add">' + glyph('plus') + 'Add Player</button></div><ul class="pk-players" data-role="players"></ul></div>' +
        '</aside>' +
      '</div>';
    if (window.pudlFields) window.pudlFields.enhance($('gm-view'));
    /* Bets and talk are placed for the table's size, so a change of size,
       such as a window going from maximised to floating, places them again. */
    var wrap = $('gm-view').querySelector('.pk-felt-wrap'), lastSize = '';
    new ResizeObserver(function () {
      var size = wrap.clientWidth + 'x' + wrap.clientHeight;
      if (size === lastSize || route.view !== 'table') return;
      lastSize = size; drawTableState(tables[route.id]);
    }).observe(wrap);
    drawTableState(t);
  }
  function q(r) { return $('gm-view').querySelector('[data-role="' + r + '"]'); }

  function drawTableState(t) {
    var felt = q('felt'); if (!felt) return;
    felt.querySelectorAll('.pk-seat, .pk-bet').forEach(function (e) { e.remove(); });
    var h = t.hand, over = t.status === 'finished';
    var seated = over ? [] : t.seats.filter(function (s) { return !s.left; });
    var count = seated.length, me = seated.filter(function (s) { return s.kind === 'person'; })[0], first = seated.indexOf(me || seated[0]);
    var winners = {}; if (h && h.over && h.pots) h.pots.forEach(function (p) { p.winners.forEach(function (w) { winners[w] = true; }); });
    var person = !!me;
    felt.closest('.pk-main').classList.toggle('has-person', person);
    seated.forEach(function (s, at) {
      var i = idx(t, s), k = (at - first + count) % count, angle = (90 + 360 * k / count) * Math.PI / 180;
      var x = 50 + 49 * Math.cos(angle), y = 50 + 50 * Math.sin(angle), acting = h && !h.over && h.acting === i && t.status !== 'finished';
      var el = document.createElement('div');
      el.className = 'pk-seat' + (k === 0 ? ' at-bottom' : '') + (s.folded ? ' is-folded' : '') + (acting ? ' is-acting' : '') + (s.kind === 'person' ? ' is-me' : '') + (winners[i] ? ' is-winner' : '') +
        (Math.sin(angle) > 0.3 ? ' say-below' : '') + (Math.cos(angle) < -0.3 ? ' say-start' : Math.cos(angle) > 0.3 ? ' say-end' : '');
      el.style.left = x + '%'; el.style.top = y + '%';
      el.dataset.seat = i;
      var marks = (h && h.button === i ? '<span class="pk-mark pk-dealer" title="Button">D</span>' : '') + (h && h.sb === i ? '<span class="pk-mark" title="Small blind">SB</span>' : '') + (h && h.bbs === i ? '<span class="pk-mark" title="Big blind">BB</span>' : '');
      var show = s.kind === 'person' || (t.reveal && !person) || (h && h.over && s.shown && !s.folded);
      var cards = s.cards ? (s.folded ? '' : s.cards.map(function (c) { return card(show ? c : null); }).join('')) : '';
      var state = s.stack === 0 && !s.bet && !(h && dealtIn(s)) ? 'Out' : s.folded ? 'Folded' : (s.stack === 0 && s.cards) ? 'All in' : acting ? (s.kind === 'person' ? 'Your move' : 'Thinking <span data-role="clock"></span>') : '';
      el.innerHTML = (s.say && h && !h.over ? '<div class="pk-say" role="note" title="' + esc(s.say) + '">“' + esc(s.say) + '”</div>' : '') +
        '<div class="pk-cards">' + cards + marks + '</div>' +
        '<div class="pk-plate"><button type="button" class="icon-btn pk-info" data-info="' + i + '" aria-label="About ' + esc(s.name) + '" title="About ' + esc(s.name) + '">' + glyph('info') + '</button>' +
          '<div class="pk-name"><span class="pk-name-text">' + esc(s.name) + '</span></div>' +
          '<div class="pk-sub">' + (s.kind === 'person' ? '&nbsp;' : '<span class="pk-prov">' + esc(s.provider) + ' · </span>' + esc(s.model)) + '</div>' +
          '<div class="pk-stack">' + num(s.stack) + '</div>' +
          '<div class="pk-usage">' + (usageWords(s) || '&nbsp;') + '</div>' +
          /* One line says the seat's state in play and its hand at the end. */
          (s.handName && h && h.over && !s.folded ? '<div class="pk-hand-name">' + (winners[i] ? glyph('tick') : '') + esc(s.handName) + '</div>'
            : '<div class="pk-state">' + (state || '&nbsp;') + '</div>') + '</div>';
      felt.appendChild(el);
      if (s.bet > 0 && h && !h.over) {
        var bet = document.createElement('div'); bet.className = 'pk-bet' + (k === 0 ? ' bet-bottom' : '');
        var slim = felt.clientWidth < 320;
        bet.style.left = (50 + (slim ? 14 : 27) * Math.cos(angle)) + '%'; bet.style.top = (50 + (Math.sin(angle) > 0 ? (slim ? 30 : 21) : (slim ? 34 : 26)) * Math.sin(angle)) + '%';
        bet.innerHTML = '<span class="pk-chip" aria-hidden="true"></span>' + num(s.bet); felt.appendChild(bet);
      }
    });
    var board = h && !over ? h.board : [], slots = '';
    for (var b = 0; b < 5; b++) slots += board[b] ? card(board[b]) : '<span class="pk-card pk-slot" aria-hidden="true"></span>';
    q('board').innerHTML = slots; q('board').hidden = over;
    var pot = h ? h.pot + t.seats.reduce(function (n, s) { return n + s.bet; }, 0) : 0;
    q('pot').textContent = h && !over && !h.over ? 'Pot ' + num(pot) : over ? '' : ' ';
    placeBets(felt);
    placeTalk(felt.parentElement);
    var out = q('outcome');
    if (over) {
      var rows = t.seats.slice().sort(function (a, c) { return c.stack - a.stack; });
      out.hidden = false;
      out.innerHTML = '<p class="pk-outcome-title">Final standings · ' + num(t.hands) + ' hands</p><table class="pk-standings"><thead><tr><th scope="col"><span class="visually-hidden">Place</span></th><th scope="col">Player</th><th scope="col">Chips</th><th scope="col">Won or lost</th><th scope="col">Tokens</th></tr></thead><tbody>' +
        rows.map(function (s, n) {
          var net = s.stack - s.buyIn;
          return '<tr' + (n === 0 ? ' class="is-first"' : '') + '><td>' + (n === 0 ? glyph('tick') : n + 1) + '</td><td>' + esc(s.name) + '<span class="pk-standing-what">' + (s.kind === 'person' ? 'You' : esc(s.provider + ' · ' + s.model)) + '</span></td>' +
            '<td class="pk-num">' + num(s.stack) + '</td><td class="pk-num ' + (net > 0 ? 'pk-up' : net < 0 ? 'pk-down' : '') + '">' + (net > 0 ? '+' : net < 0 ? '−' : '') + num(Math.abs(net)) + '</td><td class="pk-num">' + esc(usageWords(s)) + '</td></tr>';
        }).join('') + '</tbody></table>';
    } else if (h && h.over && h.pots) {
      out.hidden = false;
      out.innerHTML = '<p class="pk-outcome-title">Hand ' + h.number + '</p>' + h.pots.map(function (p) {
        return '<p class="pk-outcome-line">' + glyph('tick') + '<span><strong>' + esc(p.winners.map(function (w) { return t.seats[w].name; }).join(' and ')) + '</strong> wins ' + num(p.amount) + (p.hand ? ' with ' + esc(p.hand.toLowerCase()) : ', uncontested') + '</span></p>';
      }).join('');
    } else { out.hidden = true; out.innerHTML = ''; }
    drawLog(t); drawHistory(t); drawPlayers(t); drawControls(t);
  }

  /* A bet keeps its place between its seat and the pot unless that place
     touches a plate or the board; then it moves along the same line to the
     first clear place. The place depends only on the layout, so a bet does
     not move between one drawing and the next. */
  function placeBets(felt) {
    /* Positions are measured from the inside of the felt's border, as a
       bet's percentages are. */
    var o = felt.getBoundingClientRect(), W = felt.clientWidth, H = felt.clientHeight;
    var ox = o.left + felt.clientLeft, oy = o.top + felt.clientTop;
    var plates = Array.prototype.map.call(felt.querySelectorAll('.pk-plate'), function (p) { return p.getBoundingClientRect(); });
    var board = felt.querySelector('.pk-board').getBoundingClientRect(), pot = felt.querySelector('.pk-pot').getBoundingClientRect();
    function meet(a, b) { return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom; }
    felt.querySelectorAll('.pk-bet:not(.bet-bottom)').forEach(function (bet) {
      var r = bet.getBoundingClientRect(), w = r.width, hgt = r.height;
      var x0 = r.left + w / 2 - ox, y0 = r.top + hgt / 2 - oy, cx = W / 2, cy = H / 2;
      /* Try the place first, then further from the pot, then nearer it. */
      var steps = [0];
      for (var s = 0.05; s <= 0.6; s += 0.05) { steps.push(-s); steps.push(s); }
      var len = Math.max(1, Math.hypot(cx - x0, cy - y0)), px = -(cy - y0) / len, py = (cx - x0) / len;
      var sides = [0, 14, -14, 28, -28, 42, -42, 56, -56];
      for (var n = 0; n < steps.length * sides.length; n++) {
        var st = steps[n % steps.length], sd = sides[Math.floor(n / steps.length)];
        var x = x0 + (cx - x0) * st + px * sd, y = y0 + (cy - y0) * st + py * sd;
        if (x < w / 2 || x > W - w / 2 || y < hgt / 2 || y > H - hgt / 2) continue;
        var box = { left: ox + x - w / 2 - 4, right: ox + x + w / 2 + 4, top: oy + y - hgt / 2 - 4, bottom: oy + y + hgt / 2 + 4 };
        if (!plates.some(function (p) { return meet(box, p); }) && !meet(box, board) && !(pot.height && meet(box, pot))) {
          bet.style.left = (100 * x / W) + '%'; bet.style.top = (100 * y / H) + '%'; return;
        }
      }
    });
  }

  /* A line of talk goes on the free side of its own seat: above it, below
     it, then beside it, the first place that touches no plate, card, bet,
     the board, the pot or the moves and stays in view. If none fits it
     shortens to one line, and if that does not fit either it is not drawn
     on the felt; the whole line is always in Moves and the seat's details. */
  function placeTalk(wrap) {
    var area = wrap.getBoundingClientRect();
    var blocks = Array.prototype.map.call(wrap.querySelectorAll('.pk-plate, .pk-card, .pk-bet, .pk-board, .pk-pot, .pk-controls:not([hidden]), .gm-side-toggle'), function (e) { return e.getBoundingClientRect(); })
      .filter(function (r) { return r.width && r.height; });
    function meet(a, b) { return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom; }
    wrap.querySelectorAll('.pk-say').forEach(function (say) {
      var seat = say.parentElement, sr = seat.getBoundingClientRect();
      function tryPlace() {
        say.style.left = '0px'; say.style.top = '0px'; say.style.right = 'auto'; say.style.bottom = 'auto'; say.style.transform = 'none'; say.style.margin = '0';
        var w = say.offsetWidth, h = say.offsetHeight, mid = sr.left + sr.width / 2;
        var spots = [[mid - w / 2, sr.top - h - 4], [mid - w / 2, sr.bottom + 4], [sr.left - w - 4, sr.bottom - h - 4], [sr.right + 4, sr.bottom - h - 4], [sr.left - w - 4, sr.top], [sr.right + 4, sr.top]];
        for (var n = 0; n < spots.length; n++) {
          var x = Math.max(area.left + 4, Math.min(spots[n][0], area.right - w - 4)), y = spots[n][1];
          var box = { left: x - 2, right: x + w + 2, top: y - 2, bottom: y + h + 2 };
          if (y < area.top + 2 || y + h > area.bottom - 2) continue;
          if (blocks.some(function (b) { return meet(box, b); })) continue;
          say.style.left = (x - sr.left) + 'px'; say.style.top = (y - sr.top) + 'px'; return true;
        }
        return false;
      }
      say.hidden = false;
      if (tryPlace()) return;
      say.classList.add('is-short');
      if (tryPlace()) return;
      say.hidden = true;
    });
  }

  function drawLog(t) {
    var log = q('log'), h = t.hand;
    if (!h) { log.innerHTML = '<li class="pk-empty">No hand in play.</li>'; return; }
    var street = null, person = t.seats.some(function (s) { return s.kind === 'person' && !s.left; }), html = '<li class="pk-log-head">Hand ' + h.number + '</li>';
    h.actions.forEach(function (a) {
      if (a.street !== street) { street = a.street; if (street !== 'preflop') html += '<li class="pk-log-street">' + street + '</li>'; }
      html += '<li class="pk-log-move"><span class="pk-log-what">' + esc(moveWords(a, t.seats[a.seat].name)) + '</span>' +
        (a.seconds != null ? '<span class="pk-log-time">' + a.seconds + 's</span>' : '') + (a.say ? '<q class="pk-log-say">' + esc(a.say) + '</q>' : '') +
        (a.reasoning && t.reveal && !person ? '<details class="pk-reason"><summary>Reasoning</summary><p>' + esc(a.reasoning) + '</p></details>' : '') + '</li>';
    });
    if (h.over && h.pots) h.pots.forEach(function (p) { html += '<li class="pk-log-win">' + esc(p.winners.map(function (w) { return t.seats[w].name; }).join(' and ')) + ' won ' + num(p.amount) + (p.hand ? ' with ' + esc(p.hand.toLowerCase()) : '') + '</li>'; });
    var box = log.parentElement, stick = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
    log.innerHTML = html; if (stick) box.scrollTop = box.scrollHeight;
  }
  function drawHistory(t) { q('history').innerHTML = t.history.length ? t.history.map(function (r) { return '<li><span class="pk-history-no">' + r.number + '</span> ' + esc(r.summary) + '</li>'; }).join('') : '<li class="pk-empty">None yet.</li>'; }
  function playerHtml(t, s) {
    var i = idx(t, s), over = t.status === 'finished';
    var figures = s.kind === 'person' ? '' : usageWords(s) + (s.moves ? ' · ' + Math.round(s.seconds / s.moves) + 's a move' : '') + (s.faults ? ' · ' + s.faults + ' moves made for it' : '');
    return '<div class="pk-player-head"><span class="pk-player-name">' + esc(s.name) + '</span><span class="pk-player-stack">' + num(s.stack) + '</span></div>' +
      '<div class="pk-player-what">' + (s.kind === 'person' ? 'You' : esc(s.provider + ' · ' + s.model)) + '</div>' +
      (s.bio ? '<p class="pk-bio">' + esc(s.bio) + '</p>' : '<p class="pk-bio pk-bio-none">No bio.</p>') +
      (s.say ? '<p class="pk-player-what">Said: “' + esc(s.say) + '”</p>' : '') +
      (figures ? '<div class="pk-player-what">' + figures + '</div>' : '') +
      (s.left ? '<div class="pk-player-what">Left with ' + num(s.stack) + '.</div>' : over ? '' :
        '<div class="pk-player-actions">' + (s.leaving ? '<span class="pk-player-what">Leaves after this hand.</span>' : '<span></span>') +
        '<button type="button" class="btn btn-sm" data-leave="' + i + '">' + (s.leaving ? 'Stay' : s.kind === 'person' ? 'Leave After Hand' : 'Remove After Hand') + '</button></div>');
  }
  function drawPlayers(t) {
    q('players').innerHTML = t.seats.map(function (s) { return '<li class="pk-player">' + playerHtml(t, s) + '</li>'; }).join('');
    var add = $('gm-view').querySelector('.pk-players-head [data-cmd="add"]');
    if (add) add.disabled = t.status === 'finished' || live(t).length >= 6 || t.seats.length >= 24;
    if (popSeat != null && $('gm-pop').matches(':popover-open')) $('gm-pop').innerHTML = playerHtml(t, t.seats[popSeat]);
  }

  function drawControls(t) {
    var c = q('controls'), h = t.hand, me = h && !h.over && h.acting != null && t.seats[h.acting].kind === 'person' ? t.seats[h.acting] : null;
    var l = me && t.status !== 'finished' ? legal(t, me) : null;
    c.hidden = !l; if (!l) return;
    var b = function (m) { return c.querySelector('[data-move="' + m + '"]'); };
    b('fold').hidden = !l.fold; b('check').hidden = !l.check; b('call').hidden = l.call == null; b('call').textContent = 'Call ' + num(l.call);
    var raise = q('raise'), range = q('range'), amount = q('amount');
    raise.hidden = l.minTo == null;
    if (l.minTo != null) {
      var key = h.number + ':' + h.actions.length;
      range.min = amount.min = l.minTo; range.max = amount.max = l.maxTo; range.step = 1;
      if (c.dataset.key !== key) { amount.value = range.value = l.minTo; c.dataset.key = key; }
      b('raise').textContent = (l.bet ? 'Bet ' : 'Raise to ') + num(amount.value);
      if (window.pudlFields) { window.pudlFields.refresh(range); window.pudlFields.refresh(amount); }
    }
  }
  function sizeTo(which) {
    var t = tables[route.id], h = t.hand; if (!h || h.acting == null || t.seats[h.acting].kind !== 'person') return;
    var me = t.seats[h.acting], l = legal(t, me), to;
    if (which === 'min') to = l.minTo; else if (which === 'all') to = l.maxTo;
    else { var pot = h.pot + t.seats.reduce(function (n, s) { return n + s.bet; }, 0) + (l.call || 0); to = h.currentBet + Math.round(which === 'half' ? pot / 2 : pot); }
    to = Math.max(l.minTo, Math.min(l.maxTo, to));
    q('amount').value = q('range').value = to;
    q('controls').querySelector('[data-move="raise"]').textContent = (l.bet ? 'Bet ' : 'Raise to ') + num(to);
    if (window.pudlFields) { window.pudlFields.refresh(q('range')); window.pudlFields.refresh(q('amount')); }
  }
  function personMove(kind) {
    var t = tables[route.id], h = t.hand; if (!h || h.over) return;
    var i = h.acting, l = legal(t, t.seats[i]);
    var m = { kind: kind, seconds: Math.max(1, Math.round((Date.now() - h.actingFrom) / 1000)) };
    if (kind === 'raise') m.to = Math.max(l.minTo, Math.min(l.maxTo, +q('amount').value || l.minTo));
    if ((kind === 'fold' && !l.fold) || (kind === 'check' && !l.check) || (kind === 'call' && l.call == null) || (kind === 'raise' && l.minTo == null)) return;
    apply(t, i, m); draw(); later(t, h.over ? Math.max(4 * t.pace, 3500) : t.pace / 2);
  }

  function drawStatus() {
    var el = $('gm-status');
    if (route.view === 'home') { el.innerHTML = '<span>' + Object.keys(tables).length + ' tables</span>'; return; }
    if (route.view === 'new') { var n = document.querySelectorAll('#gm-seat-rows .pk-seat-row').length; el.innerHTML = '<span>' + n + ' seats</span>'; return; }
    var t = tables[route.id], tok = totalTokens(t), acu = totalAcu(t);
    var words = 'Usage ' + num(tok) + ' tokens' + (acu ? ' · ' + acu.toFixed(2) + ' ACU' : '');
    el.innerHTML = '<span data-role="usage">' + words + '</span>' +
      (t.cap ? '<meter class="meter" min="0" max="' + t.cap + '" value="' + Math.min(tok, t.cap) + '" aria-label="Usage against the cap"></meter><span>Cap ' + num(t.cap) + '</span>' : '<span>No cap</span>');
  }

  function draw() {
    $('gm-window').hidden = closed; $('gm-closed').hidden = !closed;
    var t = route.view === 'table' ? tables[route.id] : null;
    $('gm-win-title').textContent = t ? t.title : route.view === 'new' ? 'New Table' : "Hold 'Em";
    $('gm-reopen-words').textContent = $('gm-win-title').textContent;
    $('gm-table-menu-wrap').hidden = !t || closed || t.status === 'finished';
    drawToolbar();
    if (route.view === 'table') drawTableState(t);
    if (route.view === 'home') drawHome();
    drawStatus();
  }

  /* The thinking clock counts between draws. */
  setInterval(function () {
    var t = route.view === 'table' ? tables[route.id] : null, c = document.querySelector('[data-role="clock"]');
    if (c && t && t.hand && t.hand.actingFrom) c.textContent = Math.round((Date.now() - t.hand.actingFrom) / 1000) + 's';
  }, 1000);

  /* === Routing =========================================================== */
  function go() {
    var hash = location.hash.replace(/^#/, ''), m = /^t=(\w+)$/.exec(hash);
    if (popSeat != null && $('gm-pop').matches(':popover-open')) $('gm-pop').hidePopover();
    lastToolbar = '';
    leave();
    if (m && tables[m[1]]) { route = { view: 'table', id: m[1] }; drawTable(); resume(); }
    else if (hash === 'new') { route = { view: 'new', id: null }; drawNew(); }
    else { route = { view: 'home', id: null }; drawHome(); }
    draw();
  }
  window.addEventListener('hashchange', go);

  /* === Events ============================================================ */
  document.addEventListener('click', function (e) {
    var el = e.target.closest('[data-cmd], [data-act], [data-move], [data-size], [data-info], [data-tab], [data-leave], [data-delete]');
    if (!el || el.disabled) return;
    var t = route.view === 'table' ? tables[route.id] : null;
    if (el.hasAttribute('data-move')) { personMove(el.getAttribute('data-move')); return; }
    if (el.hasAttribute('data-size')) { sizeTo(el.getAttribute('data-size')); return; }
    if (el.hasAttribute('data-tab')) {
      tab = el.getAttribute('data-tab');
      document.querySelectorAll('.pk-tabs [role="tab"]').forEach(function (x) { var on = x === el; x.setAttribute('aria-selected', String(on)); x.tabIndex = on ? 0 : -1; });
      document.querySelectorAll('.pk-tab-panel').forEach(function (p) { p.hidden = p.getAttribute('data-panel') !== tab; });
      return;
    }
    if (el.hasAttribute('data-info')) {
      var pop = $('gm-pop'), i = +el.getAttribute('data-info');
      if (pop.matches(':popover-open')) { pop.hidePopover(); if (popSeat === i) return; }
      popSeat = i; pop.innerHTML = playerHtml(t, t.seats[i]);
      if (!el.id) el.id = 'gm-info-' + i;
      pop.setAttribute('data-menu-anchor', el.id); pop.showPopover();
      var r = el.getBoundingClientRect(), w = pop.offsetWidth;
      pop.style.position = 'fixed'; pop.style.margin = '0';
      pop.style.left = Math.max(8, Math.min(r.left + r.width / 2 - w / 2, innerWidth - w - 8)) + 'px';
      pop.style.top = (r.bottom + pop.offsetHeight + 8 < innerHeight ? r.bottom + 6 : Math.max(8, r.top - pop.offsetHeight - 6)) + 'px';
      return;
    }
    if (el.hasAttribute('data-leave')) { var s = t.seats[+el.getAttribute('data-leave')]; s.leaving = !s.leaving; draw(); return; }
    if (el.hasAttribute('data-delete')) { confirmDelete(el.getAttribute('data-delete')); return; }
    var cmd = el.getAttribute('data-cmd') || el.getAttribute('data-act');
    switch (cmd) {
      case 'new': location.hash = 'new'; break;
      case 'home': location.hash = ''; break;
      case 'create': create(); break;
      case 'add-seat': { var rows = $('gm-seat-rows'), last = rows.lastElementChild; rows.appendChild(seatRow('model', last.querySelector('[data-f="provider"]').value, last.querySelector('[data-f="model"]').value)); numberSeats(); break; }
      case 'remove-seat': el.closest('.pk-seat-row').remove(); numberSeats(); break;
      case 'reveal': t.reveal = !t.reveal; draw(); break;
      case 'side': { var on = !$('gm-window').classList.contains('show-side'); $('gm-window').classList.toggle('show-side', on); el.setAttribute('aria-pressed', String(on)); break; }
      case 'play':
        if (t.status === 'playing') t.pausing = true; else { t.status = 'playing'; t.pausing = false; step(t); }
        draw(); break;
      case 'end': t.ending = !t.ending; if (t.ending && t.status === 'paused') { finish(t); } draw(); break;
      case 'add': openAdd(t); break;
      case 'settings': openSettings(t); break;
      case 'delete': confirmDelete(t.id); break;
    }
  });
  document.addEventListener('click', function (e) {
    var sw = e.target.closest('.switch'); if (sw) sw.setAttribute('aria-checked', String(sw.getAttribute('aria-checked') !== 'true'));
  });
  document.addEventListener('input', function (e) {
    if (e.target.matches('[data-role="range"], [data-role="amount"]')) {
      var t = tables[route.id];
      if (!t || !t.hand || t.hand.acting == null || t.seats[t.hand.acting].kind !== 'person') return;
      var other = q(e.target.getAttribute('data-role') === 'range' ? 'amount' : 'range');
      other.value = e.target.value; if (window.pudlFields) window.pudlFields.refresh(other);
      q('controls').querySelector('[data-move="raise"]').textContent = (legal(t, t.seats[t.hand.acting]).bet ? 'Bet ' : 'Raise to ') + num(e.target.value);
    }
  });

  function openAdd(t) {
    var box = $('gm-add-seat'); box.innerHTML = '';
    var person = t.seats.some(function (s) { return s.kind === 'person' && !s.left; });
    var row = seatRow('model', 'claude', 'Sonnet 5.5', person);
    row.querySelector('[data-act="remove-seat"]').remove(); row.querySelector('.pk-seat-no').remove();
    box.appendChild(row); $('gm-add').showModal();
  }
  $('gm-add-cancel').addEventListener('click', function () { $('gm-add').close(); });
  $('gm-add-form').addEventListener('submit', function (e) {
    e.preventDefault();
    var t = tables[route.id], r = $('gm-add-seat'), v = function (k) { return r.querySelector('[data-f="' + k + '"]').value.trim(); };
    var s = v('kind') === 'person' ? seat('person', v('name') || 'You', null, null, t.start, 0, v('bio')) : seat('model', v('name') || pick(NEW_NAMES), v('provider'), v('model'), t.start, 0, v('bio') || pick(NEW_BIOS));
    s.buyIn = t.start; t.seats.push(s); $('gm-add').close(); tab = 'players'; drawTable(); draw();
  });

  function openSettings(t) {
    $('gm-settings-body').innerHTML = settingsFields(t, 'gm-set');
    $('gm-settings').showModal();
  }
  $('gm-settings-cancel').addEventListener('click', function () { $('gm-settings').close(); });
  $('gm-settings-form').addEventListener('submit', function (e) {
    e.preventDefault();
    var t = tables[route.id], f = function (k) { return $('gm-settings-body').querySelector('[data-f="' + k + '"]').value; };
    t.pace = +f('pace'); t.turn = +f('turn') || t.turn; t.cap = +f('cap') || null; t.talk = $('gm-set-talk').getAttribute('aria-checked') === 'true';
    $('gm-settings').close(); draw();
  });

  var deleting = null;
  function confirmDelete(id) { deleting = id; $('gm-confirm-text').textContent = 'Delete ' + tables[id].title + '?'; $('gm-confirm').returnValue = ''; $('gm-confirm').showModal(); }
  $('gm-confirm').addEventListener('close', function () {
    if ($('gm-confirm').returnValue !== 'ok' || !deleting) return;
    clearTimeout(timers[deleting]); delete tables[deleting]; deleting = null;
    if (location.hash) location.hash = ''; else go();
  });

  /* Closing a table's window, or leaving it for the list, pauses it at
     once, mid-hand. Opening it again never restarts it: only Play does. */
  function leave() { var t = route.view === 'table' ? tables[route.id] : null; if (t && t.status === 'playing') { clearTimeout(timers[t.id]); t.status = 'paused'; t.pausing = false; } }
  $('gm-close').addEventListener('click', function () { leave(); closed = true; draw(); });
  $('gm-reopen').addEventListener('click', function () { closed = false; draw(); });
  function resume() { var t = route.view === 'table' ? tables[route.id] : null; if (t && running(t)) { if (t.hand && t.hand.acting != null) t.hand.actingFrom = Date.now(); later(t, 300); } }

  /* === The host: launcher, Table menu and the first-ask toast ============ */
  /* The launcher, as Dinah's lists it: a category list and its entries. A
     game is an extension of its own, found under Games. */
  var LAUNCH = [
    ['documents', 'Diagrams', 'diagram'], ['documents', 'Docs', 'document'], ['documents', 'Editor', 'file'], ['documents', 'Files', 'folder'], ['documents', 'Slides', 'image'],
    ['chats', 'Org Chart', 'branch'], ['terminals', 'Terminal', 'terminal'], ['tools', 'Git', 'commit'], ['games', 'Hold \'Em', 'diamond'], ['settings', 'Settings', 'gear']
  ];
  var CATS = [['', 'All'], ['documents', 'Documents'], ['chats', 'Chats'], ['terminals', 'Terminals'], ['tools', 'Tools'], ['games', 'Games'], ['settings', 'Settings']];
  var launchCat = 'games';
  function drawLauncher() {
    var find = $('gm-launcher-find').value.trim().toLowerCase();
    $('gm-launcher-cats').innerHTML = CATS.map(function (c) {
      var n = LAUNCH.filter(function (e) { return !c[0] || e[0] === c[0]; }).length;
      return '<li class="md-row"><button type="button" class="start-category" data-cat="' + c[0] + '" aria-current="' + (c[0] === launchCat) + '"><span>' + c[1] + '</span><span class="gm-tab-count">' + n + '</span></button></li>';
    }).join('');
    $('gm-launcher-items').innerHTML = LAUNCH.filter(function (e) { return (!launchCat || e[0] === launchCat) && (!find || e[1].toLowerCase().indexOf(find) >= 0); }).sort(function (a, b) { return a[1].localeCompare(b[1]); }).map(function (e) {
      return '<li class="md-row"><button type="button" class="menu-action md-item start-item" data-launch="' + esc(e[1]) + '">' + glyph(e[2]) + '<span class="start-name">' + esc(e[1]) + '</span></button></li>';
    }).join('');
  }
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
    $('gm-launcher').hidePopover();
    if (l.getAttribute('data-launch') === 'Hold \'Em') { closed = false; if (location.hash) location.hash = ''; else go(); }
  });

  /* The table window's own Table menu, in Dinah's bar while it is open. */
  $('gm-table-menu').addEventListener('beforetoggle', function (e) {
    if (e.newState !== 'open') return;
    var t = tables[route.id], playing = t.status === 'playing';
    function row(cmd, words, g, off) { return '<button type="button" class="menu-action" data-cmd="' + cmd + '"' + (off ? ' disabled' : '') + '>' + glyph(g) + esc(words) + '</button>'; }
    this.innerHTML = row('play', playing ? 'Pause' : 'Play', playing ? 'pause' : 'play', t.pausing || t.ending) +
      row('end', t.ending ? 'Keep Playing' : 'End Game', 'flag') +
      row('add', 'Add a Player…', 'plus', live(t).length >= 6 || t.seats.length >= 24) + '<hr class="menu-sep">' +
      row('settings', 'Settings…', 'gear') + row('delete', 'Delete Table…', 'bin');
    $('gm-table-menu-btn').setAttribute('aria-expanded', 'true');
    var r = $('gm-table-menu-btn').getBoundingClientRect();
    this.style.position = 'fixed'; this.style.margin = '0'; this.style.inset = 'auto';
    this.style.left = Math.max(8, Math.min(r.left, innerWidth - 240)) + 'px'; this.style.top = (r.bottom + 4) + 'px';
  });
  $('gm-table-menu').addEventListener('toggle', function (e) { if (e.newState === 'closed') $('gm-table-menu-btn').setAttribute('aria-expanded', 'false'); });
  $('gm-table-menu').addEventListener('click', function (e) { if (e.target.closest('[data-cmd]')) this.hidePopover(); });

  /* The first time in a run of Dinah that an extension asks a model, Dinah
     says which extension and which providers, once. It is the host's own
     toast, in the host window, and it waits until it is dismissed. */
  var asked = {}, quiet = {};
  function firstAsk(t) {
    var ext = 'Hold \'Em';
    if (asked[ext] || quiet[ext]) return;
    asked[ext] = true;
    var provs = [];
    t.seats.forEach(function (s) { if (s.kind === 'model' && !s.left && provs.indexOf(s.provider) < 0) provs.push(s.provider); });
    var words = provs.length > 1 ? provs.slice(0, -1).join(', ') + ' and ' + provs[provs.length - 1] : provs[0];
    var toast = document.createElement('div');
    toast.className = 'toast'; toast.setAttribute('role', 'status'); toast.dataset.toastSticky = '';
    toast.innerHTML = '<div class="toast-text"><strong>' + esc(ext) + ' is using your models</strong>Its players\' moves count toward your ' + esc(words) + ' usage.' +
      '<label class="check"><input type="checkbox" data-quiet> Don\'t show this again</label></div>' +
      '<button type="button" class="toast-close" aria-label="Dismiss" title="Dismiss"></button>';
    toast.querySelector('.toast-close').addEventListener('click', function () { if (toast.querySelector('[data-quiet]').checked) quiet[ext] = true; toast.remove(); });
    $('gm-toasts').appendChild(toast);
  }

  /* The review bar. */
  $('gm-theme').addEventListener('click', function () {
    var dark = document.documentElement.dataset.theme !== 'dark';
    document.documentElement.dataset.theme = dark ? 'dark' : 'light'; this.textContent = dark ? 'Light' : 'Dark';
  });
  $('gm-size').addEventListener('change', function () { $('gm-desk').dataset.size = this.value; });

  window.__games = { tables: tables, playing: function (id) { return running(tables[id]) && shown(tables[id]); } };
  go();
  document.documentElement.dataset.mockReady = 'true';
})();
