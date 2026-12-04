/* Display reads choose their source explicitly. A failed store read never
   falls back to decoding the untouched JSON transcript. */
(function () {
  'use strict';
  function admit(chat, page) {
    chat.boundedDisplay = page && page.legacy === true ? null : { before: page.before, hasBefore: !!page.hasBefore, tailMissing: false };
  }
  async function read(api, chat, deferred) {
    var page = api.ReadChatDisplay ? await api.ReadChatDisplay(chat.id) : { legacy: true };
    if (page && page.legacy === true) {
      if (!deferred) chat.boundedDisplay = null;
      var saved = api.SavedConversation ? await api.SavedConversation(chat.id) : null;
      return deferred && saved ? Object.assign({}, saved, { legacy: true }) : saved;
    }
    if (!page || page.error) throw new Error(page && page.error || 'The saved chat is unavailable.');
    if (!deferred) admit(chat, page);
    return page;
  }

  function mount(o) {
    var pending = null, disposed = false, alignment = 0, alignedLog = null, alignedState = null;
    function current(s, state, log) {
      return !disposed && o.chat() === s && s.boundedDisplay === state && s.log === log && log.isConnected && o.reading();
    }
    async function earlier() {
      var s = o.chat(), state = s && s.boundedDisplay;
      if (disposed || pending || !state || state.waitingBefore === state.before || !state.hasBefore || !state.before || s.loading || s.settling || s.boundedRefresh ||
          !o.viewport.clientHeight || o.viewport.scrollTop > 16 || !s.log.isConnected) return;
      if (alignedLog !== s.log || alignedState !== state) { alignedLog = s.log; alignedState = state; alignment = 0; }
      var log = s.log, cursor = state.before, revision = state.rebuildRevision || 0, mine = {};
      pending = mine; o.status.textContent = 'Loading earlier messages…';
      try {
        var page = await o.api().ReadChatDisplayBefore(s.id, cursor);
        if (!current(s, state, log)) return;
        if (page && !page.error && page.complete === false && page.hasBefore && page.before === cursor && !(page.messages || []).length) {
          state.waitingBefore = cursor;
          state.waitingWarning = page.warning || 'Earlier messages are being prepared.';
          if (!page.backfilling) o.error(new Error(state.waitingWarning));
          return;
        }
        if (!page || page.error || page.legacy || page.hasBefore && (!page.before || page.before === cursor)) throw new Error(page && page.error || 'Earlier messages could not be read.');
        var copy = await o.render(s, page);
        if (!current(s, state, log)) return;
        var holder = document.createElement('div');
        holder.style.cssText = 'position:absolute;visibility:hidden;pointer-events:none;inset-inline:0;top:0';
        holder.appendChild(copy.log); o.viewport.appendChild(holder);
        copy.log.hidden = false; copy.log.setAttribute('data-preserve-scroll-layout', '');
        try {
          if (!current(s, state, log)) return;
          // Capture at arrival so scrolling during the request remains valid.
          var top = o.viewport.getBoundingClientRect().top;
          function visible(row) { var rect = row.getBoundingClientRect(); return rect.height > 0 && rect.bottom > top; }
          var anchor = Array.from(log.querySelectorAll('.activity-row img, .activity-row .msg-text > :not(.sent-images)')).find(visible) || Array.from(log.querySelectorAll('.activity-row')).find(visible);
          var before = anchor && anchor.getBoundingClientRect().top;
          o.pause(); log.setAttribute('data-preserve-scroll-layout', '');
          var added = Array.from(copy.log.children);
          added=added.filter(function(row){
            if(!row.dataset.foundationPicturePart)return true;
            var target=log.querySelector('[data-foundation-seq="'+row.dataset.foundationSeq+'"]');if(!target)return true;
            var from=row.querySelector('.sent-images'),to=target.querySelector('.sent-images');
            // Keep each gallery's wrapping unchanged when older pictures arrive.
            if(from){if(to)to.before(from);else target.querySelector('.msg-text').appendChild(from);}
            return false;
          });
          log.prepend.apply(log, added);
          o.admit(copy, added);
          copy.log = log;
          if (anchor) {
            o.position(o.viewport.scrollTop + anchor.getBoundingClientRect().top - before);
            // scrollTop is quantized by some hosts. Preserve its fractional
            // remainder in paint space in the same frame as insertion.
            alignment -= anchor.getBoundingClientRect().top - before;
            log.style.transform = 'translateY(' + alignment + 'px)';
          }
          state.before = page.before; state.hasBefore = !!page.hasBefore;
          o.trim(s, anchor);
        } finally { holder.remove(); }
      } catch (error) {
        if (current(s, state, log)) o.error(error);
      } finally {
        if (pending === mine) {
          pending = null;
          if (current(s, state, log)) {
            o.status.textContent = state.waitingBefore ? state.waitingWarning : '';
            if (state.waitingBefore && (state.rebuildRevision || 0) !== revision) { state.waitingBefore = null; earlier(); }
          }
        }
      }
    }
    function intent(event) { if (event.type === 'wheel' ? event.deltaY < 0 : event.key === 'Home' || event.key === 'PageUp' || event.key === 'ArrowUp') earlier(); }
    o.viewport.addEventListener('wheel', intent, { passive: true });
    o.viewport.addEventListener('keyup', intent);
    o.viewport.addEventListener('scroll', earlier, { passive: true });
    return { changed: function (s) {
      var state = s && s.boundedDisplay;
      if (!state || o.chat() !== s || disposed) return;
      state.rebuildRevision = (state.rebuildRevision || 0) + 1;
      if (state.waitingBefore) { state.waitingBefore = null; if (!pending) earlier(); }
    }, destroy: function () { disposed = true; o.viewport.removeEventListener('wheel', intent); o.viewport.removeEventListener('keyup', intent); o.viewport.removeEventListener('scroll', earlier); o.status.textContent = ''; } };
  }
  window.dinahChatHistoryPages = { read: read, admit: admit, mount: mount };
})();
