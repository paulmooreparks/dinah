/* The page's session records retain their identity across snapshots and
   live updates. The shell supplies log creation and metadata notifications. */
(function () {
  'use strict';

  function provider(session) {
    // The provider is the one the engine reports for the chat; a chat it has not reported on has none yet.
    return session && session.info.provider || '';
  }

  function create(adapter) {
    const records = {};
    const removed = new Set(), retiredOwners = new Map(), lifecycle = new Map();
    function epoch(value) {
      return typeof value === 'string' && /^(0|[1-9][0-9]{0,19})$/.test(value) && BigInt(value) <= 18446744073709551615n ? BigInt(value) : null;
    }
    function get(id) {
      let session = records[id];
      if (!session) {
        session = records[id] = {
          id: id, info: { sessionId: id, title: '', open: false },
          log: adapter.createLog(), rows: {}, current: null, options: [], working: false, queued: []
        };
      }
      return session;
    }
    // Others that need to know of every Info applied, such as the chat sequencer.
    var infoListeners = [];
    function onInfo(fn) { infoListeners.push(fn); }
    function applyInfo(session, info, again) {
      if (removed.has(session.id) || records[session.id] !== session) return false;
      const boundary = lifecycle.get(session.id);
      const incoming = epoch(info.stateEpoch);
      if (boundary && (incoming === null || incoming <= boundary.cutoff)) return false;
      const retired = retiredOwners.get(session.id);
      // Restoring the saved chat does not revive the removed runtime owner.
      // Even a previously unseen version from that generation is obsolete.
      if (retired && (!info.stateGen || info.stateGen === retired.gen || retired.epoch && info.stateEpoch === retired.epoch)) return false;
      // A snapshot older than the one already applied is ignored (state-order.js).
      // Saved-only catalog entries cannot supersede a live versioned owner.
      if (again && info.stateVer === undefined && window.dinahStateOrder.held('agent:session', session.id)) return false;
      if (!window.dinahStateOrder.accept('agent:session', session.id, info, again)) return false;
      return installInfo(session, info, again);
    }
    function installInfo(session, info, again) {
      session.info = Object.assign({}, session.info, info);
      if (Object.prototype.hasOwnProperty.call(info, 'title')) session.titleKnown = true;
      // A versioned snapshot is the whole of the chat's information, so what it leaves out is gone: a hold that
      // has ended, a choice that was forgotten.
      if (info.stateVer !== undefined) { if (!info.hold) session.info.hold = null; if (!info.choice) session.info.choice = ''; if (!info.switch) delete session.info.switch; if (!info.lead) session.info.lead = null; }
      if (info.stateVer !== undefined) { if (!info.chatState) delete session.info.chatState; if (!info.team) delete session.info.team; if (!info.model) delete session.info.model; }
      if (again && !info.model) delete session.info.model;
      if (typeof info.working === 'boolean') session.working = info.working;
      if (session.working === false) session.stopping = false;
      if (Array.isArray(info.queued)) session.queued = info.queued;
      if (Array.isArray(info.background)) session.background = info.background;
      if (Array.isArray(info.subagents)) {
        const earlier = (session.subagents || []).filter(sub => !sub.thisRun).length;
        session.subagents = info.subagents;
        adapter.subagentsChanged(session.subagents.filter(sub => !sub.thisRun).length !== earlier);
      }
      infoListeners.forEach(fn => fn(session.id, info));
      document.dispatchEvent(new CustomEvent('dinah:session-info', { detail: { id: session.id } }));
      return true;
    }
    function remove(id, cutoff) {
      const through = epoch(cutoff), previous = lifecycle.get(id);
      if (cutoff !== undefined && through === null) return false;
      if (through !== null) {
        if (previous && through <= previous.cutoff) return false;
        lifecycle.set(id, { cutoff: through, restored: false });
        // A reordered lifecycle notification must not dispose a newer owner.
        const current = records[id] && epoch(records[id].info.stateEpoch);
        if (current != null && current > through) return false;
      } else if (previous || removed.has(id)) return false;
      removed.add(id);
      const owner = window.dinahStateOrder.held('agent:session', id);
      if (owner) retiredOwners.set(id, owner);
      delete records[id];
      return true;
    }
    function beginRestore(id, cutoff) {
      const through = epoch(cutoff), previous = lifecycle.get(id);
      if (through === null) return cutoff === undefined && !removed.has(id) && !previous;
      if (previous && through < previous.cutoff) return false;
      lifecycle.set(id, { cutoff: through, restored: true });
      removed.delete(id);
      // Keep a closed projection while the restored directory metadata is read.
      const session = get(id), current = epoch(session.info.stateEpoch);
      if (current === null || current <= through) installInfo(session, {sessionId: id, open: false, working: false, chatState: {life: 'closed'}}, true);
      return true;
    }
    function restore(info, cutoff) {
      const id = info.sessionId;
      if (!beginRestore(id, cutoff)) return null;
      const session = get(id), boundary = lifecycle.get(id);
      if (!boundary) applyInfo(session, info, true);
      else {
        const current = epoch(session.info.stateEpoch);
        if (current === null || current <= boundary.cutoff) installInfo(session, info, true);
      }
      return session;
    }
    return { records, get, applyInfo, onInfo, provider, remove, beginRestore, restore, isRemoved: id => removed.has(id) };
  }

  window.dinahSessionStore = { create };
}());
