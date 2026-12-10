const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { test } = require('node:test');

function makeElement(tag, id = '') {
  const listeners = new Map();
  const children = [];
  const attrs = new Map();
  const classSet = new Set();
  const el = {
    tagName: tag.toUpperCase(),
    id,
    value: '',
    hidden: false,
    disabled: false,
    textContent: '',
    title: '',
    href: '',
    dataset: {},
    parentNode: null,
    parentElement: null,
    scrollTop: 0,
    scrollLeft: 0,
    children,
    classList: {
      add: (...names) => names.forEach(n => classSet.add(n)),
      contains: name => classSet.has(name)
    },
    get className() { return Array.from(classSet).join(' '); },
    set className(v) { classSet.clear(); String(v || '').split(/\s+/).filter(Boolean).forEach(n => classSet.add(n)); },
    get childElementCount() { return children.length; },
    get firstChild() { return children[0] || null; },
    get firstElementChild() { return children[0] || null; },
    get lastElementChild() { return children[children.length - 1] || null; },
    get nextElementSibling() {
      if (!el.parentNode) return null;
      const idx = el.parentNode.children.indexOf(el);
      return idx >= 0 ? el.parentNode.children[idx + 1] || null : null;
    },
    set innerHTML(html) {
      children.length = 0;
      if (html.includes('session-title')) {
        const a = makeElement('a');
        const line = makeElement('span');
        line.classList.add('browser-row-line');
        const titleSpan = makeElement('span');
        titleSpan.classList.add('browser-row-title', 'session-title');
        const slot = makeElement('span');
        slot.classList.add('session-attention-slot');
        line.appendChild(titleSpan);
        line.appendChild(slot);
        const reason = makeElement('span');
        reason.classList.add('session-reason');
        const meta = makeElement('span');
        meta.classList.add('md-meta', 'session-row-meta');
        a.appendChild(line);
        a.appendChild(reason);
        a.appendChild(meta);
        el.appendChild(a);
      }
    },
    appendChild(child) {
      if (child.parentNode) {
        const prev = child.parentNode.children.indexOf(child);
        if (prev >= 0) child.parentNode.children.splice(prev, 1);
      }
      child.parentNode = el;
      child.parentElement = el;
      children.push(child);
      return child;
    },
    replaceChildren(...nodes) {
      children.forEach(c => { c.parentNode = null; c.parentElement = null; });
      children.length = 0;
      nodes.forEach(n => el.appendChild(n));
    },
    remove() {
      if (!el.parentNode) return;
      const idx = el.parentNode.children.indexOf(el);
      if (idx >= 0) el.parentNode.children.splice(idx, 1);
      el.parentNode = null;
      el.parentElement = null;
    },
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
    removeAttribute(k) { attrs.delete(k); },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    matches() { return false; },
    contains(node) {
      for (let cur = node; cur; cur = cur.parentNode) if (cur === el) return true;
      return false;
    },
    closest(selector) {
      if (selector === '.browser-group') return el._group || el;
      return null;
    },
    querySelector(selector) { return el.querySelectorAll(selector)[0] || null; },
    querySelectorAll(selector) {
      const out = [];
      const walk = node => {
        for (const child of node.children) {
          if (matchesSelector(child, selector, node === el)) out.push(child);
          walk(child);
        }
      };
      walk(el);
      return out;
    }
  };
  return el;
}

function matchesSelector(el, selector, isDirectChild) {
  if (selector === 'input.session-rename') return el.tagName === 'INPUT' && el.classList.contains('session-rename');
  if (selector === '[data-menu-for]') return el.getAttribute('data-menu-for') !== null;
  if (selector === '.md-row[data-session-row]') return el.classList.contains('md-row') && !!el.dataset.sessionRow;
  if (selector === '.session-title') return el.classList.contains('session-title');
  if (selector === '.md-meta') return el.classList.contains('md-meta');
  if (selector === '.session-reason') return el.classList.contains('session-reason');
  if (selector === '.session-badge') return el.classList.contains('session-badge');
  if (selector === '.browser-row-line') return el.classList.contains('browser-row-line');
  if (selector === '.session-attention-slot') return el.classList.contains('session-attention-slot');
  if (selector === '.team-state-slot') return el.classList.contains('team-state-slot');
  if (selector === '.browser-group-body') return el.classList.contains('browser-group-body');
  if (selector === '.empty-state-title') return el.classList.contains('empty-state-title');
  if (selector === '.empty-state-body') return el.classList.contains('empty-state-body');
  if (selector === ':scope > .browser-group-head > .browser-group-count') return el.classList.contains('browser-group-count');
  const exactRow = selector.match(/^\.md-row\[data-session-row="(.+)"\]$/);
  if (exactRow) return el.classList.contains('md-row') && el.dataset.sessionRow === exactRow[1];
  return false;
}

