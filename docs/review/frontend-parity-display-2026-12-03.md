# Frontend parity repair, 3 December 2026

The frontend branch starts at `7a2994e1`. The lead owns integration. Paul's trusted-link decision authorizes the assigned repository repairs and focused hidden tests. Installation, reset and restart of his application remain excluded. The canonical Architectural Principles document applies.

## Model reopen

A reopen-required option now waits for an existing foundation restoration to finish, then performs its own host operation. The pending choice belongs to that operation rather than a mutable field shared with restoration. Local open and resumed state remain unchanged until a successful host result arrives. A failed host operation rejects the option request. Successful attachment replacement clears cached durations from the prior attachment.

The invented lifecycle tests cover a pending history read, a pending options read after the restore's open check, allocation failure and duration-cache replacement. The allocation failure and cache regression fail against the original implementation. All three controls pass after the change. The hidden foundation model-choice browser suite passes with zero page errors through the shared test lock.

## Remaining work

Steering receipts still need review against unreported, detached and closed-view cases. The display phase must preserve readable history under sustained tool updates, reconcile native append/snapshot identities without modifying raw exports, render Thinking Markdown and restore authoritative live work. Codex and Claude are separate receiving cases. Existing scrollback and disclosure preservation remain required. No display clearance is claimed by the model-reopen tests.

## Local receipts and Thinking formatting

Foundation restoration now stages a display copy and admits it through the same receipt-preserving replacement path as refresh. Unreported rows participate before a host receipt ID exists. Receipt maps follow replacement rows. Closed-view replacement preserves unresolved model rows and remaps their local references within the ordinary model retention bound. Submission failures find the current retained row by a page-local submission identity, so a closed view keeps its recovery payload instead of writing into a discarded element.

The new steering lifecycle browser check passes an unreported refresh, the first pending receipt, view closure, a failed receipt and rejected host call, then reopen and explicit Copy to Draft. The existing steering receipt and recovery suites pass. The first two harness attempts stopped before calling the host because the initial fixture lacked execution state and the first implementation used a secure-context-only UUID API. The implementation now uses a page-local monotonic counter and the fixture supplies the ordinary execution projection.

Thinking uses the existing bounded Markdown renderer and a block container. Codex and Claude fixtures pass restore, view reopen and page reload with bold and inline code; the retained screenshot was inspected. These fixtures test rendering and do not claim actual-provider capture acceptance.

The live-reading, tool/timing, ordinary display, steering, composer-options and steering-recovery browser suites pass on this working source through the shared lock, with zero page errors. The lifecycle unit controls still pass. Readable paging and authoritative work reconstruction remain unfinished.

## Native capture identity

Identified append capture now retains native turn and item identity in metadata. Adjacent chunks merge only within the same host turn, role and native item. Completion snapshots remain separate correction records, including completion-only text. Raw history stays append-only. The production capture fixture checks two chunks for one item, a different adjacent item, and a completed snapshot of the first item. It passes through the shared lock. Its first check incorrectly compared the first-chunk preview with the complete message; the corrected check reads the bounded text range before comparison.

This capture change supplies identity for a future display projection. The display does not yet consume it. Earlier append rows lacking native IDs cannot safely be associated with historical corrections by content matching.

The proposed readable-history storage seam is a derived indexed display-head projection, maintained for new writes and rebuilt in bounded background batches for existing v4 records. It must preserve raw history and export bytes. Startup and chat opening must not scan history. Ownership and the rebuild/pending-read contract were sent to the lead and engine for coordination before editing storage tables.

## Native display and live work

The display bridge now exposes native item identity and append/snapshot mode, with native turns scoped by provider attachment. Both retained presenters use that identity to apply snapshots to their delta rows. Snapshot-only additions remain visible. The browser regression covers interleaved thought and reply items, a completion snapshot, a second attachment using the same native IDs, view reopen and reload. It passes with zero page errors, and its screenshot was inspected. This reconciliation applies to items present in the bounded page; it does not solve raw-update page crowding or cross-page identity projection.

The host supplies the current prompt's attachment, host turn and active flag as one copied observation. Historical unfinished tools cannot establish active work. The presenter restores only the matching active group while the chat's execution projection is working. Restored work has no elapsed-time estimate because the host has not supplied a start time. Trusted terminal identity and known timing prevent a stale display read from reviving a completed turn. A delayed terminal from an earlier turn cannot finish the current group.

