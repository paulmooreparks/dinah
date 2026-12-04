# Engine workspace continuation work record

Engine owns `engine/parity-continuation-20261203` in `<repos>/dinah-engine-parity-20261203`, based on assigned `1bee5d98a2e78e40c52477a0f1362e223034d244`. The design was committed before implementation at `4cdbac4db2dabb1d1325168bb931f407d69a5c86`. The contract is `docs/design/foundation-workspace-continuation.md`.

## Storage phase

The new store operation prepares a bounded handoff export and native target before atomically creating a destination chat, its provider attachment and the historical continuation edge. The source attachment and workspace remain intact. Preparation failures publish no destination. Submission failures preserve the committed destination with the existing explicit handoff outcome. Original message rows are not copied.

The new metadata readers resolve a conversation's original recipient and current destination, and return oldest-first history segments with sequence fences. They bound traversal to 100 segments and reject cycles or missing segments. Continued sources reject new messages, provider-run admission and provider switches. Historical source deletion provisionally refuses while a destination depends on its rows. Leaf deletion removes the incoming edge atomically at final erasure.

This phase is not an application repair candidate. No application entry point calls the new continuation operation. Provider option-category filtering, preview revisions, runtime publication, bus routing, ancestral exports/brief selection and bounded display integration remain to be implemented. The new table is additive to the existing foundation schema; no live profile was opened or altered.

## Verification

The following commands ran through `scripts/with-test-lock.ps1` in the owned worktree.

- `go test ./internal/foundation -run TestWorkspaceContinuation -count=1` passed in 3.417 seconds before later storage additions.
- `go test ./internal/foundation -run 'TestWorkspaceContinuation|TestSwitch' -count=1` passed in 4.199 seconds after source and deletion protection.
- `go test ./internal/foundation -count=1` passed in 27.828 seconds on the final storage source.
- `go vet ./internal/foundation` completed without diagnostics through shared ticket 9068.

`git diff --check` passed. No owned command remains active.

The tests use invented content. They verify atomic publication, no source-row copy, callbacks outside transactions with one pooled connection, source retention on allocation failure, stale activation rejection, failed first submission retention, stale sequence rejection before allocation, protected historical rows, leaf deletion, repeated moves and route reconstruction from a second store connection. Existing foundation tests also pass. No desktop build, provider receiving, browser check, installation or restart is claimed.

## Coordination stop

Engine requested Front End's bounded ancestor-display seam in bus message 402. Engine requested the lead's preservation policy in message 415 because the provisional source-deletion refusal changes the reference behavior. Shared identity and display contracts must be resolved before application integration. The storage phase remains provisional and must not be integrated as a complete parity fix. Engine retains ownership until an accepted handoff or reassignment.

## Follow-up storage and API phase

The lead accepted the dependency-preserving deletion policy in message 418. The concrete segment API was sent to Front End in message 426. `HistorySegment` and continuation links serialize 64-bit fences as decimal strings. `AuthorizeHistoryMessage` checks original message keys under committed destination ancestry and refuses descendant, unrelated and beyond-fence requests. It assumes the caller has already authorized the destination chat.

The follow-up also freezes picture appends on historical sources and checks deletion dependencies before lifecycle drain. A refused source deletion therefore leaves its runtime untouched. The typed deletion error carries the dependent chat ID, title and workspace for the required navigation action. Its UI integration remains with the shared display contract.

The complete `internal/foundation` suite passed in 9.066 seconds through shared ticket 9090 after these changes. The targeted earlier API run passed in 2.048 seconds before the deletion-lifecycle follow-up. No claim of new package vet or desktop receiving is made for this phase.

The recipient audit and its implementation are a separate phase described in `workspace-recipient-audit-2026-12-03.md`. Its focused tagged tests are still queued. The application workspace operation remains disconnected while the concrete display contract and Release review are pending.

## Receiving checkpoint at 14:44

The storage/API phase is committed at `1abfa660310cc2606cf2fea3bac29cdef315fd47`. The recipient phase remains uncommitted in the owned worktree. Its exact changed paths are the seven application files listed in the recipient audit, the new `foundation_workspace_recipient_test.go`, that audit document, and this work record. No display, capture or projection files were edited.

The focused command is `go test -tags desktop,production ./cmd/dinah-desktop -run 'TestFoundationWorkspaceRecipient|TestFoundationTeamIdentity|TestFoundationKnownBusIdentity|TestFoundationClosedMetadata' -count=1`, submitted through the shared wrapper as ticket 9098. Unified execution session 64385 owns the waiting command. The last observation was queue position 3 behind the renderer's full-repository run, whose shared-lock holder PID is 190096. That process belongs to another member and must not be touched. Resume by reading the existing execution session; do not submit a duplicate test command. No test result or completed recipient commit is claimed.

Shared display entry-point integration still awaits Front End's response to the concrete API in messages 426 and 450. Release review of the contract is also pending. No owned desktop program was started, and no installation, reset or restart occurred.

## Superseding checkpoint at 14:53

The lead withdrew the provisional deletion policy in message 430. Engine committed the concrete replacement contract at `cc5224f2c255b48f4c7d981459727fe5b175f5b3`, in `docs/design/foundation-retained-history.md`, and requested Release, Front End and lead review in message 484. That proposal specifies retained ownership, strict non-visibility, atomic last-owner enqueue, bounded reclamation, recipient retirement/reversion and an offline schema-5 transition. The offline transition and the shared projection initializer require coordination before schema entry-point changes. No retained-owner implementation is claimed.

The old waiting test command ended without compiling because PowerShell expanded the unquoted tag list into an array. The corrected quoted-tag command passed in 2.988 seconds through ticket 9110. Existing production switch tests then passed in 1.795 seconds. The recipient phase is now ready for its separate commit; it is still based on the provisional visible-chat edge model. The new contract must replace that model's deletion behavior and extend recipient resolution to history-only roots before integration as a complete parity fix.

All owned commands have ended. The shared schema, retained-owner integration and production workspace entry points remain pending. No app launch, installation, reset, live-profile schema change or restart occurred.

## Current implementation checkpoint

Schema boundary `d5ffc9a3` and retained ownership `12103d8e` are committed. The inherited-streaming phase is also committed on the same owned branch. Its current evidence and limitations are in `engine-inherited-streaming-2026-12-03.md`; retained deletion evidence is in `engine-retained-ownership-2026-12-03.md`, and frozen v4 downgrade controls are in `engine-schema5-2026-12-03.md`.

The current code supports retained inherited segments after source deletion, non-revival, recipient reversion/retirement, bounded owned reclamation, original-key text/picture/provider authorization, and streaming handoff exports/briefs through the shared resolver. The 100-stage cap and cycle rejection are tested. The source-deletion refusal from the early phase is superseded.

Production workspace preview and allocation/publication entry points remain disconnected. Engine requested the shared host allocation/publication ownership split in bus message 555 before editing those seams. Front End's user-export delegation request is in message 549; its projection initializer must replace the explicitly non-shipping schema placeholder. The lead's schema-5 offline rollout decision remains held. All owned commands have ended, and no app launch, installation, reset, live-profile upgrade or restart occurred.
