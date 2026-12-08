/* Bridge mockup: Chicago bridge, four seats in two partnerships, North and
   South against East and West. Everything is invented, and a small engine
   plays the model seats; nothing calls a provider. Addresses: no hash is
   the Bridge window, #new is a new table and #t=<id> is a table. The
   host's parts are host.js, shared with Hold 'Em and Spades. */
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
  var SUIT = { s: ['♠', 'spades'], h: ['♥', 'hearts'], d: ['♦', 'diamonds'], c: ['♣', 'clubs'] };
  var STRAINS = ['c', 'd', 'h', 's', 'n'], STRAIN_SIGN = { c: '♣', d: '♦', h: '♥', s: '♠', n: 'NT' };
  var RANKS = '23456789TJQKA', RNAME = { A: 'ace', K: 'king', Q: 'queen', J: 'jack', T: 'ten', '9': 'nine', '8': 'eight', '7': 'seven', '6': 'six', '5': 'five', '4': 'four', '3': 'three', '2': 'two' };
  /* Chicago: four deals a round, North deals first; nobody vulnerable on
     the first, the dealer's side on the second and third, both on the fourth. */
  var ROUND_DEALER = [2, 3, 0, 1];
  var TALK = ['Partner, I like where this is going.', 'I count nine tricks, give or take two.', 'The dummy is the best player at this table.', 'Your lead tells me everything.',
    'A part score is a game in waiting.', 'I would have bid that too. Probably.'];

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
  function vulOf(roundDeal, dealer) { return roundDeal === 0 ? [false, false] : roundDeal === 3 ? [true, true] : side(dealer) === 0 ? [true, false] : [false, true]; }
  function vulWords(v) { return v[0] && v[1] ? 'Both' : v[0] ? 'North and South' : v[1] ? 'East and West' : 'Neither'; }
  function callWords(c) { return c === 'P' ? 'Pass' : c === 'X' ? 'Double' : c === 'XX' ? 'Redouble' : c.charAt(0) + STRAIN_SIGN[c.charAt(1)]; }
  function callShort(c) { return c === 'P' ? 'Pass' : c === 'X' ? 'X' : c === 'XX' ? 'XX' : c.charAt(0) + STRAIN_SIGN[c.charAt(1)]; }
  function bidRank(c) { return (+c.charAt(0) - 1) * 5 + STRAINS.indexOf(c.charAt(1)); }

  /* === The tables ======================================================== */
  function newTable(id, title, seats, o) {
    var t = { id: id, title: title, limit: 20, pace: 900, turn: 120, cap: null, status: 'playing', pausing: false, ending: false, deals: 0, total: [0, 0], part: [0, 0], round: [], history: [], seats: seats, reveal: false, talk: true };
    for (var k in o) t[k] = o[k];
    return t;
  }
  var tables = {
    b1: newTable('b1', 'Tuesday Bridge', [seat('person', 'You', null, null, 0, 'Counts every trump, twice.'), seat('model', 'Rafe Dunmore', 'codex', 'Default', 64210, 'Plays the player, never the cards.'),
      seat('model', 'Odile Varga', 'claude', 'Opus 5.5', 98400, 'Learned the game on a night train.'), seat('model', 'Nell Quist', 'ollama', 'qwen3:32b', 71320, 'Tells everyone the truth, which nobody believes.')], { deals: 5, total: [420, 300], part: [0, 60] }),
    b2: newTable('b2', 'Late Round', [seat('person', 'You', null, null, 0), seat('model', 'Pia Lorne', 'claude', 'Haiku 5.5', 41200, 'Defends like a locked door.'),
      seat('model', 'Teo Halvard', 'claude', 'Sonnet 5.5', 52300, 'Declares every hand he can.'), seat('model', 'Mira Osk', 'codex', 'Default', 47700, 'Leads trumps when in doubt.')], { deals: 9, total: [760, 880], part: [70, 0] }),
    b3: newTable('b3', 'Model Bridge', [seat('model', 'Cass Ferrante', 'claude', 'Sonnet 5.5', 210330, 'Raises the stakes when bored.'), seat('model', 'Lutz Amberley', 'ollama', 'gemma3:27b', 180020, 'Keeps a notebook on every opponent.'),
      seat('model', 'Ysolde Brant', 'claude', 'Fable 5.2', 240115, 'Retired from chess for being too aggressive.'), seat('model', 'Bram Okonkwo', 'devin', 'Default', 0.61, 'Builds a plan for every hand, then changes it.')], { status: 'paused', cap: 1000000, deals: 13, total: [1310, 1170], part: [0, 0] }),
    b4: newTable('b4', 'Club Night', [seat('model', 'Cass Ferrante', 'claude', 'Sonnet 5.5', 910330), seat('model', 'Lutz Amberley', 'ollama', 'gemma3:27b', 880020),
      seat('model', 'Ysolde Brant', 'claude', 'Fable 5.2', 1040115), seat('model', 'Rafe Dunmore', 'codex', 'Default', 900400)], { status: 'finished', deals: 20, total: [1450, 980] }),
    b5: newTable('b5', 'Even Match', [seat('person', 'You', null, null, 0), seat('model', 'Nell Quist', 'ollama', 'qwen3:32b', 460330),
      seat('model', 'Odile Varga', 'claude', 'Opus 5.5', 501400), seat('model', 'Mira Osk', 'codex', 'Default', 444980)], { status: 'finished', deals: 20, total: [1220, 1220] })
  };
  Object.keys(tables).forEach(function (id) {
    var t = tables[id];
    for (var n = Math.max(1, t.deals - 7); n <= t.deals; n++) t.history.unshift({ number: n, summary: n % 5 === 0 ? 'Passed out' : (2 + n % 3) + STRAIN_SIGN[STRAINS[n % 5]] + ' by ' + SEATS[n % 4] + (n % 3 ? ', made' : ', down 1') });
    var rd = t.deals % 4;
    for (var k = 0; k < rd; k++) t.round.push({ deal: t.deals - rd + 1 + k, dealer: ROUND_DEALER[k], vul: vulOf(k, ROUND_DEALER[k]), contract: k === 1 ? null : (2 + k) + STRAIN_SIGN[STRAINS[(k + 3) % 5]] + ' ' + SEATS[(k + 2) % 4].charAt(0), score: k === 1 ? [0, 0] : side((k + 2) % 4) === 0 ? [k === 0 ? 110 : 420, 0] : [0, k === 0 ? 110 : 140] });
  });

  /* === The engine ======================================================== */
  function suitOf(c) { return c.charAt(1); }
  function rankOf(c) { return RANKS.indexOf(c.charAt(0)); }
  var ORDER = 'shdc';
  function sortHand(h) { return h.sort(function (a, b) { return ORDER.indexOf(suitOf(a)) - ORDER.indexOf(suitOf(b)) || rankOf(b) - rankOf(a); }); }
  function deal(t, fixed) {
    var deck = []; RANKS.split('').forEach(function (r) { 'shdc'.split('').forEach(function (s) { deck.push(r + s); }); });
    for (var i = deck.length - 1; i > 0; i--) { var j = Math.floor(Math.random() * (i + 1)); var x = deck[i]; deck[i] = deck[j]; deck[j] = x; }
    var cards = [0, 1, 2, 3].map(function (k) { return deck.slice(k * 13, k * 13 + 13); });
    if (fixed) {
      var rest = deck.filter(function (c) { return fixed.indexOf(c) < 0; });
      cards = [fixed.slice()].concat([0, 1, 2].map(function (k) { return rest.slice(k * 13, k * 13 + 13); }));
    }
    var rd = t.deals % 4;
    if (rd === 0) { t.round = []; t.part = [0, 0]; }
    t.deals += 1;
    var dealer = ROUND_DEALER[rd];
    t.hand = { number: t.deals, roundDeal: rd, dealer: dealer, vul: vulOf(rd, dealer), phase: 'auction', calls: [], cards: cards.map(sortHand),
      turn: dealer, acting: dealer, actingFrom: Date.now(), contract: null, declarer: null, dummy: null, trick: [], tricks: [0, 0], shown: false, log: [], winner: null };
    t.seats.forEach(function (s) { s.say = null; });
  }
  function lastBid(h) { for (var i = h.calls.length - 1; i >= 0; i--) if (/^\d/.test(h.calls[i].call)) return h.calls[i]; return null; }
  function lastAct(h) { for (var i = h.calls.length - 1; i >= 0; i--) if (h.calls[i].call !== 'P') return h.calls[i]; return null; }
  /* The legal calls: higher bids, Pass, and Double or Redouble only where allowed. */
  function legalCalls(h, i) {
    var lb = lastBid(h), la = lastAct(h), from = lb ? bidRank(lb.call) + 1 : 0, calls = ['P'];
    for (var r = from; r < 35; r++) calls.push((Math.floor(r / 5) + 1) + STRAINS[r % 5]);
    if (la && /^\d/.test(la.call) && side(la.seat) !== side(i)) calls.push('X');
    if (la && la.call === 'X' && side(la.seat) !== side(i)) calls.push('XX');
    return calls;
  }
  function call(t, i, c) {
    var h = t.hand, a = { seat: i, kind: 'call', call: c, seconds: 2 + Math.floor(Math.random() * 6) };
    h.calls.push({ seat: i, call: c }); charge(t, i); talk(t, i, a); h.log.push(a);
    var n = h.calls.length, lb = lastBid(h);
    var passes = 0; for (var k = n - 1; k >= 0 && h.calls[k].call === 'P'; k--) passes++;
    if (!lb && passes === 4) { passOut(t); return; }
    if (lb && passes === 3) { endAuction(t); return; }
    h.turn = (i + 1) % 4; h.acting = h.turn; h.actingFrom = Date.now();
  }
  function endAuction(t) {
    var h = t.hand, lb = lastBid(h), strain = lb.call.charAt(1), sd = side(lb.seat);
    var after = h.calls.slice(h.calls.indexOf(lb) + 1).filter(function (c) { return c.call !== 'P'; });
    var dbl = after.length ? (after[after.length - 1].call === 'XX' ? 2 : 1) : 0;
    var declarer = h.calls.filter(function (c) { return /^\d/.test(c.call) && c.call.charAt(1) === strain && side(c.seat) === sd; })[0].seat;
    h.contract = { level: +lb.call.charAt(0), strain: strain, dbl: dbl };
    h.declarer = declarer; h.dummy = (declarer + 2) % 4; h.phase = 'play';
    h.turn = (declarer + 1) % 4; h.acting = h.turn; h.actingFrom = Date.now();
  }
  function passOut(t) {
    var h = t.hand; h.phase = 'over'; h.acting = null; h.result = { passed: true };
    t.round.push({ deal: h.number, dealer: h.dealer, vul: h.vul, contract: null, score: [0, 0] });
    t.history.unshift({ number: h.number, summary: 'Passed out' });
    afterDeal(t);
  }
  function legal(t, i) {
    var h = t.hand, mine = h.cards[i];
    if (!h.trick.length) return mine.slice();
    var led = suitOf(h.trick[0].card), follow = mine.filter(function (c) { return suitOf(c) === led; });
    return follow.length ? follow : mine.slice();
  }
  /* Who decides a seat's card: the declarer decides the dummy's. */
  function decider(h, i) { return h.dummy === i ? h.declarer : i; }
  function play(t, i, card) {
    var h = t.hand, a = { seat: i, kind: 'play', card: card, by: decider(h, i), seconds: 2 + Math.floor(Math.random() * 6) };
    h.cards[i].splice(h.cards[i].indexOf(card), 1);
    h.trick.push({ seat: i, card: card }); charge(t, a.by); if (h.dummy !== i) talk(t, i, a); h.log.push(a);
    h.shown = true;
    if (h.trick.length < 4) { h.turn = (i + 1) % 4; h.acting = h.turn; h.actingFrom = Date.now(); return; }
    var led = suitOf(h.trick[0].card), trump = h.contract.strain, best = h.trick[0];
    h.trick.forEach(function (p) {
      var pt = suitOf(p.card) === trump, bt = suitOf(best.card) === trump;
      if ((pt && !bt) || (suitOf(p.card) === suitOf(best.card) && rankOf(p.card) > rankOf(best.card) && (pt || suitOf(p.card) === led))) best = p;
    });
    h.tricks[side(best.seat)] += 1; h.winner = best.seat; h.acting = null;
    h.log.push({ seat: best.seat, kind: 'wins' });
  }
  function clearTrick(t) {
    var h = t.hand; h.trick = []; h.turn = h.winner; h.winner = null;
    if (!h.cards[0].length && !h.cards[1].length) { score(t); return; }
    h.acting = h.turn; h.actingFrom = Date.now();
  }
  /* Chicago scoring, with part scores carried through the round. */
  function score(t) {
    var h = t.hand, c = h.contract, sd = side(h.declarer), vul = h.vul[sd], got = h.tricks[sd], need = c.level + 6, pts = [0, 0];
    var mult = c.dbl === 2 ? 4 : c.dbl === 1 ? 2 : 1;
    var per = c.strain === 'c' || c.strain === 'd' ? 20 : 30, trickPts = (c.strain === 'n' ? 40 + 30 * (c.level - 1) : per * c.level) * mult;
    if (got >= need) {
      var over = got - need, overPts = c.dbl ? over * (vul ? 200 : 100) * (c.dbl === 2 ? 2 : 1) : over * per;
      var game = trickPts + t.part[sd] >= 100;
      pts[sd] = trickPts + overPts + (game ? (vul ? 500 : 300) : 50) + (c.level === 6 ? (vul ? 750 : 500) : c.level === 7 ? (vul ? 1500 : 1000) : 0) + (c.dbl ? 50 * c.dbl : 0);
      if (game) t.part = [0, 0]; else t.part[sd] += trickPts;
      if (!game && h.roundDeal === 3) pts[sd] += 100;
    } else {
      var down = need - got;
      pts[1 - sd] = c.dbl ? (vul ? 200 + 300 * (down - 1) : 100 + 200 * Math.min(down - 1, 2) + 300 * Math.max(down - 3, 0)) * (c.dbl === 2 ? 2 : 1) : down * (vul ? 100 : 50);
    }
    t.total[0] += pts[0]; t.total[1] += pts[1];
    var words = c.level + STRAIN_SIGN[c.strain] + (c.dbl === 2 ? 'XX' : c.dbl ? 'X' : '') + ' ' + SEATS[h.declarer].charAt(0);
    t.round.push({ deal: h.number, dealer: h.dealer, vul: h.vul, contract: words, score: pts });
    h.phase = 'over'; h.acting = null; h.result = { words: words, made: got >= need, by: got - need, pts: pts };
    t.history.unshift({ number: h.number, summary: words + (got >= need ? ', made' + (got > need ? ' plus ' + (got - need) : '') : ', down ' + (need - got)) });
    afterDeal(t);
  }
  function afterDeal(t) { if (t.deals >= t.limit) t.over = true; if (t.cap && totalTokens(t) >= t.cap) t.pausing = true; }
  function finish(t) { t.status = 'finished'; t.pausing = false; t.ending = false; t.hand = null; }
  function charge(t, i) { var s = t.seats[i]; if (s.kind === 'model') s.usage += s.unit === 'ACU' ? 0.01 : 900 + Math.floor(Math.random() * 900); }
  function talk(t, i, a) { if (t.talk && t.seats[i].kind === 'model' && Math.random() < 0.25) { a.say = pick(TALK); t.seats[i].say = a.say; } }

  /* A model's call: it supports its partner's last suit once, otherwise
     passes, and opens now and then; always a legal call. */
  function modelCall(t, i) {
    var h = t.hand, ok = legalCalls(h, i), partner = h.calls.filter(function (c) { return c.seat === (i + 2) % 4 && /^\d/.test(c.call); }).pop();
    var mine = h.calls.filter(function (c) { return c.seat === i && /^\d/.test(c.call); }).length;
    if (partner && !mine) { var raise = (+partner.call.charAt(0) + 1) + partner.call.charAt(1); if (ok.indexOf(raise) >= 0 && +raise.charAt(0) <= 4) return raise; }
    if (!lastBid(h) && Math.random() < 0.4) return pick(['1c', '1d', '1h', '1s', '1n']);
    return 'P';
  }

  var timers = {}, route = { view: 'home', id: null }, closed = false, tab = 'moves', popSeat = null, lastToolbar = '', lastHome = '', level = null;
  function running(t) { return t.status === 'playing'; }
  function shown(t) { return !closed && route.view === 'table' && route.id === t.id; }
  function later(t, ms) { clearTimeout(timers[t.id]); timers[t.id] = setTimeout(function () { step(t); }, ms); }
  function personSeat(t) { var p = -1; t.seats.forEach(function (s, i) { if (s.kind === 'person') p = i; }); return p; }
  /* The seat whose turn it is, and the seat that decides it. */
  function step(t) {
    if (!running(t) || !shown(t)) return;
    var h = t.hand;
    if (!h || h.phase === 'over') {
      if (t.over || t.ending) { finish(t); draw(); return; }
      if (t.pausing) { t.status = 'paused'; t.pausing = false; draw(); return; }
      deal(t); draw(); later(t, t.pace); return;
    }
    if (h.winner != null) { clearTrick(t); draw(); later(t, h.phase === 'over' ? 3500 : t.pace / 2); return; }
    var i = h.turn, who = h.phase === 'play' ? decider(h, i) : i;
    if (t.seats[who].kind === 'person') { draw(); return; }
    clearTimeout(timers[t.id]);
    timers[t.id] = setTimeout(function () {
      if (!running(t) || !shown(t) || t.hand !== h || h.turn !== i) return;
      gmHost.firstAsk('Bridge', provs(t));
      if (h.phase === 'auction') call(t, i, modelCall(t, i)); else play(t, i, pick(legal(t, i)));
      draw(); later(t, h.winner != null ? Math.max(1200, t.pace) : h.phase === 'over' ? 3500 : t.pace / 2);
    }, t.pace);
  }
  function provs(t) { var p = []; t.seats.forEach(function (s) { if (s.kind === 'model' && p.indexOf(s.provider) < 0) p.push(s.provider); }); return p; }
  function totalTokens(t) { return t.seats.reduce(function (n, s) { return n + (s.kind === 'model' && s.unit === 'tokens' ? s.usage : 0); }, 0); }
  function totalAcu(t) { return t.seats.reduce(function (n, s) { return n + (s.unit === 'ACU' ? s.usage : 0); }, 0); }

  /* Tuesday Bridge opens on the person's call: East dealt and passed. */
  (function () {
    var t = tables.b1, keep = t.round, part = t.part;
    deal(t, ['As', 'Ks', 'Js', '9s', '6s', '3s', 'Qh', '8h', 'Ad', '7d', '4d', 'Kc', '5c']);
    t.round = keep; t.part = part;
    var h = t.hand; h.dealer = 3; h.turn = 3; h.vul = vulOf(1, 3); h.roundDeal = 1;
    call(t, 3, 'P');
  })();
  /* Late Round: the person is the dummy, and North declares four hearts. */
  (function () {
    var t = tables.b2, keep = t.round, part = t.part;
    deal(t); t.round = keep; t.part = part;
    var h = t.hand; h.dealer = 2; h.turn = 2; h.roundDeal = 1; h.vul = vulOf(1, 2);
    ['1h', 'P', '3h', 'P', '4h', 'P', 'P', 'P'].forEach(function (c) { call(t, h.turn, c); });
    for (var n = 0; n < 5; n++) { play(t, h.turn, pick(legal(t, h.turn))); if (h.winner != null) clearTrick(t); }
    t.seats.forEach(function (s) { s.say = null; });
  })();
  /* Model Bridge opens part way through a deal, East declaring. */
  (function () {
    var t = tables.b3; deal(t);
    var h = t.hand;
    ['1s', '2c', 'P', '2s', 'P', 'P', 'P'].forEach(function (c) { call(t, h.turn, c); });
    for (var n = 0; n < 6; n++) { play(t, h.turn, pick(legal(t, h.turn))); if (h.winner != null) clearTrick(t); }
    t.seats.forEach(function (s) { s.say = null; });
  })();

  /* === Drawing =========================================================== */
  function stateOf(t) {
    if (t.status === 'finished') return ['Finished', 'muted', 'flag'];
    if (t.ending) return ['Ending after deal', 'warn', 'flag'];
    if (t.pausing) return ['Pausing after deal', 'warn', 'pause'];
    if (t.status === 'paused') return ['Paused', 'muted', 'pause'];
    return ['Playing', 'positive', 'play'];
  }
  function tb(cmd, words, g, o) {
    o = o || {};
    return '<button type="button" class="btn btn-sm' + (o.primary ? ' btn-primary' : '') + '" data-cmd="' + cmd + '"' + (o.pressed != null ? ' aria-pressed="' + o.pressed + '"' : '') + (o.disabled ? ' disabled' : '') + ' title="' + esc(o.title || words) + '" aria-label="' + esc(words) + '">' + glyph(g) + '<span class="toolbar-words">' + esc(words) + '</span></button>';
  }
  function drawToolbar() {
    var html;
    if (route.view === 'home') html = '<div class="toolbar-group gm-end" role="group" aria-label="Tables">' + tb('new', 'New Table', 'plus', { primary: true }) + '</div>';
    else if (route.view === 'new') html = '<div class="toolbar-group" role="group" aria-label="Go">' + tb('home', 'Tables', 'back') + '</div><div class="toolbar-group gm-end" role="group" aria-label="Table">' + tb('create', 'Open Table', 'play', { primary: true }) + '</div>';
    else {
      var t = tables[route.id], st = stateOf(t), playing = t.status === 'playing', person = personSeat(t) >= 0;
      html = '<div class="toolbar-group" role="group" aria-label="Go">' + tb('home', 'Tables', 'back') + '</div>' +
        '<span class="gm-state" data-tone="' + st[1] + '" title="' + st[0] + '">' + glyph(st[2]) + '<span class="gm-state-word">' + st[0] + '</span></span><span class="gm-meta" data-role="meta"></span>' +
        (t.status === 'finished' ? '<div class="toolbar-group gm-end" role="group" aria-label="Table">' + tb('delete', 'Delete', 'bin') + '</div>'
          : '<div class="toolbar-group gm-end" role="group" aria-label="Table">' + tb('reveal', 'Show Every Hand', 'eye', { pressed: !!t.reveal, disabled: person, title: person ? 'You are seated, so no seat\'s cards are shown' : 'Show Every Hand' }) +
            tb('settings', 'Settings', 'gear') + tb('end', t.ending ? 'Keep Playing' : 'End Game', t.ending ? 'triangle' : 'flag') +
            tb('play', playing ? 'Pause' : 'Play', playing ? 'pause' : 'play', { primary: !playing, disabled: t.pausing || t.ending, title: t.ending ? 'The game ends after this deal' : t.pausing ? 'Pausing after this deal' : null }) + '</div>');
    }
    if (html !== lastToolbar) { $('gm-toolbar').innerHTML = html; lastToolbar = html; }
    var meta = $('gm-toolbar').querySelector('[data-role="meta"]');
    if (meta) { var t2 = tables[route.id]; meta.textContent = 'Deal ' + (t2.hand ? t2.hand.number : t2.deals) + ' of ' + t2.limit; }
  }
  function card(c, cls) {
    var r = c.charAt(0), s = SUIT[c.charAt(1)];
    return '<span class="pk-card ' + (cls || '') + (c.charAt(1) === 'h' || c.charAt(1) === 'd' ? ' pk-red' : '') + '" role="img" aria-label="' + RNAME[r] + ' of ' + s[1] + '"><span class="pk-rank" aria-hidden="true">' + (r === 'T' ? '10' : r) + '</span><span class="pk-suit" aria-hidden="true">' + s[0] + '</span></span>';
  }
  function words(c) { var r = c.charAt(0); return (r === 'T' ? '10' : r) + SUIT[c.charAt(1)][0]; }
  function sideMark(i) { return '<span class="pk-mark sp-side sp-side-' + side(i) + '" title="' + SIDES[side(i)] + '">' + (side(i) ? 'EW' : 'NS') + '</span>'; }

  function drawHome() {
    var rows = Object.keys(tables).map(function (id) {
      var t = tables[id], st = stateOf(t), n = function (i) { return esc(t.seats[i].name); };
      return '<tr><td><a href="#t=' + id + '" class="pk-table-title">' + esc(t.title) + '</a></td><td class="gm-players">' + n(0) + ' and ' + n(2) + ' against ' + n(1) + ' and ' + n(3) + '</td>' +
        '<td class="pk-num">' + num(t.total[0]) + ' to ' + num(t.total[1]) + '</td><td class="pk-num">' + num(t.deals) + '</td>' +
        '<td><span class="gm-state" data-tone="' + st[1] + '">' + glyph(st[2]) + '<span class="gm-state-word">' + st[0] + '</span></span></td>' +
        '<td><button type="button" class="icon-btn danger" data-delete="' + id + '" aria-label="Delete ' + esc(t.title) + '" title="Delete">' + glyph('bin') + '</button></td></tr>';
    }).join('');
    var html = '<div class="gm-home"><section class="gm-tables" aria-labelledby="gm-tables-h"><h3 id="gm-tables-h">Tables</h3>' +
      (rows ? '<div class="data-table-wrap"><table class="data-table gm-table-grid"><thead><tr><th scope="col">Table</th><th scope="col">Partnerships</th><th scope="col" class="pk-num">Score</th><th scope="col" class="pk-num">Deals</th><th scope="col">State</th><th scope="col"><span class="visually-hidden">Delete</span></th></tr></thead><tbody>' + rows + '</tbody></table></div>' : '<p class="pk-empty">No tables.</p>') +
      '</section></div>';
    if (html !== lastHome || !$('gm-view').querySelector('.gm-home')) { $('gm-view').innerHTML = html; lastHome = html; }
  }

  /* === A new table: four seats in two partnerships, and a hand limit. ===== */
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
      '<div class="gm-grid"><label class="form-label">Title<input class="form-input" data-f="title" placeholder="Thursday Bridge"></label>' +
        '<label class="form-label">Hand limit (deals)<span class="number-field"><input class="form-input" type="number" min="4" max="200" step="4" data-f="limit" value="20"></span></label></div>' +
      '<section aria-labelledby="sp-ns-h"><h3 id="sp-ns-h">North and South</h3><div class="gm-seats pk-seat-rows sp-pair" data-side="0"></div></section>' +
      '<section aria-labelledby="sp-ew-h"><h3 id="sp-ew-h">East and West</h3><div class="gm-seats pk-seat-rows sp-pair" data-side="1"></div></section>' +
      '<section aria-labelledby="gm-table-h"><h3 id="gm-table-h">Table</h3><div class="gm-grid" id="gm-new-settings">' + settingsFields({ pace: 900, turn: 120, cap: null, talk: true }, 'gm-new') + '</div></section></div>';
    var ns = document.querySelector('.sp-pair[data-side="0"]'), ew = document.querySelector('.sp-pair[data-side="1"]');
    ns.appendChild(seatRow(0, 'person', 'claude', 'Fable 5.2')); ns.appendChild(seatRow(2, 'model', 'claude', 'Opus 5.5'));
    ew.appendChild(seatRow(1, 'model', 'codex', 'Default')); ew.appendChild(seatRow(3, 'model', 'ollama', 'qwen3:32b'));
  }
  var NEW_NAMES = ['Pia Lorne', 'Teo Halvard', 'Mira Osk', 'Jem Callow'];
  function create() {
    var f = function (k) { return document.querySelector('.gm-new [data-f="' + k + '"]').value; };
    var id = 'b' + (10 + Math.floor(Math.random() * 1000)), seats = [];
    [0, 1, 2, 3].forEach(function (i) {
      var r = document.querySelectorAll('.sp-seat-row')[[0, 2, 1, 3].indexOf(i)], v = function (k) { return r.querySelector('[data-f="' + k + '"]').value.trim(); };
      seats[i] = v('kind') === 'person' ? seat('person', v('name') || 'You', null, null, 0, v('bio')) : seat('model', v('name') || NEW_NAMES[i], v('provider'), v('model'), 0, v('bio'));
    });
    tables[id] = newTable(id, f('title').trim() || 'Thursday Bridge', seats, { limit: Math.max(4, +f('limit') || 20), pace: +f('pace'), turn: +f('turn') || 120, cap: +f('cap') || null, talk: $('gm-new-talk').getAttribute('aria-checked') === 'true' });
    location.hash = 't=' + id;
  }

  /* === A table =========================================================== */
  function q(r) { return $('gm-view').querySelector('[data-role="' + r + '"]'); }
  function drawTable() {
    $('gm-view').innerHTML =
      '<div class="pk-main sp-main br-main">' +
        '<div class="pk-felt-wrap sp-wrap"><button type="button" class="icon-btn gm-side-toggle" data-cmd="side" aria-label="Moves, Score and Players" title="Moves, Score and Players" aria-pressed="false">' + glyph('list') + '</button>' +
          '<div class="br-strip" data-role="strip"></div><div class="sp-reveal" data-role="reveal" hidden></div>' +
          '<div class="sp-felt" data-role="felt"><div class="sp-center" data-role="center"></div></div>' +
          '<div class="br-dummy-slot" data-role="dslot"></div>' +
          '<div class="sp-hand" data-role="hand"></div>' +
        '</div>' +
        '<aside class="pk-side"><div class="tablist pk-tabs" role="tablist" aria-label="Beside the table">' +
          ['moves', 'score', 'players'].map(function (k) { return '<button type="button" role="tab" data-tab="' + k + '" aria-selected="' + (tab === k) + '"' + (tab === k ? '' : ' tabindex="-1"') + '>' + { moves: 'Moves', score: 'Score', players: 'Players' }[k] + '</button>'; }).join('') + '</div>' +
          '<div class="pk-tab-panel" data-panel="moves"' + (tab === 'moves' ? '' : ' hidden') + '><ol class="pk-log" data-role="log"></ol></div>' +
          '<div class="pk-tab-panel" data-panel="score"' + (tab === 'score' ? '' : ' hidden') + '><div data-role="sheet"></div></div>' +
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
  function drawTableState(t) {
    var felt = q('felt'); if (!felt) return;
    var h = t.hand, over = t.status === 'finished', me = personSeat(t), base = me >= 0 ? me : 0;
    felt.querySelectorAll('.sp-seat, .br-dummy').forEach(function (e) { e.remove(); });
    q('dslot').innerHTML = '';
    var spots = ['bottom', 'left', 'top', 'right'];
    t.seats.forEach(function (s, i) {
      var spot = spots[(i - base + 4) % 4], who = h ? (h.phase === 'play' ? decider(h, h.turn) : h.turn) : -1;
      var acting = h && h.phase !== 'over' && h.acting === i && !over;
      var role = h && h.phase === 'play' ? (h.declarer === i ? 'Declarer' : h.dummy === i ? 'Dummy' : 'Defender') : h && h.dealer === i ? 'Dealer' : '&nbsp;';
      var state = acting ? (t.seats[who].kind === 'person' ? (h.phase === 'auction' ? 'Your call' : who !== i ? 'Yours to play' : 'Your play') : h.dummy === i ? 'The declarer plays' : 'Thinking <span data-role="clock"></span>') : '';
      var el = document.createElement('div');
      el.className = 'sp-seat sp-at-' + spot + (acting ? ' is-acting' : '') + (s.kind === 'person' ? ' is-me' : '');
      el.dataset.seat = i;
      el.innerHTML = (s.say && h && h.phase !== 'over' && !over ? '<div class="pk-say" role="note" title="' + esc(s.say) + '">“' + esc(s.say) + '”</div>' : '') +
        '<div class="pk-plate sp-plate sp-plate-' + side(i) + '"><button type="button" class="icon-btn pk-info" data-info="' + i + '" aria-label="About ' + esc(s.name) + '" title="About ' + esc(s.name) + '">' + glyph('info') + '</button>' +
          '<div class="pk-name"><span class="pk-name-text">' + esc(s.name) + '</span></div>' +
          '<div class="pk-sub">' + sideMark(i) + ' ' + (s.kind === 'person' ? 'You' : '<span class="pk-prov">' + esc(s.provider) + ' · </span>' + esc(s.model)) + '</div>' +
          '<div class="pk-stack">' + role + '</div>' +
          '<div class="pk-usage">' + (usageWords(s) || '&nbsp;') + '</div>' +
          '<div class="pk-state">' + (state || '&nbsp;') + '</div></div>';
      felt.appendChild(el);
    });
    drawStrip(t); drawReveal(t, me >= 0);
    /* The dummy's hand, face up beside its seat once the lead is made,
       unless the dummy is the person, whose hand is along the bottom. */
    drawCenter(t, base, spots);
    if (h && h.phase === 'play' && h.shown && h.dummy !== me) drawDummy(t, felt, me);
    fitTrick(felt); drawHand(t, me);
    gmHost.placeTalk(felt.parentElement);
    drawLog(t); drawSheet(t); drawPlayers(t);
  }
  function drawStrip(t) {
    var h = t.hand, el = q('strip'), order = [1, 2, 3, 0];
    var rows = '';
    if (h) {
      var cells = []; for (var p = 0; p < order.indexOf(h.dealer); p++) cells.push('');
      h.calls.forEach(function (c) { cells.push('<span class="br-call' + (c.call === 'P' ? ' is-pass' : '') + (c.call.charAt(1) === 'h' || c.call.charAt(1) === 'd' ? ' pk-red-text' : '') + '">' + callShort(c.call) + '</span>'); });
      for (var r = 0; r < cells.length; r += 4) rows += '<tr>' + [0, 1, 2, 3].map(function (k) { return '<td>' + (cells[r + k] || '') + '</td>'; }).join('') + '</tr>';
    }
    var head = order.map(function (i) { return '<th scope="col"' + (h && h.dealer === i ? ' class="is-dealer" title="Dealer"' : '') + '>' + SEATS[i] + (h && h.dealer === i ? ' <span class="pk-mark pk-dealer">D</span>' : '') + '</th>'; }).join('');
    var c = h && h.contract, info;
    if (t.status === 'finished') info = '<p class="br-line">Game over after ' + num(t.deals) + ' deals</p>';
    else if (!h) info = '';
    else info = '<p class="br-line"><strong>' + (c ? c.level + STRAIN_SIGN[c.strain] + ' by ' + SEATS[h.declarer] : h.phase === 'over' ? 'Passed out' : 'Auction') + '</strong>' +
      (c && c.dbl ? ' · ' + (c.dbl === 2 ? 'Redoubled' : 'Doubled') : '') + '</p>' +
      '<p class="br-line">Vulnerable: ' + vulWords(h.vul) + '</p>' +
      '<p class="br-line">Deal ' + (h.roundDeal + 1) + ' of 4 in the round' + (c ? ' · Tricks ' + h.tricks[side(h.declarer)] + ' of ' + (c.level + 6) : '') + '</p>';
    el.innerHTML = '<div class="br-auction"><table class="br-auction-table"><thead><tr>' + head + '</tr></thead><tbody>' + rows + '</tbody></table></div>' +
      '<div class="br-info">' + info + '<p class="br-line br-totals">' + sideMark(0) + ' ' + num(t.total[0]) + ' · ' + sideMark(1) + ' ' + num(t.total[1]) + '</p></div>';
    var box = el.querySelector('.br-auction'); box.scrollTop = box.scrollHeight;
  }
  function drawReveal(t, person) {
    var el = q('reveal'), on = !!t.reveal && !person && t.hand && t.status !== 'finished';
    el.hidden = !on; if (!on) { el.innerHTML = ''; return; }
    el.innerHTML = t.seats.map(function (s, i) {
      return '<div class="sp-reveal-row"><span class="sp-reveal-name">' + sideMark(i) + ' ' + esc(s.name) + '</span>' + suitRuns(t.hand.cards[i]) + '</div>';
    }).join('');
  }
  function suitRuns(cards) {
    return 'shdc'.split('').map(function (u) {
      var c = cards.filter(function (x) { return suitOf(x) === u; }).map(function (x) { return x.charAt(0) === 'T' ? '10' : x.charAt(0); });
      return c.length ? '<span class="sp-suit-run' + (u === 'h' || u === 'd' ? ' pk-red-text' : '') + '">' + SUIT[u][0] + ' ' + c.join(' ') + '</span>' : '';
    }).join('');
  }
  /* The dummy, by suit, beside its seat: inward from it where there is room,
     else beside or below it. When the person declares, its legal cards are
     pressable on the dummy's turn. */
  function drawDummy(t, felt, me) {
    var h = t.hand, d = h.dummy, mine = me >= 0 && h.declarer === me && h.turn === d && h.winner == null, ok = mine ? legal(t, d) : [];
    var el = document.createElement('div');
    el.className = 'br-dummy' + (mine ? ' is-yours' : '');
    el.setAttribute('role', 'group'); el.setAttribute('aria-label', 'The dummy, ' + t.seats[d].name);
    el.innerHTML = '<div class="br-dummy-head">Dummy' + (mine ? ' · your play' : '') + '</div>' + 'shdc'.split('').map(function (u) {
      var cs = h.cards[d].filter(function (x) { return suitOf(x) === u; });
      return '<div class="br-dummy-row"><span class="br-dummy-suit' + (u === 'h' || u === 'd' ? ' pk-red-text' : '') + '">' + SUIT[u][0] + '</span>' + (cs.length ? cs.map(function (c) {
        var can = ok.indexOf(c) >= 0;
        return '<button type="button" class="br-chip' + (u === 'h' || u === 'd' ? ' pk-red-text' : '') + (mine && !can ? ' is-greyed' : '') + '" data-dummy="' + c + '"' + (can ? '' : ' disabled') + ' aria-label="Play the dummy\'s ' + RNAME[c.charAt(0)] + ' of ' + SUIT[u][1] + '">' + (c.charAt(0) === 'T' ? '10' : c.charAt(0)) + '</button>';
      }).join('') : '<span class="br-void">–</span>') + '</div>';
    }).join('');
    /* A phone-width window keeps a row for the dummy below the felt. */
    var slot = q('dslot');
    if (getComputedStyle(slot).display !== 'none') { slot.appendChild(el); return; }
    felt.appendChild(el);
    var seatEl = felt.querySelector('.sp-seat[data-seat="' + d + '"]'), fr = felt.getBoundingClientRect(), ox = fr.left + felt.clientLeft, oy = fr.top + felt.clientTop;
    var sr = seatEl.getBoundingClientRect(), w = el.offsetWidth, hh = el.offsetHeight, W = felt.clientWidth, H = felt.clientHeight;
    /* Clear of every plate, and of the trick where possible. */
    var plates = Array.prototype.map.call(felt.querySelectorAll('.pk-plate'), function (p) { return p.getBoundingClientRect(); });
    var trick = felt.querySelector('.sp-trick'), withTrick = trick ? plates.concat([trick.getBoundingClientRect()]) : plates;
    function meet(a, b) { return a.left < b.right + 6 && b.left < a.right + 6 && a.top < b.bottom + 6 && b.top < a.bottom + 6; }
    var spots = [[sr.right + 8, sr.top], [sr.left - w - 8, sr.top], [sr.left + sr.width / 2 - w / 2, sr.bottom + 8], [sr.left + sr.width / 2 - w / 2, sr.top - hh - 8], [sr.right + 8, sr.bottom - hh], [sr.left - w - 8, sr.bottom - hh]];
    var tries = [withTrick, plates];
    for (var m = 0; m < tries.length; m++) for (var n = 0; n < spots.length; n++) {
      var x = spots[n][0] - ox, y = spots[n][1] - oy;
      if (x < 4 || y < 4 || x + w > W - 4 || y + hh > H - 4) continue;
      var box = { left: ox + x, right: ox + x + w, top: oy + y, bottom: oy + y + hh };
      if (tries[m].some(function (p) { return meet(box, p); })) continue;
      el.style.left = x + 'px'; el.style.top = y + 'px'; return;
    }
    el.style.left = Math.max(4, Math.min(sr.right + 8 - ox, W - w - 4)) + 'px'; el.style.top = Math.max(4, sr.top - oy) + 'px';
  }
  /* The middle of the felt: the person's call, the trick in play, the end
     of a deal, or at the game's end the winning partnership. */
  function drawCenter(t, base, spots) {
    var h = t.hand, el = q('center');
    if (t.status === 'finished') {
      var win = t.total[0] === t.total[1] ? -1 : t.total[0] > t.total[1] ? 0 : 1;
      el.innerHTML = '<div class="pk-outcome sp-outcome" role="status"><p class="pk-outcome-title">Game over · ' + num(t.deals) + ' deals</p>' +
        '<p class="pk-outcome-line sp-winner">' + glyph('tick') + '<span><strong>' + (win < 0 ? 'A shared win' : SIDES[win] + ' win') + '</strong>, ' + num(Math.max(t.total[0], t.total[1])) + (win < 0 ? ' each' : ' to ' + num(Math.min(t.total[0], t.total[1]))) + '</span></p>' +
        '<p class="pk-player-what">' + (win < 0 ? SIDES[0] + ' and ' + SIDES[1] : esc(t.seats[win].name) + ' and ' + esc(t.seats[win + 2].name)) + '</p></div>';
      return;
    }
    if (h && h.phase === 'over') {
      el.innerHTML = '<div class="pk-outcome sp-outcome" role="status"><p class="pk-outcome-title">Deal ' + h.number + '</p><p class="pk-player-what">' +
        (h.result.passed ? 'Passed out' : esc(h.result.words) + (h.result.made ? ', made' + (h.result.by ? ' plus ' + h.result.by : '') : ', down ' + (-h.result.by)) + ': ' + SIDES[0] + ' ' + h.result.pts[0] + ', ' + SIDES[1] + ' ' + h.result.pts[1]) + '</p></div>';
      return;
    }
    if (h && h.phase === 'auction' && t.seats[h.turn].kind === 'person') {
      /* Between 600 and 900 wide the box takes the row kept under the felt,
         which the dummy takes once the lead is made. */
      var slot = q('dslot'), wide = $('gm-view').querySelector('.sp-wrap').clientWidth > 600;
      if (getComputedStyle(slot).display !== 'none' && wide) { el.innerHTML = ''; slot.innerHTML = biddingBox(h, h.turn); }
      else el.innerHTML = biddingBox(h, h.turn);
      return;
    }
    var slots = '';
    for (var k = 0; k < 4; k++) {
      var at = (base + k) % 4, play = h && h.trick.filter(function (p) { return p.seat === at; })[0];
      slots += '<div class="sp-slot sp-slot-' + spots[k] + (play && h.winner === play.seat ? ' is-winner' : '') + '">' + (play ? card(play.card) : '<span class="pk-card pk-slot" aria-hidden="true"></span>') + '<span class="sp-who">' + esc(t.seats[at].name.split(' ')[0]) + '</span></div>';
    }
    el.innerHTML = '<div class="sp-trick" aria-label="The trick">' + slots + '</div>';
  }
  /* The bidding box: the level first, then the strain; a level or strain
     that cannot be bid is not offered, nor Double or Redouble unless allowed. */
  function biddingBox(h, i) {
    var ok = legalCalls(h, i), levels = '';
    for (var l = 1; l <= 7; l++) {
      var any = STRAINS.some(function (s) { return ok.indexOf(l + s) >= 0; });
      levels += any ? '<button type="button" class="btn btn-sm br-level" data-level="' + l + '" aria-pressed="' + (level === l) + '">' + l + '</button>' : '<span class="br-gap" aria-hidden="true"></span>';
    }
    var strains = STRAINS.map(function (s) {
      var c = level + s;
      return level && ok.indexOf(c) >= 0 ? '<button type="button" class="btn btn-sm br-strain' + (s === 'h' || s === 'd' ? ' pk-red-text' : '') + '" data-call="' + c + '" aria-label="Bid ' + callWords(c) + '">' + STRAIN_SIGN[s] + '</button>' : '<span class="br-gap" aria-hidden="true"></span>';
    }).join('');
    var extra = '<button type="button" class="btn btn-sm" data-call="P">Pass</button>' + (ok.indexOf('X') >= 0 ? '<button type="button" class="btn btn-sm" data-call="X">Double</button>' : '') + (ok.indexOf('XX') >= 0 ? '<button type="button" class="btn btn-sm" data-call="XX">Redouble</button>' : '');
    return '<div class="pk-controls br-box" role="group" aria-label="Your call"><div class="br-row">' + levels + '</div><div class="br-row">' + strains + '</div><div class="br-row br-extra">' + extra + '</div></div>';
  }
  function fitTrick(felt) {
    var trick = felt.querySelector('.sp-trick'); if (!trick) return;
    var blocks = Array.prototype.map.call(felt.querySelectorAll('.pk-plate, .br-dummy'), function (p) { return p.getBoundingClientRect(); });
    function meet(a, b) { return a.left < b.right + 4 && b.left < a.right + 4 && a.top < b.bottom + 4 && b.top < a.bottom + 4; }
    function clear() { return !Array.prototype.some.call(trick.querySelectorAll('.pk-card, .sp-who'), function (c) { var r = c.getBoundingClientRect(); return r.height && blocks.some(function (p) { return meet(r, p); }); }); }
    var cs = getComputedStyle(felt.closest('.sp-main')), minScale = parseFloat(cs.getPropertyValue('--hcard-h')) / 2 / parseFloat(cs.getPropertyValue('--tcard-h'));
    var layouts = ['', 'is-row'];
    for (var n = 0; n < layouts.length; n++) {
      trick.classList.toggle('is-row', layouts[n] === 'is-row');
      var least = layouts[n] ? minScale : Math.max(minScale, 0.8);
      for (var k = 1; k >= least - 0.001; k -= 0.05) { trick.style.setProperty('--tscale', Math.max(k, least).toFixed(3)); if (clear()) return; }
    }
    trick.style.setProperty('--tscale', minScale.toFixed(3));
  }
  /* The person's hand. When they declare and it is the dummy's turn, their
     own hand is greyed; when they are the dummy, the declarer plays it and
     they press nothing. */
  function drawHand(t, me) {
    var el = q('hand');
    $('gm-view').querySelector('.sp-main').classList.toggle('has-person', me >= 0);
    if (me < 0 || !t.hand || t.status === 'finished') { el.innerHTML = ''; el.hidden = me < 0; return; }
    el.hidden = false;
    var h = t.hand, dummy = h.phase === 'play' && h.dummy === me;
    var turn = h.phase === 'play' && h.turn === me && !dummy && h.winner == null, forDummy = h.phase === 'play' && h.declarer === me && h.turn === h.dummy && h.winner == null;
    var ok = turn ? legal(t, me) : [];
    el.innerHTML = (dummy ? '<p class="br-hand-note">You are the dummy. ' + esc(t.seats[h.declarer].name.split(' ')[0]) + ' plays your cards.</p>' : '') +
      '<div class="sp-cards" role="group" aria-label="Your hand">' + h.cards[me].map(function (c) {
        var can = ok.indexOf(c) >= 0;
        return '<button type="button" class="sp-card-btn' + ((turn && !can) || forDummy ? ' is-greyed' : '') + '" data-card="' + c + '"' + (can ? '' : ' disabled') + ' aria-label="Play the ' + RNAME[c.charAt(0)] + ' of ' + SUIT[c.charAt(1)][1] + '">' + card(c) + '</button>';
      }).join('') + '</div>';
    el.classList.toggle('is-dummy', dummy);
  }
  function drawLog(t) {
    var log = q('log'), h = t.hand;
    if (!h) { log.innerHTML = '<li class="pk-empty">No deal in play.</li>'; return; }
    var person = personSeat(t) >= 0, html = '<li class="pk-log-head">Deal ' + h.number + '</li>';
    h.log.forEach(function (a) {
      var n = esc(t.seats[a.seat].name);
      html += '<li class="pk-log-move"><span class="pk-log-what">' + (a.kind === 'call' ? n + ': ' + callWords(a.call) : a.kind === 'play' ? (a.by !== a.seat ? esc(t.seats[a.by].name) + ' plays ' + words(a.card) + ' from the dummy' : n + ' plays ' + words(a.card)) : n + ' wins the trick') + '</span>' +
        (a.seconds != null ? '<span class="pk-log-time">' + a.seconds + 's</span>' : '') + (a.say ? '<q class="pk-log-say">' + esc(a.say) + '</q>' : '') +
        (t.reveal && !person && a.kind !== 'wins' ? '<details class="pk-reason"><summary>Reasoning</summary><p>' + (a.kind === 'call' ? 'Counted points and support; the call keeps the auction honest.' : 'Second hand low; keep the entry to the dummy.') + '</p></details>' : '') + '</li>';
    });
    var box = log.parentElement, stick = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
    log.innerHTML = html; if (stick) box.scrollTop = box.scrollHeight;
  }
  /* The Chicago score sheet: the round's four deals, with the dealer, who
     is vulnerable, the contract and each side's score, the part scores
     carried, and the totals. */
  function drawSheet(t) {
    var rows = '';
    for (var k = 0; k < 4; k++) {
      var r = t.round[k], dealer = ROUND_DEALER[k], vul = vulOf(k, dealer);
      rows += '<tr' + (t.hand && t.hand.roundDeal === k && !r ? ' class="is-now"' : '') + '><th scope="row">' + (k + 1) + '</th><td>' + SEATS[dealer] + '</td><td>' + vulWords(vul) + '</td><td>' + (r ? (r.contract ? esc(r.contract) : 'Passed out') : '') + '</td>' +
        '<td class="pk-num">' + (r && r.score[0] ? num(r.score[0]) : '') + '</td><td class="pk-num">' + (r && r.score[1] ? num(r.score[1]) : '') + '</td></tr>';
    }
    q('sheet').innerHTML = '<table class="br-sheet"><thead><tr><th scope="col">Deal</th><th scope="col">Dealer</th><th scope="col">Vulnerable</th><th scope="col">Contract</th><th scope="col" class="pk-num">NS</th><th scope="col" class="pk-num">EW</th></tr></thead><tbody>' + rows + '</tbody>' +
      '<tfoot><tr><th scope="row" colspan="4">Part scores carried</th><td class="pk-num">' + num(t.part[0]) + '</td><td class="pk-num">' + num(t.part[1]) + '</td></tr>' +
      '<tr><th scope="row" colspan="4">Total</th><td class="pk-num">' + num(t.total[0]) + '</td><td class="pk-num">' + num(t.total[1]) + '</td></tr></tfoot></table>' +
      '<ol class="pk-history br-history">' + t.history.map(function (r) { return '<li><span class="pk-history-no">' + r.number + '</span> ' + esc(r.summary) + '</li>'; }).join('') + '</ol>';
  }
  function playerHtml(t, s) {
    var i = t.seats.indexOf(s);
    return '<div class="pk-player-head"><span class="pk-player-name">' + esc(s.name) + '</span><span class="pk-player-stack">' + SEATS[i] + '</span></div>' +
      '<div class="pk-player-what">' + (s.kind === 'person' ? 'You' : esc(s.provider + ' · ' + s.model)) + ' · ' + SIDES[side(i)] + '</div>' +
      (s.bio ? '<p class="pk-bio">' + esc(s.bio) + '</p>' : '<p class="pk-bio pk-bio-none">No bio.</p>') +
      (s.say ? '<p class="pk-player-what">Said: “' + esc(s.say) + '”</p>' : '') + (s.kind === 'model' ? '<div class="pk-player-what">' + usageWords(s) + '</div>' : '');
  }
  function drawPlayers(t) {
    q('players').innerHTML = t.seats.map(function (s) { return '<li class="pk-player">' + playerHtml(t, s) + '</li>'; }).join('');
    if (popSeat != null && $('gm-pop').matches(':popover-open')) $('gm-pop').innerHTML = playerHtml(t, t.seats[popSeat]);
  }
  function drawStatus() {
    var el = $('gm-status');
    if (route.view === 'home') { el.innerHTML = '<span>' + Object.keys(tables).length + ' tables</span>'; return; }
    if (route.view === 'new') { el.innerHTML = '<span>4 seats</span>'; return; }
    var t = tables[route.id], acu = totalAcu(t);
    var tok = totalTokens(t);
    el.innerHTML = '<span>Usage ' + num(tok) + ' tokens' + (acu ? ' · ' + acu.toFixed(2) + ' ACU' : '') + '</span>' +
      (t.cap ? '<meter class="meter" min="0" max="' + t.cap + '" value="' + Math.min(tok, t.cap) + '" aria-label="Usage against the cap"></meter><span>Cap ' + num(t.cap) + '</span>' : '<span>No cap</span>');
  }
  function draw() {
    $('gm-window').hidden = closed; $('gm-closed').hidden = !closed;
    var t = route.view === 'table' ? tables[route.id] : null;
    $('gm-win-title').textContent = t ? t.title : route.view === 'new' ? 'New Table' : 'Bridge';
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

  /* === Routing, closing and pausing, as in Hold 'Em and Spades ========== */
  function leave() { var t = route.view === 'table' ? tables[route.id] : null; if (t && t.status === 'playing') { clearTimeout(timers[t.id]); t.status = 'paused'; t.pausing = false; } }
  function resume() { var t = route.view === 'table' ? tables[route.id] : null; if (t && running(t)) { if (t.hand && t.hand.acting != null) t.hand.actingFrom = Date.now(); later(t, 300); } }
  function go() {
    var hash = location.hash.replace(/^#/, ''), m = /^t=(\w+)$/.exec(hash);
    if ($('gm-pop').matches(':popover-open')) $('gm-pop').hidePopover();
    lastToolbar = ''; leave(); level = null;
    if (m && tables[m[1]]) { route = { view: 'table', id: m[1] }; drawTable(); resume(); }
    else if (hash === 'new') { route = { view: 'new', id: null }; drawNew(); }
    else { route = { view: 'home', id: null }; drawHome(); }
    draw();
  }
  window.addEventListener('hashchange', go);
  $('gm-close').addEventListener('click', function () { leave(); closed = true; draw(); });
  $('gm-reopen').addEventListener('click', function () { closed = false; draw(); });

  document.addEventListener('click', function (e) {
    var el = e.target.closest('[data-cmd], [data-level], [data-call], [data-card], [data-dummy], [data-info], [data-tab], [data-delete]');
    if (!el || el.disabled) return;
    var t = route.view === 'table' ? tables[route.id] : null, h = t && t.hand;
    if (el.hasAttribute('data-level')) { level = +el.getAttribute('data-level'); draw(); return; }
    if (el.hasAttribute('data-call')) { var c = el.getAttribute('data-call'); if (legalCalls(h, h.turn).indexOf(c) < 0) return; level = null; call(t, h.turn, c); draw(); later(t, t.pace / 2); return; }
    if (el.hasAttribute('data-card') || el.hasAttribute('data-dummy')) {
      var cardId = el.getAttribute('data-card') || el.getAttribute('data-dummy');
      if (legal(t, h.turn).indexOf(cardId) < 0) return;
      play(t, h.turn, cardId); draw(); later(t, h.winner != null ? Math.max(1200, t.pace) : t.pace / 2); return;
    }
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
      case 'reveal': t.reveal = !t.reveal; draw(); break;
      case 'play': if (t.status === 'playing') t.pausing = true; else { t.status = 'playing'; t.pausing = false; step(t); } draw(); break;
      case 'end': t.ending = !t.ending; if (t.ending && t.status === 'paused') finish(t); draw(); break;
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
  gmHost.launcher('Bridge', function () { closed = false; if (location.hash) location.hash = ''; else go(); });
  gmHost.tableMenu(function (row) {
    var t = tables[route.id], playing = t.status === 'playing';
    return row('play', playing ? 'Pause' : 'Play', playing ? 'pause' : 'play', t.pausing || t.ending) + row('end', t.ending ? 'Keep Playing' : 'End Game', 'flag') +
      '<hr class="menu-sep">' + row('settings', 'Settings…', 'gear') + row('delete', 'Delete Table…', 'bin');
  });
  gmHost.reviewBar();

  window.__bridge = { tables: tables, legal: legal, legalCalls: legalCalls, playing: function (id) { return running(tables[id]) && shown(tables[id]); } };
  gmHost.onFonts(function () { if (route.view === 'table') drawTableState(tables[route.id]); });
  go();
  document.documentElement.dataset.mockReady = 'true';
})();