function fixture(initialChats) {
  const elements = {};
  for (const id of ['sessions', 'workspace-chats', 'sessions-empty', 'workspace-chats-empty', 'chat-filter', 'chat-scope', 'remove', 'remove-title', 'remove-body', 'remove-go']) {
    elements[id] = makeElement('div', id);
  }
  elements['chat-scope'].value = 'all';
  for (const emptyId of ['sessions-empty', 'workspace-chats-empty']) {
    const t = makeElement('div'); t.classList.add('empty-state-title');
    const b = makeElement('div'); b.classList.add('empty-state-body');
    elements[emptyId].appendChild(t); elements[emptyId].appendChild(b);
  }
  const wsGroup = makeElement('section');
  const wsHead = makeElement('div'); wsHead.classList.add('browser-group-head');
  const wsCount = makeElement('span'); wsCount.classList.add('browser-group-count');
  wsHead.appendChild(wsCount); wsGroup.appendChild(wsHead);
  elements['workspace-chats']._group = wsGroup;

  const hostHandlers = new Map();
  const directoryChats = initialChats.map(c => Object.assign({}, c));
  const sessions = {};
  const failures = [];
  const disposed = [];
  let readDirectoryCalls = 0;

  const api = {
    ReadChatDirectory: async query => {
      readDirectoryCalls++;
      const chats = directoryChats.filter(c => {
        if (query.workspace && c.cwd.toLowerCase() !== query.workspace.toLowerCase()) return false;
        if (query.filter && !(c.title || '').toLowerCase().includes(query.filter.toLowerCase())) return false;
        return true;
      });
      return { chats, after: '', hasMore: false };
    },
    ListChatCleanup: async () => ({
      rows: directoryChats.map(c => ({ sessionId: c.sessionId, title: c.title, workspace: c.cwd, provider: c.provider, lastActivity: c.updatedAt }))
    })
  };

  const document = {
    activeElement: null,
    getElementById: id => elements[id] || null,
    createElement: tag => makeElement(tag),
    querySelectorAll: selector => [
      ...elements['sessions'].querySelectorAll(selector),
      ...elements['workspace-chats'].querySelectorAll(selector)
    ],
    addEventListener() {},
    dispatchEvent() {}
  };

  const window = {
    dinahHost: {
      on(event, fn) {
        if (!hostHandlers.has(event)) hostHandlers.set(event, []);
        hostHandlers.get(event).push(fn);
      }
    },
    dinahStateOrder: { forget() {} },
    dinahRender: { enqueue(_host, _key, fn) { fn(); } },
    dinahHelpers: {
      arrange(container, list) { container.replaceChildren(...list); },
      windowOf: () => null,
      setAttr() {},
      message: e => String(e)
    },
    dinahChatState: {
      setBusyRemoved() {},
      read: info => ({ exec: { state: 'idle' }, life: info.open ? 'open' : 'closed', window: false, elsewhere: false }),
      describe: () => ({ label: 'Idle' }),
      badge: () => { const b = makeElement('span'); b.classList.add('session-badge'); return b; },
      busyCount: () => 0
    },
    dinahBrowserList: {
      badge: () => makeElement('span'),
      setCount() {}
    }
  };

  const sandbox = {
    window,
    document,
    dinahRegional: { format: () => '12:00' },
    CSS: { escape: s => s },
    CustomEvent: function (name) { this.type = name; },
    MutationObserver: function () { this.observe = () => {}; },
    requestAnimationFrame: () => 1,
    performance: { now: () => 0 },
    setTimeout,
    clearTimeout,
    queueMicrotask
  };
  vm.runInNewContext(fs.readFileSync(require.resolve('../../chat-browser.js'), 'utf8'), sandbox);

  function S(id) {
    if (!sessions[id]) sessions[id] = { id, info: { sessionId: id, title: '', cwd: '', provider: 'devin', updatedAt: '', open: false } };
    return sessions[id];
  }
  function applyInfo(s, row) {
    Object.assign(s.info, row);
    return true;
  }
  const browser = window.dinahChatBrowser.create({
    app: () => api,
    fail: err => failures.push(err),
    toast: msg => { failures.push(new Error(msg)); return makeElement('div'); },
    productName: () => 'Invented Product',
    sessionProvider: s => s.info.provider || 'devin',
    providerName: p => p,
    notices: { list: () => [], remove() {} },
    sessions,
    S,
    applyInfo,
    removeSession: id => { delete sessions[id]; return true; },
    beginRestore: () => true,
    restoreSession: info => { const s = S(info.sessionId); applyInfo(s, info); return s; },
    isRemoved: () => false,
    show() {},
    openSession: async id => S(id),
    workspace: () => 'C:/WS-A',
    openPaths: () => ['C:/WS-A'],
    workspaceLabel: ws => ws,
    needsCount: () => 0,
    earlierSubagents: () => [],
    active: () => null,
    disposeChat: s => { if (s) disposed.push(s.id); },
    browserSection: (host, key) => {
      const sec = makeElement('section');
      sec.dataset.section = key;
      const head = makeElement('div'); head.classList.add('browser-group-head');
      const count = makeElement('span'); count.classList.add('browser-group-count');
      head.appendChild(count);
      const body = makeElement('div'); body.classList.add('browser-group-body');
      sec.appendChild(head); sec.appendChild(body);
      host.appendChild(sec);
    }
  });

  const emitHost = (event, payload) => {
    for (const fn of hostHandlers.get(event) || []) fn(payload);
  };
  const renderedIds = hostId => elements[hostId].querySelectorAll('.md-row[data-session-row]').map(r => r.dataset.sessionRow);

  return { window, browser, directoryChats, sessions, failures, disposed, emitHost, renderedIds, readDirectoryCalls: () => readDirectoryCalls };
}

