/* The order of state snapshots. The engine puts a generation and a version
   (stateGen, stateVer) on each event or call result that says the whole of some
   state, taken from the owner's counter in the same critical section that read
   the value: a session's information, queue and options, a provider's state and
   account, the window's settings and the update state. Events are emitted after
   the owner's lock is released, so two of them can arrive in the opposite order
   to the one the changes happened in. The page applies a snapshot only if its
   version is higher than the last one it applied for the same kind and owner,
   and session stateEpoch orders replacement owners within this host's lifetime.
   Decimal epochs compare without numeric conversion. Missing or invalid stamps
   cannot replace accepted epoch-stamped state. Other legacy owners retain a
   bounded filter for recently superseded generations. A reread after a resync
   goes through the same rule as an event does. Host replacement reloads the page
   before dispatch (internal/bridge). */
(function () {
  'use strict';

  var records = new Map();
  // Keep only the immediately superseded owners. Generations are opaque;
  // an unseen generation still establishes a new owner as before.
  var PREVIOUS_GENERATIONS = 8;

  function key(name, owner) { return name + '\u0000' + (owner || ''); }
  function versioned(data) { return !!data && typeof data.stateVer === 'number' && data.stateGen !== undefined; }
  function epoch(data) {
    var value = data && data.stateEpoch;
    return typeof value === 'string' && /^[1-9][0-9]{0,19}$/.test(value) &&
      (value.length < 20 || value <= '18446744073709551615') &&
      typeof data.stateGen === 'string' && data.stateGen.length > 0 &&
      Number.isSafeInteger(data.stateVer) && data.stateVer > 0 ? value : null;
  }
  function compareEpoch(a, b) { return a.length === b.length ? (a < b ? -1 : a > b ? 1 : 0) : (a.length < b.length ? -1 : 1); }

  /* True when the snapshot is not newer than the one already applied (or, for
     a snapshot that may be applied again, older than it). Nothing is recorded;
     a caller that only looks, such as a list being merged, uses it. */
  function stale(name, owner, data, again) {
    var held = records.get(key(name, owner));
    if (held && held.epoch) {
      var incoming = epoch(data);
      if (!incoming) return true;
      var order = compareEpoch(incoming, held.epoch);
      if (order !== 0) return order < 0;
      if (held.gen !== data.stateGen) return true;
    }
    if (!versioned(data)) return false;
    if (held && held.epoch) return again ? data.stateVer < held.ver : data.stateVer <= held.ver;
    return !!held && (held.previous.includes(data.stateGen) || held.gen === data.stateGen && (again ? data.stateVer < held.ver : data.stateVer <= held.ver));
  }

  /* True when the snapshot should be applied, and then it is the one held. An
     event is applied once. A read passes again, since several windows each read
     the same state and apply it to their own copy; the same snapshot is then
     applied by each, and an older one by none. */
  function accept(name, owner, data, again) {
    if (stale(name, owner, data, again)) return false;
    if (!versioned(data)) return true;
    if (data.stateEpoch !== undefined && !epoch(data)) return false;
    var held = records.get(key(name, owner));
    var previous = held ? held.previous : [];
    if (held && held.gen !== data.stateGen) previous = [held.gen].concat(previous).slice(0, PREVIOUS_GENERATIONS);
    records.set(key(name, owner), { gen: data.stateGen, ver: data.stateVer, epoch: epoch(data), previous: previous });
    return true;
  }

  /* A session that is gone from the page leaves nothing behind. */
  function forget(owner) {
    var suffix = '\u0000' + (owner || '');
    Array.from(records.keys()).forEach(function (k) { if (k.slice(-suffix.length) === suffix) records.delete(k); });
  }

  window.dinahStateOrder = { accept: accept, stale: stale, forget: forget, held: function (name, owner) { return records.get(key(name, owner)) || null; } };
})();
