# File search across workspaces

This design extends Find and Open so a person can find a file without remembering its workspace or opening its chat. It is a proposal for review, dated 28 November 2026. The stages are ordered: names and paths first, text contents second, declared deliverables third. This document authorizes no product implementation. The clickable review is [the file-search mockup](../mockups/file-search/index.html); its simulated behaviour is described in its [README](../mockups/file-search/README.md).

The cross-project architectural reference is `C:\Users\paul\OneDrive\Documents\Architectural Principles.md`. The existing transient Find and Open chooser remains the quick entry point. Persistent search results and the Deliverables view get addressable resources and filter state when implemented. No new UI framework is proposed.

## Current source and the gap

The source audit used desktop revision `09126f56`. The mockup was added independently on the same branch. The following paths describe current behaviour, rather than proposed calls.

| Area | What exists |
|---|---|
| `cmd/dinah-desktop/frontend/find-applet.js` | Find and Open draws chat rows, skills, registered sources and open windows. It filters `title + detail` by a case-insensitive substring and sorts recent ranked entries first. `>` switches to commands. Tools and Windows are separate modes. Ctrl+P opens the chooser; Enter opens its first result. |
| `frontend/app.js`, `frontend/chat-browser.js`, `saved_chats.go` | Chat rows come from the SavedChats inventory, not a file scan or an agent history request. The list is not limited to currently running chats. |
| `frontend/documents.js`, `recent_documents.go` | The registered document source contributes Recent entries, newest first. Availability is checked against the workspace registry. This is not restricted to files in currently open workspaces, but it cannot discover a file that has never been opened. |
| `internal/workspaces/workspaces.go`, `load.go`, `settings.go` | `workspaces.json` holds stable workspace IDs and source IDs independently of open windows. Each workspace has an execution path and one or more sources. Local folders have a path; other source kinds carry provider data. Labels and mount aliases are presentation, not identity. |
| `workspace_resource_gateway.go`, `workspace_resources.go`, `internal/resource/localfs` | ResourceRef already identifies a file by workspace ID, source ID and relative path. Local reads use the resource service's containment and hidden/link checks. Opening a local association is an explicit person action and is not exposed by applet read calls. |
| `workspace_watch.go` | fsnotify v1.9.0 watches folders currently shown plus up to 32 recently read document folders, with a 300ms quiet interval. Errors invalidate all watched folders. It does not inventory or recursively watch closed workspaces. |
| `internal/applet/broker/watch.go`, `internal/extensions/host.go` | Separate watchers serve invocation folders and extension changes. Their scope and lifetime do not supply a file-search index. |
| `go.mod` | fsnotify v1.9.0 and modernc.org/sqlite v1.50.1 are already dependencies. Stage 2 still needs a build test for the required FTS5 features. |

The missing capability is a bounded catalogue of files in every registered local source, including closed workspaces. An execution folder that is not an attached local source is not silently scanned; the person can attach it. Home, computer-wide virtual mounts, remote provider trees and unregistered folders are outside the catalogue. Existing chat, skill, recent-document and window sources remain separate and keep their current authority.

## Ownership and lifetime

The desktop host owns one local index coordinator per user, product profile and state-directory identity. It starts on desktop startup after the person's indexing choice is loaded. Closing a workspace does not stop its coverage. Exiting the desktop stops watching and scanning; a restart reconciles the saved catalogue before claiming fresh coverage. This is not a background operating-system service.

Only the person can enable indexing, approve eligible sources, change ignore rules, pause, rebuild or clear the cache. Query and registration calls never create a scanner, add a root, rebuild an index or invoke an agent. A source created by an agent is pending personal indexing approval. Normal watcher reactions to file changes are allowed regardless of which program wrote the file; this does not grant the writer an indexing control API. No agent-readable all-workspaces search endpoint is introduced.

The coordinator uses a single writer and bounded workers. A second desktop instance with the same state identity uses the existing documented application-lock discipline before obtaining index ownership; it must not invent process-based ownership inference. If that lock cannot be shared safely with the current startup model, implementation stops for a contract decision. Different state directories do not share a cache or registry.

