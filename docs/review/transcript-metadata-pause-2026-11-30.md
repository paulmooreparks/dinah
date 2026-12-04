# Transcript metadata repair

## Resumed work

Work resumed on 30 November 2026 after the requested restart. The repair publishes a bounded immutable header and message count after the existing successful replacement. Lineage and cleanup-count readers reuse it when the file size and modification time match. The cache holds at most 1,024 entries with a 2 MiB retained-entry budget and retains no message or attachment payloads. These are disposable listing hints, with the same freshness limitations as the existing listing caches. They never authorize continuation or a provider change; those paths still read and hash the file contents.

An open, unparked conversation supplies its current workspace to waitingRoute. A closed or parked target retains the validated saved-file fallback. JSON format, temporary-file replacement, write acknowledgement and confirmation validation remain unchanged. Whole-file writes remain a separate problem for the proposed storage design.

The body-read regressions failed on unchanged product code. The Windows fixtures use documented CreateFile sharing rights to allow metadata queries while refusing body reads, and verify that precondition themselves. After the repair, lineage and count reads succeed under that restriction. Focused cases also pass for live workspace selection, closed-target validation, own-write refresh, deletion, external replacement, failed replacement, immutable copies and cache budgets. Existing confirmation cases still reject external corruption and same-size history changes.

The covering machine-locked gate passed sessionhost in 22.889 seconds and the full desktop package in 586.071 seconds. The uncached profile guard passed with no SKIP, and the initial commit/patch scan found zero hits in two records. The handoff repeats that scan for the final record revision. Focused desktop regressions passed in 1.517 seconds; the focused host and authority cases passed in 0.297 seconds. No hosted or installed-program claim is made. The next action is integration review and the hosted gate, followed by the authorized downstream lane. No personal settings, installed programs or live state were changed.

Independent file-I/O attribution subsequently identified bus database query scans as the dominant read-transfer source. This repair does not touch those SQL paths and must not be credited with removing that traffic. It also leaves whole-transcript write amplification for the approved separate storage work.

## Historical pause record

Work stopped on 30 November 2026 at about 04:11 Singapore time for the requested program restart. It must not resume until the person authorizes resumption through the team lead.

At the pause, the worktree was `<repos>/dinah-transcript-metadata`, on `engine/transcript-committed-metadata`, based on `e1df6dde`. No product code or tests had been changed and the pause record was uncommitted. No test, build or helper process had been started for this worktree.

The approved small change would publish immutable transcript header and person/agent message-count metadata only after a successful existing file replacement. Lineage and count readers would reuse that committed metadata. Full content and digest validation for confirmation and authority checks must remain. The waiting route would use a live conversation's workspace and retain validated-file fallback for a closed target. Every current persistence boundary remains; acknowledged writes must not be batched away. The planned next step was a failing regression for avoiding body reads after an in-process commit, followed by replacement/invalidation, closed-target fallback and unchanged confirmation-validation cases. Cache memory and entry counts must be bounded. The implemented listing hint uses size and modification time, as described above, while authority retains content validation.

The display investigation established that three messages presented as late had native provider prompts and directly parent-linked assistant responses at 02:37, seconds apart. The page has an unbounded agent-event array. Its render scheduler does not drain while the page is hidden, and resync waits for this array to drain. An isolated read-only VM probe of the unchanged source retained 20,000 events while hidden and dispatched them over 157 frames after visibility returned. Its metadata-only result is outside this repository at `<repos>/reviews-20261129/degradation-20261130/engine-display-queue-proof.json`. That probe establishes the mechanism; it does not measure the former live queue's size. Front End owns the page lifecycle and queue work.

The missing-part notice is emitted by page sequence recovery after a truncated per-chat event-log response, a gap that remains after recovery, or a failed recovery call. It does not establish deletion of saved conversation history. The examined saved transcript parsed successfully, had no capture-error or deletion flag, and was marked incomplete while its turn was working. The exact recovery response and cursor at the time of the notice were not captured, so no claim of zero lost display events or complete durable-history preservation has been established.

Quality independently confirmed whole-file rewrite amplification and substantial per-rewrite allocation. Its evidence is outside this repository under `%TEMP%/quality-resource-20261130/`. Process I/O transfer counters do not establish physical disk traffic or attribute cumulative mutex wait to a particular lock.

The combined append-only transcript and bounded view-history design has not been written. It must cover migration without loss, every shared reader and legacy projection, present crash-durability guarantees, stable view-row identities and checkpoints, aggregate disposable-cache budgets, and bounded owned handles for unsent attachment bytes. The team lead and Software Director must receive that design before implementation. The preparation handoff date needs reassessment after this work is sized; no revised date has been committed.

No personal settings, live state files, installed programs or windows were changed. No debugger was attached to the running program. No process was stopped.
