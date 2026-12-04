# Foundation display runtime

The display runtime follows the source demand and retained-owner contract in [foundation-retained-history.md](foundation-retained-history.md). Engine owns visibility, ownership, segment authorization and recycling. Display code consumes those APIs without granting provider or bus authority.

## Lifetime and demand

The existing foundation storage service starts the display worker after the store's schema transaction has committed. Startup does not wait for raw-history reconstruction. The service owns one shared cancellation boundary for reconstruction and notification fan-out, and joins both before the database closes. A stopped worker disables its capture hooks. Pure store users start no background worker implicitly.

Catalog seeding handles at most 64 chat identities at a time. The shared demand query determines whether each source is queued. A pending source is a candidate, and each batch revalidates its eligibility and ceiling inside the writer transaction before reading raw rows. A batch projects at most eight source rows and 64 KiB of metadata. Capture hooks and retry scheduling use the same demand ceiling. A source with no active demand pauses, keeps its watermark and raw data, and has no projection failure merely because its owners are invisible.

`RefreshDisplayOwner(ctx, owner)` is the restore integration hook. The caller invokes it after the visibility transaction commits and releases the metadata writer. The helper resolves at most 100 history segments, rechecks their demands in one bounded metadata transaction, and wakes the existing display worker. It starts no worker or provider and grants no source read access. Recycling must preserve ownership references; final deletion remains a separate lifecycle.

## Read scopes

The integrated reader holds the destination admission lease across segment resolution and page construction. Each derived segment page, text range and picture query uses `WithHistorySegmentRead` with the original source and exact fence. The callback context expires synchronously. Derived readers reject a supplied frame with a different source, fence or store, and reject an expired frame. A segment frame cannot invoke whole-history display or prompt inventory.

## Refresh fan-out

Committed reconstruction batches enqueue their original source identity. The owned queue retains at most 64 sources, coalesces repeated changes and applies cancellable backpressure when full. Each step reads at most 100 visible owners through Engine's indexed keyset API. Continuations return to the queue so other sources can progress. A change during an active traversal schedules one fresh traversal after it completes.

The queue emits `foundation_changed` only for owners present in the current mounted-window registry. It never creates a conversation, opens a provider or wakes a bus recipient. Hidden ancestors remain source identities only. Failed owner lookups are recorded in diagnostics and do not stop other source tasks. Cancellation releases blocked producers and joins the lookup loop before store shutdown.

An empty, unchanged earlier-page cursor with `backfilling: true` is a waiting state. The reader preserves its current log and position, displays the reconstruction message, and suppresses repeated reads. A committed refresh notification retries the pending page. A notification that overtakes an outstanding read is retained by a local revision counter so that completion cannot leave the view waiting indefinitely.
