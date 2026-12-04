# Visible history-owner metadata API

`VisibleHistoryOwners(ctx, sourceChatID, afterOwnerID, limit)` returns `HistoryOwnerPage{Owners, After, HasMore}` with at most 100 owner IDs. It uses a primary-key self lookup and the reverse `history_segment_owners` range index. It reads no message body and does not scan the catalog.

A history-only or recycled source may be an input. Only visible, non-deleting self or inherited owners are returned. Bin reservation must clear visibility atomically before any callback, and every pending bin phase stays invisible. Retention still counts recycled ownership references, independently of this active-query predicate.

`HistoryProjectionEligible(ctx, sourceChatID)` is true when that source has an active visible owner. A missing or erasing source returns false. The predicate permits a visible descendant to request derived work for a hidden ancestor. It does not open a provider, wake a bus recipient or replace exact-fence read authorization.

The focused metadata tests passed in 0.955 seconds through the shared wrapper. They cover visible self and multiple descendants, one-item keyset pages, a final history-only source, active-owner exclusion through visibility reservations, and unchanged retention references. The reservation fixture explicitly models the required bin visibility invariant; it does not claim that the bin lifecycle is implemented or accepted. Actual recycled-owner tests remain required with that lifecycle.

Front End owns mounted-view fanout and its bounded coalescing queue. The separate bin contract is `foundation-recycle-bin.md`. No live-profile access, installation, reset or restart occurred.
