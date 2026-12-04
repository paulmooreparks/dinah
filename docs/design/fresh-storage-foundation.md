# A fresh-profile storage foundation

This proposal gives each chat a stable Dinah ID and one history. Provider sessions attach to that ID. Switching changes the active provider session without creating another chat, copying history or moving bus identity, team membership or pins.

The build requires a fresh profile. It contains no reader, converter or migration for old conversation files or history databases. Existing Markdown exports are the only bridge. The application refuses a profile without the new format marker before changing it. This design follows the canonical Architectural Principles document and requires approval before product code is written.

## SQLite storage

Keep history in `foundation.db` and messaging in the existing separate `bus.db`. Both use stable chat IDs. Switching requires no cross-database transaction because no messaging identity changes. Configuration stays in its existing files.

| Table | Stored fields |
| --- | --- |
| `chats` | Stable ID, workspace, title, active provider-session ID, next sequence, execution generation. |
| `provider_sessions` | Internal ID, chat ID, provider, native session ID, model/options, state. |
| `messages` | Chat ID, sequence, role, provider session, turn/event identity, time, small metadata, completion state. |
| `message_text` | Chat ID, message sequence, content kind, chunk number, bytes. Each chunk is at most 64 KiB. |
| `message_pictures` | Chat ID, message sequence, picture hash, media type and order. |

Primary keys are `(chat_id, seq)` and `(chat_id, seq, kind, chunk_no)`. Provider event identity is unique within its provider session to prevent duplicate replay. Small metadata is bounded; large tool input/output and structured metadata use typed chunks. Pictures remain protected files referenced by hash, without base64 copies in messages.

A logical message has one message row. Most text occupies one chunk. Existing provider capture calls a new append interface that splits incoming text into scalar-safe chunks and commits bounded batches. Existing adapters and wire parsers remain. Completed history is append-only; later corrections append an attributed correction rather than rewrite completed text. Active messages publish committed chunks and become complete when capture finishes.

Read text with one ordered ranged query and iterate its rows, selecting by chat, message, kind and chunk range. Never issue one `QueryRow` per chunk or concatenate all chunks before returning a range. Export iterates ordered message/chunk ranges with bounded batches. No per-field rows, custom object files, framed payload format, part index or sharded text directories are introduced.

