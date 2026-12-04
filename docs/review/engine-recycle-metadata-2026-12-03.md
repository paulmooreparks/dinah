# Recycle Bin restore and native metadata

This storage phase adds bounded pin snapshots scoped to the selected stable chat, stable-key attachment inventory pages and token-checked native deletion results. Each pin/result row is limited to 8 KiB, and pages contain at most 32 rows. Identical writes can retry; conflicting saved values refuse. Restore publication refuses while snapshots remain, and snapshot cleanup removes at most 32 rows per transaction after host settings repair.

An insert trigger records creation ordinals for new provider attachments. Existing rows receive no guessed order. Inventory pages use session identity and return an explicit order-known flag; the host must arrange known deletion attempts by recorded ordinal. An additional 64-row erasure phase removes creation metadata before provider attachment rows. The bounded raw-text phase keeps its existing position.

`BeginRecycleFinalization` reserves a retained token for explicit final deletion or verified expiry. It prevents Restore before any provider attempt. Native results can be persisted only in finalizing and only for provider attachments owned by that stable chat. These APIs perform no native calls and grant no public deletion capability.

Focused bin, deletion and retained-history tests passed in 5.141 seconds through the shared wrapper. They cover forty pins across two pages, bounded cleanup, unowned/conflicting snapshot rejection, creation order differing from ID order, unknown legacy order, expiry admission, finalization versus Restore and native-result ownership. An earlier run caught the new erasure phase displacing the raw-text phase used by a deletion-bound test; placing creation-metadata cleanup immediately before provider attachment cleanup preserves that contract.

The full foundation suite passed from the final source in 12.481 seconds through the same wrapper.

Application integration and final local ownership release remain unfinished. Public cleanup stays guarded. This phase does not call providers, touch a live profile, install or restart the application.
