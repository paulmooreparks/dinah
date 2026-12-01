/* Cooperative rendering for Dinah's live views. A draw callback does one
   bounded piece of work and returns true if it has more. */
(function () {
  'use strict';
  var pending = new Map(), roots = new Map(), frame = 0, running = false, invalidated = false;
  var budget = 6;
  var observer = new ResizeObserver(wake);
  function watch(root) {
    if (!root) return;
    var count = roots.get(root) || 0;
    if (!count) observer.observe(root);
    roots.set(root, count + 1);
  }
  function unwatch(root) {
    if (!root) return;
    var count = roots.get(root) - 1;
    if (count) roots.set(root, count);
    else { roots.delete(root); observer.unobserve(root); }
  }
  function visible(root) {
    return !root || (root.isConnected && root.getClientRects().length > 0);
  }
  function current(job) {
    var win = job.root && job.root.closest && job.root.closest('.win');
    return !win || win === document.querySelector('.win.active');
  }
  function drawable(job) { return visible(job.root) && (!job.waitForShow || current(job)); }
  function finishCurrent() {
    if (document.hidden || running) return;
    var work = [];
    pending.forEach(function (job, key) {
      if (!current(job)) { job.waitForShow = true; return; }
      if (visible(job.root)) work.push([key, job]);
    });
    if (!work.length) return;
    running = true;
    var after = [];
    try {
      work.forEach(function (entry) {
        var key = entry[0], job = entry[1];
        if (pending.get(key) !== job) return;
        job.waitForShow = false;
        try {
          var more;
          do {
            var version = job.version;
            more = job.draw(Infinity) === true || version !== job.version;
          } while (more && pending.get(key) === job);
          if (pending.get(key) === job) remove(key);
          if (job.after) after.push(job.after);
        } catch (error) {
          remove(key);
          setTimeout(function (err) { return function () { throw err; }; }(error), 0);
        }
      });
      after.forEach(function (fn) {
        try { fn(); }
        catch (error) { setTimeout(function () { throw error; }, 0); }
      });
    } finally {
      running = false;
      deferredReveal = Array.from(pending.values()).some(function (job) { return job.waitForShow; });
      settle();
    }
  }
  function wake() {
    if (!running && !frame && pending.size && !document.hidden) frame = requestAnimationFrame(flush);
  }
  function remove(key) {
    var job = pending.get(key);
    if (!job) return;
    pending.delete(key); unwatch(job.root);
    if (!pending.size && frame) { cancelAnimationFrame(frame); frame = 0; }
    settle();
  }
  /* idle() returns a promise that resolves when the queue has nothing it
     can draw: no frame is running or requested, and every job still queued
     belongs to a view that cannot be seen. A hidden page draws nothing, so
     it counts as idle. A check waits on this promise, never on a length of
     time (docs/CONTRIBUTING.md, Writing browser checks). Passing a root waits
     only for jobs rooted inside that view, independently of other windows. */
  var idlers = [];
  function quiet(root) {
    if (running && !root) return false;
    if (document.hidden) return true;
    if (frame && !root) return false;
    var work = false;
    pending.forEach(function (job) { if (!job.blocked && (!root || root === job.root || job.root && root.contains(job.root))) work = true; });
    return !work;
  }
  function settle() {
    if (!idlers.length) return;
    var waiters = idlers; idlers = [];
    waiters.forEach(function (waiter) { if (quiet(waiter.root)) waiter.resolve(); else idlers.push(waiter); });
  }
  function idle(root) { return new Promise(function (resolve) { idlers.push({ root: root, resolve: resolve }); settle(); }); }
  function enqueue(key, root, draw, after, label) {
    if (running) invalidated = true;
    var previous = pending.get(key);
    if (previous && previous.root === root) {
      previous.draw = draw; previous.after = after; previous.version++;
    } else {
      remove(key);
      pending.set(key, { root: root, draw: draw, after: after, version: 0, since: performance.now(), label: label || 'view update' });
      watch(root);
    }
    if (!previous || previous.root !== root || !previous.blocked) wake();
  }
  function flush() {
    frame = 0;
    if (document.hidden) return;
    running = true;
    invalidated = false;
    // Read visibility before any writes. Hidden jobs remain queued without
    // requesting frames until a window or size change wakes the queue.
    var ready = [];
    pending.forEach(function (job, key) {
      var wasBlocked = job.blocked;
      job.blocked = !drawable(job);
      if (job.blocked || wasBlocked) job.since = performance.now();
      if (!job.blocked) ready.push([key, job]);
    });
    var deadline = performance.now() + budget, after = [], more = false;
    try {
      for (var i = 0; i < ready.length; i++) {
        if (i && performance.now() >= deadline) { more = true; break; }
        var key = ready[i][0], job = ready[i][1];
        if (pending.get(key) !== job) continue;
        // Move unfinished work to the tail so a busy view cannot starve
        // the others. A job can run only once in this frame.
        pending.delete(key); pending.set(key, job);
        try {
          var version = job.version;
          var started = performance.now(), wait = started - job.since;
          if (job.draw(deadline) === true || version !== job.version) more = true;
          else if (pending.get(key) === job) remove(key);
          if (window.dinahAgentDiagnostics) window.dinahAgentDiagnostics.record(job.label, performance.now() - started, wait);
          if (window.dinahResponsiveness) window.dinahResponsiveness.record('render', job.label, performance.now() - started, wait);
          job.since = performance.now();
          if (job.after) after.push({ fn: job.after, label: job.label });
        } catch (error) {
          remove(key);
          setTimeout(function (err) { return function () { throw err; }; }(error), 0);
        }
      }
      // Geometry reads, including chat scrolling, follow all frame writes.
      after.forEach(function (entry) {
        try {
          var started = performance.now();
          entry.fn();
          if (window.dinahAgentDiagnostics) window.dinahAgentDiagnostics.record('layout follow-up', performance.now() - started, 0);
          if (window.dinahResponsiveness) window.dinahResponsiveness.record('render', 'layout follow-up', performance.now() - started, 0);
        }
        catch (error) { setTimeout(function () { throw error; }, 0); }
      });
    } finally {
      running = false;
      if (more || invalidated) wake();
      settle();
    }
  }
  document.addEventListener('pudl:windows-change', function () { if (deferredReveal) finishCurrent(); wake(); });
  var deferredReveal = false;
  document.addEventListener('dinah:window-uncovered', function () { if (deferredReveal) { finishCurrent(); wake(); } });
  document.addEventListener('visibilitychange', function () {
    pending.forEach(function (job) { job.since = performance.now(); });
    if (!document.hidden) { deferredReveal = true; finishCurrent(); }
    wake();
    settle();
  });
  window.dinahRender = { enqueue: enqueue, cancel: remove, wake: wake, idle: idle, diagnostics: function () {
    var blocked = 0, oldest = 0, now = performance.now();
    pending.forEach(function (job) { if (job.blocked) blocked++; oldest = Math.max(oldest, now - job.since); });
    return { pending: pending.size, blocked: blocked, watchedRoots: roots.size, framePending: !!frame, oldestWaitMs: Math.max(0, oldest) };
  } };
})();
