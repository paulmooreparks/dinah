# Engine inherited streaming phase

This phase follows retained ownership `12103d8e`. Streaming exports and bounded handoff briefs now use the same `HistorySegments` resolver as display. They read hidden ancestor rows only under a visible owner's fenced history scope. Original message keys, provider attachment attribution, typed tool fields and pictures stay intact.

`StreamHistory` visits bounded metadata batches and supplies a synchronous `HistoryMessageReader`. Its field writers preserve byte ceilings and release SQL cursors before invoking the sink. Reader methods use a private immutable original key; mutating presentation metadata cannot redirect a read. Readers reject use after their callback returns.

A normal stream acquires its destination serializer once. The switch core already owns that serializer, so only synchronous export preparation and brief selection receive a private expiring context scope. Allocation and asynchronous dispatch receive the ordinary context. The scope cannot leak into a later provider turn, and an escaped export context is rejected after preparation returns. No durable capability or registry is added.

The shared Markdown renderer is in `foundation_history_export.go`. Handoff exports use it through the existing long-line wrapper. Front End's owned `foundation.go` still needs `writeFoundationMarkdownThrough` delegated to that helper for user Save History; Engine requested that single seam in message 549 and has not edited the file.

## Verification

The new stream and nested-switch tests passed in 0.903 seconds. They cover deleted ancestors, original task and recent-turn brief text, original-key integrity, expired readers and export inside the source serializer without deadlock.

The tagged inherited renderer, handoff and existing production provider-switch checks passed in 7.389 seconds. The renderer fixture confirms that a deleted source's original reply and tool output remain in Markdown under the original provider heading. All content is invented.

The complete foundation suite passed in 45.086 seconds before narrowing scope lifetime to synchronous preparation. The affected stream, switch and workspace continuation tests passed in 2.620 seconds after that correction, including an assertion that dispatch receives no history scope. Cycle rejection and the real 100-stage/101st-stage refusal tests then passed in 2.441 seconds. The overflow refusal occurs before provider allocation.

Tagged vet for `internal/foundation` and `cmd/dinah-desktop` passed through the shared wrapper. `git diff --check` passed. All owned commands have ended.

## Remaining work

The production workspace preview and allocation/publication entry points remain disconnected. Engine requested ownership confirmation for the shared host allocation/publication seams in message 555 before editing them, while preserving Front End's reopen method. Front End's schema initializer and user-export delegation remain composition work. The explicit schema placeholder cannot ship, and the offline upgrade rollout boundary remains held. No owned desktop program, installation, reset, live-profile upgrade or restart occurred.
