/* Agent defaults mockup. Every agent, its models and its options are
   invented; nothing is saved and no program is started. */
(function () {
  'use strict';

  function fresh() {
    return {
      defaultId: 'claude',
      agents: [
        { id: 'claude', name: 'Claude', status: 'ready', path: 'C:\\Programs\\Claude\\claude-agent.exe',
          models: ['Opus 5.5', 'Sonnet 5.5', 'Haiku 5.5'], model: 'Opus 5.5',
          options: [{ id: 'mode', name: 'Mode', values: ['Ask', 'Accept Edits', 'Plan'], value: '' },
                    { id: 'thinking', name: 'Thinking', values: ['Off', 'On'], value: 'On' }] },
        { id: 'codex', name: 'Codex', status: 'ready', path: 'C:\\Programs\\Codex\\codex.exe',
          models: ['GPT-6.2-Sol', 'GPT-6.2', 'GPT-6.1-Mini'], model: '',
          options: [{ id: 'effort', name: 'Effort', values: ['Low', 'Medium', 'High'], value: '' },
                    { id: 'approval', name: 'Approval', values: ['Ask', 'Auto', 'Read Only'], value: '' }] },
        { id: 'devin', name: 'Devin', status: 'ready', path: 'C:\\Programs\\Devin\\devin.exe',
          models: ['Adaptive', 'Fast'], model: '',
          options: [{ id: 'mode', name: 'Mode', values: ['Normal', 'Plan'], value: '' }] },
        { id: 'antigravity', name: 'Antigravity', status: 'signin', path: 'C:\\Programs\\Antigravity\\antigravity.exe',
          models: null, model: '', options: [] },
        { id: 'ollama', name: 'Ollama', status: 'ready', path: 'http://127.0.0.1:11434',
          models: ['llama-4:8b', 'qwen-4:14b', 'tiny:4b'], model: 'qwen-4:14b',
          options: [{ id: 'context', name: 'Context', values: ['8K', '32K', '128K'], value: '' }] }
      ]
    };
  }
  var state = fresh();
  var $ = function (id) { return document.getElementById(id); };
  var cards = $('mock-cards'), said = $('mock-said');

  function say(text) { said.textContent = text; }
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function agent(id) { return state.agents.filter(function (a) { return a.id === id; })[0]; }

  function badge(a) {
    if (a.status === 'testing') return el('span', 'badge accent', 'Testing');
    if (a.status === 'signin') return el('span', 'badge warn', 'Sign In');
    return el('span', 'badge positive', 'Ready');
  }

  function select(label, a, current, values, onChange) {
    var id = 'mock-' + a.id + '-' + label.toLowerCase();
    var l = el('label', 'form-label', label); l.htmlFor = id;
    var wrap = el('span', 'form-select-wrap'), s = el('select', 'form-select'); s.id = id;
    var own = el('option', null, a.name + ' default'); own.value = ''; s.appendChild(own);
    values.forEach(function (v) { var o = el('option', null, v); o.value = v; o.selected = v === current; s.appendChild(o); });
    s.addEventListener('change', function () { onChange(s.value); });
    wrap.appendChild(s);
    return [l, wrap];
  }

  function card(a) {
    var c = el('section', 'card vstack gap-3 mock-card'); c.dataset.agent = a.id;
    var head = el('div', 'mock-card-head');
    head.append(el('h3', 'card-title', a.name));
    if (a.id === state.defaultId) head.append(el('span', 'badge accent', 'Default'));
    head.append(badge(a));
    c.appendChild(head);

    var fields = el('div', 'mock-fields');
    if (!a.models) {
      fields.append(el('p', 'form-help mock-missing', 'Models not loaded.'));
    } else {
      fields.append.apply(fields, select('Model', a, a.model, a.models, function (v) {
        a.model = v; say(a.name + ': ' + (v || a.name + ' default') + ' for new chats.');
      }));
      a.options.forEach(function (o) {
        fields.append.apply(fields, select(o.name, a, o.value, o.values, function (v) {
          o.value = v; say(a.name + ': ' + o.name + ' ' + (v || a.name + ' default') + ' for new chats.');
        }));
      });
    }
    c.appendChild(fields);

    var actions = el('div', 'settings-actions');
    var test = el('button', 'btn btn-sm', a.status === 'signin' ? 'Sign In' : 'Test'); test.type = 'button';
    test.disabled = a.status === 'testing';
    test.addEventListener('click', function () { runTest(a); });
    var make = el('button', 'btn btn-sm', 'Make Default'); make.type = 'button';
    make.disabled = a.id === state.defaultId || !a.models;
    make.addEventListener('click', function () { makeDefault(a.id); });
    actions.append(test, make);
    c.appendChild(actions);

    var program = el('details', 'mock-program');
    program.append(el('summary', null, 'Program'), el('p', 'form-help', a.path));
    var choose = el('button', 'btn btn-sm', 'Choose…'); choose.type = 'button';
    choose.addEventListener('click', function () { say(a.name + ': the system\u2019s file picker opens.'); });
    program.append(choose);
    c.appendChild(program);
    return c;
  }

  function runTest(a) {
    a.status = 'testing'; draw(); say(a.name + ': testing.');
    setTimeout(function () {
      a.status = 'ready';
      if (!a.models) {
        a.models = ['Gemini 4 Pro', 'Gemini 4 Flash'];
        a.options = [{ id: 'mode', name: 'Mode', values: ['Agent', 'Review'], value: '' }];
      }
      draw(); say(a.name + ': ready, ' + a.models.length + ' models.');
    }, 900);
  }

  function makeDefault(id) {
    state.defaultId = id; draw(); say(agent(id).name + ' is the default for new chats.');
  }

  function draw() {
    var open = {};
    cards.querySelectorAll('details[open]').forEach(function (d) { open[d.closest('[data-agent]').dataset.agent] = true; });
    cards.replaceChildren.apply(cards, state.agents.map(card));
    Object.keys(open).forEach(function (id) { var d = cards.querySelector('[data-agent="' + id + '"] details'); if (d) d.open = true; });
    var def = $('mock-default');
    def.replaceChildren.apply(def, state.agents.filter(function (a) { return a.models; }).map(function (a) {
      var o = el('option', null, a.name); o.value = a.id; o.selected = a.id === state.defaultId; return o;
    }));
  }

  $('mock-default').addEventListener('change', function (e) { makeDefault(e.target.value); });
  $('mock-scan').addEventListener('click', function () { say('Found ' + state.agents.length + ' agents.'); });
  $('mock-test-all').addEventListener('click', function () { state.agents.forEach(runTest); });
  $('mock-size').addEventListener('change', function (e) { $('mock-window').dataset.size = e.target.value; });
  $('mock-theme').addEventListener('click', function (e) {
    var dark = document.documentElement.dataset.theme !== 'dark';
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    e.target.textContent = dark ? 'Light' : 'Dark';
  });
  $('mock-reset').addEventListener('click', function () { state = fresh(); say(''); draw(); });
  draw();
})();
