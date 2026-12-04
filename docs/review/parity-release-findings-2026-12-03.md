# Parity source review findings

Release sent these findings to the lead in message 356 at 13:02 on 3 December 2026. The reviewed source was `3acbfdc16e1bbfd8790c86468b06db5cf16bdc07` against `5df6ba3c` in the lead's parity checkout. Release ran no tests or launches and changed no files. Its verdict was Hold with two blocking findings. Line numbers below refer to that reviewed revision. Front End must check the current source before applying a repair.

## Reopen state and race

`reopenWith` sets `s.info.open = false` and `s.reopenWith = { option, value }`, then enters `restoreFoundation`. That function awaits `FoundationChat` and `readDisplay` before checking `if (!s.info.open)`. The backend chat remains open during those awaits, so an arriving `agent:session` event can restore `s.info.open = true`. The function then skips `ReopenSessionWith`, and `s.reopenWith` remains dangling.

If `ReopenSessionWith` fails, the backend chat can remain open because `foundationReopenWith` validates and allocates before switching. The catch in `restoreFoundation` swallows the error and leaves `s.info.open = false`. `barOptions()` then returns an empty list, hiding Mode, Model and Effort until another session event or resynchronization.

The active attachment can also change after `ReopenSessionWith` or `OpenSessionAt` without clearing `s.foundationTimes`, although the initial attachment read clears it.

The affected source locations were `frontend/session-lifecycle.js:114-131,593-598`. Release recommended triggering reopen when `!s.info.open || s.reopenWith`, preserving the real open state on foundation chats, surfacing reopen failures, and clearing `s.foundationTimes` whenever the active attachment changes. The repaired behavior needs delayed-event and allocation-failure regression coverage.

## Steer rows across replacement

The local steer row enters `s.unreportedSteers` before it has `data-steer-id` or `data-steer`. A foundation refresh during that interval calls `adoptCopy`, which preserves only `.activity-row[data-steer-id]`. The local row is detached, and the later pending event mutates that detached node. `adoptCopy` must also preserve rows referenced by `s.unreportedSteers`.

The lookup `s.steerRows[e.steer]` wins over the stored DOM lookup even if its node was detached when `adoptCopy` installed a stored row. Release recommended rejecting that cached reference when `m.li.parentNode !== s.log`, before the DOM fallback.

The closed-view branch of `adoptCopy` returns early without preserving pending, queued, failed or rejected steer rows. The corresponding closed presenter neither sets `row.steerId` nor falls back to matching `entry.steerId`. Closed-view refresh needs the same receipt-preservation contract.

The affected source locations were `frontend/session-lifecycle.js:498-505` and `frontend/chat-applet.js:874-878,3300-3302,3635-3640`. The repair must cover the interval before a pending event, stored-row replacement of a cached node, and closed-view rebuilding, while retaining ordinary bounded row retention.

## Cleared areas and remaining observations

Release found no blocking issue in the activation lock order. `live.binding`, then `a.mu`, then `live.mu` matched the existing binding and turn paths. `bushost.Service.With` releases its mutex before calling its callback. Bus paths do not acquire `live.binding`.

- Release suggested joining the runtime to the bus before publishing it with `PutConversationLocked`, then publishing the bus title after releasing the attachment lock. The reviewed code had a small interval with an empty runtime bus ID and performed bus-title SQLite work under that attachment lock.
- Release cleared the option-read fences involving `optionsRevision`, `stateGen`, provider, open state and drained events.
- Release cleared Claude's configured-model allocation and its thinking-summary setting. It suggested guarding empty current option values before copying them and checking the activated session for nil in `foundationReopenWith`.
- Release cleared teardown ordering and the constructor's native-window restore. The later invalid version-0 file recovery is a separate finding, repaired in `1bee5d98` and still subject to independent review and receiving.
- Release cleared recipient receipts, workspace lookup and atomic team folding. It suggested excluding an empty directory value from folder-name matching and revisiting the receipt for a group post addressed only to Paul, which reports no eligible sessions to wake.

These cleared areas describe the reviewed source only. They do not clear later deltas or the installed application's remaining display regressions.

## Additional Release review at 14:04

Release reviewed `3acbfdc1..6023ae48` and retained both blockers above. It cleared the receipt-test corrections, empty filtered-message suppression, accepted-decision delivery regression, automatic Codex summary request and staged page-cursor admission. Actual Codex summary receiving remains required.

Release found that disclosure capture calls querySelector('details') on a work group, thereby capturing the first nested tool's disclosure under a group key. The repair must scope details capture to tool rows. A key containing only host turn also collides when interim replies split a turn into multiple groups. Each group needs attachment, host turn and first-item sequence or stable group ordinal. Only the latest group of the authoritative active turn can be Working. Minor findings concern missing navigation.update() after tailMissing changes and one redundant rejected refresh queued before readback.

Release accepted the indexed display-item architecture subject to explicit snapshot/delta tool semantics, bounded crash-idempotent chronological backfill with a contiguous source watermark, truthful incomplete/error availability and per-chat failure isolation. The lead adopted those requirements in `docs/review/live-display-reconstruction-2026-12-03.md` before schema changes. Front End owns these repairs.

## Current ownership and authority

Front End accepted the reopen, steer and display work in its separate checkout `<repos>/dinah-frontend-parity-20261203`, branch `frontend/parity-display-20261203`, based on `7a2994e1`. Its scope includes capture identity and bounded display projection. Engine owns workspace continuation and must coordinate any overlapping storage work before editing those files. The lead owns integration.

Paul's answer 370 authorizes repository reads, shell commands, edits and focused tests for these repairs while retaining installation and restart gates. Front End reports its trusted-link authorization in answer 390. Neither this record nor a member assignment authorizes installation, profile reset or restarting Paul's application.
