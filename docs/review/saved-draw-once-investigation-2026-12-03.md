# Saved draw cancellation test investigation

Front End owns this follow-up in the isolated `frontend/saved-draw-investigation-20261203` worktree, based on release candidate `c3c6e7793e95101eb1bf2981daca5f96c08b037d`. The release candidate and earlier frozen Front End branches remain unchanged. This investigation does not gate the approved release.

## Reproduced cause

The unchanged `saved-draw-once.js` test fails identically on `c3c6e779` and `e632bb2331c666407a1681662673523652f60a14`. In both runs the first draw was demonstrably unfinished when replaced. Both completion observers saw three replacement rows and zero rows from the cancelled first draw. Both runs had zero page errors.

The test supplies three separate saved messages (`Second 0.`, `Second 1.`, `Second 2.`), but its assertions require one row containing that prefix. Those assertions date from `fb3250b6`, when consecutive user messages could share an accumulator. The bounded-storage integration `39deae62` explicitly resets the current accumulator for every saved user message. The existing renderer message identity contract also requires saved rows to retain their recorded boundaries. The observed three rows agree with that contract. This failure provides no evidence that draw cancellation or the completion ordering is broken.

The test correction will assert the complete ordered replacement text sequence at both completion observers and zero cancelled-draw rows. It will retain the controlled unfinished-first-draw boundary. It will also retain a captured JSON result so future failures show each observer's result. Product source needs no correction for this reproduced failure.

The exact command is `node cmd/dinah-desktop/frontend/e2e/saved-draw-once.js unused <temp>/dinah-saved-draw-20261203`, with Playwright resolved from the existing Studio test dependency directory. The shared browser lock was used. Before-change logs are retained in that output directory as `e632bb23-before.txt` and `c3c6e779-before.txt`. Only invented fixture messages were read.

The unrelated saved-view loading hang remains unresolved. The test failure does not identify its cause. Integrator's independently retained failure artifacts have been requested; no additional Integrator run was requested.

## Test correction and verification

The test now compares the full ordered rendered message texts with `Second 0.`, `Second 1.`, and `Second 2.` at each completion callback. It still rejects any first-draw row and proves that the first draw was unfinished when replaced. The exact sequence also rejects duplicated, merged, missing or reordered replacement messages. The runner writes `saved-draw-once.json` with both observer snapshots.

The corrected test passed on the release-candidate source and on unchanged baseline source, with all three assertions passing and zero page errors in each run. The baseline used an external copy of the corrected test with its helper resolved to the baseline worktree. No baseline product or test file was edited. The after-change logs are `c3c6e779-after.txt` and `e632bb23-after.txt` under the retained output directory; full snapshots are in `fixed/saved-draw-once.json` and `baseline-fixed/saved-draw-once.json`.

A separate external mutation replaced the first draw's returned promise with an immediately resolved promise while leaving the real draw scheduled. The corrected waiter assertion failed, observing an empty transcript before replacement, while the replacement-content assertion passed. Its exit status was 1 and its log is `early-settle-mutation.txt`. This confirms that the corrected test still detects premature completion. The mutation touched no product source.

Only the browser test and this investigation record change. The release pin, product source, diagnostic branch and flicker branch remain unchanged. The original loading investigation retains its two-chat scope.
