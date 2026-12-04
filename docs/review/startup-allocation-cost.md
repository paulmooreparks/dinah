# Startup allocation receiving

Replay completion now compares normalized row streams without constructing normalized transcript copies. The capture computes the comparison once while it holds the history lock and passes that result directly into completion. Independent callers of History.FinishReplayLocked still perform their own comparison. The stream preserves Unicode whitespace, byte distinctions in malformed UTF-8, UTF-8 sequences split across agent rows, adjacent-message joining, ordered compaction and first-mismatch diagnostics.

Applet-context redaction and hook-marker stripping skip regexp replacement when their literal prefixes are absent. The guards preserve the order of composed marker removal and redaction. Existing token recognition, split-token filtering and composite-marker fallback remain unchanged. The native item decoder no longer decodes aggregatedOutput into an unused field before the result-content decoder reads it.

## Measurements

An invented in-process app-server fixture loads 5,000 delivery/tool/agent groups, with 8,259 bytes of tool output per group and an invented valid applet token in each tool result. It traverses the native adapter, SnapshotToolCalls recording, redaction, replay numbering, reconciliation and saved-transcript writing. Identical fixtures on the parent and candidate allocated 3,002,882,832 and 1,788,905,888 bytes by runtime.TotalAlloc, a 40.4% reduction. Elapsed time was 7.28 and 7.35 seconds on the shared machine; this result does not establish a CPU improvement.

Raw allocation profiles use a 64 KiB sampling rate and a pre-load baseline. Their totals were 2,874.87 MiB before and 1,722.64 MiB after. The fake server's response encoding is included in those totals and separately identified under codexAllocationReply, about 242 MiB. That fixture-side cost is excluded when attributing application work. Profile cumulative rows overlap and must not be added together.

| Allocation path, cumulative MiB | Before | After | Interpretation |
| --- | ---: | ---: | --- |
| Regexp replacement | 757.28 | 235.69 | Prefix guards remove benign copies; actual token replacement remains necessary. |
| Replay reconciliation normalization | 588.98 | No sampled allocation | Matched comparisons also pass a zero-allocation regression. |
| Snapshot tool recording | 615.28 | 96.91 | Remaining prefix clones and row assembly are bounded to the existing 16 KiB per-tool limit. |
| VisibleTextStream.Apply | 246.67 | No sampled allocation | Its earlier cost was filtering already-redacted text; its safeguards are retained. |
| JSON unmarshal | 502.27 | 458.22 | Native result, adapter fields, raw update envelopes and recorded content remain distinct representations. The unused output decode was removed. |
| Native-to-ACP update encoding | 97.79 | Approximately 98 | The adapter constructs a new envelope from native fields. These are not existing identical message bytes. |
| Replay numbering | 191.61 | 194.69 | The numbered event log and caller-buffer isolation remain unchanged. |
| ACP framing/read | 121.91 | 121.91 | The complete native response and transport copies belong to the separately planned streaming ingress. |

The full ranking, line listings, raw before/after profiles, fixture source and invocation scripts are retained in the receiving artifacts. The fixture has no composite hook markers or context headings. The post-change Apply listing has no sampled allocation. Remaining whole response decoding, raw envelope copies and persistence are visible separately from the removed normalized history copies. Further changes to their ownership or framing require the streaming-ingress contract rather than dropping event-log entries or weakening copy isolation.

## Verification

Local build and vet passed. Focused replay, delivery, snapshot, redaction and marker tests passed with the race detector. The comparison was checked against the prior normalization algorithm over 3,000 deterministic mixed-role cases and explicit Unicode, malformed and split UTF-8, empty and compacted histories. Existing public tool-result, file-diff and omitted-image tests passed. The private profile guard passed without a skip. The paired profiles use invented data and do not claim attribution of the entire real startup allocation total. A combined hidden run and an installed Diagnostics capture remain separate receiving steps.

## Replay comparison CPU receiving

A paired 6,000-row fixture confirmed that the initial stream spent CPU on per-byte UTF-8 handling even when saved and replayed row text matched. The old completion's two normalization passes took 88.51 ms per load; the initial stream took 190.00 ms. The stream's CPU profile attributed 94.22% of samples cumulatively to replayNormalizedBytes.next, including 29.33% flat in utf8.FullRune.

Single-row groups now use exact text equality before normalization. The fallback compares ASCII word bytes together using an ASCII-space table, and only bytes at or above utf8.RuneSelf enter the Unicode path. Whitespace differences, joined rows and malformed or split UTF-8 still use the same normalized comparison contract.

In the final CPU pair, the old completion took 79.99 ms for exact text and 81.87 ms for differing ASCII whitespace. The fixed stream took 0.937 ms and 29.06 ms respectively. A separate three-sample run without CPU profiling reported median 0.956 ms and 28.14 ms. Exact and normalized-fallback zero-allocation regressions passed, along with the 3,000-case reference comparison and focused replay/delivery/snapshot tests under the race detector. The differential corpus includes U+00A0, U+3000, all ASCII whitespace and agent text that forms a UTF-8 sequence across row boundaries.

BenchmarkReplayCompletionCPU retains the paired 2,000-group fixture with 4,096 bytes of tool text per group. The CPU profiles and command scripts are retained in the receiving artifacts. These figures isolate reconciliation; combined hidden load timing remains a separate check.
