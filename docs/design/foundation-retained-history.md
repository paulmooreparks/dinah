# Retained history ownership and schema 5

This contract refines the continuation direction accepted in lead messages 430 and 432 and Release message 435. It replaces the provisional source-deletion refusal in Engine commits `00425e33` and `1abfa660`. Release must review this concrete contract before its implementation is integrated. The canonical Architectural Principles document applies.

## Visibility and ownership

A visible chat owns its own message segment implicitly. Each destination also owns explicit references to every inherited segment, with an ordinal and exact inclusive sequence fence. Creating a continuation inserts at most 99 inherited references and its destination chat in the same transaction. It copies ownership metadata, not message bodies or transcripts. An owner never references itself, and its inherited segment ordinals are unique. The complete history contains at most 100 segments.

The proposed table is `chat_history_owners(owner_chat, segment_chat, ordinal, through_seq)`, with primary key `(owner_chat, segment_chat)`, unique `(owner_chat, ordinal)`, and an index beginning with `segment_chat` for last-owner checks. Both identities reference retained chat rows. Only visible chats hold ownership references. A deleted history-only segment cannot itself keep another segment alive.

Chat rows gain `visible`, `head` and `recipient` fields. Existing chats default to visible heads, with an empty recipient meaning their own ID. A unique partial expression index permits only one visible, non-deleting head for each effective recipient. The original recipient string survives in every descendant even if its source chat becomes history-only. It is not a provider attachment ID.

Final deletion removes a chat's visibility and all ownership references held by that chat in one transaction. Ordinary removal instead reserves the thirty-day Recycle Bin and retains ownership, as specified in `foundation-recycle-bin.md`. A finalized chat's own segment remains history-only if another active or restorable chat owns it. Its provider-attachment metadata and message/picture rows remain available only through an authorized surviving owner's inherited history. Drafts, permissions, applet capabilities, queues and native runtime membership are revoked through the deletion lifecycle; retaining history grants no runtime authority.

All public chat queries require visibility. This includes directory, saved inventory, Org Chart, Sessions, title/provider lookup, open, restore, reconnect, continuation, and ordinary text or picture entry points. A history-only ancestor is not an openable chat, and deleting a leaf cannot make it visible again. Internal segment reads use separate scoped authorization; changing `chatAvailable` globally to accept history-only rows is forbidden.

## Projection demand and eligibility

Engine owns the bin-aware source-demand predicate and its bounded indexed metadata API. An eligible source must exist and must not be in final deletion or reclamation. It needs at least one visible, non-recycled, non-deleting owner. The source itself counts as an owner only while it is an active visible chat; otherwise an explicit inherited segment reference supplies ownership and its immutable sequence fence. The predicate does not require the owner to be the current recipient head, since an accessible historical stage may still display its history.

The rebuild target is bounded by demand. An active self-owner permits projection through the source's current committed end; inherited owners permit only their recorded fences. A history-only or recycled source may therefore rebuild on behalf of a visible descendant, but never solely for its own bin entry or another recycled owner. Cached projection beyond a reduced demand fence need not be erased, but readers must continue enforcing their exact authorized fence. Restoration can resume reconstruction from its existing contiguous watermark without recreating history.

Engine must expose eligibility and the required source ceiling to Front End using the same owner predicate as the keyset-paged visible-owner notification lookup. Each lookup/batch is bounded; source demand cannot require a catalog or history scan. Worker selection and each write batch recheck demand under the metadata/capture transaction policy, so recycling or deleting an owner cannot leave an unbounded rebuild running. Ordinary recycling retains ownership and raw data despite removing active demand. No-demand is a paused condition, not a projection error or permission to reclaim rows.

This metadata API grants no read authority. Projection page/text/picture reads must still retain destination admission and enforce committed ancestry and the exact requested fence. Background completion refreshes mounted visible owners only and never opens a provider, wakes a bus recipient or revives a hidden ancestor.

The acceptance cases include active self-ownership, hidden and recycled sources serving an active descendant, no active owners, all owners recycled, owner restore, a source tail beyond every active inherited fence, demand removal during a batch and notification pagination. These cases must preserve the Recycle Bin's no-work and no-erasure contract.

