# Pinned prompt and live work viewport geometry

The installed baseline is `793fb5a1a25fb9faa05ee47e0b7ad4b7627c503b`. The sticky prompt occupies normal flow before the transcript. Removing it after a scroll changes the position of the transcript independently of the input. The correction offsets only that layout movement; the prompt still appears and disappears under the existing rule.

## Reproduction and correction

The browser regression measures the same visible text range relative to the activity viewport. A real upward wheel event of 24 CSS pixels changes scrollTop from 632 to 608 and moves the line from 55.59375 to 79.59375 pixels. Before correction, hiding the pin moves the line to 33 pixels, an unwanted -46.59375 pixel displacement. After correction, the line is at 80 pixels, a residual of 0.40625 pixels. The reverse wheel gesture shows the pin with a residual of -0.40625 pixels. Home and End retain their normal behavior. The transcript extent still changes by 47 pixels as the pin leaves or enters flow.

The retained traces and screenshots are under the temporary `dinah-scroll-geometry-20261204` directory, in `before` and `after-controls-02`. The failed intermediate control is also retained.

## Tail viewport

The two installed tail changes are separate from the pinned prompt. The first occurs at 90057.4 to 90074.1 ms, when the first tool causes the work dock to appear. The activity client height changes from 401 to 366 pixels, with the pin hidden throughout. The second occurs at 168237.2 to 168253.9 ms, around the terminal event at 168247.5 ms, when the dock disappears and client height returns to 401 pixels. The pin is visible throughout that second transition. Both retain the same transcript and bottom distance zero. The corresponding retained screencast pairs are `00217.jpg`/`00218.jpg` and `00435.jpg`/`00436.jpg` in `dinah-jumping-20261203/live-793fb5a1-tail-01/frames`. The images show the work dock and composer separately. The matching reader capture has no client height transition.

The live work dock follows the existing work-group visibility rule and intentionally occupies space outside the activity viewport. The regression measures its actual height. In the invented fixture the client contracts from 326 to 289 pixels as the 36.796875 pixel dock appears; it returns to 326 when the dock hides. Every observed frame retains the transcript and following state, with client height plus dock height within one pixel of the initial client height. The isolated dock test also sampled a pre-existing one-frame terminal insertion with a 33 pixel bottom distance on both baseline and candidate. The completed group enters the transcript during this operation, and the queued tail alignment returns the distance to zero on the next sample. The initial strict assertion failed and the traces remain retained. The revised geometry gate checks conservation on every sample, separately requires recovery by the next sample and verifies the final position. The correction leaves this behavior intact.

## Clean build and live receiving

The product commit `67e0520e016e694ef13aff65e17c9eb6cd9de5ea` was built from a clean isolated clone. Go vet, the private source guard and all four builds (desktop, CLI, peer and seed helper) passed. Desktop and CLI stamps report the full revision and `vcs.modified=false`. The exact-pin live receiving used the same warmup and eight-tool Claude workload as the existing Sunday `432a5566` and installed `793fb5a1` references, with additional per-frame dock measurements. Capture began before warmup. The whole runs are retained in the temporary `dinah-jumping-20261203` directory. No native WebView compositor or installed desktop check is claimed.

| Build and position | Stream samples | Max tail distance / reader scrollTop range | Transcript identities | Client transitions in whole run |
| --- | ---: | --- | ---: | ---: |
| Sunday tail | 4558 | 67 px | 1 | 3 |
| Sunday reader | 5090 | 0 to 0 px | 1 | 3 |
| Installed tail | 5132 | 2 px | 1 | 2 |
| Installed reader | 4742 | 0 to 0 px | 1 | 0 |
| Corrected tail | 4274 | 1 px | 1 | 2 |
| Corrected reader | 4632 | 0 to 0 px | 1 | 0 |

The candidate tail measured client height 401 to 366 at 66486.1 to 66502.7 ms, with dock height 0 to 34.796875 px. At 130049.9 to 130066.5 ms, client height returned to 401 and dock height to zero. Both transitions retain bottom distance zero. The corresponding reviewed screencast pairs are `00251.jpg`/`00252.jpg` and `00432.jpg`/`00433.jpg` in `live-67e0520e-tail-01/frames`. All complete stored replies matched the retained model and rendered text, including the warmup. The tail had eight tool rows; 445 screencast frames were retained without drops.

The candidate reader crossed the deliberate full-scroll boundary at 88984.8 to 89001.4 ms: scrollTop 4264 to 0, pin height 59 to zero, extent 4665 to 4618, client height unchanged at 401. This clamped gesture is distinct from the small-wheel line-anchor test. All 4632 stream samples retained scrollTop zero and following false. The reader had eight stored tool rows and complete stored final marker; the bounded reader did not paint the new tail. The warmup matched stored and rendered text. Its baseline and completed screenshots show the same readable prompt position. There were 303 screencast frames without drops. Both runs retained one transcript identity, zero page errors, zero top flashes and zero height collapses. The reference and candidate traces contain the full transitions; only the stream phase is used for the reader-position assertion.

## Browser gate disposition

The initial selected run passed 11 of 13 suites. It included the pin-specific checks, final-tail, refresh identity, refresh race, work paint, streaming and closed-scroll. The dock test's initial stronger assertion failed on both baseline and candidate because of the separately retained terminal insertion sample; the geometry and next-frame alignment test passes. `chat-scroll-place` retains its previously reported baseline failure on the long-transcript and middle-reader preconditions. This repair neither changes that fixture nor clears the separate follow-up. Three additional browser checks (`foundation-refresh-position`, `foundation-live-reading`, `foundation-backfill-reading`) pass with no page errors. The full suite has not been claimed green. Detailed results, traces, screenshots, the live comparison JSON, clean build stamps and failure artifacts remain under `dinah-scroll-geometry-20261204` and the original live run directories.
