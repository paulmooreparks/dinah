# File search stage 1 implementation plan

This plan resumes the approved names-and-paths stage on 29 November 2026. The design and clickable review remain on `docs/file-search` in `docs/design/file-search.md` and `docs/mockups/file-search/`. Their recommendations are approved except for the opening shortcut, which requires a separate choice. This change contains no product implementation.

## Sequence and ownership

Backend work covers the local index, source enumeration, documented watching and reconciliation, personal indexing controls and host calls. Frontend work covers the existing Find and Open chooser, scope controls, result presentation, coverage presentation and command registration. Both retain the agreed opaque result identities and source labels.

Backend implementation follows the wizard sequence. Its availability depends on approval and completion of that sequence; it has no calendar commitment for file search yet. Frontend work can prepare the adapter and covering fixtures against the agreed representation after the host contract is frozen. Installation waits for the real host calls and composed acceptance checks.

1. The backend exposes `ReadFileSearchState` and person-only `ConfigureFileSearch` and `ReconcileFileSearch`. The names index has the approved bounded local storage, exclusions and rescan fallback. A search cannot start indexing. Closed workspaces are covered without opening them or waking chats.
2. The backend exposes `SearchFiles` with query, scope (`current`, `open` or `all`), optional workspace ID, `mode=names`, page size and cursor. It returns rows, next cursor, generation, coverage and legal actions. The frontend retains existing chat, skill, window and recent-document sources alongside indexed files, with recent documents first on an empty ordinary query.
3. The frontend adds the approved scope control and renders workspace name, source name and relative path. Equal file names and equal workspace names remain distinguishable. Incomplete coverage cannot produce a claim that no files exist. Search cancellation and generation checks prevent late responses replacing a newer query.
4. The backend exposes `OpenFileSearchResult` with an opaque reference, generation and selected action. It revalidates identity, authority and availability. The frontend invokes the offered action. A closed-workspace result opens that workspace and file without waking a chat. Missing and offline results offer no file-opening action.
5. The frontend registers the approved replacement shortcut once in the command registry. Menus, Commands and Keyboard Shortcuts derive the chord from that entry. Neither Ctrl+P nor any new chord changes until the choice is approved.

The row fields remain `id`, `kind`, `title`, `workspaceId`, `workspaceName`, `workspaceOpen`, `sourceId`, `sourceName`, `relativePath`, `fileType`, `modifiedAt`, `availability` and host-supplied actions. Coverage retains its state, last completed time, indexed and excluded counts, limited sources and reason codes. File references never derive from display labels or arbitrary paths supplied by the chooser.

## Acceptance and handoff

Backend checks verify bounded enumeration, ignored trees, changing sources, documented watcher failure and rescan fallback, source identity changes, closed workspaces and revalidation. Privacy checks cover exports and diagnostics. These checks use invented files in disposable roots and never build an index through an agent action.

Frontend checks verify recent-first empty search, scope changes, duplicate names across workspaces and sources, incomplete coverage, stale responses, pagination and closed-workspace opening. The selected shortcut must work from the host, all four editors, a chat prompt and a terminal in both ribbon modes. It must send no terminal input. Menu and command changes run `keyboard` and `host-menus-order` before handoff, alongside the changed Find and Open suites.

The composed check uses the real host calls with two invented workspaces, including a closed one, then adds, renames and removes files and disconnects a source. It verifies coverage and opening from rendered results. Stage 2 content search and stage 3 deliverables remain later work.

Each handoff supplies the branch, head, changed-file scope, focused results, staged guard without a SKIP line and termscan result. Full checks run on GitHub from the pushed branch under the current guide. No installation is claimed from fixture checks alone.