## One history resolver

`HistorySegments(ctx, destination, through)` first requires a visible, non-deleting destination. It reads the destination's inherited ownership rows by ordinal and appends its current segment. It returns original chat IDs and exact inclusive fences in oldest-first order, with at most 100 entries. A zero request fence snapshots the destination's current end; a returned zero fence is an empty segment. Display and export both skip empty segments.

The resolver validates ownership metadata against the committed continuation chain. It rejects cycles, duplicate segments, missing rows, invalid ordinals and depth overflow. It never recursively reconstructs or copies history text. Broken ancestry is an error rather than a shorter successful export. Immutable ownership fences do not widen when another surviving stage resumes and appends later messages.

Every ancestor text/picture operation requires a visible destination, an owned original `(chatId, seq)` key, and `seq <= through_seq`. The read must retain that authorization through the operation, using a destination admission lease or an authorization predicate in the actual read. Ordinary raw-read fallback is forbidden. `AuthorizeHistoryMessage` remains the metadata check; scoped reads must also be able to read retained rows that ordinary `Chat` and `ReadText` refuse.

Front End owns the single projection-backed reader. Its cursors contain `(destinationChatId, segmentChatId, segmentFence, itemCursor)` and reject stale, missing or unrelated segments. Its item/byte limits span the whole returned page. Incomplete backfill or a projection error in any traversed segment propagates `complete: false`; older raw rows not yet projected keep `hasBefore: true`. Projection repair must never infer identities from text.

## Recipient ownership and deletion

The recipient's bus home workspace stays unchanged. Its execution workspace comes from the current visible head. The store exposes separate operations for visible-chat-to-recipient lookup and recipient-to-visible-head lookup. The latter may resolve a recipient whose original chat is history-only, but it never returns that history-only row as the current chat. A direct open or continuation request for a deleted source still fails.

Activation sets the source's head flag to false and the destination's flag to true in the same transaction as destination creation and ownership references. The source send gate includes user sends and bus delivery from fence capture through commit. Runtime publication detaches the source's bus membership before joining the destination to the original recipient. It does not end or recreate that recipient. Provider-only handoff keeps the same chat/head and changes only its attachment.

Deleting a non-head chat leaves the recipient's current head unchanged. Deleting a head chooses the nearest still-visible ancestor from its bounded ordered history. That survivor becomes the head in the same transaction. History-only ancestors are skipped permanently. If no visible ancestor survives, the transaction leaves no head and the application ends the bus session. `chatOfBus` and wake routes then return not-found; they cannot fall back to the deleted root.

For `A -> B`, deleting B reverts to A only when A is still visible. If A was deleted first, deleting B retires the recipient. For `A -> B -> C`, deleting A or B preserves C's ownership of their fenced segments; deleting C reverts only to a visible ancestor. Team and Org Chart head inventories count the resolved visible head once, while surviving historical stages can still appear in ordinary history navigation.

## Last-owner reclamation

Streaming reads use an operation-local history scope. A normal export acquires the destination serializer once for its full stream. A switch already owns that serializer, so the store supplies a private, expiring context scope to its synchronous host callbacks instead of acquiring it recursively. Scope-bearing callbacks cannot retain their readers after return. Reader methods retain original keys and field byte ceilings, close SQL cursors before calling the sink, and reject an expired scope. No durable capability or ownership record is created by this mechanism.

The visibility transaction examines the deleted chat's own segment and its at most 99 inherited references. For each now-hidden segment with no remaining visible owner, it marks the existing chat row as deleting and reclamation-pending. This enqueues the whole newly unreferenced ancestor chain atomically. It removes obsolete continuation edges only after determining the surviving head, and only where no surviving owner requires them for ancestry validation. A commit error cannot authorize speculative erasure or route publication.