test('Foundation directory removes deleted chat cleanly without TypeError and restores it into sidebar', async () => {
  const f = fixture([
    { sessionId: 'chat-a', title: 'Alpha', cwd: 'C:/WS-A', provider: 'devin', updatedAt: '2026-12-05T08:00:00Z', open: false },
    { sessionId: 'chat-b', title: 'Beta', cwd: 'C:/WS-A', provider: 'devin', updatedAt: '2026-12-05T09:00:00Z', open: false }
  ]);

  await f.browser.refreshSessions();
  assert.deepEqual(f.renderedIds('sessions'), ['chat-b', 'chat-a']);
  assert.deepEqual(f.renderedIds('workspace-chats'), ['chat-b', 'chat-a']);

  // Simulate host removing chat-a: directory drops chat-a without throwing TypeError.
  const removedChat = f.directoryChats.splice(0, 1)[0];
  assert.doesNotThrow(() => f.emitHost('chat:removed', { sessionId: 'chat-a' }));
  assert.equal(f.failures.length, 0);
  assert.equal(f.sessions['chat-a'], undefined);
  assert.deepEqual(f.disposed, ['chat-a']);
  assert.deepEqual(f.renderedIds('sessions'), ['chat-b']);
  assert.deepEqual(f.renderedIds('workspace-chats'), ['chat-b']);

  // Simulate host restoring chat-a: chat-a immediately reappears in Foundation sidebar lists.
  f.directoryChats.push(removedChat);
  const callsBeforeRestore = f.readDirectoryCalls();
  f.window.dinahChats.restore({
    sessionId: removedChat.sessionId,
    title: removedChat.title,
    workspace: removedChat.cwd,
    provider: removedChat.provider,
    lastActivity: removedChat.updatedAt
  });
  assert.deepEqual(f.renderedIds('sessions'), ['chat-b', 'chat-a']);
  assert.deepEqual(f.renderedIds('workspace-chats'), ['chat-b', 'chat-a']);
  await new Promise(resolve => setImmediate(resolve));
  assert.ok(f.readDirectoryCalls() > callsBeforeRestore, 'restore should refresh Foundation directory');
  assert.deepEqual(f.renderedIds('sessions'), ['chat-b', 'chat-a']);
  assert.deepEqual(f.renderedIds('workspace-chats'), ['chat-b', 'chat-a']);
  assert.equal(f.failures.length, 0);
});

test('Foundation directory remove ignores missing sessions[id] even during pending refresh', async () => {
  const f = fixture([
    { sessionId: 'chat-a', title: 'Alpha', cwd: 'C:/WS-A', provider: 'devin', updatedAt: '2026-12-05T08:00:00Z', open: false },
    { sessionId: 'chat-b', title: 'Beta', cwd: 'C:/WS-A', provider: 'devin', updatedAt: '2026-12-05T09:00:00Z', open: false }
  ]);

  await f.browser.refreshSessions();
  // Manually drop sessions['chat-a'] to verify visibleChatIds guards undefined sessions safely.
  delete f.sessions['chat-a'];
  assert.doesNotThrow(() => f.browser.drawSessions());
  assert.deepEqual(f.renderedIds('sessions'), ['chat-b']);
  assert.deepEqual(f.renderedIds('workspace-chats'), ['chat-b']);
});

test('Foundation directory restore respects workspace scoping', async () => {
  const f = fixture([
    { sessionId: 'chat-a', title: 'Alpha', cwd: 'C:/WS-A', provider: 'devin', updatedAt: '2026-12-05T08:00:00Z', open: false }
  ]);

  await f.browser.refreshSessions();
  const other = { sessionId: 'chat-other', title: 'Other WS', cwd: 'C:/WS-B', provider: 'devin', updatedAt: '2026-12-05T10:00:00Z', open: false };
  f.directoryChats.push(other);
  f.window.dinahChats.restore({
    sessionId: other.sessionId,
    title: other.title,
    workspace: other.cwd,
    provider: other.provider,
    lastActivity: other.updatedAt
  });
  assert.deepEqual(f.renderedIds('sessions'), ['chat-other', 'chat-a']);
  assert.deepEqual(f.renderedIds('workspace-chats'), ['chat-a']);
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(f.renderedIds('sessions'), ['chat-other', 'chat-a']);
  assert.deepEqual(f.renderedIds('workspace-chats'), ['chat-a']);
  assert.equal(f.failures.length, 0);
});
