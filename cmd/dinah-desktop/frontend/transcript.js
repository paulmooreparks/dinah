/* A transcript owns following, deliberate navigation and per-message seen
   state. Chat and group adapters supply their message rows and persistence. */
(function () {
  'use strict';
  var node = window.dinahHelpers.node;
  /* An attribute written with the value it already has still makes the
     browser look again at every style rule that reads it, and a rule with
     :has() carries that to the window's whole content and to its
     neighbours. A streamed chunk wrote these several times each, which
     restyled thousands of elements for nothing (17 November 2026), so each
     is written only when it changes. */
  function setHidden(el, value) { value = !!value; if (el.hidden !== value) el.hidden = value; }
  /* The window in front, kept from the window layer's announcement of each
     change, which carries its state. Asking the layer for its state instead
     copies the whole arrangement, and every transcript asked on every
     streamed chunk. */
  var topKey;
  function topWindow() {
    if (topKey === undefined) topKey = window.pudlWindows.state().top || null;
    return topKey;
  }
  document.addEventListener('pudl:windows-change', function (event) { topKey = event.detail && event.detail.top || null; });
  // Whether the element's window is drawn at all (covered-windows.js). Measuring inside one that is not would lay it out.
  function covered(el) { return !!window.dinahCovered && window.dinahCovered.is(el); }
  function mount(o) {
    var log = o.log, content = o.content, disposed = false, following = true;
    var frame = 0, navigationTarget = null, leavingEnd = false;
    var known = new Set(), unseen = new Map(), started = false, sequence = 0, localKeys = new WeakMap(), seenSignature = '';
    log.setAttribute('data-follow-end', '');
    log.tabIndex = log.tabIndex < 0 ? 0 : log.tabIndex;
    var wrap = o.jump && o.jump.parentElement || node('div', 'jump-end-wrap');
    var jump = o.jump || node('button', 'icon-btn jump-end');
    if (!o.jump) {
      jump.type = 'button'; jump.setAttribute('aria-label', 'Jump to the latest'); jump.title = 'Jump to the latest';
      var glyph = node('span', 'glyph'); glyph.style.setProperty('--glyph', 'var(--glyph-arrow-down)'); glyph.setAttribute('aria-hidden', 'true');
      jump.appendChild(glyph); wrap.appendChild(jump); log.appendChild(wrap);
    }
    var stopped = o.stopped || node('button', 'btn btn-sm', 'Last Read');
    if (!o.stopped) stopped.title = 'Go to where you stopped reading';
    var controls = o.stopped || node('div', 'transcript-unread-controls');
    stopped.type = 'button';
    if (!o.stopped) { controls.appendChild(stopped); log.before(controls); }
    // A host that keeps the control in place itself, enabling it rather
    // than hiding it, is told when it is offered.
    function showStopped(shown) { if (o.stoppedChanged) o.stoppedChanged(shown); else setHidden(controls, !shown); }
    showStopped(false);
    var divider = node('p', 'transcript-unread-divider'); divider.setAttribute('role', 'status');
    var unreadGlyph = node('span', 'glyph'), unreadWords = node('span');
    unreadGlyph.style.setProperty('--glyph', 'var(--glyph-info)'); unreadGlyph.setAttribute('aria-hidden', 'true'); divider.append(unreadGlyph, unreadWords);
    function atEnd() { return log.scrollHeight - log.scrollTop - log.clientHeight < 24; }
    // An upward wheel gesture owns the position even inside the end tolerance.
    // Release this guard once it leaves that tolerance or reverses direction.
    function mayResume() {
      if (!atEnd()) leavingEnd = false;
      return !leavingEnd && atEnd() && !(o.tailMissing && o.tailMissing());
    }
    function active() {
      var win = o.root.closest('.win');
      return !!win && !win.hidden && topWindow() === win.dataset.win && document.visibilityState === 'visible' && !!log.clientHeight;
    }
    function ready() { return (!o.ready || o.ready()) && document.documentElement.dataset.uiStateReady === 'true'; }
    function setFollowing(value) {
      following = !!value;
      if (log.dataset.following !== String(following)) log.dataset.following = String(following);
      if (following) { leavingEnd = false; navigationTarget = null; window.dinahChatText.releasePlace(log); }
      if (o.followingChanged) o.followingChanged(following);
      setHidden(jump, !log.clientHeight || !(o.tailMissing && o.tailMissing()) && (following || atEnd()));
    }
    function release() {
      navigationTarget = null;
      window.dinahChatText.releasePlace(log);
      if (window.dinahUIState) window.dinahUIState.releaseScroll(log);
    }
    function wholeVisible(el) {
      if (!el || !el.isConnected) return false;
      var a = log.getBoundingClientRect(), b = el.getBoundingClientRect();
      var style = getComputedStyle(log), paddingTop = parseFloat(style.paddingTop) || 0, paddingBottom = parseFloat(style.paddingBottom) || 0;
      var top = Math.max(a.top + log.clientTop + paddingTop, 0), bottom = Math.min(a.top + log.clientTop + log.clientHeight - paddingBottom, innerHeight);
      var intersection = Math.max(0, Math.min(b.bottom, bottom) - Math.max(b.top, top));
      return b.height > 0 && intersection + 2 >= Math.min(b.height, bottom - top);
    }
    function messages() {
      return (o.entries ? o.entries() : []).filter(function (entry) { return entry.element && entry.eligible !== false; }).map(function (entry) {
        if (entry.key === undefined) { var identity = entry.identity || entry.element; if (!localKeys.has(identity)) localKeys.set(identity, 'local-' + (++sequence)); entry.key = localKeys.get(identity); }
        entry.key = String(entry.key); return entry;
      });
    }
    function updateSeen() {
      if (disposed || !ready()) return;
      var rows = messages(), present = new Set();
      rows.forEach(function (entry) {
        present.add(entry.key);
        if (!known.has(entry.key) && (started || o.initialSeen && !o.initialSeen(entry))) unseen.set(entry.key, entry);
        if (unseen.has(entry.key)) unseen.set(entry.key, entry);
      });
      // Remember only current keys; removed rows must remain collectible.
      known = present;
      started = true;
      Array.from(unseen.keys()).forEach(function (key) { if (!present.has(key)) unseen.delete(key); });
      if (active()) {
        if (mayResume()) { unseen.clear(); setFollowing(true); }
        else unseen.forEach(function (entry, key) { if (wholeVisible(entry.element)) unseen.delete(key); });
      }
      var pending = rows.filter(function (entry) { return unseen.has(entry.key); }), first = pending[0];
      var anchor = !following && rows.find(function (entry) { return entry.element.getBoundingClientRect().bottom > log.getBoundingClientRect().top; });
      var anchorTop = anchor && anchor.element.getBoundingClientRect().top - log.getBoundingClientRect().top;
      var words = pending.length + (pending.length === 1 ? ' new message' : ' new messages');
      if (first) {
        if (unreadWords.textContent !== words) unreadWords.textContent = words;
        if (divider.nextElementSibling !== first.element) first.element.before(divider);
      } else if (divider.parentNode) divider.remove();
      showStopped(!!first);
      setHidden(jump, !log.clientHeight || !(o.tailMissing && o.tailMissing()) && (following || atEnd()));
      if (anchor && anchor.element.isConnected) {
        var shift = anchor.element.getBoundingClientRect().top - log.getBoundingClientRect().top - anchorTop;
        if (Math.abs(shift) > 0.5) { log.scrollTop += shift; }
      }
      var reachedEnd = active() && atEnd();
      var signature = JSON.stringify([rows.map(function (entry) { return entry.key; }), pending.map(function (entry) { return entry.key; }), reachedEnd]);
      if (signature !== seenSignature) {
        seenSignature = signature;
        if (o.seenChanged) o.seenChanged({ entries: rows, unseen: pending, atEnd: reachedEnd });
      }
      reportShown(active() ? rows.filter(function (entry) { return wholeVisible(entry.element); }).map(function (entry) { return entry.key; }) : []);
    }
    /* The host is told which messages are on screen whole while this window
       is in front, each time that list changes, and an empty list when the
       window goes behind another or closes. */
    var shownSignature = '';
    function reportShown(keys) {
      if (!o.shown) return;
      var signature = keys.join(',');
      if (signature === shownSignature) return;
      shownSignature = signature; o.shown(keys);
    }
    function check() {
      if (disposed || covered(log) || !log.clientHeight) return;
      // Only deliberate navigation releases following. A delayed layout scroll
      // can carry an old position after both the extent and viewport settled.
      if (following) queueTail();
      else setFollowing(mayResume());
      updateSeen();
    }
    function scroll(force) {
      /* A covered window's transcript is not laid out, so there is nothing
         to follow yet; it is brought to its end when the window shows again
         (uncovered, below). */
      if (disposed || covered(log) || !log.clientHeight) return;
      if (window.dinahUIState && window.dinahUIState.restorePending(log)) {
        window.dinahUIState.restoreNow(log); setFollowing(atEnd()); updateSeen(); return;
      }
      if (force) setFollowing(true);
      if (following) { window.dinahChatText.releasePlace(log); log.scrollTop = log.scrollHeight; }
      if (o.scrolled) o.scrolled();
      setHidden(jump, !(o.tailMissing && o.tailMissing()) && (following || atEnd())); updateSeen();
      // Seen controls and the unread divider can change the viewport or extent.
      // Finish the same operation at the resulting end, before another frame.
      if (following) log.scrollTop = log.scrollHeight;
    }
    function queueTail() {
      if (disposed || !following || o.canTail && !o.canTail()) return;
      schedule();
    }
    function centreTarget() {
      if (!navigationTarget) return;
      if (!navigationTarget.isConnected) { navigationTarget = null; return; }
      var viewport = log.getBoundingClientRect(), row = navigationTarget.getBoundingClientRect();
      var shift = (row.top + row.bottom - viewport.top - viewport.bottom) / 2;
      if (Math.abs(shift) > 0.5) log.scrollTop += shift;
    }
    function navigate(row) {
      release(); setFollowing(false); navigationTarget = row;
      centreTarget(); schedule();
    }
    function schedule() {
      if (disposed || frame) return;
      frame = requestAnimationFrame(function () { frame = 0; if (disposed || covered(log)) return; if (following && (!o.canTail || o.canTail())) scroll(); else { updateSeen(); centreTarget(); } });
    }
    /* The window layer's changes concern a transcript only when its own
       window is the one now in front, which is when what it shows counts as
       read. Every transcript used to lay itself out for every change to any
       window, so raising one window cost a layout for each open chat. A
       change to the transcript's own size reaches it through its resize
       observer. */
    function windowsChanged(event) {
      var win = o.root.closest('.win');
      if (!win || !event.detail || event.detail.top === win.dataset.win) schedule();
    }
    function uncovered(event) { if (event.detail.window.contains(log)) schedule(); }
    function input(event) {
      if (event.type === 'keydown' && (event.defaultPrevented || event.target !== log || !['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', ' '].includes(event.key))) return;
      if (event.type === 'pointerdown' && event.target !== log) return;
      if (event.type === 'keydown' && !event.altKey && (!event.shiftKey || event.key === ' ') && (!(event.ctrlKey || event.metaKey) || event.key === 'Home' || event.key === 'End')) {
        event.preventDefault();
        if (event.key === 'End') latest();
        else {
          release(); setFollowing(false);
          if (event.key === 'Home') log.scrollTop = 0;
          else {
            var line = parseFloat(getComputedStyle(log).lineHeight) || parseFloat(getComputedStyle(log).fontSize) * 1.5;
            var amount = event.key === 'ArrowUp' || event.key === 'ArrowDown' ? line : log.clientHeight;
            var backward = event.key === 'ArrowUp' || event.key === 'PageUp' || event.key === ' ' && event.shiftKey;
            log.scrollTop += backward ? -amount : amount;
          }
          updateSeen();
        }
        return;
      }
      release();
      if (event.type === 'wheel' && event.deltaY) leavingEnd = event.deltaY < 0;
      if (event.type !== 'wheel' || event.deltaY < 0) setFollowing(false);
    }
    function restored() { window.dinahChatText.releasePlace(log); setFollowing(atEnd()); schedule(); }
    function latest() {
      release(); if (o.jumped) o.jumped(); scroll(true);
    }
    function whereStopped() {
      var first = Array.from(unseen.values())[0]; if (!first) return;
      release(); setFollowing(false); first.element.scrollIntoView({ block: 'start' }); schedule();
    }
    jump.addEventListener('click', latest); stopped.addEventListener('click', whereStopped);
    log.addEventListener('scroll', check, { passive: true }); log.addEventListener('dinah:scroll-restored', restored);
    ['wheel', 'touchstart', 'pointerdown'].forEach(function (name) { log.addEventListener(name, input, { passive: true }); });
    log.addEventListener('keydown', input);
    // A new row has no remembered size. Measure its content box before auto
    // visibility can skip it, then keep that measurement as its first fallback.
    var sizingRoot = o.root || content, sizingRows = new WeakSet();
    var rowSizes = new ResizeObserver(function (entries) {
      entries.forEach(function (entry) {
        var row = entry.target;
        if (!sizingRoot.contains(row) || entry.contentRect.height <= 0) return;
        var height = entry.contentRect.height + 'px';
        if (row.style.getPropertyValue('--activity-estimated-block-size') !== height) row.style.setProperty('--activity-estimated-block-size', height);
        if (!row.hasAttribute('data-transcript-measured')) row.setAttribute('data-transcript-measured', '');
      });
    });
    function sizeRows(node, removed) {
      if (node.nodeType !== 1) return;
      var rows = Array.from(node.querySelectorAll('.activity-row'));
      if (node.matches('.activity-row')) rows.unshift(node);
      rows.forEach(function (row) {
        if (removed && !sizingRoot.contains(row)) { rowSizes.unobserve(row); sizingRows.delete(row); }
        else if (!sizingRows.has(row)) { sizingRows.add(row); rowSizes.observe(row); }
      });
    }
    var rowChanges = new MutationObserver(function (changes) {
      changes.forEach(function (change) {
        change.removedNodes.forEach(function (node) { sizeRows(node, true); });
        change.addedNodes.forEach(function (node) { sizeRows(node, false); });
      });
    });
    rowChanges.observe(sizingRoot, { childList: true, subtree: true }); sizeRows(sizingRoot, false);
    var mutation = new MutationObserver(schedule); mutation.observe(content, { childList: true, subtree: true, characterData: true });
    var resize = new ResizeObserver(schedule); resize.observe(content); resize.observe(log);
    document.addEventListener('pudl:windows-change', windowsChanged); document.addEventListener('visibilitychange', schedule);
    document.addEventListener('dinah:window-uncovered', uncovered);
    setFollowing(true); schedule();
    return {
      admitHistory: function () { messages().forEach(function (entry) { known.add(entry.key); }); },
      pause: function () { release(); setFollowing(false); },
      resetMessages: function () { known.clear(); unseen.clear(); started = false; seenSignature = ''; divider.remove(); showStopped(false); },
      navigate: navigate, atEnd: atEnd, following: function () { return following; }, scroll: scroll, queueTail: queueTail, update: schedule,
      keep: function (run, deferTail) {
        if (!following) return window.dinahChatText.keepPlace(log, run);
        window.dinahChatText.releasePlace(log); var result = run(); if (!deferTail) scroll(true); return result;
      },
      position: function (value) {
        if (!value) return { following: following, top: log.scrollTop };
        release(); setFollowing(value.following); log.scrollTop = following ? log.scrollHeight : value.top; schedule();
      },
      destroy: function () {
        known.clear(); unseen.clear(); navigationTarget = null;
        reportShown([]);
        disposed = true; if (frame) cancelAnimationFrame(frame); mutation.disconnect(); resize.disconnect(); rowChanges.disconnect(); rowSizes.disconnect(); controls.remove(); divider.remove();
        jump.removeEventListener('click', latest); stopped.removeEventListener('click', whereStopped);
        log.removeEventListener('scroll', check); log.removeEventListener('dinah:scroll-restored', restored);
        ['wheel', 'touchstart', 'pointerdown', 'keydown'].forEach(function (name) { log.removeEventListener(name, input); });
        document.removeEventListener('pudl:windows-change', windowsChanged); document.removeEventListener('visibilitychange', schedule);
        document.removeEventListener('dinah:window-uncovered', uncovered);
      }
    };
  }
  window.dinahTranscript = { mount: mount };
})();
