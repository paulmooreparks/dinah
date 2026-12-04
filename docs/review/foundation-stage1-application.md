# Fresh storage application receiving

The fresh application uses the existing desktop shell and provider adapters with a marked SQLite profile. The normal entry resolves the selected profile and validates its format marker before opening settings, catalogs, capture services or databases. An absent or unsupported marker refuses startup without conversion or initialization. Tests create fresh profiles through `foundation.InitFresh` in unused temporary directories.

## Storage and identity

The format and schema version is 2. `foundation.db` owns chat metadata, provider attachments, messages, typed text chunks and picture references. The message sequence belongs to the stable chat. Each logical message has one metadata row; text, tool input, tool output and structured metadata use ordered UTF-8 chunks of at most 64 KiB. Pictures stream into protected hash-addressed files. The message cursor also pages picture references within the encoded response budget.

The existing bus uses a separate `bus.db`. A new chat retains its allocated bus identity as its stable chat identity. Its active provider attachment stores the native transport address. Prompt, cancellation, options, close and incoming-event routing translate through that attachment. Incoming events from a different connection are refused. The settings file does not own a second chat-to-bus identity map for fresh chats.

SQLite uses WAL, FULL synchronization and foreign keys. Four connections each have a 4 MiB page cache. Append operations commit ordered batches, while incomplete rows remain readable as incomplete after an interrupted writer. Replaying an incomplete event identity returns `ErrIncompleteReplay`.

## Bounded display and directories

The first page and earlier pages use the foundation source. Opening stored history does not call the full saved-conversation or prompt-history readers, and it does not connect a provider. Transcript responses contain at most 64 rows and 256 KiB, with 2 KiB previews and 64 KiB text ranges. The page retains at most 200 mounted message rows, 512 KiB of text and 4,000 DOM nodes. Earlier-page insertion uses the existing reserved 28-pixel strip and preserves the reader's anchor.

Picture references count against that same response budget. Ordinary image elements use lazy loading and explicit dimensions; Go streams the selected protected file. Lazy loading does not impose a browser decoding memory ceiling. Browser process memory must be reported separately from JavaScript heap measurements.

The existing chat lists request catalog pages during normal scrolling. Workspace and title predicates run before the 100-row limit. Keyset cursors use activity time and a chat-ID tiebreaker, and reject changed predicates. The page discards results belonging to an older filter or workspace query. It retains references to shared session metadata rather than duplicate accumulated snapshots.

Prompt recall requests bounded prompt references and retrieves only the selected body. Older references load as the person traverses them. The current draft and selected prompt body are retained; previous recalled bodies are released. Chat, selection and draft generation checks prevent a late response from replacing newer text. Retrieval failure preserves the draft.

## Capture and explicit results

Existing adapters feed the foundation append interface. Live agent text retains an active row key rather than a completed transcript buffer. Tool content keeps the existing text and diff projection, stores large typed fields separately, and puts known picture blocks into protected files. Compact numbered events tell the page to refresh bounded data without retaining another prompt body in the event log.

An explicit ask reply retains committed ranges fenced by chat, provider attachment, chat generation and the requested host turn. A tool boundary resets the final-answer range. Wait preflights the escaped result against the existing applet JSON limit before materializing its bounded answer. Empty, failed and canceled turns retain their existing completion behavior. Concurrent requests must not consume another turn's rows.

Explicit history export streams complete message text, typed fields and picture references through the shared Markdown renderer. Picture links refer to retained protected profile files; the export does not copy those attachments into a portable archive. Explicit Copy, Edit and Quote can retrieve complete agent rows larger than 1 MiB. They stop at the selected committed byte boundary rather than following subsequent output.

## Reopen and scope

Reopen displays foundation pages only. No production adapter is currently integrated with a documented fence that proves both load completion and association with a later Dinah-started turn. Consequently this stage refuses production reattachment. Stored history remains readable, and interrupted turns remain interrupted. A later stage must provide the approved new-session handoff before a person can continue such a saved chat. Storage fixture event identities establish storage replay behavior only.

The saved-copy reconnect card is suppressed only while a foundation-backed chat displays stored history without an open live provider attachment. Existing failure and permission notices retain their conditions. The composer and clipboard presentation otherwise remain unchanged.

This stage includes no old-profile reader, migration, switching, reset, installation or restart. Fresh chat deletion refuses before entering the legacy cleanup lifecycle and is not claimed as implemented. Refusal must preserve rows, protected pictures, the open chat, bus identity and settings. This isolated stage cannot be installed. Deletion must be resolved or explicitly accepted before a later release.

## Receiving requirements

Component tests cover chunk boundaries, replay and interruption, directory traversal, prompt references, typed tool capture, picture paging, explicit result bounds and stable/native address routing. Browser checks cover directory traversal beyond 200 rows, stale filter replies, complete prompt recall, draft restoration, complete large-row copying and unaffected notices. Real-host checks must measure the unchanged production build against a copied large fixture, including four open windows and picture pages.

Fixture loading time is reported separately from startup and chat opening. Independent receiving must reproduce actual startup and cold/warm page timings, scrolling drift, read/write volume, retained and peak memory, and concurrent live capture. Raw corpus data and process traces remain outside the repository. The application author does not freeze, install or restart the candidate.

The author run opened an 80,000-message chat, a giant-field chat and two opaque context chats through the real desktop bridge. All four used bounded readers. The first long-chat page appeared in 402 ms, and twenty warm bridge reads had a 28 ms p95. Four windows increased Go process private memory by approximately 2 MiB. These measurements precede independent frozen-head receiving and do not establish an app-only startup target, peak allocation ceiling or browser decoding limit. The cold shell measurement included browser launch and exceeded two seconds. Independent receiving must resolve those remaining measurements before passing the stage.

The follow-up shell probe with Edge already launched took 3.05 seconds from hidden desktop process launch to usable external page. That probe still includes native hidden WebView2 initialization and external-page creation/navigation. It exceeds the two-second target for that measured interval, so startup is not reported as passed. Independent receiving must distinguish native window readiness from external harness overhead.

## Early refusal diagnostics

Before a profile marker has been accepted, startup failures use the existing standard diagnostic output and error window. They do not open profile logging. The selected-marker state resets before each validation attempt, so a later refusal cannot inherit permission to log from a previous validation in the same process.

`TestFoundationNormalEntryGuard` exercises both marker validation and failure reporting. `TestFoundationProductionEntryRefusal` runs an explicitly supplied production executable through normal entry against absent, unmarked and unsupported synthetic profiles. It compares the complete directory inventories, file modes, lengths and SHA-256 hashes before and after refusal, requires the expected diagnostic and no shell entry, and requires an absent profile to remain absent. Set `DINAH_FOUNDATION_REFUSAL_BINARY` to the independently built `desktop,production` executable when running that regression.
