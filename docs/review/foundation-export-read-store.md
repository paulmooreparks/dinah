# Committed handoff export reads

Fresh format 4 records an immutable handoff export on its existing provider-session row in the activation transaction. The columns are `export_name`, `export_through`, `export_bytes` and `export_sha256`. The name is a basename in `history-exports`, never an arbitrary caller path. No directory-content lookup or separate grant record is introduced.

The exact marker bytes are `{"format":"dinah-foundation","version":4}` followed by a newline. The database user version is 4. Earlier prototype profiles are refused without conversion. Existing fixtures and evidence remain versioned independently.

`OpenActiveHandoff(ctx, chatID, sessionID, generation, requestedPath)` returns the confined opened file and its recorded metadata. It checks the active chat, current provider-session identity and generation, deletion exclusion, expected owned filename, regular-file type and recorded size under a short immediate SQL transaction. The transaction ends before integrity hashing, streaming or application callbacks. The returned handle starts at offset zero after bounded-memory SHA-256 verification; the caller closes it.

The read never acquires the per-chat switch serializer. A protocol handler already holds the native attachment read lease. Switch and deletion hold the serializer while draining such handlers, so reacquiring it from a read would deadlock. Front End retains that attachment lease through handler completion. Existing admitted reads finish before detachment and erasure; later opens fail after activation or tombstone publication.

The store opens only the recorded basename through a confined profile/history-exports root. A path supplied by the provider must name that recorded export. Neighbouring profile files, other sessions' exports, traversal, alternate paths and uncommitted files receive no authority from this seam. Ordinary file policy and all writes remain unchanged in the application.

Verification covers metadata committed with activation, reopen persistence, stale generation/session refusal, pre-activation and deletion denial, confined paths and integrity failures. Deterministic switch/delete drain callbacks and independent Store handles exercise read admission without acquiring the switch serializer. Actual provider callback routing and attachment-lease completion remain application receiving gates.
