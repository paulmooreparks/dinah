# Reconcile admitted display rows

The measured baseline is `5410342e`, with product source `e5dec12a`. The saved history refresh already stages a complete bounded copy and tests its generation, completeness, reader position and live journal checkpoint immediately before admitting it. The subsequent adoption unconditionally changes `s.log`, and presentation replaces the visible log. Even unchanged rows have already been constructed and formatted for that copy. This accounts for the observed log identity changes; it does not by itself measure the cost of each render callback.

The new `foundation-refresh-identity.js` fixture starts with four identified saved rows. It changes one reply, updates a tool result with the same picture and adds a final reply. The baseline observation under `<temp>/dinah-redraw-20261204/before` loses the log identity and all four original row identities although the final reply is complete. Four Markdown draws occur. The corrected observation retains the log, both unchanged and changed message rows, the tool row, work group and existing image node, with two Markdown draws for the changed and new replies. An identical subsequent projection requires zero Markdown draws. The source continues to stage changes until the existing admission fence allows them.

The reconciliation is restricted to bounded display refresh. Stable row identities derive from the Foundation sequence and native item identity, or the existing normalized tool identity. Equal source and model values allow reuse of existing presentations and omission of redundant formatting. A changed ordinary message with the same source shape adopts its staged content inside the existing row; a changed tool with compatible bounded representation keeps its row and gallery while updating staged output and status. Groups retain their existing identity and disclose state. Unmatched rows, ambiguous identities, changed picture references, bounded text and fallback errors use their staged presentation. A skipped staged draw is completed at admission if the old row is no longer suitable. The text-item ledger and tool references are remapped onto retained entries. No live row is mutated while the page is staged.

The old log remains attached. Reconciliation moves only the required nodes and retires absent rows, resetting the readback alignment when a new page is admitted. The original pin logic, stale-page admission, terminal reconciliation and ordinary hidden scheduling remain in place. The existing race and work-paint tests now observe actual admission or bounded refresh completion instead of requiring log replacement as a precondition. The delayed and incomplete projection assertions are unchanged.

The fixture measures Markdown draw calls as well as row identity. Live timing gates use the same invented two-turn workload as the measured baseline, with scheduler callback durations and message draw counts recorded by explicit capture phase. Synchronous callback timing includes layout work executed in those callbacks; it is not process CPU or compositor timing. Exact clean-build and live captures must be completed before release handoff.

## Exact product verification

The frozen product commit `a97549725c02d75a1e19fb68f346093a7e7ab409` was built in the clean detached clone `dinah-redraw-verify-20261204`. The desktop and CLI builds, vet and private term guard pass. The exact browser run passes 16 routed suites, six additional reader/reopen/correction/tool suites and four picture page controls. The earlier-page backfill control, five final-tail interleavings and four session/generation replacement cases also pass. File-level ESLint reports the same existing `retained` redeclaration in the unrelated send path as the installed base; no new lint findings occur. The full Go suite is not repeated for this targeted frontend candidate; the known backend baseline failures remain with their owners.

The strengthened controlled identity fixture fails on the unchanged `e5dec12a` build with four message draws, four replaced rows, replaced group and replaced image. It passes on the candidate with two message draws and the same log, all four rows, work group and image. The unchanged repeat has zero message draws and keeps all rows. The baseline and corrected receipts are `before-final/identity.json` and `identity-final/identity.json` under the redraw evidence root.

## Live comparison

| Capture | Warmup log replacements | Tool-turn log replacements | Screencast frames |
| --- | ---: | ---: | ---: |
| Sunday tail | 0 | 0 | 326 |
| Measured e5 tail | 33 | 22 | 431 |
| Candidate tail | 0 | 0 | 449 |
| Sunday scrollback | 0 | 0 | 367 |
| Measured e5 scrollback | 41 | 0 | 309 |
| Candidate scrollback | 0 | 0 | 423 |
| Timed e5 tail repeat | 37 | 32 | 419 |

The measured e5 tail replacement counts by admitted tool count 0 through 8 are 7, 2, 2, 2, 2, 2, 2, 1 and 2. The candidate and Sunday report zero in every bucket. Both candidate captures pass their existing final-text and reader assertions with no page errors or dropped frames. The tail has complete stored, model and rendered replies and stays within two pixels of the end. The reader remains at scroll top zero throughout the tool turn, with all eight tool rows captured in storage. No sampled stream frame contains a hidden log or a transcript contraction exceeding two pixels. The deliberate pin-hiding transition remains separately recorded (46 pixels in the candidate's integer scroll-height samples, compared with 47 pixels in the earlier measured control). Nothing in the pin logic changes.

| Timed callback work | e5 warmup | Candidate warmup | e5 tool turn | Candidate tool turn |
| --- | ---: | ---: | ---: | ---: |
| Message draws | 137 | 27 | 305 | 25 |
| Message draw duration (ms) | 44.1 | 15.9 | 71.5 | 5.9 |
| Saved history callback duration (ms) | 29.7 | 27.5 | 101.5 | 94.2 |
| Chat output callback duration (ms) | 45.9 | 46.2 | 94.3 | 26.9 |

The timed baseline and candidate use the same instrumentation and workload, but their real-provider output lengths and event timing vary. The 305-to-25 draw reduction and 94.3-to-26.9 ms callback reduction are measured samples, rather than a controlled throughput benchmark. The message draw duration is included in the output callback duration and should not be added to it. The candidate's scrollback tool turn records no message draws and only three output callbacks totaling 0.3 ms. Native WebView compositor acceptance remains separate.

The complete capture folders `redraw-a975-tail-01`, `redraw-a975-top-01` and `redraw-e5-timed-tail-01` are under the retained jumping evidence root. The analysis script, full phase records, timings and inspected contact sheet are `compare-candidate.py`, `comparison.json` and `comparison-contact.png` under `<temp>/dinah-redraw-20261204`. Exact build and browser receipts are `redraw-gates` and `redraw-browser` under the existing hidden-restore evidence root. All original evidence remains retained. This product candidate is ready for independent composition and release gates; no installation or live-profile manipulation occurred.