An owned cancellable worker reads a bounded page of reclamation-pending metadata and uses the existing bounded erasure batches for message chunks, pictures, messages and provider attachments. It does not run an unbounded synchronous deletion on the initiating UI call. It joins on shutdown. Startup resumes only indexed pending metadata; it does not scan history. A failed batch leaves its durable deleting row for retry and does not prevent another eligible segment from progressing. Final removal follows the existing export and unreferenced-picture cleanup boundaries.

Reclamation never removes provider-attachment attribution while a visible owner can still read the segment. Deleting a source alone cannot imply erasure of history already inherited by another surviving chat. No parent transcript copy, deletion cascade into visible descendants, timeout aging or separate operation journal is introduced.

## Lead rollout ratification

The lead ratifies an explicit offline upgrade helper. Preparation and isolated tests are authorized; execution against the person's profile is not. Paul must first confirm that every older desktop and command-line writer for that profile is closed and automatic launch is disabled. The helper also refuses known remaining writers or process-inspection failure, but cannot treat a process census or momentary SQLite lock as proof of global exclusion. Store.Open and ordinary startup return upgrade-required for a v4 profile instead of converting it automatically. The reviewed helper and close/upgrade/relaunch procedure must be ready before rollout authorization is requested. The helper cannot kill processes, reset the profile or silently reopen the application.

## Schema transition and downgrade refusal

Engine owns the single schema/version entry point. Schema 5 creates ownership references, visibility/head/recipient fields and reclamation indexes. Front End owns the additive projection schema through `initializeDisplaySchema(ctx context.Context, tx *sql.Tx) error` in a separate `display_schema.go`. Engine invokes that initializer inside the same schema transaction. The initializer creates empty derived tables/indexes and bounded progress metadata; it must not read or index existing raw history. Existing-profile backfill runs later in the approved bounded background worker.

The database `user_version` becomes 5 in the successful transaction. The profile marker also becomes version 5, and new `InitFresh` profiles start at 5. New code accepts markers 4 and 5 for recovery inspection but never exposes a writable store until the database is fully at 5. Older v4 code refuses either the v5 marker or the v5 database before executing its old schema and deletion implementation. The marker is synchronized and replaced using the existing state-file write contract.

The transition is an offline metadata upgrade. Every process using the selected profile must be closed, automatic launch must be disabled, and concurrent launch is outside the procedure's contract. Process-inspection failure refuses the upgrade. The helper never kills a process. This uses the same explicit offline boundary as the approved foundation reset procedure, but copies or resets no profile data. No SQLite lock probe is treated as proof that an older idle process is absent.

The lead ratified an explicit offline utility in message 516. The prepared command is `dinah foundation-upgrade --profile ABSOLUTE-PATH --confirmed-offline`. The person must first confirm that all older desktop and CLI writers are closed. The flag records that procedural confirmation; a process census only rejects known counterexamples and never establishes global exclusion. Preparation and invented-profile tests are authorized, but running the utility against the person's profile still requires the separate reviewed release step. Ordinary startup remains upgrade-required on v4.

The helper writes the v5 marker before its bounded schema transaction. If the transaction fails, the v5 marker keeps old binaries out, and the new helper can retry the still-v4 database. If the transaction commits but reporting fails, the next attempt observes version 5 and validates its schema without repeating ownership work. Unknown marker/database versions refuse. Installation and this offline upgrade require the existing separate approval; Engine will exercise only invented isolated profiles. An automatic live-profile upgrade at ordinary startup is outside this contract.

## Review and verification

Release must review the offline boundary and schema initializer together with retained ownership and route semantics. Tests must cover deletion in every order for visible and history-only ancestors, recipient reversion/retirement, exclusive runtime membership, original-key authorization after deletion, shared media and attribution, transitive last-owner enqueue, interruption/resume of reclamation, and cycles/depth overflow. Downgrade controls must use the frozen v4 reader as well as the new reader on interrupted and completed upgrades. Large raw histories must show no startup/open body scan or synchronous rebuild.

The current implementation still contains the provisional refusal. This document is a review proposal, and no new retained-owner/schema-5 behavior is claimed implemented. The separate recipient audit phase retains its pending tagged test. No live profile was upgraded, and no installation, reset or restart occurred.
