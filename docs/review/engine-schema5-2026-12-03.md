# Engine schema-5 boundary

This phase implements the isolated schema boundary from `foundation-retained-history.md`. Fresh profiles have marker/database version 5. Ordinary Open refuses version-4 profiles with `ErrUpgradeRequired`; it performs no automatic upgrade. `UpgradeOffline` requires a successful caller-owned exclusion callback before publishing the v5 marker and running the metadata transaction. No production caller supplies that exclusion yet, and rollout remains held for the lead's offline-boundary decision.

The new schema contains retained-ownership tables and indexes, plus visibility/head/recipient/reclamation fields. This phase does not yet implement their deletion semantics. The separate `display_schema_placeholder.go` is an explicit composition placeholder for Front End's reviewed initializer. It must be removed before accepting an integrated repair candidate. Engine has not modified Front End's reserved Store display field or Close worker hunks.

`AuthorizeHistoryMessageAtFence` requires exact equality for committed ancestor fences. A destination's own live segment permits an older snapshot ceiling, but never reads a sequence beyond that supplied ceiling or the current segment end. Front End still owns cursor construction and integration into scoped reads.

## Verification

The focused schema and continuation tests passed in 1.612 seconds through the shared wrapper. The first full foundation run failed because the historical format test asserted fresh marker/database version 4. That test now asserts version 5 while retaining version-3 rejection and no-mutation checks. The corrected complete foundation suite passed in 8.819 seconds.

The final focused schema/fence controls passed in 1.205 seconds. They use the frozen v4 schema and reader/open functions from `1bee5d98`. The frozen reader accepts its own v4 fixture, refuses the upgraded v5 marker, refuses a v5 database even with a manually reverted marker, and refuses the interrupted marker-first upgrade. The interrupted transaction leaves marker 5/database 4; a new offline attempt completes it. A failed or absent exclusion leaves the marker unchanged. All fixtures are invented isolated profiles.

No production profile, installation, reset or restart was touched. The retained-owner deletion implementation, scoped retained body reads, reclamation worker, application continuation entry points and final display composition remain outstanding.
