# Projection demand ceiling

`ProjectionDemand(ctx, source)` returns eligibility and an inclusive decimal-string `Through` ceiling. Active self ownership demands the current end from chat metadata. Inherited-only demand uses the maximum fence of visible, non-deleting owners through the reverse ownership index. Sources undergoing final reclamation have no demand. Empty active segments remain eligible with ceiling zero.

The foundation package's `historyProjectionDemand(ctx, db, source)` accepts either the store database or the worker's existing transaction. Front End must use it when selecting and revalidating each batch, without starting another transaction. The previous boolean helper delegates to this API for compatibility.

Focused demand and visible-owner tests passed through the shared wrapper in 1.120 seconds. Metadata fixtures cover an unreachable source tail, different inherited ceilings, visibility exclusion, resumed self demand, empty active self and final-reclamation exclusion. These fixtures do not claim actual Recycle Bin implementation. Restore-triggered runtime notification remains required with that lifecycle.
