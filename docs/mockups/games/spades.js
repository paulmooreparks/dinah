/* Spades mockup. Four seats in two partnerships, North and South against
   East and West. Everything is invented, and a small engine plays the model
   seats at random among their legal cards; nothing calls a provider.
   Addresses: no hash is the Spades window, #new is a new table and
   #t=<id> is a table. The host's parts are host.js, shared with Hold 'Em. */
(function () {
  'use strict';

  var PROVIDERS = [
    { id: 'claude', name: 'Claude', unit: 'tokens', models: ['Fable 5.2', 'Opus 5.5', 'Sonnet 5.5', 'Haiku 5.5'] },
    { id: 'codex', name: 'Codex', unit: 'tokens', models: ['Default'] },
    { id: 'ollama', name: 'Ollama', unit: 'tokens', models: ['qwen3:32b', 'gemma3:27b'] },
    { id: 'devin', name: 'Devin', unit: 'ACU', models: ['Default'] }
  ];
  var PACES = [[400, 'Quick'], [900, 'Steady'], [2000, 'Slow']];
  var SEATS = ['South', 'West', 'North', 'East'];
  var SIDES = ['North and South', 'East and West'];
  var SUIT = { s: ['♠', 'spades'], h: ['♥', 'hearts'], c: ['♣', 'clubs'], d: ['♦', 'diamonds'] };
  var RANKS = '23456789TJQKA', RNAME = { A: 'ace', K: 'king', Q: 'queen', J: 'jack', T: 'ten', '9': 'nine', '8': 'eight', '7': 'seven', '6': 'six', '5': 'five', '4': 'four', '3': 'three', '2': 'two' };
  var TALK = ['Partner, I trust you completely. Mostly.', 'That trick was a gift. Thank you.', 'Spades are a state of mind.', 'Count the bags, not the tricks.',
    'I bid what I see, and I see a lot.', 'Nil is a promise. I keep promises.', 'Quiet hands win games.', 'Your lead, and I already know it.'];

  var $ = function (id) { return document.getElementById(id); };
  var esc = gmHost.esc, glyph = gmHost.glyph;
  function num(n) { return Number(n || 0).toLocaleString('en-US'); }
  function pick(a) { return a[Math.floor(Math.random() * a.length)]; }
  function provider(id) { return PROVIDERS.filter(function (p) { return p.id === id; })[0]; }
  function side(i) { return i % 2; }
  function usageWords(s) { return s.kind === 'person' ? '' : s.unit === 'ACU' ? s.usage.toFixed(2) + ' ACU' : num(s.usage) + ' tokens'; }
  function seat(kind, name, prov, model, usage, bio) {
    var p = provider(prov) || {};
    return { kind: kind, name: name, provider: p.name || '', model: model || '', unit: p.unit || 'tokens', usage: usage || 0, bio: bio || '', say: null };
  }

  /* === The tables ======================================================== */
  var tables = {
    s1: { id: 's1', title: 'Sunday Spades', limit: 100, pace: 900, turn: 120, cap: null, talk: true, status: 'playing', pausing: false, ending: false, hands: 6,
      score: [312, 268], bags: [4, 7], history: [],
      seats: [seat('person', 'You', null, null, 0, 'Counts trumps out loud.'),
        seat('model', 'Rafe Dunmore', 'codex', 'Default', 88210, 'Plays the player, never the cards.'),
        seat('model', 'Odile Varga', 'claude', 'Opus 5.5', 121400, 'Learned the game on a night train. Still plays like the train is late.'),
        seat('model', 'Nell Quist', 'ollama', 'qwen3:32b', 99320, 'Tells everyone the truth, which nobody believes.')] },
    s2: { id: 's2', title: 'Model Spades', limit: 100, pace: 900, turn: 120, cap: 1000000, talk: true, status: 'paused', pausing: false, ending: false, hands: 11,
      score: [402, 377], bags: [6, 2], history: [],
      seats: [seat('model', 'Cass Ferrante', 'claude', 'Sonnet 5.5', 210330, 'Raises the stakes when bored. Gets bored quickly.'),
        seat('model', 'Lutz Amberley', 'ollama', 'gemma3:27b', 180020, 'Keeps a notebook on every opponent and reads it aloud.'),
        seat('model', 'Ysolde Brant', 'claude', 'Fable 5.2', 240115, 'Retired from chess for being too aggressive.'),
        seat('model', 'Bram Okonkwo', 'devin', 'Default', 0.61, 'Builds a plan for every hand, then changes it.')] },
    s3: { id: 's3', title: 'Long Night', limit: 100, pace: 900, turn: 120, cap: null, talk: false, status: 'finished', hands: 100, score: [488, 471], bags: [3, 8], history: [], byLimit: true,
      seats: [seat('model', 'Cass Ferrante', 'claude', 'Sonnet 5.5', 1210330), seat('model', 'Lutz Amberley', 'ollama', 'gemma3:27b', 980020),
        seat('model', 'Ysolde Brant', 'claude', 'Fable 5.2', 1340115), seat('model', 'Rafe Dunmore', 'codex', 'Default', 1100400)] },
    s4: { id: 's4', title: 'Quick Game', limit: 100, pace: 900, turn: 120, cap: null, talk: true, status: 'finished', hands: 23, score: [362, 507], bags: [5, 1], history: [],
      seats: [seat('person', 'You', null, null, 0), seat('model', 'Nell Quist', 'ollama', 'qwen3:32b', 260330),
        seat('model', 'Odile Varga', 'claude', 'Opus 5.5', 301400), seat('model', 'Rafe Dunmore', 'codex', 'Default', 244980)] }
  };
  Object.keys(tables).forEach(function (id) {
    var t = tables[id];
    for (var n = Math.max(1, t.hands - 9); n <= t.hands; n++) t.history.unshift({ number: n, summary: SIDES[n % 2] + (n % 3 ? ' made ' + (5 + n % 4) + ' of ' + (5 + n % 4) : ' fell short by 1') + '; ' + SIDES[(n + 1) % 2] + ' made ' + (4 + n % 3) });
  });

  /* === The engine ======================================================== */
  function suitOf(c) { return c.charAt(1); }
  function rankOf(c) { return RANKS.indexOf(c.charAt(0)); }
  var ORDER = 'shcd';
  function sortHand(h) { return h.sort(function (a, b) { return ORDER.indexOf(suitOf(a)) - ORDER.indexOf(suitOf(b)) || rankOf(b) - rankOf(a); }); }
  function deal(t) {
    var deck = []; RANKS.split('').forEach(function (r) { 'shdc'.split('').forEach(function (s) { deck.push(r + s); }); });
    for (var i = deck.length - 1; i > 0; i--) { var j = Math.floor(Math.random() * (i + 1)); var x = deck[i]; deck[i] = deck[j]; deck[j] = x; }
    var dealer = t.hand ? (t.hand.dealer + 1) % 4 : 0;
    t.hands += 1;
    t.hand = { number: t.hands, dealer: dealer, phase: 'bid', bids: [null, null, null, null], cards: [0, 1, 2, 3].map(function (k) { return sortHand(deck.slice(k * 13, k * 13 + 13)); }),
      trick: [], leader: (dealer + 1) % 4, turn: (dealer + 1) % 4, tricks: [0, 0, 0, 0], broken: false, log: [], result: null, acting: (dealer + 1) % 4, actingFrom: Date.now() };
    t.seats.forEach(function (s) { s.say = null; });
  }
  function legal(t, i) {
    var h = t.hand, mine = h.cards[i];
    if (!h.trick.length) {
      var plain = mine.filter(function (c) { return suitOf(c) !== 's'; });
      return h.broken || !plain.length ? mine.slice() : plain;
    }
    var led = suitOf(h.trick[0].card), follow = mine.filter(function (c) { return suitOf(c) === led; });
    return follow.length ? follow : mine.slice();
  }
  function bidWords(b) { return b === 'nil' ? 'Nil' : String(b); }
  function contract(h, sd) { return [0, 1, 2, 3].filter(function (i) { return side(i) === sd && h.bids[i] != null && h.bids[i] !== 'nil'; }).reduce(function (n, i) { return n + h.bids[i]; }, 0); }
  function taken(h, sd) { return h.tricks[sd] + h.tricks[sd + 2]; }
  function charge(t, i) { var s = t.seats[i]; if (s.kind === 'model') s.usage += s.unit === 'ACU' ? 0.01 : 900 + Math.floor(Math.random() * 900); }
  function talk(t, i, a) { if (t.talk && t.seats[i].kind === 'model' && Math.random() < 0.3) { a.say = pick(TALK); t.seats[i].say = a.say; } }

  function bid(t, i, b) {
    var h = t.hand, a = { seat: i, kind: 'bid', bid: b, seconds: 2 + Math.floor(Math.random() * 6) };
    h.bids[i] = b; charge(t, i); talk(t, i, a); h.log.push(a);
    h.turn = (i + 1) % 4;
    if (h.bids.every(function (x) { return x != null; })) { h.phase = 'play'; h.turn = h.leader; }
    h.acting = h.turn; h.actingFrom = Date.now();
  }
  function play(t, i, card) {
    var h = t.hand, a = { seat: i, kind: 'play', card: card, seconds: 2 + Math.floor(Math.random() * 6) };
    h.cards[i].splice(h.cards[i].indexOf(card), 1);
    if (suitOf(card) === 's') h.broken = true;
    h.trick.push({ seat: i, card: card }); charge(t, i); talk(t, i, a); h.log.push(a);
    if (h.trick.length < 4) { h.turn = (i + 1) % 4; h.acting = h.turn; h.actingFrom = Date.now(); return; }
    var led = suitOf(h.trick[0].card), best = h.trick[0];
    h.trick.forEach(function (p) {
      var trumps = suitOf(p.card) === 's', bestTrumps = suitOf(best.card) === 's';
      if ((trumps && !bestTrumps) || (suitOf(p.card) === suitOf(best.card) && rankOf(p.card) > rankOf(best.card) && (trumps || suitOf(p.card) === led))) best = p;
    });
    h.tricks[best.seat] += 1; h.winner = best.seat; h.acting = null;
    h.log.push({ seat: best.seat, kind: 'wins' });
  }
  function clearTrick(t) {
    var h = t.hand; h.trick = []; h.leader = h.turn = h.winner; h.winner = null;
    if (!h.cards[0].length) { score(t); return; }
    h.acting = h.turn; h.actingFrom = Date.now();
  }
  function score(t) {
    var h = t.hand, lines = [];
    [0, 1].forEach(function (sd) {
      var bid = contract(h, sd), got = 0, change = 0;
      [sd, sd + 2].forEach(function (i) {
        if (h.bids[i] === 'nil') { change += h.tricks[i] ? -100 : 100; got += 0; t.bags[sd] += h.tricks[i]; }
        else got += h.tricks[i];
      });
      if (got >= bid) { change += 10 * bid + (got - bid); t.bags[sd] += got - bid; } else change -= 10 * bid;
      if (t.bags[sd] >= 10) { t.bags[sd] -= 10; change -= 100; }
      t.score[sd] += change;
      lines.push({ side: sd, bid: bid, got: got, change: change });
    });
    h.phase = 'over'; h.acting = null; h.result = lines;
    t.history.unshift({ number: h.number, summary: lines.map(function (l) { return SIDES[l.side] + (l.got >= l.bid ? ' made ' : ' fell short, ') + l.got + ' of ' + l.bid + ', ' + (l.change >= 0 ? '+' : '−') + Math.abs(l.change); }).join('; ') });
    if (Math.max(t.score[0], t.score[1]) >= 500 && t.score[0] !== t.score[1]) t.over = true;
    else if (t.hands >= t.limit) { t.over = true; t.byLimit = true; }
    if (t.cap && totalTokens(t) >= t.cap) t.pausing = true;
  }
  function finish(t) { t.status = 'finished'; t.pausing = false; t.ending = false; t.hand = null; }

  var timers = {}, route = { view: 'home', id: null }, closed = false, tab = 'moves', popSeat = null, lastToolbar = '', lastHome = '';
  function running(t) { return t.status === 'playing'; }
  function shown(t) { return !closed && route.view === 'table' && route.id === t.id; }
  function later(t, ms) { clearTimeout(timers[t.id]); timers[t.id] = setTimeout(function () { step(t); }, ms); }
  function step(t) {
    if (!running(t) || !shown(t)) return;
    var h = t.hand;
    if (!h || h.phase === 'over') {
      if (t.over || t.ending) { finish(t); draw(); return; }
      if (t.pausing) { t.status = 'paused'; t.pausing = false; draw(); return; }
      deal(t); draw(); later(t, t.pace); return;
    }
    if (h.winner != null) { clearTrick(t); draw(); later(t, h.phase === 'over' ? Math.max(4 * t.pace, 3500) : t.pace / 2); return; }
    var i = h.turn, s = t.seats[i];
    if (s.kind === 'person') { draw(); return; }
    clearTimeout(timers[t.id]);
    timers[t.id] = setTimeout(function () {
      if (!running(t) || !shown(t) || t.hand !== h || h.turn !== i) return;
      gmHost.firstAsk('Spades', provs(t));
      if (h.phase === 'bid') { var high = h.cards[i].filter(function (c) { return rankOf(c) >= 10 || suitOf(c) === 's'; }).length; bid(t, i, high <= 2 && Math.random() < 0.3 ? 'nil' : Math.max(1, Math.min(13, Math.round(high * 0.6)))); }
      else play(t, i, pick(legal(t, i)));
      draw(); later(t, h.winner != null ? Math.max(1200, t.pace) : t.pace / 2);
    }, t.pace);
  }
  function provs(t) { var p = []; t.seats.forEach(function (s) { if (s.kind === 'model' && p.indexOf(s.provider) < 0) p.push(s.provider); }); return p; }
  function totalTokens(t) { return t.seats.reduce(function (n, s) { return n + (s.kind === 'model' && s.unit === 'tokens' ? s.usage : 0); }, 0); }
  function totalAcu(t) { return t.seats.reduce(function (n, s) { return n + (s.unit === 'ACU' ? s.usage : 0); }, 0); }

  /* Sunday Spades opens on the person's bid: West 3, North 4, East 2. */
  (function () {
    var t = tables.s1; t.hand = { dealer: 3 }; t.hands = 6; deal(t);
    var h = t.hand; h.dealer = 0; h.leader = 1;
    h.cards[0] = sortHand(['As', 'Qs', '9s', '4s', 'Kh', '7h', '3h', 'Ac', 'Jc', '8c', '5c', 'Qd', '6d']);
    var rest = []; RANKS.split('').forEach(function (r) { 'shdc'.split('').forEach(function (s) { if (h.cards[0].indexOf(r + s) < 0) rest.push(r + s); }); });
    rest.sort(function () { return Math.random() - 0.5; });
    [1, 2, 3].forEach(function (k) { h.cards[k] = sortHand(rest.slice((k - 1) * 13, k * 13)); });
    h.turn = 1; h.acting = 1;
    bid(t, 1, 3); t.seats[1].say = h.log[0].say = 'Three, and not one trick more.'; bid(t, 2, 4); bid(t, 3, 2);
    t.seats.forEach(function (s, i) { if (i !== 1) s.say = null; });
    h.log.forEach(function (a) { if (a.seat !== 1) a.say = null; });
  })();
  /* Model Spades opens part way through its twelfth hand. */
  (function () {
    var t = tables.s2; t.hands = 11; deal(t);
    var h = t.hand;
    for (var k = 0; k < 4; k++) bid(t, h.turn, [3, 'nil', 4, 3][k]);
    for (var n = 0; n < 9; n++) { play(t, h.turn, pick(legal(t, h.turn))); if (h.winner != null) clearTrick(t); }
    t.seats.forEach(function (s) { s.say = null; });
  })();

  /* === Drawing =========================================================== */
  function stateOf(t) {
    if (t.status === 'finished') return ['Finished', 'muted', 'flag'];
    if (t.ending) return ['Ending after hand', 'warn', 'flag'];
    if (t.pausing) return ['Pausing after hand', 'warn', 'pause'];
    if (t.status === 'paused') return ['Paused', 'muted', 'pause'];
    return ['Playing', 'positive', 'play'];
  }
  function tb(cmd, words, g, o) {
    o = o || {};
    return '<button type="button" class="btn btn-sm' + (o.primary ? ' btn-primary' : '') + '" data-cmd="' + cmd + '"' + (o.disabled ? ' disabled' : '') + ' title="' + esc(o.title || words) + '" aria-label="' + esc(words) + '">' + glyph(g) + '<span class="toolbar-words">' + esc(words) + '</span></button>';
  }
  /* Show Every Hand, as in Hold 'Em: off and explained while a person is seated. */
  function revealButton(t) {
    var person = t.seats.some(function (s) { return s.kind === 'person'; });
    var why = person ? "You are seated, so no seat's cards are shown" : 'Show Every Hand';
    return '<button type="button" class="btn btn-sm" data-cmd="reveal" aria-pressed="' + !!t.reveal + '"' + (person ? ' disabled' : '') + ' title="' + esc(why) + '" aria-label="Show Every Hand">' + glyph('eye') + '<span class="toolbar-words">Show Every Hand</span></button>';
  }
  function drawToolbar() {
    var html;
    if (route.view === 'home') html = '<div class="toolbar-group gm-end" role="group" aria-label="Tables">' + tb('new', 'New Table', 'plus', { primary: true }) + '</div>';
    else if (route.view === 'new') html = '<div class="toolbar-group" role="group" aria-label="Go">' + tb('home', 'Tables', 'back') + '</div><div class="toolbar-group gm-end" role="group" aria-label="Table">' + tb('create', 'Open Table', 'play', { primary: true }) + '</div>';
    else {
      var t = tables[route.id], st = stateOf(t), playing = t.status === 'playing';
      html = '<div class="toolbar-group" role="group" aria-label="Go">' + tb('home', 'Tables', 'back') + '</div>' +
        '<span class="gm-state" data-tone="' + st[1] + '" title="' + st[0] + '">' + glyph(st[2]) + '<span class="gm-state-word">' + st[0] + '</span></span><span class="gm-meta" data-role="meta"></span>' +
        (t.status === 'finished' ? '<div class="toolbar-group gm-end" role="group" aria-label="Table">' + tb('delete', 'Delete', 'bin') + '</div>'
          : '<div class="toolbar-group gm-end" role="group" aria-label="Table">' + revealButton(t) + tb('settings', 'Settings', 'gear') + tb('end', t.ending ? 'Keep Playing' : 'End Game', t.ending ? 'triangle' : 'flag') +
            tb('play', playing ? 'Pause' : 'Play', playing ? 'pause' : 'play', { primary: !playing, disabled: t.pausing || t.ending, title: t.ending ? 'The game ends after this hand' : t.pausing ? 'Pausing after this hand' : null }) + '</div>');
    }
    if (html !== lastToolbar) { $('gm-toolbar').innerHTML = html; lastToolbar = html; }
    var meta = $('gm-toolbar').querySelector('[data-role="meta"]');
    if (meta) { var t2 = tables[route.id]; meta.textContent = 'Hand ' + (t2.hand ? t2.hand.number : t2.hands) + ' of ' + t2.limit; }
  }
  function card(c, cls) {
    if (!c) return '<span class="pk-card pk-card-back ' + (cls || '') + '" role="img" aria-label="a card face down"></span>';
    var r = c.charAt(0), s = SUIT[c.charAt(1)];
    return '<span class="pk-card ' + (cls || '') + (c.charAt(1) === 'h' || c.charAt(1) === 'd' ? ' pk-red' : '') + '" role="img" aria-label="' + RNAME[r] + ' of ' + s[1] + '"><span class="pk-rank" aria-hidden="true">' + (r === 'T' ? '10' : r) + '</span><span class="pk-suit" aria-hidden="true">' + s[0] + '</span></span>';
  }
  function words(c) { var r = c.charAt(0); return (r === 'T' ? '10' : r) + SUIT[c.charAt(1)][0]; }

  function drawHome() {
    var rows = Object.keys(tables).map(function (id) {
      var t = tables[id], st = stateOf(t), n = function (i) { return esc(t.seats[i].name); };
      return '<tr><td><a href="#t=' + id + '" class="pk-table-title">' + esc(t.title) + '</a></td><td class="gm-players">' + n(0) + ' and ' + n(2) + ' against ' + n(1) + ' and ' + n(3) + '</td>' +
        '<td class="pk-num">' + num(t.score[0]) + ' to ' + num(t.score[1]) + '</td><td class="pk-num">' + num(t.hands) + '</td>' +
        '<td><span class="gm-state" data-tone="' + st[1] + '">' + glyph(st[2]) + '<span class="gm-state-word">' + st[0] + '</span></span></td>' +
        '<td><button type="button" class="icon-btn danger" data-delete="' + id + '" aria-label="Delete ' + esc(t.title) + '" title="Delete">' + glyph('bin') + '</button></td></tr>';
    }).join('');
    var html = '<div class="gm-home"><section class="gm-tables" aria-labelledby="gm-tables-h"><h3 id="gm-tables-h">Tables</h3>' +
      (rows ? '<div class="data-table-wrap"><table class="data-table gm-table-grid"><thead><tr><th scope="col">Table</th><th scope="col">Partnerships</th><th scope="col" class="pk-num">Score</th><th scope="col" class="pk-num">Hands</th><th scope="col">State</th><th scope="col"><span class="visually-hidden">Delete</span></th></tr></thead><tbody>' + rows + '</tbody></table></div>' : '<p class="pk-empty">No tables.</p>') +
      '</section></div>';
    if (html !== lastHome || !$('gm-view').querySelector('.gm-home')) { $('gm-view').innerHTML = html; lastHome = html; }
  }

  /* === A new table: four seats, two partnerships, across from each other. */
  function providerOptions(sel) { return PROVIDERS.map(function (p) { return '<option value="' + p.id + '"' + (p.id === sel ? ' selected' : '') + '>' + p.name + '</option>'; }).join(''); }
  function modelOptions(pid, sel) { return (provider(pid) || PROVIDERS[0]).models.map(function (m) { return '<option' + (m === sel ? ' selected' : '') + '>' + esc(m) + '</option>'; }).join(''); }
  function seatRow(i, kind, prov, model) {
    var row = document.createElement('div');
    row.className = 'pk-seat-row sp-seat-row';
    row.innerHTML = '<span class="pk-seat-no">' + SEATS[i] + '</span>' +
      '<label class="form-label">Player<span class="form-select-wrap"><select class="form-select" data-f="kind"><option value="model">Model</option><option value="person">You</option></select></span></label>' +
      '<label class="form-label" data-model-only>Provider<span class="form-select-wrap"><select class="form-select" data-f="provider">' + providerOptions(prov) + '</select></span></label>' +
      '<label class="form-label" data-model-only>Model<span class="form-select-wrap"><select class="form-select" data-f="model">' + modelOptions(prov, model) + '</select></span></label>' +
      '<label class="check" data-model-only><input type="checkbox" data-f="thinking"> Thinking</label>' +
      '<label class="form-label pk-name-field">Name<input class="form-input" data-f="name" maxlength="24"></label>' +
      '<label class="form-label pk-bio-field">Bio<textarea class="form-textarea" rows="1" maxlength="400" data-f="bio"></textarea></label>';
    var k = row.querySelector('[data-f="kind"]'); k.value = kind;
    function byKind() {
      var person = k.value === 'person';
      row.querySelectorAll('[data-model-only]').forEach(function (e) { e.style.visibility = person ? 'hidden' : ''; });
      row.querySelector('[data-f="name"]').placeholder = person ? 'You' : 'Model chooses';
      row.querySelector('[data-f="bio"]').placeholder = person ? 'Optional' : 'Model writes it';
    }
    k.addEventListener('change', function () {
      if (k.value === 'person') document.querySelectorAll('.sp-pair [data-f="kind"]').forEach(function (o) { if (o !== k && o.value === 'person') { o.value = 'model'; o.dispatchEvent(new Event('change')); } });
      byKind();
    });
    row.querySelector('[data-f="provider"]').addEventListener('change', function () { row.querySelector('[data-f="model"]').innerHTML = modelOptions(this.value, null); });
    byKind();
    return row;
  }
  function talkSwitch(on, id) { return '<button type="button" class="switch" role="switch" id="' + id + '" aria-checked="' + on + '"><span class="switch-track"><span class="switch-thumb"></span></span>Talk between hands</button>'; }
  function settingsFields(t, prefix) {
    return '<label class="form-label">Pace<span class="form-select-wrap"><select class="form-select" data-f="pace">' + PACES.map(function (p) { return '<option value="' + p[0] + '"' + (p[0] === t.pace ? ' selected' : '') + '>' + p[1] + '</option>'; }).join('') + '</select></span></label>' +
      '<label class="form-label">Seconds to move<span class="number-field"><input class="form-input" type="number" min="15" max="900" data-f="turn" value="' + t.turn + '"></span></label>' +
      '<label class="form-label">Usage cap (tokens)<span class="number-field"><input class="form-input" type="number" min="0" step="100000" data-f="cap" placeholder="None" value="' + (t.cap || '') + '"></span></label>' +
      '<div class="gm-switch-cell">' + talkSwitch(!!t.talk, prefix + '-talk') + '</div>';
  }
  function drawNew() {
    $('gm-view').innerHTML = '<div class="gm-new">' +
      '<div class="gm-grid"><label class="form-label">Title<input class="form-input" data-f="title" placeholder="Friday Spades"></label></div>' +
      '<section aria-labelledby="sp-ns-h"><h3 id="sp-ns-h">North and South</h3><div class="gm-seats pk-seat-rows sp-pair" data-side="0"></div></section>' +
      '<section aria-labelledby="sp-ew-h"><h3 id="sp-ew-h">East and West</h3><div class="gm-seats pk-seat-rows sp-pair" data-side="1"></div></section>' +
      '<section aria-labelledby="gm-table-h"><h3 id="gm-table-h">Table</h3><div class="gm-grid" id="gm-new-settings">' +
        '<label class="form-label">Hand limit<span class="number-field"><input class="form-input" type="number" min="1" max="500" data-f="limit" value="100"></span></label>' +
        settingsFields({ pace: 900, turn: 120, cap: null, talk: true }, 'gm-new') +
      '</div></section></div>';
    var ns = document.querySelector('.sp-pair[data-side="0"]'), ew = document.querySelector('.sp-pair[data-side="1"]');
    ns.appendChild(seatRow(0, 'person', 'claude', 'Fable 5.2')); ns.appendChild(seatRow(2, 'model', 'claude', 'Opus 5.5'));
    ew.appendChild(seatRow(1, 'model', 'codex', 'Default')); ew.appendChild(seatRow(3, 'model', 'ollama', 'qwen3:32b'));
  }
  var NEW_NAMES = ['Pia Lorne', 'Teo Halvard', 'Mira Osk', 'Jem Callow'];
  function create() {
    var f = function (k) { return document.querySelector('.gm-new [data-f="' + k + '"]').value; };
    var id = 's' + (10 + Math.floor(Math.random() * 1000));
    var t = { id: id, title: f('title').trim() || 'Friday Spades', limit: Math.max(1, +f('limit') || 100), pace: +f('pace'), turn: +f('turn') || 120, cap: +f('cap') || null,
      talk: $('gm-new-talk').getAttribute('aria-checked') === 'true', status: 'playing', pausing: false, ending: false, hands: 0, score: [0, 0], bags: [0, 0], history: [], seats: [] };
    [0, 1, 2, 3].forEach(function (i) {
      var r = document.querySelectorAll('.sp-seat-row')[[0, 2, 1, 3].indexOf(i)], v = function (k) { return r.querySelector('[data-f="' + k + '"]').value.trim(); };
      t.seats[i] = v('kind') === 'person' ? seat('person', v('name') || 'You', null, null, 0, v('bio')) : seat('model', v('name') || NEW_NAMES[i], v('provider'), v('model'), 0, v('bio'));
    });
    tables[id] = t;
    location.hash = 't=' + id;
  }

  /* === A table =========================================================== */
  function q(r) { return $('gm-view').querySelector('[data-role="' + r + '"]'); }
  function drawTable() {
    $('gm-view').innerHTML =
      '<div class="pk-main sp-main">' +
        '<div class="pk-felt-wrap sp-wrap"><button type="button" class="icon-btn gm-side-toggle" data-cmd="side" aria-label="Moves, Hands and Players" title="Moves, Hands and Players" aria-pressed="false">' + glyph('list') + '</button>' +
          '<div class="sp-score" data-role="score"></div><div class="sp-reveal" data-role="reveal" hidden></div>' +
          '<div class="sp-felt" data-role="felt"><div class="sp-center" data-role="center"></div></div>' +
          '<div class="sp-hand" data-role="hand"></div>' +
        '</div>' +
        '<aside class="pk-side"><div class="tablist pk-tabs" role="tablist" aria-label="Beside the table">' +
          ['moves', 'hands', 'players'].map(function (k) { return '<button type="button" role="tab" data-tab="' + k + '" aria-selected="' + (tab === k) + '"' + (tab === k ? '' : ' tabindex="-1"') + '>' + { moves: 'Moves', hands: 'Hands', players: 'Players' }[k] + '</button>'; }).join('') + '</div>' +
          '<div class="pk-tab-panel" data-panel="moves"' + (tab === 'moves' ? '' : ' hidden') + '><ol class="pk-log" data-role="log"></ol></div>' +
          '<div class="pk-tab-panel" data-panel="hands"' + (tab === 'hands' ? '' : ' hidden') + '><ol class="pk-history" data-role="history"></ol></div>' +
          '<div class="pk-tab-panel" data-panel="players"' + (tab === 'players' ? '' : ' hidden') + '><ul class="pk-players" data-role="players"></ul></div>' +
        '</aside></div>';
    var wrap = $('gm-view').querySelector('.sp-wrap'), lastSize = '';
    new ResizeObserver(function () {
      var size = wrap.clientWidth + 'x' + wrap.clientHeight;
      if (size === lastSize || route.view !== 'table') return;
      lastSize = size; drawTableState(tables[route.id]);
    }).observe(wrap);
    drawTableState(tables[route.id]);
  }
  function sideMark(i) { return '<span class="pk-mark sp-side sp-side-' + side(i) + '" title="' + SIDES[side(i)] + '">' + (side(i) ? 'EW' : 'NS') + '</span>'; }
  function drawTableState(t) {
    var felt = q('felt'); if (!felt) return;
    var h = t.hand, over = t.status === 'finished';
    felt.querySelectorAll('.sp-seat').forEach(function (e) { e.remove(); });
    var me = t.seats.filter(function (s) { return s.kind === 'person'; })[0], base = me ? t.seats.indexOf(me) : 0;
    /* The person sits at the bottom; their partner across the table. */
    var spots = ['bottom', 'left', 'top', 'right'];
    t.seats.forEach(function (s, i) {
      var spot = spots[(i - base + 4) % 4], acting = h && h.phase !== 'over' && h.acting === i && !over;
      var bidText = h && h.bids[i] != null ? 'Bid ' + bidWords(h.bids[i]) + ' · Took ' + h.tricks[i] : h && h.phase === 'bid' ? 'No bid yet' : '&nbsp;';
      var state = acting ? (s.kind === 'person' ? (h.phase === 'bid' ? 'Your bid' : 'Your play') : 'Thinking <span data-role="clock"></span>') : h && h.dealer === i ? 'Dealer' : '';
      var el = document.createElement('div');
      el.className = 'sp-seat sp-at-' + spot + (acting ? ' is-acting' : '') + (s.kind === 'person' ? ' is-me' : '');
      el.dataset.seat = i;
      el.innerHTML = (s.say && h && h.phase !== 'over' && !over ? '<div class="pk-say" role="note" title="' + esc(s.say) + '">“' + esc(s.say) + '”</div>' : '') +
        '<div class="pk-plate sp-plate sp-plate-' + side(i) + '"><button type="button" class="icon-btn pk-info" data-info="' + i + '" aria-label="About ' + esc(s.name) + '" title="About ' + esc(s.name) + '">' + glyph('info') + '</button>' +
          '<div class="pk-name"><span class="pk-name-text">' + esc(s.name) + '</span></div>' +
          '<div class="pk-sub">' + sideMark(i) + ' ' + (s.kind === 'person' ? 'You' : '<span class="pk-prov">' + esc(s.provider) + ' · </span>' + esc(s.model)) + '</div>' +
          '<div class="pk-stack">' + bidText + '</div>' +
          '<div class="pk-usage">' + (usageWords(s) || '&nbsp;') + '</div>' +
          '<div class="pk-state">' + (state || '&nbsp;') + '</div></div>';
      felt.appendChild(el);
    });
    drawScore(t); drawReveal(t, !!me); drawCenter(t, base, spots); fitTrick(felt); drawHand(t, me ? base : -1);
    gmHost.placeTalk(felt.parentElement);
    drawLog(t); drawHistory(t); drawPlayers(t);
  }
  function drawScore(t) {
    var h = t.hand, el = q('score');
    function row(sd) {
      var names = esc(t.seats[sd].name) + ' and ' + esc(t.seats[sd + 2].name);
      var bid = h ? contract(h, sd) + ([sd, sd + 2].some(function (i) { return h.bids[i] === 'nil'; }) ? ' and Nil' : '') : '–';
      return '<tr><th scope="row">' + sideMark(sd) + ' <span class="sp-names">' + names + '</span></th><td class="pk-num">' + (h ? bid : '&nbsp;') + '</td><td class="pk-num">' + (h ? taken(h, sd) : '&nbsp;') + '</td><td class="pk-num">' + num(t.score[sd]) + '</td><td class="pk-num">' + t.bags[sd] + '</td></tr>';
    }
    el.innerHTML = '<table class="sp-score-table"><thead><tr><th scope="col"><span class="visually-hidden">Partnership</span></th><th scope="col" class="pk-num">Bid</th><th scope="col" class="pk-num">Took</th><th scope="col" class="pk-num">Score</th><th scope="col" class="pk-num">Bags</th></tr></thead><tbody>' + row(0) + row(1) + '</tbody></table>' +
      '<span class="sp-broken"' + (h ? '' : ' style="visibility: hidden"') + ' data-on="' + !!(h && h.broken) + '" title="' + (h && h.broken ? 'Spades are broken' : 'Spades are not broken') + '"><span class="sp-broken-mark" aria-hidden="true">♠</span>' + (h && h.broken ? 'Broken' : 'Not broken') + '</span>';
  }
  /* The middle of the felt: the trick in play, the person's bid, the end
     of a hand, or at the game's end the winning partnership. */
  function drawCenter(t, base, spots) {
    var h = t.hand, el = q('center');
    if (t.status === 'finished') {
      var win = t.score[0] === t.score[1] ? -1 : t.score[0] > t.score[1] ? 0 : 1;
      el.innerHTML = '<div class="pk-outcome sp-outcome" role="status"><p class="pk-outcome-title">' + (t.byLimit ? 'Ended at the hand limit · ' + num(t.hands) + ' hands' : 'Game over · ' + num(t.hands) + ' hands') + '</p>' +
        '<p class="pk-outcome-line sp-winner">' + glyph('tick') + '<span><strong>' + (win < 0 ? 'A tie' : SIDES[win] + ' win') + '</strong>, ' + num(Math.max(t.score[0], t.score[1])) + ' to ' + num(Math.min(t.score[0], t.score[1])) + '</span></p>' +
        (win >= 0 ? '<p class="pk-player-what">' + esc(t.seats[win].name) + ' and ' + esc(t.seats[win + 2].name) + '</p>' : '') + '</div>';
      return;
    }
    if (h && h.phase === 'over' && h.result) {
      el.innerHTML = '<div class="pk-outcome sp-outcome" role="status"><p class="pk-outcome-title">Hand ' + h.number + '</p>' + h.result.map(function (l) {
        return '<p class="pk-player-what">' + SIDES[l.side] + ': took ' + l.got + ' of ' + l.bid + ', ' + (l.change >= 0 ? '+' : '−') + Math.abs(l.change) + '</p>';
      }).join('') + '</div>';
      return;
    }
    var mine = h && h.acting != null && t.seats[h.acting].kind === 'person' && h.phase === 'bid';
    if (mine) {
      var b = '<button type="button" class="btn btn-sm" data-bid="nil">Nil</button>';
      for (var n = 1; n <= 13; n++) b += '<button type="button" class="btn btn-sm" data-bid="' + n + '">' + n + '</button>';
      el.innerHTML = '<div class="pk-controls sp-bids" role="group" aria-label="Your bid">' + b + '</div>';
      return;
    }
    var slots = '';
    for (var k = 0; k < 4; k++) {
      var play = h && h.trick.filter(function (p) { return (p.seat - base + 4) % 4 === k; })[0];
      var who = t.seats[(base + k) % 4].name.split(' ')[0];
      slots += '<div class="sp-slot sp-slot-' + spots[k] + (play && h.winner === play.seat ? ' is-winner' : '') + '">' + (play ? card(play.card) : '<span class="pk-card pk-slot" aria-hidden="true"></span>') + '<span class="sp-who">' + esc(who) + '</span></div>';
    }
    el.innerHTML = '<div class="sp-trick" aria-label="The trick">' + slots + '</div>';
  }
  /* The trick takes the free middle of the felt: if its cards would touch a
     plate it is drawn smaller, by a scale that depends only on the layout,
     so it does not change as cards are played. */
  function fitTrick(felt) {
    var trick = felt.querySelector('.sp-trick'); if (!trick) return;
    var plates = Array.prototype.map.call(felt.querySelectorAll('.pk-plate'), function (p) { return p.getBoundingClientRect(); });
    function meet(a, b) { return a.left < b.right + 4 && b.left < a.right + 4 && a.top < b.bottom + 4 && b.top < a.bottom + 4; }
    function clear() {
      return !Array.prototype.some.call(trick.querySelectorAll('.pk-card, .sp-who'), function (c) {
        var r = c.getBoundingClientRect(); return r.height && plates.some(function (p) { return meet(r, p); });
      });
    }
    /* A trick card is never less than half the height of a card in hand. */
    var main = felt.closest('.sp-main'), cs = getComputedStyle(main);
    var minScale = parseFloat(cs.getPropertyValue('--hcard-h')) / 2 / parseFloat(cs.getPropertyValue('--tcard-h'));
    /* The cross first; where the felt is short, a row across the middle,
       each card marked with who played it. */
    var layouts = ['', 'is-row'];
    for (var n = 0; n < layouts.length; n++) {
      trick.classList.toggle('is-row', layouts[n] === 'is-row');
      /* The cross shrinks only a little before the row is tried. */
      var least = layouts[n] ? minScale : Math.max(minScale, 0.8);
      for (var k = 1; k >= least - 0.001; k -= 0.05) {
        trick.style.setProperty('--tscale', Math.max(k, least).toFixed(3));
        if (clear()) return;
      }
    }
    trick.style.setProperty('--tscale', minScale.toFixed(3));
  }
  /* Show Every Hand, on a table with nobody seated: each seat's hand under
     the score, and each move's reasoning in Moves. */
  function drawReveal(t, person) {
    var el = q('reveal'), on = !!t.reveal && !person && t.hand && t.status !== 'finished';
    el.hidden = !on; if (!on) { el.innerHTML = ''; return; }
    el.innerHTML = t.seats.map(function (s, i) {
      var bySuit = 'shcd'.split('').map(function (u) {
        var c = t.hand.cards[i].filter(function (x) { return suitOf(x) === u; }).map(function (x) { return x.charAt(0) === 'T' ? '10' : x.charAt(0); });
        return c.length ? '<span class="sp-suit-run' + (u === 'h' || u === 'd' ? ' pk-red-text' : '') + '">' + SUIT[u][0] + ' ' + c.join(' ') + '</span>' : '';
      }).join('');
      return '<div class="sp-reveal-row"><span class="sp-reveal-name">' + sideMark(i) + ' ' + esc(s.name) + '</span>' + bySuit + '</div>';
    }).join('');
  }
  /* The person's own hand along the bottom; on their turn only the legal
     cards can be pressed, and the others are greyed. */
  function drawHand(t, me) {
    var el = q('hand');
    $('gm-view').querySelector('.sp-main').classList.toggle('has-person', me >= 0);
    if (me < 0 || !t.hand || t.status === 'finished') { el.innerHTML = ''; el.hidden = me < 0; return; }
    el.hidden = false;
    var h = t.hand, turn = h.phase === 'play' && h.acting === me && h.winner == null, ok = turn ? legal(t, me) : [];
    el.innerHTML = '<div class="sp-cards" role="group" aria-label="Your hand">' + h.cards[me].map(function (c) {
      var can = ok.indexOf(c) >= 0;
      return '<button type="button" class="sp-card-btn' + (turn && !can ? ' is-greyed' : '') + '" data-card="' + c + '"' + (can ? '' : ' disabled') + ' aria-label="Play the ' + RNAME[c.charAt(0)] + ' of ' + SUIT[c.charAt(1)][1] + '">' + card(c) + '</button>';
    }).join('') + '</div>';
  }
  function drawLog(t) {
    var log = q('log'), h = t.hand;
    if (!h) { log.innerHTML = '<li class="pk-empty">No hand in play.</li>'; return; }
    var html = '<li class="pk-log-head">Hand ' + h.number + '</li>';
    h.log.forEach(function (a) {
      var n = esc(t.seats[a.seat].name);
      html += '<li class="pk-log-move"><span class="pk-log-what">' + (a.kind === 'bid' ? n + ' bids ' + bidWords(a.bid) : a.kind === 'play' ? n + ' plays ' + words(a.card) : n + ' wins the trick') + '</span>' +
        (a.seconds != null ? '<span class="pk-log-time">' + a.seconds + 's</span>' : '') + (a.say ? '<q class="pk-log-say">' + esc(a.say) + '</q>' : '') +
        (t.reveal && a.kind !== 'wins' && !t.seats.some(function (x) { return x.kind === 'person'; }) ? '<details class="pk-reason"><summary>Reasoning</summary><p>' + (a.kind === 'bid' ? 'Counted the sure tricks and one likely one.' : 'Follow suit low; keep the high card for later.') + '</p></details>' : '') + '</li>';
    });
    var box = log.parentElement, stick = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
    log.innerHTML = html; if (stick) box.scrollTop = box.scrollHeight;
  }
  function drawHistory(t) { q('history').innerHTML = t.history.map(function (r) { return '<li><span class="pk-history-no">' + r.number + '</span> ' + esc(r.summary) + '</li>'; }).join(''); }
  function playerHtml(t, s) {
    var i = t.seats.indexOf(s);
    return '<div class="pk-player-head"><span class="pk-player-name">' + esc(s.name) + '</span><span class="pk-player-stack">' + SEATS[i] + '</span></div>' +
      '<div class="pk-player-what">' + (s.kind === 'person' ? 'You' : esc(s.provider + ' · ' + s.model)) + ' · ' + SIDES[side(i)] + '</div>' +
      (s.bio ? '<p class="pk-bio">' + esc(s.bio) + '</p>' : '<p class="pk-bio pk-bio-none">No bio.</p>') +
      (s.say ? '<p class="pk-player-what">Said: “' + esc(s.say) + '”</p>' : '') +
      (s.kind === 'model' ? '<div class="pk-player-what">' + usageWords(s) + '</div>' : '');
  }
  function drawPlayers(t) {
    q('players').innerHTML = t.seats.map(function (s) { return '<li class="pk-player">' + playerHtml(t, s) + '</li>'; }).join('');
    if (popSeat != null && $('gm-pop').matches(':popover-open')) $('gm-pop').innerHTML = playerHtml(t, t.seats[popSeat]);
  }
  function drawStatus() {
    var el = $('gm-status');
    if (route.view === 'home') { el.innerHTML = '<span>' + Object.keys(tables).length + ' tables</span>'; return; }
    if (route.view === 'new') { el.innerHTML = '<span>4 seats</span>'; return; }
    var t = tables[route.id], tok = totalTokens(t), acu = totalAcu(t);
    el.innerHTML = '<span>Usage ' + num(tok) + ' tokens' + (acu ? ' · ' + acu.toFixed(2) + ' ACU' : '') + '</span>' +
      (t.cap ? '<meter class="meter" min="0" max="' + t.cap + '" value="' + Math.min(tok, t.cap) + '" aria-label="Usage against the cap"></meter><span>Cap ' + num(t.cap) + '</span>' : '<span>No cap</span>');
  }
  function draw() {
    $('gm-window').hidden = closed; $('gm-closed').hidden = !closed;
    var t = route.view === 'table' ? tables[route.id] : null;
    $('gm-win-title').textContent = t ? t.title : route.view === 'new' ? 'New Table' : 'Spades';
    $('gm-reopen-words').textContent = $('gm-win-title').textContent;
    $('gm-table-menu-wrap').hidden = !t || closed || t.status === 'finished';
    drawToolbar();
    if (route.view === 'table') drawTableState(t);
    if (route.view === 'home') drawHome();
    drawStatus();
  }
  setInterval(function () {
    var t = route.view === 'table' ? tables[route.id] : null, c = document.querySelector('[data-role="clock"]');
    if (c && t && t.hand && t.hand.actingFrom) c.textContent = Math.round((Date.now() - t.hand.actingFrom) / 1000) + 's';
  }, 1000);

  /* === Routing, closing and pausing, as in Hold 'Em ======================= */
  function leave() { var t = route.view === 'table' ? tables[route.id] : null; if (t && t.status === 'playing') { clearTimeout(timers[t.id]); t.status = 'paused'; t.pausing = false; } }
  function resume() { var t = route.view === 'table' ? tables[route.id] : null; if (t && running(t)) { if (t.hand && t.hand.acting != null) t.hand.actingFrom = Date.now(); later(t, 300); } }
  function go() {
    var hash = location.hash.replace(/^#/, ''), m = /^t=(\w+)$/.exec(hash);
    if ($('gm-pop').matches(':popover-open')) $('gm-pop').hidePopover();
    lastToolbar = ''; leave();
    if (m && tables[m[1]]) { route = { view: 'table', id: m[1] }; drawTable(); resume(); }
    else if (hash === 'new') { route = { view: 'new', id: null }; drawNew(); }
    else { route = { view: 'home', id: null }; drawHome(); }
    draw();
  }
  window.addEventListener('hashchange', go);
  $('gm-close').addEventListener('click', function () { leave(); closed = true; draw(); });
  $('gm-reopen').addEventListener('click', function () { closed = false; draw(); });

  document.addEventListener('click', function (e) {
    var el = e.target.closest('[data-cmd], [data-bid], [data-card], [data-info], [data-tab], [data-delete]');
    if (!el || el.disabled) return;
    var t = route.view === 'table' ? tables[route.id] : null;
    if (el.hasAttribute('data-bid')) { var b = el.getAttribute('data-bid'); bid(t, t.hand.acting, b === 'nil' ? 'nil' : +b); draw(); later(t, t.pace / 2); return; }
    if (el.hasAttribute('data-card')) { var h = t.hand, c = el.getAttribute('data-card'); if (legal(t, h.acting).indexOf(c) < 0) return; play(t, h.acting, c); draw(); later(t, h.winner != null ? Math.max(1200, t.pace) : t.pace / 2); return; }
    if (el.hasAttribute('data-tab')) {
      tab = el.getAttribute('data-tab');
      document.querySelectorAll('.pk-tabs [role="tab"]').forEach(function (x) { var on = x === el; x.setAttribute('aria-selected', String(on)); x.tabIndex = on ? 0 : -1; });
      document.querySelectorAll('.pk-tab-panel').forEach(function (p) { p.hidden = p.getAttribute('data-panel') !== tab; });
      return;
    }
    if (el.hasAttribute('data-info')) {
      var pop = $('gm-pop'), i = +el.getAttribute('data-info');
      if (pop.matches(':popover-open')) { pop.hidePopover(); if (popSeat === i) return; }
      popSeat = i; pop.innerHTML = playerHtml(t, t.seats[i]); pop.showPopover();
      var r = el.getBoundingClientRect(), w = pop.offsetWidth;
      pop.style.position = 'fixed'; pop.style.margin = '0';
      pop.style.left = Math.max(8, Math.min(r.left + r.width / 2 - w / 2, innerWidth - w - 8)) + 'px';
      pop.style.top = (r.bottom + pop.offsetHeight + 8 < innerHeight ? r.bottom + 6 : Math.max(8, r.top - pop.offsetHeight - 6)) + 'px';
      return;
    }
    if (el.hasAttribute('data-delete')) { confirmDelete(el.getAttribute('data-delete')); return; }
    switch (el.getAttribute('data-cmd')) {
      case 'new': location.hash = 'new'; break;
      case 'home': location.hash = ''; break;
      case 'create': create(); break;
      case 'side': { var on = !$('gm-window').classList.contains('show-side'); $('gm-window').classList.toggle('show-side', on); el.setAttribute('aria-pressed', String(on)); break; }
      case 'play': if (t.status === 'playing') t.pausing = true; else { t.status = 'playing'; t.pausing = false; step(t); } draw(); break;
      case 'end': t.ending = !t.ending; if (t.ending && t.status === 'paused') finish(t); draw(); break;
      case 'reveal': t.reveal = !t.reveal; draw(); break;
      case 'settings': $('gm-settings-body').innerHTML = settingsFields(t, 'gm-set'); $('gm-settings').showModal(); break;
      case 'delete': confirmDelete(t.id); break;
    }
  });
  document.addEventListener('click', function (e) { var sw = e.target.closest('.switch'); if (sw) sw.setAttribute('aria-checked', String(sw.getAttribute('aria-checked') !== 'true')); });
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

  /* === The host ========================================================== */
  gmHost.launcher('Spades', function () { closed = false; if (location.hash) location.hash = ''; else go(); });
  gmHost.tableMenu(function (row) {
    var t = tables[route.id], playing = t.status === 'playing';
    return row('play', playing ? 'Pause' : 'Play', playing ? 'pause' : 'play', t.pausing || t.ending) + row('end', t.ending ? 'Keep Playing' : 'End Game', 'flag') +
      '<hr class="menu-sep">' + row('settings', 'Settings…', 'gear') + row('delete', 'Delete Table…', 'bin');
  });
  gmHost.reviewBar();

  window.__spades = { tables: tables, legal: legal, playing: function (id) { return running(tables[id]) && shown(tables[id]); } };
  gmHost.onFonts(function () { if (route.view === 'table') drawTableState(tables[route.id]); });
  go();
  document.documentElement.dataset.mockReady = 'true';
})();