The active-work browser fixture passes refresh, view reopen, reload, stale active read and delayed prior-terminal controls. The first screenshot exposed an indirect completion through terminal status-row construction despite a preliminary DOM assertion. The terminal handler now exits before that path for another turn, the test waits for rendering settlement, and the corrected screenshot visibly retains Working in the live-work surface. The production capture/display fixture and tagged host presentation checks remain to be recorded after their queued run. No installed-app receiving is claimed.

Focused host work/native/terminal/reply tests pass. The existing tagged host presentation checks pass. The production capture-to-display fixture is queued through `with-test-lock.ps1` behind another workspace's full Go suite; its result is still pending. The final live-reading, tool/timing and steering-lifecycle browser rerun passes with zero page errors. Node syntax checks and the staged diff check pass. The private tracked-file guard has not run because `DINAH_FORBIDDEN_TERMS` is unset; the configured path was requested from the lead. The work header has a separate encoded-size reservation within the existing display payload budget.

The remaining integration dependency is the readable-paging projection and its existing-profile rebuild contract. No foundation table or storage-version change has been made in this branch. Review and production acceptance remain outstanding.

## Review follow-ups and deferred options

The tagged production capture-to-display fixture passes on the committed native-display source. The configured private tracked-file guard also passes after setting the path supplied by the lead; its contents were neither printed nor copied.

That fixture verifies retained native identity and text through the production capture/display bridge. It does not assert a single backend-projected row. The lead's separate desired-behavior proof at `c794f391` remains a required projection regression; the current raw-page bridge still returns append and correction records separately for the frontend item ledger to reconcile.

The closed-view matching-row path now copies submission identity and recovery payload onto the stored replacement. Its focused model test passes. Disclosure capture reads nested details only on tool rows and uses a distinct group key containing the attachment/turn and first item sequence. Stored interim replies split groups; only the latest matching group restores as Working. The three-group browser test passes independent expansion and nested-detail state through refresh. Its screenshot was inspected. Readback refusal updates navigation and avoids a redundant queued read while the person remains in scrollback.

The composer restores options through the atomic `SessionOptionState` snapshot when available, subject to existing generation, event-revision and state-version fences. Active options remain unchanged. Pending values overlay selection and have a visible next-turn label in menus, panel labels and command details. Choosing the confirmed value lets the host cancel its pending choice. Provider close or replacement clears local pending state. The existing getter remains a compatibility fallback.

The pending-options browser fixture passes replacement, cancellation, Mode and Effort selection, reload, pending-clear events and a delayed atomic read overtaken by a newer event. The first attempts waited for toolbar text that PUDL had folded out of sight. The final fixture checks the retained command state and opens the rendered menu, whose screenshot visibly labels the pending model. Its screenshot was inspected. Actual composed Codex receiving is pending lead composition with Relay's backend commit `8a61bf27`.

The lifecycle unit tests, live-reading, tool/timing, steering-lifecycle and composer-options browser checks pass after these changes, with zero page errors. The disclosure and pending-options checks also pass. Projection implementation awaits the coordinated Store schema/runtime seam requested from Engine; the accepted rebuild contract and segment API have been read and answered. No installation, reset or restart occurred.

## Projection implementation

Engine confirmed the shared initializer signature and ownership. The empty initializer is committed at `98ae0e1b` in `internal/foundation/display_schema.go`. It declares per-chat state, ordered item identities and per-source derived versions with indexed item/fence/output access. It performs only idempotent DDL inside the caller's transaction. Engine owns invoking it inside the schema-5 transaction before the version marker, for fresh and upgraded stores. No startup scan or runtime rebuild is started by the initializer. Runtime projection, transaction hooks and reader integration are still being implemented and have no clearance yet.

## Projection storage phase

The storage implementation now maintains derived item versions and a contiguous per-chat source watermark in raw write transactions. A savepoint isolates a projection failure, leaves the watermark at its successful prefix, and records a durable per-chat error while raw capture continues. New writes cannot jump an unprojected prefix. An older active-row append rewinds the exposed prefix and schedules the dependent suffix for bounded rebuilding, so stale later aggregates cannot remain readable. Retry preserves the successful prefix.

The owned worker seeds only bounded catalog metadata and rebuilds at most eight source rows and 64 KiB of source metadata per transaction. Previews and typed reads have independent byte limits. It resumes a committed watermark, emits a change callback per committed batch, skips deleting chats and joins before the store closes. Failure of one chat does not stop another. No page read runs backfill. A read can only prioritize its source's queued metadata work.

