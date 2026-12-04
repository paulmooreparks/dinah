/* Bound the DOM and parsing cost of a single oversized message. The caller
   retains the complete text for copy, export and provider context. */
(function () {
  'use strict';
  var limit = 16384, views = new WeakMap(), positions = new WeakMap();
  function boundary(text, index) {
    if (index > 0 && index < text.length && /[\uDC00-\uDFFF]/.test(text[index])) return index - 1;
    return index;
  }
  /* A text within the limit is drawn by small. Its second argument is true
     when the element still shows the paged view, so that a caller drawing
     incrementally knows to start again. keepPlace lets the owning transcript
     finish a page change and its scroll correction in the same render. */
  function draw(el, text, small, keepPlace) {
    sources.delete(el);
    if (text.length <= limit) { small(text, views.delete(el)); return; }
    var view = views.get(el);
    if (!view) {
      var position = positions.get(el); positions.delete(el);
      view = { text: text, page: position ? position.page : 0, tail: position ? position.tail : true };
      views.set(el, view); el.replaceChildren();
      var bar = document.createElement('span'); bar.className = 'bounded-text-controls';
      bar.style.cssText = 'display:flex;flex-wrap:wrap;gap:.4rem;align-items:center;white-space:normal';
      view.label = document.createElement('span'); bar.appendChild(view.label);
      function button(label, move) {
        var b = document.createElement('button'); b.type = 'button'; b.className = 'btn btn-sm'; b.textContent = label;
        b.addEventListener('click', function () {
          move(); window.dinahRender.enqueue(el, null, function () { if (el.isConnected && views.get(el) === view) { if (view.keepPlace) view.keepPlace(paint); else paint(); } }, null, 'large text page');
        });
        bar.appendChild(b); return b;
      }
      view.first = button('First', function () { view.tail = false; view.page = 0; });
      view.prev = button('Previous', function () { view.tail = false; view.page--; });
      view.next = button('Next', function () { view.tail = false; view.page++; });
      view.last = button('Latest', function () { view.tail = true; });
      view.body = document.createElement('span');
      view.body.style.cssText = 'display:block;white-space:pre-wrap;overflow-wrap:anywhere';
      el.append(bar, view.body);
    }
    view.text = text; view.keepPlace = keepPlace;
    function paint() {
      var count = Math.ceil(view.text.length / limit);
      view.page = view.tail ? count - 1 : Math.max(0, Math.min(view.page, count - 1));
      var start = boundary(view.text, view.page * limit), end = boundary(view.text, Math.min(view.text.length, (view.page + 1) * limit));
      view.label.textContent = 'Large message, plain text page ' + (view.page + 1) + ' of ' + count + '. All text is retained.';
      view.body.textContent = view.text.slice(start, end);
      view.first.disabled = view.prev.disabled = view.page === 0;
      view.next.disabled = view.page === count - 1;
      view.last.disabled = view.tail;
    }
    paint();
  }
  var sources = new WeakMap();
  function drawSource(el, prefix, source, read, keepPlace, failed) {
    var view = sources.get(el);
    if (view && view.token === source.token) return;
    view = { token: source.token, offsets: ['0', source.offset], index: 0, busy: false, done: false };
    sources.set(el, view); el.replaceChildren();
    var bar = document.createElement('span'), label = document.createElement('span'), body = document.createElement('span');
    bar.className = 'bounded-text-controls';
    bar.style.cssText = 'display:flex;flex-wrap:wrap;gap:.4rem;align-items:center';
    body.style.cssText = 'display:block;white-space:pre-wrap;overflow-wrap:anywhere';
    bar.appendChild(label);
    function button(words, move) {
      var b = document.createElement('button'); b.type = 'button'; b.className = 'btn btn-sm'; b.textContent = words;
      b.addEventListener('click', async function () {
        if (view.busy) return;
        var index = move(); view.busy = true; view.error = null; state();
        try {
          var page = await read(view.offsets[index]);
          if (sources.get(el) !== view || !el.isConnected) return;
          if (!page || page.error || !page.done && page.next === view.offsets[index]) throw new Error(page && page.error || 'The message could not be read.');
          var paint = function () { view.index = index; view.done = !!page.done; if (!page.done) view.offsets[index + 1] = page.next; body.textContent = page.text || ''; };
          if (keepPlace) keepPlace(paint); else paint();
        } catch (error) { view.error = String(error.message || error); failed(error); }
        finally { view.busy = false; state(); }
      }); bar.appendChild(b); return b;
    }
    var first = button('First', function () { return 0; });
    var prev = button('Previous', function () { return view.index - 1; });
    var next = button('Next', function () { return view.index + 1; });
    function state() {
      label.textContent = view.error || 'Large message, plain text page ' + (view.index + 1) + '.';
      first.disabled = prev.disabled = view.busy || view.index === 0;
      next.disabled = view.busy || view.done;
    }
    body.textContent = prefix; el.append(bar, body); state();
  }
  window.dinahBoundedText = { draw: draw, drawSource: drawSource,
    state: function (el) { var view = views.get(el); return view ? { page: view.page, tail: view.tail } : null; },
    restore: function (el, position) { if (position) { views.delete(el); positions.set(el, { page: position.page, tail: position.tail }); } }
  };
})();
