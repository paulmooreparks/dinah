# Recycle Bin storage reservations

This phase adds durable thirty-day reservations and restore publication to foundation storage. `BeginRecycle` hides a chat atomically, preserves its head reservation and retains all raw history, provider attachments and inherited ownership. Duplicate staging preserves its original token and expiry. Token-checked phase transitions support restart recovery. Restore remains hidden until host repair finishes, then publishes the same chat with a new generation. Explicit Restore can reclaim a dormant recipient when no surviving or recycled head reserves it.

Final-erasure admission and reclamation now reject bin reservations, including implicit self ownership of a recycled ancestor after its descendants are finalized. Recycled owners create no active projection demand, while active descendants can still demand a recycled source's inherited segment. Restore renews metadata demand; the application must notify the projection runtime after publication.

Focused reservation, demand and final-erasure tests passed in 2.050 seconds through the shared wrapper. They cover reopen recovery, preserved raw rows and attachments, retained ancestor references, no ancestor promotion on staging, stale tokens and generations, exact nanosecond expiry, physical lifecycle refusal before callbacks and explicit dormant-recipient restoration. One test initially failed to compile because it treated the recipient ID as a struct; that test typo was corrected before the passing run.

The full foundation suite then passed from the final source in 11.748 seconds through the same shared wrapper.

Public cleanup remains guarded. This phase does not implement pin/settings snapshots, native-attempt records, expiry finalization, application recovery, draft tombstones or runtime/bus disposal. It supplies no product route and performs no provider calls. Those remaining phases and their receiving checks are required before ordinary Delete Chat is enabled. The schema remains development-only schema 5 and must compose with Front End's real projection initializer before rollout.