`ReadDisplayItems(ctx, sourceChat, inclusiveFence, beforeItem, limit)` returns at most 64 ordered readable items and 256 KiB encoded with incomplete/backfilling/error state. A zero fence is empty. Item identity contains original chat, attachment, host turn and native identity where present. Missing, invalid or oversized identities use standalone raw-sequence items. `ReadDisplayText(ctx, originalItemKey, fence, offset)` lazily reads at most 64 source ranges and 64 KiB, with indexed body offsets and a watermark ceiling. Snapshot output replaces the earlier canonical body; merged output retains ordered source bodies. A late nonterminal update cannot replace a completed snapshot. Per-source versions retain older fence semantics.

Future tool capture records update kind, snapshot/append policy and the exact title/status header byte boundary. Oversized native IDs remain in their raw typed field without truncation and fall back to individual display identity. Historical parsing uses only the retained capture header and stored provider policy. Raw messages, correction records and complete exports are unchanged.

The full foundation suite passes (11.675 s), focused host capture checks pass (17.764 s), and the focused display tests pass under the race detector (18.153 s). The controls include more than the old page limit of updates to one call, 135 readable items across pages, lazy incremental output, snapshot correction and empty correction, exact old fences, zero fences, a large Unicode body, per-chat fault isolation/retry, older-row watermark rewind and stop/resume from a committed worker batch. The latest-group browser suite also passes after clearing terminal identity on close/dispose/attachment boundaries.

The format initializer is not invoked from this branch's version-4 `Store.Open`; Engine owns that transition. The app startup worker and the app display/text/picture reader are not yet connected to these APIs. Composition must use Engine's one authorized segment resolver and exact fence helper, plus the final retained-owner schema. Engine also must prepend `displayDeleteStatements` before raw erasure so derived-index cleanup is bounded. These integration dependencies are explicit; this storage phase does not clear the person's display regression or the lead's one-item production proof. Actual provider receiving, sustained-update flicker receiving and aggregate speed/memory acceptance remain outstanding.

Final focused storage checks pass after a late typed-tool-identity rekey regression was added. Package vet and the configured private tracked-file guard pass with no skips. Syntax/diff checks pass. The app integration also needs a bounded source-to-visible-owner notification lookup so a backfilled hidden ancestor refreshes its displayed descendant without reviving the ancestor or scanning all chats. That metadata API was requested from Engine. All owned commands have ended.

## Frozen real Codex receiving

The separate clean receiving clone is `<repos>/dinah-frontend-real-codex-20261203`, detached at `3ff4fce64b8f0d629c66bf65dbe98131cf2d15ab`. Its CLI and desktop binaries report that revision with `vcs.modified=false`; desktop tags are `desktop,production` and CGO is disabled. Artifacts and run receipts are retained under `<temp>/dinah-frontend-real-codex-20261203/`.

Run 02 reached a real Codex shell-tool hold in an invented workspace. The model was selected, cancelled and selected again while that turn remained active. Effort was also deferred, and a queued prompt ran after release. The pending screenshot visibly shows the next-turn model. The completed screenshot shows the interim reply, Worked for 9 seconds, the first response and the queued response. Native `turn_context` facts from only the invented thread confirm `gpt-6.2-sol` with medium effort for the held turn and `gpt-6.2-astra` with low effort for the queued turn. The receipt reports zero page errors. The owned hidden host was stopped, and all isolated artifacts were retained. No Delete action, profile copy or change to the frozen source occurred.

The first attempt stopped on a driver error: its direct pin call did not update the page's favorites, so its generic menu helper tried a disabled heading. Run 02 uses the ordinary pin UI before the hold. Build preparation also required quoting the comma-separated tags in the child PowerShell script. These attempts are retained as harness failures.

Actual nonempty reasoning-summary receiving remains uncleared because this real provider run produced no native reasoning records. A real apply-time provider refusal was not induced. A focused browser control now verifies that an apply-time error appears once and remains visible after a trailing authoritative snapshot.

## Trailing reply follow-up

A newly added case places an interim reply after the last tool group while the host prompt remains active. It fails on the prior frontend source because the latest matching group is still reactivated. Restoration now also checks for a later agent reply and leaves that group closed. The extended three-group regression passes, as does the one-shot pending-options error control. This is a separate corrective delta; it does not modify the frozen receiving pin.

Recycle Bin staging remains Engine-owned. Projection startup is still disconnected until the bin-aware source eligibility and visible-owner notification predicates are composed. A simple source-visibility filter would incorrectly starve inherited reads from history-only ancestors; the required active-owner predicate was requested from Engine.