## Storage and schema

The disposable index lives below `os.UserCacheDir()/[profile application ID]/file-search/[state-identity]/search-v1.db`, never below a workspace. The application ID comes from the profile; the state-identity component is a hash of the normalized configured state location. The hash separates installations and is not encryption. On Windows this uses LocalAppData; on macOS it uses Library/Caches; on Linux it uses the documented user cache directory. Cache-location failure disables indexing visibly rather than falling back into a workspace. These locations follow [Go's UserCacheDir contract](https://pkg.go.dev/os#UserCacheDir).

The proposed SQLite schema is versioned and private. It is not an export format.

| Table | Principal fields and constraints |
|---|---|
| `sources` | Workspace ID, source ID, configured-root fingerprint, policy revision, scan generation, last completed scan, watch coverage, state and bounded reason codes. The pair of IDs is unique. |
| `files` | Integer row ID, workspace ID, source ID, exact relative path, basename, normalized search name/path, extension, byte size, filesystem modification time, last observed time, content hash when read, content-index status, seen generation. The IDs plus exact path are unique. |
| `name_terms` | Derived name/path terms associated with the file row ID. A trigram index accelerates substring queries of at least three characters; the metadata table remains authoritative. |
| `text_terms` | Stage 2 contentless-delete FTS5 entries keyed by file row ID. Terms and positions are stored; file bodies and excerpts are not. |
| `jobs` | Bounded dirty directories, resumable scan cursors and invalidation generations. Jobs contain references, never query text or file contents. |
| `deliverable_projection` | Stage 3 disposable search fields derived from the durable declaration store. It is rebuilt independently of file existence. |

Only the exact reference identifies a file. Case folding and Unicode normalization apply to search text, never to reference resolution or identity. Two paths differing only in case stay distinct where the filesystem permits them. Paths in two source mounts remain separate results even when they happen to refer to the same physical file. Content equality never merges provenance or workspace boundaries. A rename is a disappearance plus an appearance unless a move performed through Dinah supplies both references; no inode or rename-event pairing is required for correctness.

Stage 2 uses documented [FTS5 contentless-delete tables](https://sqlite.org/fts5.html#contentless_delete_tables), which permit replacement/deletion without storing the original body. The implementation must test creation, updates, deletes, tokenization and reopen with the pinned Go driver on all supported platforms before accepting this choice. Failure is a capability blocker, not permission to retain raw text. Snippets are produced from a bounded live read only after a result passes current policy and resource-access checks. Token indexes remain sensitive even without original bodies.

The proposed defaults below are sizing decisions for approval, not measurements of achieved performance.

| Bound | Proposed default and behaviour at the bound |
|---|---|
| Eligible catalogue | 100,000 files per source, 1,000,000 per user, maximum depth 64. Stop further discovery for that source and show partial coverage with the reason. Never report an exhaustive empty result. |
| Database space | 2 GiB total derived index, with 256 MiB reserved for name metadata and maintenance. Stop admitting text terms before names; retain existing useful results and report the limit. Count WAL and temporary rebuild space in the budget. |
| Stage 2 input | 2 MiB per file and 2 GiB of accepted text bytes across sources. Larger files remain name-searchable and show that content was excluded. No prefix-only indexing presented as complete content search. |
| Worker memory | Two readers, at most 8 MiB of file/excerpt buffers, and 10,000 dirty-directory entries. Dirty-queue overflow collapses to a source-wide rescan marker. |
| Watch cost | At most 4,096 estimated watch descriptors across this coordinator, with an operating-system refusal taking precedence. Sources beyond the budget use rescan fallback. Other product watchers retain their budgets. |
| Search | Query length 256 characters, 50 results per page, maximum 200 per request and a 250ms database execution budget. A timed-out query returns an explicit incomplete/refine-query state. Cursors bind query, filters and index generation. |
| Excerpts | At most 160 displayed characters per row, from at most 20 files per response, escaped as text. Excerpts are never cached or logged. |

One-character and two-character name searches use an escaped metadata substring query under the same execution budget; they are not fed into a trigram matcher that cannot represent them. A short query can require refinement on a large catalogue. SQL and FTS operators supplied as text are escaped or bound; the first release offers literal words and quoted phrases, not an unbounded query language.

## Eligibility and ignore rules

Only registered, personally enabled `local-folder` sources are walked. Every enumeration and read uses the resource service's root containment, hidden/system-entry and link policy. The scanner never follows symbolic links or junctions into another tree. If a platform cannot uphold that boundary through the documented resource layer, that source is unsupported until the gap is resolved. Opening a result revalidates the same rules; an indexed path is no authority to read it later.

Search exclusions are held in per-user settings, not a repository file that an agent can change to cause more indexing. Directory patterns are source-relative, slash-separated and matched by a documented small glob grammar (`*`, `?`, `**`); no shell expansion or commands run. Built-in exclusions are always applied before enumeration. The person can add exclusions and can remove ordinary build exclusions, but cannot override containment, application-state or secret exclusions.

Built-in excluded directories include `.git`, `.hg`, `.svn`, `node_modules`, `vendor`, `bin`, `obj`, `dist`, `build`, `target`, `.venv`, `venv`, `__pycache__`, `.worktrees` and application cache/state folders. VCS metadata and nested worktree duplication are skipped without running Git. The first stage does not interpret `.gitignore`, whose negation and repository-discovery semantics would add a separate contract. A large monorepo can have selected subfolders attached as explicit sources instead of raising a whole-tree limit.

Credential/key files, `.env` variants, known credential directories, database/WAL files, application transcripts, raw logs, archives and generated bundles have no content indexing by default; secret/state paths are excluded from names as well. Ordinary binary formats may have names indexed but are not parsed for content. No heuristic promises that all secrets can be recognized. Each source's details distinguish policy exclusions, unreadable entries and size/count limits. A normal empty result never hides that coverage information.

Full-text allowlisting initially includes UTF-8 text (optional BOM) in `.txt`, `.md`, `.markdown`, `.csv`, `.json`, `.yaml`, `.yml`, `.toml`, `.xml`, `.html`, `.css`, `.js`, `.ts`, `.go`, `.cs`, `.py`, `.sql` and `.sh`, after the exclusions above. NUL or invalid UTF-8 makes the content unsupported; the name remains. HTML/XML are searched as literal source text, without executing, fetching or claiming rendered-text extraction. PDF, Office, images, archives, OCR, embeddings and semantic search require later explicit work.

Cloud placeholders are not opened or hydrated by indexing. A source whose mounted-filesystem provider cannot document a local-resident-file check is name-only, or excluded when even enumeration can fetch material; it must not be tested by reading a placeholder. Network and provider-backed sources are not promised working notifications. The person can choose rescan-only names for a supported mounted folder, with offline status when inaccessible.

## Watching and reconciliation

The proposed first implementation reuses the public fsnotify v1.9.0 API in a separate search coordinator. It does not borrow `folderWatch`'s visible-folder set. Directory watches are installed before their first enumeration, new directories are watched and then enumerated, and each event marks an affected directory dirty. There is a 300ms debounce with a two-second maximum delay so a continuously busy source cannot postpone processing forever. Events are hints to re-read current state; their order is not a transaction log.

| Platform | Documented interface and what the design relies on |
|---|---|
| Windows | [ReadDirectoryChangesW](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-readdirectorychangesw) reports directory changes. Buffer loss requires enumeration. Search uses fsnotify's directory API, without assuming recursive coverage from its public Add call. Unsupported filesystem notification and deleted roots fall back to reconciliation. |
| Linux | [inotify](https://man7.org/linux/man-pages/man7/inotify.7.html) requires a watch per directory for a tree. A newly watched directory must also be enumerated because it may already contain files. Queue overflow and watch-limit failure require rescan. Notification does not cover every remote or memory-mapped change. |
| macOS | [kqueue/kevent EVFILT_VNODE](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man2/kqueue.2.html) reports watched vnode changes. fsnotify's kqueue backend consumes descriptors for directory children, so its cost estimate includes those children. Reaching the budget degrades to rescan-only coverage; this design assumes no recursive or durable event stream. |

The [pinned fsnotify documentation](https://pkg.go.dev/github.com/fsnotify/fsnotify@v1.9.0) describes its nonrecursive directory watches, replacement/rename lifetime, backend limits and overflow errors. Watch parent directories to tolerate atomic-save replacement. On remove/rename, re-enumerate the affected subtree and reestablish watches; never infer a complete list of removed descendants from individual events. No OS tuning, administrator rights, private watcher API or undocumented event correlation is required.

A bounded fallback rescan runs on startup, after resume from sleep, after overflow/error, after source configuration or ignore-policy changes, when a root becomes reachable, and when the person presses Rescan. Rescan-only sources are revisited every five minutes while the desktop runs. All enabled sources also receive a thirty-minute reconciliation, including eligible text hashes, to repair changes not covered by notification. These intervals are proposed defaults; they are not freshness guarantees while paused, offline, budget-limited or continually changing. Scans yield after 250ms of work and resume from cursors rather than blocking the UI.

A scan writes a new seen generation and commits in bounded batches. Unseen file rows are deleted only after successful enumeration of their directory; an inaccessible directory becomes offline, not empty. An interrupted or limited pass cannot delete unvisited rows. The coordinator reconciles dirty directories accumulated during the pass before recording its completed generation. A file can change immediately afterwards, so even a completed scan is an observation time, not a filesystem snapshot.

Names, text terms and row revision metadata update in one transaction. A queued content job carries the source configuration generation; detach, policy change or removal invalidates it before commit. A failed read removes that file's old text terms rather than silently returning stale content matches. Files that change during reading are deferred for another bounded pass, without any assumption that one notification means a write has finished. Opening always uses the current authoritative file.

Watchers and jobs stop immediately for a detached or disabled source; its query eligibility is revoked before asynchronous cache removal. A same-ID source retargeted to a different root invalidates all old file references and jobs. Clearing or corrupting the cache rebuilds derived data from enabled roots and, at stage 3, durable declarations. Startup cleans abandoned temporary rebuild files within the owned cache only. Rebuild failure preserves the old index as stale where still eligible and displays an error.

## Stage 1: names everywhere

Find and Open gains a This Workspace / Open Workspaces / All Workspaces scope control. The proposed default is All Workspaces because forgetting the workspace is the reported problem. Its scope applies to indexed files; existing tools, commands and skills retain their existing catalogues, with their kind labels. Empty Ctrl+P still ranks available Recent documents first so Ctrl+P then Enter retains its established action. Typed queries merge indexed file matches and current sources with a stable rank, without silently broadening agent permissions.

A name search matches basename and source-relative path. Exact basename matches rank before basename prefix, then basename substring, then path substring. Within each class, recent-person opens rank first, then normalized title, workspace ID, source ID and path. Recent and indexed rows for the same exact ResourceRef are coalesced, while draft/window actions are retained. Equal file names always display workspace name, source name and relative path. If those labels also collide, show the registry's unique mount alias, with the local root in the person's details view. Labels never determine which row opens.

Selecting an available closed-workspace file opens that registered workspace and then the file through the existing document/resource dispatcher. It must not start or wake a chat. The workspace becomes open through its normal UI lifecycle; an unrelated selected workspace is not used as a fallback. Removed or retargeted identities produce a visible stale-result refusal. Missing and offline rows offer no file-open action. Existing drafts and the chosen file-format viewer follow the normal document-opening contract, including unsaved-draft protections. Executable or externally associated types keep existing explicit user-open protections.

## Stage 2: inside files

Names / Contents is an explicit search-mode control. Contents searches only enabled text indexing; switching it on does not grant indexing consent. It offers workspace (one or all eligible), file type and modified-date range filters. Dates are displayed locally, converted to UTC boundaries for the request, with inclusive start and exclusive end. The label is Modified, not Created; filesystem modification time makes no authorship claim.

Contents uses literal terms or quoted phrases. It ranks matching names first, then text relevance, followed by the stage 1 tie breakers. Each row keeps workspace, source and path, plus a bounded escaped excerpt. Matching is local and deterministic, and routine retrieval needs no chat, flow, remote service or model call. A file whose current content cannot be verified contributes no stale excerpt. If a candidate changed since its indexed hash, the response marks coverage stale and omits the outdated match until host reconciliation; the query itself does not run a scan or force an agent request.

The warm-index target is a first page within 200ms for 100,000 representative names, excluding filesystem excerpt I/O. This is an acceptance target to measure on all platforms, not a performance claim. Query cancellation discards old generations when the person types again. Returned state distinguishes no matches in covered files from partial coverage, indexing, pause, unsupported formats and offline folders.

## Host calls and result contract

These are proposed application service contracts, not existing exported methods or an authorization to publish an HTTP server. A host binding may adapt them to the resource model; domain validation remains in one service. Request filters and persistent views have canonical local resource URLs. The quick chooser can close after selecting a result without becoming a second state store.

| Call | Request and outcome |
|---|---|
| `SearchFiles` | `query`, `scope=current|open|all`, optional workspace ID, `mode=names|contents`, type list, modified-from/to, page size and cursor. Reads the existing index only. Returns rows, next cursor, index generation, coverage and legal actions. No root argument is accepted. |
| `ReadFileSearchState` | Returns personally enabled sources, coverage timestamps and bounded reason codes. It does not expose names or paths to diagnostics or agents. |
| `OpenFileSearchResult` | Opaque result reference plus generation and chosen action. Revalidates registry/root identity, availability and authority before normal workspace/document opening. Expired references require a fresh search; no arbitrary path fallback is accepted. |
| `ConfigureFileSearch` | Person-only source selection, content enablement and ignore settings. The representation offers only legal operations. |
| `ReconcileFileSearch` | Person-only rescan/rebuild control for already enabled roots. No agent capability maps to it. |

The agreed row fields are `id` (opaque), `kind`, `title`, `workspaceId`, `workspaceName`, `workspaceOpen`, `sourceId`, `sourceName`, `relativePath`, `fileType`, `modifiedAt`, `availability=available|missing|offline`, optional `excerpt`, and host-supplied `actions`. Existing nonfile kinds can omit file-specific fields. Identity and presentation stay separate. Absolute paths need not cross into list rows. The host derives allowed actions; the page never manufactures an Open action from an availability label.

The response has `coverage={state,lastCompletedAt,indexedFiles,excludedFiles,limitedSources,reasons}`. Its state is `ready|indexing|partial|paused|offline|error`. Per-source details also expose watched/rescan-only coverage and last successful observation. `ready` means no known incomplete scheduled work under the selected policy, not that ignored files were searched. Mixed sources make aggregate coverage partial or indexing as appropriate; a ready source cannot mask an offline one. The mockup uses short visible wording such as Indexing, Updated, Some folders excluded and Offline. Unknown or incomplete counts never become zero.

## Stage 3: declared deliverables

The third stage records an explicit declaration that a file is a deliverable. It does not infer a deliverable from a filename, an extension, a directory or the fact that an agent wrote it. A person can mark or unmark a file from its normal UI. Agents and flows receive a narrowly scoped registration action, proposed as `dinah.files/mark-deliverable@1`, subject to normal capability and workspace authority. The action cannot enable or rebuild an index, move/copy a file, publish it, declare it approved or search another workspace.

The durable declaration database lives in the application's owned state directory at `deliverables/registry-v1.db`, separate from the disposable cache. Transactions enforce unique keys and concurrent updates. It keeps a declaration ID, ResourceRef, title, test flag, originating logical chat ID and optional run ID, host-recorded marked time, metadata revision, current declared content revision and an append-only revision history. The caller identity comes from the authenticated invocation context; the request cannot impersonate another chat or invent a host timestamp. Person-created marks may have no originating chat.

Registration takes ResourceRef, title, expected resource revision, request ID and optional `test` flag. It accepts only an existing regular file within caller authority and the existing resource read-size limit (currently 50 MiB) until a separately designed streaming registration API exists. The host reads and hashes within that bound, verifies the expected resource revision through the existing resource contract and records what it observed. A changing, missing, unreadable or oversized input returns a reason and creates no successful declaration. It does not invent an atomic filesystem snapshot or protect writes performed outside the host.

The request ID is scoped to authenticated caller and operation. An identical retry returns its original receipt; changing arguments under that ID is refused. The declaration key is workspace ID, source ID and exact path. Re-registering unchanged bytes and metadata preserves declaration identity, revision and marked date. Re-registering changed bytes appends a revision; a title/test-flag change appends a metadata revision. Two concurrent calls serialize under the database constraints; neither can silently lose the other's record. The receipt gives declaration ID, revision ID and created/unchanged/revised outcome.

Revision history preserves the declared hashes, observations and provenance. It does not retain earlier file bodies or promise restoration after another program overwrites a file. Search files stay at their authoritative paths. A separately authorized file-versioning system would be needed for recoverable old bytes. A confirmed move through Dinah can retarget a declaration with history; an external rename leaves the old declaration missing until the person explicitly locates it. Hash equality alone never retargets a declaration.

The Deliverables view reads the durable registry even before index rebuild completes. Each row retains title, workspace/source/path, originating chat and marked date. Missing files stay listed as Missing; an unreachable source is Offline, not proof of deletion. An unregistered workspace is shown as unavailable in this person's retained registry and cannot be opened or exposed to agents. Test declarations are hidden by default, with a person-controlled Include Tests filter. A record can be available with changed bytes; details distinguish the last declared revision from the current observation and do not silently register a new revision. Unmarking removes it from normal retrieval while preserving its explicit history until the person removes that history.

Stage 3 adds `deliverableId`, `revisionId`, `originatingChat={busId,title,available}|null` and `markedAt` to result details. An originating-chat action is independent of file availability, requires a still-readable logical chat and never sends it a message. The file can be missing while its surviving chat remains openable. A missing chat does not hide the deliverable. Registered files excluded from the ordinary name scan remain in metadata retrieval under their declaration; a secret/authority exclusion still prevents content reads and open actions.

Product-specific classifications belong outside this schema. No taxonomy, central library folder or copying/import script is added here. If later metadata is needed, a neutral versioned contributor can attach read-only display/filter fields to a declaration ID through the existing extension boundary. It cannot change core authority, suppress missing records or mutate the authoritative path. That extension is deferred until a concrete consumer requires it.

## Privacy and recovery

All search and declaration stores are local to the current OS user and product profile. They contain sensitive paths, terms and provenance; contentless is not anonymous or encrypted. Use the existing documented private-state file-creation policy, including platform-appropriate access controls. Do not claim Unix mode bits implement a Windows ACL. Full-text indexing needs a separate personal opt-in before reading file bodies.

The cache, declaration database, WAL/journals, temporary rebuilds, excerpts, query text and per-source details are excluded explicitly from workspace exports, diagnostic applets, support bundles and capture payloads. Exclusion is an allowlist rule at each producer, not an assumption about folder placement. Agent-visible diagnostics receive neither paths nor terms nor per-workspace search statistics. Errors use bounded public reason codes; raw filesystem paths and queries do not enter telemetry. No query history is retained.

There are no central file copies, automatic cloud uploads, OS-wide indexing, remote fetches, embeddings or routine retrieval agent requests. An attachment to a chat remains an explicit operation under existing authority. Merely finding or registering a file never adds it to a prompt. Source exclusion takes effect for queries immediately, cancels pending work and removes derived records. Clear Index closes the coordinator and removes all owned cache files, including sidecars; it leaves durable declarations intact. It does not promise forensic erasure from storage media, snapshots or backups. Registry-history removal is a separate explicit person action.

## Verification required for implementation

1. A file never opened before is found by basename and relative path in a closed registered workspace, opens there, and starts no chat. Same-named files, equal workspace labels and overlapping source roots retain the right identities.
2. Startup, detach, root retarget, sleep/resume, atomic save, directory replacement, burst overflow, interruption and permission loss are tested through real host boundaries. An unvisited or unreadable subtree never becomes empty or missing through a failed scan.
3. Windows, Linux and macOS tests prove each documented watcher path, resource-budget fallback and successful rescan recovery. Synthetic loss injection proves the fallback; a quiet successful watch run alone is insufficient.
4. Stage 2 tests verify the pinned FTS5 contract, literal/phrase escaping, Unicode/case search, date boundaries, unsupported encodings, oversized files, changing content, content consent and cancellation. No bodies or excerpts appear in the cache or logs.
5. Stage 3 tests cover idempotent retries, mismatched request keys, concurrent changed registration, unchanged registration, revisions after restart, missing/offline files, missing chats, hidden test records and rebuilding a deleted index from declarations.
6. Security tests prove traversal/link/hidden rejection, no agent all-workspaces query or rebuild authority, immediate exclusion after policy change, and exclusion from every export/diagnostic producer. Invented secret canaries must be absent from retained artifacts.
7. Rendered checks cover empty/recent keyboard behaviour, late cancelled results, scope/filter persistence, incomplete coverage, missing versus offline and closed-workspace opening in light/dark and narrow layouts. Any menu, registered-command or shortcut change runs `keyboard` and `host-menus-order` before handoff.
8. Load checks measure initial scan, warm queries and repeated changes with representative small and large repositories under the proposed file, memory and disk budgets. Targets are approved only after all three platforms report evidence.

## Questions for Paul

The following questions settle implementation policy. Recommendations are proposals until recorded as accepted.

1. **Should All Workspaces be the initial Find and Open scope?** I recommend yes, with Ctrl+P's empty recent-first behaviour preserved. This addresses not knowing which workspace to choose.
2. **Should indexing start automatically for personally attached local sources?** I recommend a one-time names-indexing choice, then automatic coverage for sources the person adds. Agent-added sources wait for personal approval. Full text remains a separate opt-in.
3. **Are the proposed limits suitable for the first release?** I recommend 100,000 files per source, 1,000,000 total, a 2 GiB derived-index budget and 2 MiB per text file, with visible partial coverage and per-source exclusions instead of silently raising limits.
4. **Is rescan-only coverage acceptable where documented watches cannot cover a source within budget?** I recommend yes, at five-minute fallback and thirty-minute reconciliation intervals while the desktop runs, with last-completed time visible. Guaranteed real-time search on every mounted filesystem is outside this proposal.
5. **Should ignored build trees be searchable by default?** I recommend no, including vendor, dependency and worktree copies. Let the person adjust ordinary build exclusions or attach a specific folder; never allow secret/state or containment exclusions to be overridden by agents.
6. **Should stage 2 include PDF and Office extraction?** I recommend UTF-8 source/text formats only initially. File names remain available for other formats; extraction requires its own documented parser and resource limits.
7. **What does retaining deliverable revisions promise?** I recommend durable declaration/hash history without old file bodies. Recoverable historical contents would contradict the current no-copy scope and need a separate version-storage decision.
8. **Should a changed file become a new declared revision automatically?** I recommend no. Show that its bytes changed and require an explicit new mark; otherwise a scratch update could look like a newly finished deliverable.
9. **Should registry metadata travel in exports?** I recommend no for these stages, consistent with a private per-user registry. Any future explicit portable metadata export must be reviewed separately and cannot include the derived index.
10. **Should declaration provenance ever imply approval or authorship?** I recommend no. Record the authenticated declaring chat or person and observed revision; retain a separate approval workflow if later required.

## Design review record

Engine audited the existing code and read the external proposal as input only. No proposal text, product names, taxonomy or copying tools were imported. Front End owns the mockup and verified its simulated journey separately. Engine and Front End agreed the row fields, closed-workspace action, missing/offline distinction, coverage fields and stage 3 provenance details over the team bus. This document and the mockup remain proposals for the person's review. No product code, index, watcher or declaration action has been built by this change.
