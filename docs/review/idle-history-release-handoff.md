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

## Repeat pair with OS memory return

Gate 7995 passed on clean baseline `f50b34e114353e614e25bf1458d9e58fc0e9f994` and clean candidate `7aabbbccad51f958dcb8347f94f46af48799ebca`. Both source clones and the pinned dependency remained clean. The same invented corpus and three active turns were used. Both builds collected once at the loaded checkpoint. The candidate requested OS memory return once after releasing 27 chats; neither build requested another explicit collection during settling. The eligibility clock alone was advanced by six minutes.

All values in this table are decimal GB. Private memory was sampled about every 250 milliseconds, with a maximum gap of 314 milliseconds. Each private value is the first sample at its checkpoint.

| Build | Checkpoint | Private | HeapInuse | HeapIdle | HeapReleased |
| --- | --- | ---: | ---: | ---: | ---: |
| Baseline | Release | 0.418779 | 0.226124 | 0.280961 | 0.149881 |
| Baseline | Two minutes | 0.411849 | 0.226214 | 0.280871 | 0.149881 |
| Baseline | Five minutes | 0.310026 | 0.225944 | 0.281174 | 0.258474 |
| Candidate | Release | 0.077877 | 0.016622 | 0.482107 | 0.481903 |
| Candidate | Two minutes | 0.077951 | 0.016671 | 0.482058 | 0.481870 |
| Candidate | Five minutes | 0.077992 | 0.016597 | 0.482132 | 0.481788 |

Peak private memory was 0.561467 GB on baseline and 0.554541 GB on candidate. Five-minute private memory fell by 0.232034 GB, about 75 percent of baseline in this fixture. The candidate's single `FreeOSMemory` call took 42.5873 milliseconds of wall time. This measures the calling worker's duration; it is not a rendered UI latency measurement.

The candidate released 27 chats. It held chats 0, 1 and 2 because their turns were active, with reason `turn_or_configuration` for each. It held no finished chat and no legacy-layout chat. Baseline retained all thirty histories. The largest saved files were 95,155,391 bytes on baseline and 95,155,392 bytes on candidate; their source-workspace path labels account for the one-byte difference.

The actual previous-reader check passed in 0.142 seconds and the candidate-reader check passed in 0.188 seconds. These rechecked both the file with the added layout block and the file re-saved by the previous build. The memory scenarios passed in 319.95 and 319.59 seconds. Evidence is `%TEMP%/engine-idle-return-e587df3e`, including `summary.json`, `baseline-format.log`, `candidate-format.log` and both memory directories. The directory's historical name does not identify its source revision. Its overlay SHA256 is `966E8202C2394305F8542B91D01D9959578DD6C60C8C847195448F31D17F52A7`.

These figures come from the Go history/capture harness. It runs no WebView or provider protocol and uses no customer content. They demonstrate reclamation and OS memory return for the invented corpus; they do not predict a fixed saving for a live desktop workload.

## Desktop receiving and handoff limits

Review-fix gate 7994 passed on source `7aabbbccad51f958dcb8347f94f46af48799ebca`. The selected ownership, retired-tool and layout tests passed with the race detector in 1.451 seconds. Four desktop tests passed in 0.371 seconds, covering released title queries, applet-context titles, continuation capture and replay batching. The title regression proves that a released chat remains released after both title and earlier-person queries. The lease test acquires an additional lease while both application locks are held, proving that the already-leased path does not acquire either lock. The log is `%TEMP%/engine-idle-return-e587df3e/review-fixes.log`.

These selected desktop checks do not constitute a full desktop gate. The combined desktop candidate must be built and tested before installation. No push or install is part of this handoff.

The secondary memory-return change has passed the repeat pair above. Source gate 7997 passed on `775b1baf` in 12.021 seconds with `DINAH_FORBIDDEN_TERMS` set and no SKIP. The commit and patch scan examined ten records with zero hits. Its log is `%TEMP%/engine-idle-final-guard.log`; the scan receipt is in the gate output. This later record update changes no implementation. A released applet-context title is read from disk on each title lookup without restoring residency; this can add list latency for a large saved file. The idle CPU profile follows the release work and uses a separately queued hidden invented-data instance.