Use the existing SQLite driver, foreign keys, WAL and FULL synchronous commits. Verify configured settings. Readers close each bounded query before provider calls. No startup integrity sweep or history reconstruction is required. These settings rely on [documented SQLite behavior](https://sqlite.org/wal.html), not measured assumptions about locking.

## Bounded history reads

Catalog queries read indexed chat metadata only. Opening a chat never contacts a provider or scans its history. APIs expose directory pages, message pages, text ranges and streaming exports; there is no `ReadAll` or whole-history snapshot.

| Consumer | Limit |
| --- | --- |
| Directory | 100 catalog rows per response. |
| Transcript page | 64 rows and 256 KiB encoded, including metadata; previews at most 2 KiB each. |
| Text range | 64 KiB content per response. |
| Mounted transcript | 200 rows, 512 KiB retained text and 4,000 rendered nodes. |
| Search/export | Bounded ordered queries and 128 KiB working buffers. |
| Clipboard | Proposed 4 MiB complete-selection allowance; larger selections use Save to file. |

Apply byte limits before assembling responses. A large message returns a preview and continuation offsets; it cannot make the entire chat fail. Keyset cursors use sequence/chunk boundaries, not SQL OFFSET. Decimal-string public offsets avoid JavaScript integer precision errors. Generation and committed-chunk cursors join initial pages with live events without gaps or duplication.

Search scans text chunks incrementally and returns bounded snippets. It may take time proportional to history size but cannot load that history. Copy never silently truncates. Save History streams the complete Markdown renderer. Picture references use the same page cursor and count inside its 256 KiB cap. Ordinary `img` elements use `loading="lazy"`; Go streams the picture files. No separate picture API or custom decode/eviction manager is added. Any thumbnail cache is limited to 32 MiB; browser decoding is measured separately. SQLite caches total at most 24 MiB.

The proposed retained Go history budget is 8 MiB per idle open chat, with a 16 MiB page-processing peak and 16 MiB incremental rendered memory. Opening an 80,000-message chat targets a usable first page within 1 second p95; shell/directory startup targets 2 seconds; earlier-page arrival targets 250 ms p95. These are acceptance targets, not results.

Existing adapters may temporarily materialize a single provider event before chunking. That memory is measured and reported separately; this release promises bounded history retention and reads, not a new fixed bound on arbitrary wire-event decoding. Capture must release event buffers after append and must not accumulate an entire turn or historical replay. Changing wire parsers is outside scope.

## Four-step provider switch

Every provider session starts against the existing chat ID. The switch is serialized per chat, without holding a SQL transaction across export or RPCs.

1. End the current turn, or cancel it through the existing adapter and await completion. Queue new sends while switching. Finalized messages through sequence N form the export fence.
2. Stream the existing Go Markdown renderer through N into an immutable operation-owned file under `history-exports`. Build a deterministic brief of at most 16 KiB encoded from the opening task and most recent verbatim turns, retaining newest turns first. Reserve space for the existing instruction to read the attached full history. Applet instructions stay separate. Oversized turns contribute labelled verbatim ranges. No judge or inline-history fallback exists.
3. Start the target provider session with the selected model/options. If startup fails, leave the active session unchanged and the source chat usable.
4. Set the active session and advance its generation, then send the brief and file resource. A failed or unclear first send appears as an error with Try Again. Never resend automatically. Try Again uses the existing explicit recovery path; unclear outcomes remain identified as possibly submitted.

History remains readable throughout failure and retry. Only one provider session accepts new work for a chat. Events from an older generation cannot change current status or become target-session output. A restart never sends a pending handoff automatically; the person can retry explicitly. An uncertain provider allocation may leave an unused native session, but creates neither another Dinah chat nor an identity transfer.

Reopen displays only stored history and discards provider replay. Reattachment requires a documented load/resume completion fence and association with a subsequent Dinah-started turn. Without that fence, the next send needs the stage-2 file handoff. Crash-interrupted turns stay interrupted; replay never repairs them. Receiving lists each provider's supported path.

There are no allocation-intent receipts, snapshot manifests, runtime-owner tables, outbox or new reconciliation subsystem. The finite sequence fence replaces ancestor traversal. Export lifetime follows the owning chat/provider session across window closure; deletion applies existing erasure rules. Provider-native permissions remain unchanged. Claude, Codex and Antigravity must each prove actual resource reads before release.

### Chat-Bound Handoff Reader

Providers that do not issue ACP `fs/read_text_file` requests (such as Codex app-server) cannot read `<DINAH_HOME>/history-exports` through `dinah.files/read@1`, which remains strictly confined to virtual workspace paths, or through shell commands outside the workspace sandbox. To give every provider one documented exact-file read and search route without widening workspace or sandbox permissions, Dinah exposes a read-only bundled applet action on `dinah.chat` (`dinah.chat/read-handoff@1`) through the existing `dinah-applets` MCP server.

1. **Authenticated current-chat binding only**: The reader targets only the fixed host-defined current full-history export of the authenticated chat (foundation retains its single-export layout; older handoff files remain denied). The input schema accepts only one of two mutually exclusive bounded modes (`additionalProperties: false`): resumable byte-range read (`offset`, `length`) or literal search (`query` with optional `offset`, `maxMatches`, `contextBytes`). Caller-supplied paths, URIs, chat IDs and session IDs are forbidden. The host resolves the chat exclusively from the authenticated `appletContext` channel, which pins `(chatID, providerSessionID, generation, conn)` when the channel is bound at initial open or switch activation.
2. **Exact-file approval parity with native Read (neither weaker nor stronger)**: Applet context authentication never grants history access by itself. The host evaluates approval using the same policy outcomes as native exact-file reads rather than persistent workspace grants or unconditional forced prompts:
   - **No persistent workspace grant**: `allow_always` is never offered and saved `AppletGrants` are never consulted, because a workspace-wide grant would authorize future unrelated chats and handoffs.
   - **Interactive and workspace-scoped modes ask explicitly**: Under default interactive settings (`ApprovalsAsk`, `ApprovalsDevin`, `ApprovalsDinah`, Codex `ApprovalsAsk`), under Codex `ApprovalsWorkspace` (whose sandbox does not permit reads outside the workspace) and under `CodexAppletApprovals == "allow"` (which covers ordinary workspace applets only), the host resolves the current committed export path before asking and calls `permissions.Ask` with `allow_once` and `reject_once` plus structured `kind: "read"` (or `"search"` when `query` is supplied), `name: "dinah.chat/read-handoff@1"` and `locations: [{path: <current committed export path>}]`. For Claude, Dinah does not auto-approve on `ApprovalsAll` (`antigravity_approvals.go`), matching `agent_handler.go`.
   - **Blanket full-unattended parity**: Only when the person has explicitly enabled blanket full-unattended approval for that chat's provider (`approvesEverythingFor(chatID)` for Antigravity under `ApprovalsAll`, Codex `ApprovalsFull` or `CodexAppletApprovals == "all"`, Ollama `ApprovalsAll`) does the host skip the per-invocation prompt, matching that provider's native unattended file-read policy. Background service and task callers are always refused.
   - **Denial and cancellation**: Selecting `reject_once` returns refusal without opening the file or recording any persistent rule. Cancelling the wait or invocation (on switch, close, disconnect or deletion) returns cancellation immediately with no file opened and no automatic retry.
3. **Universal availability, handoff lifetime and revocation**: Every MCP-capable provider (Claude, Codex, Antigravity and others) can discover and invoke the action for its own active handoff. A handoff begins when a switch or accepted reopen commits `(chatID, activeSessionID, generation, exportPath)` and binds the new channel. **A handoff remains active across multiple turns of that same `(chatID, activeSessionID, generation)`** so follow-up turns (such as early and late fact questions) can still read the committed export; `end_turn` does not end a handoff. A handoff ends and access is revoked immediately on four concrete transitions:
   - **Replacement by a newer handoff (switch or later accepted reopen)**: `publishAppletBindingLocked` deletes prior channel tokens for the chat under `b.mu` (so stale `appletContext` values fail with HTTP 401), and switch drain cancels any in-flight prior-generation handoff-read invocations (including waiting consent prompts).
   - **Chat closure**: `revokeAppletSession(chatID)` deletes channel tokens and calls `cancelChatAppletWork`, cancelling any waiting consent or in-flight read immediately. A subsequent reopen creates a fresh handoff generation rather than reusing the closed channel.
   - **Provider connection disconnect or restart**: `revokeAppletChannels(conn)` removes channel tokens bound to `conn` and cancels in-flight reads.
   - **Chat deletion**: `DeleteChatWithLifecycle` marks `chats.deleting = 1`, revokes channels, cancels in-flight reads and erases the export file.
   - **Lease and lock order**: The handler never holds `ReadNativeAttachment()` across `permissions.Ask` (preventing reader/writer drain deadlocks) and never acquires `switchLocks`. After approval, it acquires `ReadNativeAttachment()`, re-verifies `s.Open()`, `foundationConnectionLocked(s) == owner.conn` and `ProviderRunAttachment() == (providerSessionID, generation)`, opens the file through `Store.OpenActiveHandoff`, reads the bounded slice, closes the file and releases the lease.
4. **Numeric read, search and output bounds (16 KiB encoded response cap)**:
   - **Complete encoded response cap**: Every response from `dinah.chat/read-handoff@1` is strictly bounded to at most `16,384` bytes (`16 KiB`) encoded as JSON, including all paging metadata, matching `HandoffBriefBytes`. Existing ACP `fs/read_text_file` limits (`1 MiB` in `agents.ReadProviderTextRange`) remain unchanged.
   - **Byte-range mode**: `offset` is a 0-based byte offset (integer `>= 0`, default `0`); `length` is a requested byte count (integer `1..16384`, default `8192`). The host seeks directly without loading the file, trims to valid UTF-8 boundaries, reserves space for paging metadata (`offset`, `nextOffset`, `totalBytes`, `eof`) inside the `16,384`-byte encoded cap, and returns the exact `nextOffset` so a `262,144`-byte (`256 KiB`) line remains traversable in resumable slices.
   - **Literal search mode**: `query` is a literal UTF-8 string (`1..512` bytes); `offset` is a 0-based byte offset to start or resume (integer `>= 0`, default `0`); `maxMatches` is a match count (integer `1..20`, default `10`); `contextBytes` is bytes of surrounding context per side (integer `0..256`, default `128`). Scans stream sequentially in a `32,768`-byte buffer over the current full export, returning matching lines (or bounded UTF-8 slices for long lines) with their exact byte offsets and `nextOffset`, `eof` and `truncated` continuation fields, with the complete encoded JSON response capped at `16,384` bytes (`16 KiB`).

`dinah.files/read@1` remains strictly virtual-workspace-only, provider sandboxes remain unchanged, and ACP `fs/read_text_file` (`foundation_export_read.go`) remains unchanged for ACP providers. Implementation boundaries for the feature are confined to `cmd/dinah-desktop/{applet_mcp.go,foundation_applet_binding.go,applet_consent.go,applet_chat.go}`, `internal/agents/read.go` (bounded 16 KiB streaming byte-range and literal-search helpers), `internal/foundation/handoff_brief.go` (naming the bundled reader alongside the file-reading tool inside the 16 KiB brief bound), and focused unit/race tests.

Remove `ParentSessionID`, `ParentHistory`, copied summaries, child visibility rules, bus adoption, repinning and settings-based continuation-transfer holds. A failed operation cannot produce an "unfinished continuation transfer" barrier to opening or switching the stable chat. Existing provider adapters and the shared Markdown renderer remain.

## Wakes and sidebar state

Fold the approved wake-on-address design into the foundation. Explicit group action recipients, direct messages and targeted asks wake chats. Automatic team copies and unaddressed group posts become durable notices shown on the next real turn. Preserve aliases, explicit everyone, trust checks and recipient validation.

Remove inherited hop-limit suppression from explicit delivery. Doorbell, dequeue, busy steering, closed-chat startup and receipts use the same actionable predicate. Background capacity queues retry when a slot frees, without a manual prompt. Existing configured spending or permission holds remain visible; queued work is never described as delivered. No bus-schema relocation is needed.

Derive sidebar/header/Team status from current session generation, turn, permission and failure state. Successful recovery clears its resolved current failure. Old-session errors remain historical and cannot restore Stuck. A real new failure stays visible. Ignore stale generation events. Test failed recovery followed by success, direct messages beyond the old hop limit, occupied background slots and a failed first handoff send.

## Plain offline reset

Ship a PowerShell script outside the profile. It refuses if any `dinah-desktop`, `dinah` or relay process is running; include standalone editor/window processes that share the profile. Process inspection failure also refuses. The operator closes Dinah and disables automatic launch first. The script never kills processes. Supporting concurrent launch during reset is outside this offline procedure.

Resolve and validate literal source/backup paths, reject unexpected reparse points, and require a same-volume unused dated backup. Rename the old profile to that backup, create the new folder, copy only the allowlist below, validate it and write the format marker last. A failed seed leaves the backup intact and the unmarked new folder unusable. Do not delete anything, open old chat files or run generic settings discovery. No profile-use lock protocol or operation journal is added.

| Seed | Treatment |
| --- | --- |
| Workspaces | Preserve registry, sources and managed document files; remove chat pins and session/team references. Rewrite managed paths to the fresh folder. |
| Appearance | Preserve themes, skins and presentation preferences; exclude old chat window layouts. |
| Provider defaults/approvals | Preserve default options, executable choices and configured policies; exclude per-chat state, grants, native sessions and transfer records. |
| Applets/extensions | Preserve packages and known non-history configuration; exclude logs, queues, authorizations and unknown mutable data. |
| Private terms | Copy the policy file privately without printing or publishing contents. |

Do not copy settings/UI state wholesale, bus.db, conversations, history stores, archives or caches. Unknown data remains in the backup. External workspaces remain untouched, and old sidecar chat records are not rediscovered. Existing credentials outside the profile remain unchanged.

Rollback uses the same process refusal: rename the fresh folder to another preserved dated name, rename the backup back, and restore the matching previous executable through the supported installer while closed. New chats stay in the preserved fresh folder. Rollback merges nothing and deletes nothing. Test interrupted seeding and both rollback renames in hidden instances, never against the live folder.

## Four delivery stages

Each stage freezes a candidate and passes independent Quality receiving at real scale before the next starts. A failure returns to that stage; installation remains separately approved.

| Stage | Deliverable and Quality gate |
| --- | --- |
| 1 | SQLite store, append interface, stable IDs and bounded reads. Load copied exports into a fresh test profile; measure startup/open/scroll/memory, including 80,000 messages and giant fields. |
| 2 | Four-step switching. Ten consecutive switches around Claude, Codex and Antigravity on the largest chat, all successful; verify actual file reads, early/late facts, unchanged chat identity, pins and membership. |
| 3 | Addressed wakes and generation-aware status. Reproduce the reported delivery/status failures, plus queue/restart/stale-event cases; prove notices never wake and explicit actions survive. |
| 4 | Reset script and rollback. Hidden running-process refusal, allowlist verification, failure recovery, untouched backup and return to the previous profile/build. |

The test-only harness loads copies of the already-exported Markdown through the normal append API. It reads no old profile or JSON history and is absent from production binaries. Select one primary export per chat from the private manifest, approximately forty chats and at least 400 MB, largest approximately 70 MB. Do not substitute smaller excerpts. Keep ambiguous export formatting as opaque context rather than inventing original roles; synthetic fixtures provide exact structured-message oracles.

Report exact corpus bytes/counts, fixture-load time separately, startup, cold/warm open p50/p95, scroll drift, each switch's local/provider timings, read/write MB, retained/peak Go heap, process private memory and provider memory. Exercise 1/2/4 open chats and concurrent live capture. Preserve failures and repeat affected gates after changes. Private content and raw traces stay outside the public repository.

No new migration screen or import UI is planned. Composer notice wording, the 4 MiB clipboard/Save-to-file behavior and any changed error presentation need approved mockups before UI implementation. The design goes to the person before coding; Release installs nothing before the staged Quality gates pass.
