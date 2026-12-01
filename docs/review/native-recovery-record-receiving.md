# Native recovery record receiving

The receiving source is aa64fb52 on quality/settings-persistence-design. Native prompt recovery uses bounded physical-session and stable-recipient records outside settings.json. Each path has an independent owner, with holder and waiter references retained until the last release. The 256-entry registry waits with the prompt context when full and retains no idle entries. Native paths exclusively use the new file-scoped statefile API. Other statefile callers are unchanged.

Local build and vet of ./..., the measurement overlays and internal/profile passed before queue admission. Run 8064 passed desktop receiving race tests in 16.367 seconds and admission race tests in 1.134 seconds, then completed both matched measurements. Its failures.json is empty; the wrapper exited zero after joining its process tree. The pre-existing successful-link manifest warning remains present.

The receiving tests prove that a failed durable pre-write makes zero fake-provider calls through the real turn path; cancellation after a successful hook also prevents ordinary and owned dispatch. They cover panic/admission cleanup, capacity waiting and cancellation, newer recovery owners surviving stale completion or release, deletion racing late completion, and restart from erasing removing both record kinds. Existing import regressions remain covered. The records stay machine-local and do not enter workspace export.

## Matched lock measurement

The two precompiled test binaries used the same invented fixture and measurement helper, with 20 conversations open and five fake providers working. The baseline is e97d5041; the after composition is aa64fb52. External Go overlays instrument only application-lock acquisition/release and add the measurement fixture. They do not change committed product files. Each process warms up five turns, creates an approximately 15 KiB settings file, then captures ten seconds at mutex fraction 100 and block rate 10,000,000 ns. No forced collection is used.

| Measurement | Before | After |
| --- | ---: | ---: |
| Settings bytes | 15,360 | 15,349 |
| Measured completed prompts | 170 | 435 |
| Main-lock hold per prompt, before hook | 30.2707 ms | 0.00243 ms |
| Main-lock hold per prompt, after hook | 25.9187 ms | 0.00345 ms |
| Main-lock hold per prompt, both hooks | 56.1894 ms | 0.00588 ms |
| Unrelated caller mean wait | 28.0083 ms | Below direct timer resolution |
| Unrelated caller p95 wait | 97.059 ms | Below direct timer resolution |
| Sampled unrelated mutex-lock block delay | 8.93505 s | 0.01000 s |
| Whole-process sampled mutex delay | 83.7479 s | 2.06227 s |
| Prompt latency mean | 264.090 ms | 96.722 ms |
| Prompt latency p95 | 332.220 ms | 121.556 ms |

The baseline mutex-holder stacks identify updateSettings called by beforeNativePrompt and afterNativePrompt, with sampled delays of 32.7978 and 49.0448 seconds. The unrelated caller is nativeUnrelatedProbe in the block profile. Mutex profiles attribute contention to unlock stacks, while block profiles identify the waiter. The after block sample is at the configured sampling interval; direct measurements returning zero do not establish literally zero contention. The after registry owner still appears in a smaller contention sample and is not claimed contention-free.

The headline result is removal of disk work from the main application lock. Prompt latency shows no regression in this fixture, but it still includes durable record I/O. The fixed-duration windows perform different numbers of prompts, so aggregate profile totals are observations of the working system rather than equal-operation microbenchmarks. Direct counters span the final completing five-worker round, about 10.073 seconds; the profile windows span about 10.006 seconds. The settings files differ by eleven bytes because legacy prompt flags remain on the baseline. This result does not estimate the larger settings file or Paul's live instance.

Artifacts remain under %TEMP%/quality-native-lock-pair/: paired-run.ps1, receiving.log, admission.log, before-paired.log, after-paired.log, before-report.json, after-report.json and failures.json. The measurement source and overlays are retained there for reproduction. Earlier unqueued samples were inconclusive and are superseded by this sequential shared-lease pair. This handoff requests source review and receiving acceptance; it claims no installation, hosted clearance or live-data measurement. Step 1b remains unimplemented.

## Canonical Diagnostics ancestry

The recovery commits were replayed without conflicts onto the accepted Diagnostics head e84a11f6. The range comparison maps fb5ef9c8 to 6ea63bca, dd1d02a7 to d722a0d7, c47a135b to 0424c75d, and 311bd09b to 76814b26, each with an identical patch. The duplicate provider, capture, capture-record and allocation-test commits are absent from the new range because the canonical base already contains them. A direct comparison of cmd/ and internal/ against 311bd09b is empty. Authorship and co-author trailers are preserved. Engine's final session-host source review found no blocking issue.

No additional queue run is required for this unchanged code. The appended step-1b requirement explicitly removes each legacy settings entry only after verifying its new record under the record lease.
