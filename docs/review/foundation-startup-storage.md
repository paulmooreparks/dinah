# Foundation startup storage services

The deferred startup owner calls startFoundationStorageServices(ctx) after opening the bus and stores. The method returns an idempotent stop-and-join callback and an error for an unavailable store or cancelled start. The caller controls startup ordering and must register this callback before closing shared stores. Maintenance errors after launch are logged, while refused restart records remain on disk with a review notification.

| Entry | Foundation storage authority | Startup and shutdown behavior |
| --- | --- | --- |
| Paused restart requests | Durable chat, active provider-session row and generation; registered bus recipient in the same workspace | The worker enqueues the existing keyed host result once after validation. Stop cancels its context and joins the worker. |
| Kept queue sweep and restore | Stable durable chat identity; durable deleting state | A live chat keeps its identity. Unknown files remain untouched. A durable tombstone can discard its queued input with the existing notification. No legacy continuation lookup runs. |
| Runtime idle and startup history release | Existing resident conversation state and pending-work checks | The owned periodic worker runs the existing idle release. The delayed startup release has its existing cancellation and join owner. Neither path reconstructs a legacy transcript. |
| Known chat folders | Registered workspace paths and bounded pages of durable chat metadata | Explicit program-maintenance callers receive the same deduplicated folder projection. This does not automatically run program renaming or steering rewrites. |

New foundation pause records include foundationSession and foundationGeneration, with the generation encoded as decimal text. Resume requires those fields to match the current attachment. Missing, deleting, replaced, unregistered or wrong-workspace targets stay unsent. A cancelled startup retains unfinished records. Legacy pause records and queue behavior remain unchanged when the application has no foundation store.

Restart delivery uses the stable logical chat address and normal watcher/admission processing. The restart request does not replay provider history or resubmit an earlier prompt. Repeated processing uses the existing host-result key. An awaiting-open record is written before enqueueing and is preserved if another restart still owns the outcome file.

The attachment check is performed again immediately before bus enqueue. The bus and foundation stores do not share a transaction. Later delivery still validates the current runtime attachment through normal admission, and an unavailable or changed target is not opened directly by this adapter.

Foundation capture retains row identities instead of the old resident transcript. Its legacy residency owner is unmanaged, so the existing release checks do not evict or reload old history. The periodic worker never calls reconcileChatRemovals or any legacy removal, hidden-chat, continuation, title, address or pin reconstruction sweep.

Tests reproduce the original legacy reads before correction. Invented fixtures cover fenced resume, duplicate suppression, rejection and record preservation, durable queue decisions, legacy-file preservation, bounded folder projection, cancelled startup and joining an active initial or periodic maintenance callback. Combined shell timing and real bus-triggered provider receiving belong to the startup owner's integrated verification.
