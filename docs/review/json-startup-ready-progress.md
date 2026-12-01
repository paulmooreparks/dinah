# Startup readiness verification

The final production-source checkpoint is `92ab877a`. Browser assertion corrections are `4803c044` and `89dfd6cb`; their product code is unchanged. The implementation is merged at `4bc64e91` on top of idle-history release `dd9937d9`.

The complete evidence, set-aside timing result and remaining renderer/native limits are recorded in [the handoff](json-startup-lazy-restore-handoff.md). The full gate completed at 15:54:13 SGT on 1 December 2026 under `%TEMP%/fe-startup-ready-complete-92ab877a`. The two corrected scripts passed at 15:54:34 under `%TEMP%/fe-startup-precheck-4803c044`.

Earlier queue-only log timestamps were incorrectly treated as process exit timestamps. Child output bypassed PowerShell redirection, while the gate continued writing its phase logs and completion records. Gate harnesses now write admission records and durable phase start/end records. The shared wrapper's stream-forwarding repair is separate work.
