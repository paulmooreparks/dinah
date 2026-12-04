# Recycle Bin final local release

`FinalizeRecycleBatch` requires a finalizing token and a saved outcome for every recorded owned provider attachment. It enters durable erasing only after verifying that condition. Each call then removes at most 32 pin or native-result rows, or commits the final bounded ownership transaction. The final transaction writes an ID-only tombstone, removes the reservation, releases inherited references and enqueues unreferenced segments for the existing owned reclamation worker.

The store reuses one segment resolver and one retirement transaction helper. Public history reads still require a visible destination. Internal finalization resolves the hidden owner's metadata under its token and serializer. Other active and restorable owners retain their fences. A finalized head promotes only an active ancestor; recycled ancestors remain dormant. Chat creation refuses tombstoned IDs.

Expiry can recover interrupted retaining or restore phases only after their recorded deadline. Explicit Delete Now cannot bypass those phases. Host effects remain a prerequisite to calling final local release, including runtime disposal, bus/settings cleanup and draft tombstones. Recovery from erasing does not repeat provider calls; any previously discarded detailed native outcome must remain explicitly unavailable on a resumed result.

Focused finalization, retained-history and streaming tests passed in 2.955 seconds. The full foundation suite passed after the final expiry-recovery case was added in 13.845 seconds through the shared wrapper. Coverage includes all six three-chat finalization orders with other owners in the bin, last-owner reclamation, incomplete-native refusal, restart after a committed metadata batch, active head reversion, tombstone non-revival and expiry during interrupted Restore.

These are storage tests with invented native outcomes. Actual provider deletion, application recovery, UI draft filtering and bin listing/Restore wiring are unfinished. Public deletion remains guarded; no profile upgrade, installation or restart occurred.
