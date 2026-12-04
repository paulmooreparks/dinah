# Scoped projection reads

`WithHistorySegmentRead(ctx, destination, source, fence, read)` holds the visible destination's history lease while the synchronous callback reads a derived projection. It validates committed ancestry and the exact inherited fence before calling the reader. A destination's own fence can be an older snapshot of its current end. A zero fence represents an empty segment.

The callback receives an expiring context bound to that destination, source and fence. Nested scoped reads must retain those values. Scalar history reads can reuse the lease without recursive locking. A bounded projection callback cannot widen its authorization into a whole-history export. Callers must finish their reads before returning and must pass the supplied context to nested access checks.

The focused projection, history authorization, streaming and provider-switch tests passed through the shared test wrapper in 2.383 seconds. The projection fixture covers a retained hidden ancestor, rejection before the callback for a widened inherited fence, expired callback contexts, nested live-fence widening and attempted whole-history export from a bounded frame.

Front End owns the integrated projection reader and must pass the authorized original source key and fence to its derived-table APIs inside this callback. This phase does not wire application startup, implement the Recycle Bin or authorize installation.
