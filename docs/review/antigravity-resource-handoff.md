# Antigravity resource handoff candidate

The candidate derives from migration-free bfdd7ba604e88f472173a2b054c876bdef3659c7. Its implementation contract is in `docs/design/antigravity-resource-handoff.md`. The provider registry enables the shared resource strategy only for Antigravity. The desktop turn host uses its typed continuation blocks; other providers retain the existing formatter.

The candidate creates operation-owned immutable Markdown files in the configured state folder's history-exports directory. A deterministic brief fits within 16 KiB encoded and requires no judge. Switch, retry, saved-history recovery, automatic compaction and legacy pending conversion use the same Go renderer. Delivered headings retain their saved speaker and an ISO 8601 timestamp with UTC offset. The existing manual Save action is unchanged.

Ownership receipts use the existing recoverable state-file writer beneath a cross-process operation lock. The child stores the immutable resource identity before transfer. Failed allocation and source-revision changes preserve the source and remove prepared exports. Durable children retain exports through prompt failure and restart. Tombstones remove their owned exports, while later export reconciliation retires interrupted preparations. Manual exports remain outside reclamation.

## Verification

Fourteen resource tests cover the exact encoded boundary and one byte over it, escaping and Unicode, large individual turns, newest-first turn selection, deterministic Markdown, a complete history field larger than 32 MiB, URI encoding, integrity changes, unowned paths, ownership reconciliation, erasure, source preservation, switch, recovery, compaction, retry, legacy conversion and typed prompt consumption. The existing transcript serialization differential corpus includes the new resource field. The session-host and provider suites and focused continuation races run against invented temporary state only.

Build and vet passed across all packages. The complete session-host, provider and profile suites passed; the private forbidden-term test skipped because its list was unavailable under the profile-access hold. Focused resource, continuation, recovery and transcript serialization race tests passed. No real profile or history database is read, no migration is added, and nothing is installed or restarted. Private-list scanning remains an independent receiving requirement.

## Required independent receiving

The existing ACP fs/read_text_file policy denies the state root, including the export directory. The candidate deliberately retains that policy. A passing protected-state regression establishes that no read exception was added.

Independent receiving must start an actual Antigravity destination using a large invented history whose early and late decisions cannot both be answered from the compact brief. It must identify the native read route, prove the linked outside-workspace file was read and obtain both decisions correctly. A stubbed read, resource-link acceptance or a beginning-only read cannot pass. A path refusal or a new kind of approval stops receiving before any policy change or relocation.

Receiving must also exercise Try Again, Continue from Saved History, automatic compaction, restart, erasure and an ordinary provider that retains its existing strategy. Timing evidence should separate local preparation, session startup, prompt submission and provider processing where observable. The baseline still materializes JSON history and copies parent history; no bounded process-memory or provider-latency claim is made.
