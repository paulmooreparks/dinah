/* Only the pictures exposed at startup participate in its cover. */
(function () {
  'use strict';
  var LIMIT = 10000;
  function exposed(image, win) {
    if (!image.getClientRects().length) return false;
    var clip = { left: 0, top: 0, right: document.documentElement.clientWidth, bottom: document.documentElement.clientHeight };
    for (var parent = image.parentElement; parent; parent = parent.parentElement) {
      var style = getComputedStyle(parent), box = parent.getBoundingClientRect();
      if (/(auto|scroll|hidden|clip)/.test(style.overflowX)) { clip.left = Math.max(clip.left, box.left); clip.right = Math.min(clip.right, box.right); }
      if (/(auto|scroll|hidden|clip)/.test(style.overflowY)) { clip.top = Math.max(clip.top, box.top); clip.bottom = Math.min(clip.bottom, box.bottom); }
      if (parent === win) break;
    }
    var rect = image.getBoundingClientRect();
    return clip.right > clip.left && clip.bottom > clip.top && rect.right >= clip.left && rect.left < clip.right && rect.bottom >= clip.top && rect.top < clip.bottom;
  }
  function wait(windows, report) {
    var pending = new Set(), work = [];
    windows.forEach(function (win) {
      Array.from(win.querySelectorAll('img')).forEach(function (image, index) {
        if (image.closest('[data-foundation-seq]')) return;
        if (!exposed(image, win)) return;
        var label = { window: win.dataset.win, image: index };
        pending.add(label);
        // decode() does not start a deferred lazy request.
        image.loading = 'eager';
        work.push(Promise.resolve().then(function () { return image.decode(); }).then(function () { pending.delete(label); }, function () { pending.delete(label); }));
      });
    });
    if (!work.length) return Promise.resolve();
    return new Promise(function (resolve) {
      var timer = setTimeout(function () {
        if (pending.size && report) report(Array.from(pending));
        resolve();
      }, LIMIT);
      Promise.all(work).then(function () { clearTimeout(timer); resolve(); });
    });
  }
  window.dinahStartupPictures = { wait: wait };
})();
