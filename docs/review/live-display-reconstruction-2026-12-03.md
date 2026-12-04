# Live display reconstruction repair

The person's chat must preserve reliable scrollback, expanded work and tool cards, visible interim replies and available provider reasoning summaries while retaining the foundation memory improvements. The existing latest-page query limits raw records. A stream of updates to one tool can consume that page while producing only one visible tool row. Disclosure preservation and navigation admission fix separate defects but cannot restore replies excluded by that query.

## Proposed contract for review

The display needs an indexed projection of readable conversation items. Raw captured records remain authoritative for exports and diagnostics. The projection must be derived from those records, and rebuilding it must neither invoke a provider nor invent absent text, timing or identity. This is a display repair; the deferred general storage-metadata proposal remains excluded.

An ordinary message or unattributed update has its existing stored identity. A tool item is identified by logical chat, provider attachment, host turn and the complete native tool-call identity. Different attachments or turns cannot merge. Oversized or missing identities cannot be truncated or guessed. Such records remain individually addressable. An identified message correction follows its stored native item identity; an empty correction must not erase a different item.

A page must be bounded by readable items and encoded bytes. Repeated updates for one call do not consume additional item slots. The call's header reflects its latest attributed status and most recent supplied title and command. Result history remains reachable through a bounded, lazy detail reader over its ordered source records. The detail reader must retain the existing adapter's distinction between incremental output and authoritative snapshots; that distinction needs a source-contract review before implementation. Paging cannot silently skip source output. Complete exports continue to walk the raw sequence.

The projection must be maintained as part of successful capture, with crash recovery from a durable source checkpoint. Existing profiles require resumable backfill in bounded transactions. A profile with incomplete backfill must report that state rather than claim complete history. Queries must use indexed item order and range reads. Reading the full transcript into memory, raising the raw-record limit, or repeatedly scanning the whole chat to obtain one page is outside this contract. The reviewer must settle backfill availability and failure handling before schema changes are implemented.

The browser must stage page and cursor state until admission. Navigation is rechecked after asynchronous reads and rendering. A person who starts reading back retains their position and earlier-page cursor, while incoming changes become a missing tail. Jump to Latest explicitly admits the current tail. Existing work and tool expansion is captured at admission and restored by semantic identity, within ordinary retention bounds. Retired disclosure state must be collectible.

The backend must publish authoritative live attachment and host-turn identity with the display result. A group can be Working only when it matches that active turn. A terminal arriving before or after the page must settle the same group. Closed, replaced or unidentified attachments cannot reactivate old work or lend it a duration. A stored historical group without timing retains the agreed untimed heading.

## Contract resolutions after Release review

The lead adopts the following requirements from Release's review at 14:04. Front End owns implementation of this projection and capture seam. These requirements settle the previously open design points before schema changes.

Capture must retain the update kind and snapshot/delta meaning for future tool records. The projection follows the existing provider policy: snapshot tool calls replace prior incremental output when an initial call or terminal snapshot arrives; merged tool calls retain ordered incremental output. A late nonterminal update cannot replace a terminal snapshot. Historical backfill uses the existing capture header parser and provider policy for initial calls and terminal status, and never guesses boundaries from arbitrary result text. The lazy reader strips capture title/status headers while preserving the ordered result body. Raw export continues to expose the captured attributed records.

Projection writes and their contiguous per-chat source watermark commit in the raw-capture transaction. Live capture cannot move that watermark across unprojected history. Backfill proceeds chronologically in bounded row/byte transactions and is crash-idempotent. An unbackfilled chat gets prioritized bounded work and an explicit incomplete/backfilling result, without blocking startup or scanning the full chat during a page read. Older unprojected source rows keep earlier-history availability true. Committed batches emit foundation_changed.

Projection failure is isolated per chat, with durable error state, incomplete availability and a warning. Raw capture and export must remain usable; a failed projection leaves its watermark unchanged and records the error with the successful raw append. Individually unattributable or oversized records become standalone addressable items within the existing page/range budgets. They cannot wedge the entire chat or authorize guessed identity.

Work-group identity includes provider attachment, host turn and the first display-item sequence (or an equivalently stable per-turn group ordinal). Interim replies can create multiple groups in one turn. Disclosure state is captured separately for each group; nested details state is captured only from tool rows. Only the latest group in the authoritative active attachment and host turn may say Working. Earlier groups closed by interim replies retain their completed, untimed presentation.

Codex message append and snapshot records must share authoritative native turn/item identity in the projection. A completed snapshot corrects that item rather than becoming another message. An empty snapshot can clear its own item but cannot erase another one. Distinct identities, turns or attachments remain distinct even when text is identical. The retained raw correction records and exports remain independent of this visible projection.

## Required receiving

The receiving fixture must contain more raw updates for one call than the raw page limit, with an earlier user prompt, visible reasoning summary and multiple interim replies. The page must still provide those readable items and the current call. A separate fixture must exceed the readable-item limit and prove earlier paging without omission or duplication.

During sustained updates, the person must be able to expand Working and a tool result, scroll to earlier replies, load an earlier page, return to the tail, and finish the turn. Repeat after view close, reload and an owned hidden process restart. Observe the visible positions and disclosure states between updates, including a delayed read and a delayed render. Check both event orders for completion, zero duration, stale attachments, and attachment replacement.

Record actual payload bytes, retained rows, DOM size, and retained projection/cache bounds. Preserve the current transport, DOM and retention budgets. Inspect the rendered screenshots and continuous-update assertions. Source tests alone cannot clear the reported screenshot failure. A real Codex turn must also verify the supported automatic reasoning-summary request; an empty historical summary cannot be reconstructed.

The disclosure and readback-admission subset is implemented at `2f1b175870c1f916ae0d903b5ffb1de8c4057d6d`. Logical-item projection and authoritative Working reconstruction remain unimplemented. Release review is requested on this contract before storage changes. No installation is authorized by this proposal.
