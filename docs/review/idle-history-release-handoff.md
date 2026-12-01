# Idle history release receiving record

The first measured implementation is source commit `4bfd65d7df3c5bcb090aa086bd2f37d08d329159`, based on master `f50b34e114353e614e25bf1458d9e58fc0e9f994`. It targets JSON persistence. The store port is a separate follow-up, and bounded-history stage 1 remains parked.

The implementation uses one five-minute constant and conversation-owned load leases. It leaves providers, page windows and event logs alive, preserves stream fences, and releases completed tool accumulators into the canonical saved projections described in [the provider review and format contract](../design/idle-history-late-tool-updates.md). The `toolLayout` extension is required in the later store port.

## Verification already completed

The shared sessionhost suite passed with the race detector on `451fabab` in 40.249 seconds. The subsequent ownership group passed with the race detector on `4bfd65d7` in 1.388 seconds, including the old-transcript finalizer, updates during a blocked reload, shared-mutex availability during file reads, refused unfinished captures and visible late-tool parity across eviction.

The actual previous reader on clean `f50b34e1` read a file containing `toolLayout` without changing its existing fields or input bytes. It re-saved that file without the unknown extension. The current reader on clean `4bfd65d7` loaded both versions correctly. These checks passed in 0.147 and 0.133 seconds. The streamed JSON differential corpus includes the added block and verifies bytes and hashes against `json.Marshal`.

The source and dependency clones remained clean. Their dependency was pinned to `444129580fb6f8f8d3ce3248a09f8df97c6699ac`. Evidence is outside the repositories at `%TEMP%/engine-idle-receive-4bfd65d7`; the same external Go test overlay was compiled into each revision without editing either source tree. The overlay SHA256 is `B96BD4EF7D31B4C2D382130370558CD5B85A0E28A94A1566991D4DA9C2631BA5`.

## First paired memory result

The invented history/capture fixture opened thirty chats, kept three turns active and advanced only the eviction eligibility clock by six minutes. It included a roughly 95.16 MB saved history and completed shortened/redacted tool results. One explicit garbage collection ran at each observation. The process had no WebView or live provider traffic.

| Measurement | Baseline | Candidate |
| --- | ---: | ---: |
| Retained heap in use after release, GB | 0.225894 | 0.016392 |
| Peak private memory, GB | 0.562651 | 0.554017 |
| Private memory after the short settling window, GB | 0.310022 | 0.306807 |
| Released chats | 0 | 27 |

The candidate held only invented chats 0, 1 and 2, each because its turn was active. It held no finished chat and reported no legacy-layout hold. Reloading the largest released history took 618.8362 milliseconds and brought heap in use to 0.112804 GB. Samples were about 250 milliseconds apart, with a maximum gap of 306 milliseconds.

This result proves that decoded history became unreachable. It does not demonstrate a comparable immediate reduction in OS private memory. Individual reasons and samples are in `summary.json`, `baseline-memory` and `candidate-memory` under the external evidence directory.

## Remaining receiving

Review-fix gate 7994 passed on source `7aabbbccad51f958dcb8347f94f46af48799ebca`. The selected ownership, retired-tool and layout tests passed with the race detector in 1.451 seconds. Four desktop tests passed in 0.371 seconds, covering released title queries, applet-context titles, continuation capture and replay batching. The title regression proves that a released chat remains released after both title and earlier-person queries. The lease test acquires an additional lease while both application locks are held, proving that the already-leased path does not acquire either lock. The log is `%TEMP%/engine-idle-return-e587df3e/review-fixes.log`.

These selected desktop checks do not constitute a full desktop gate. The combined desktop candidate must be built and tested before installation. No push or install is part of this handoff.

A secondary change now requests OS memory return once after a sweep actually releases chats. Its repeat pair must report private memory at release, two minutes and five minutes, together with heap in use, heap idle, heap released and the duration of that call. Until that result is recorded, the secondary change has no memory clearance. The idle CPU profile follows the release work and uses a separately queued hidden invented-data instance.
