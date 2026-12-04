# Restore diagnostics update proposal

This candidate adds the reviewed restore-phase diagnostics to installed repair `5911ce0e4f5b24d4875a4e946424b6fa20e5d95b`. It applies only diagnostic source `ea66f6e5a0b460d9c7a84e65feb4308bf6a30798`, previously reviewed as composition `a76020c9`, plus this proposal and the updated base description. The saved-draw test correction, receiving-harness changes and unrelated follow-ups are excluded. The installed final-tail correction is unchanged.

The existing read-only snapshot action gains bounded per-chat restore progress. A filtered request can identify whether a newly instrumented restore is awaiting metadata, display storage, drawing, catch-up, provider open or option refresh. The output contains phase, phase-entry times and attempt identity/count. It exports salted chat identifiers and retains no conversation text, prompts, options or error strings. The registry holds at most 256 active attempts and reports omissions; the whole response is limited to 1 MiB. The full contract is in [restore-phase-diagnostics-2026-12-03.md](restore-phase-diagnostics-2026-12-03.md).

## Approval scope and observability

This proposal requests approval for a diagnostics-only update and an orderly application restart at a time chosen by the person. Preparing and testing the candidate does not authorize either action. No affected window or live profile is manipulated during preparation.

An approved restart loads the instrumented frontend. Normal workspace restoration can then create new tracked attempts for windows the application ordinarily restores. A chat that remains closed produces no attempt until the person later opens it through normal use. The diagnostic snapshot reads the currently tracked phase without opening, reconnecting or advancing the chat. No agent needs to manipulate an affected window to collect that snapshot.

The update cannot recover the awaited phase or entry time of an already running uninstrumented attempt. Installing files without loading the new frontend does not instrument those old promises. A fresh normal restoration would be a new attempt, not recovery of the old one. If restart is not approved, this limitation remains. The proposal does not request a forced reload, close, reopen or reconnect of an affected chat.

An empty measured result means only that no retained instrumented restore matches the filter. It does not prove that the provider is connected or exclude a different loading path. Legacy background reconnects after saved-display completion are outside the completed restore attempt. Unavailable or truncated progress must be interpreted using the explicit availability and omission fields.

## Candidate gates

The focused gates cover unresolved awaits through the page diagnostic request, registered applet schema/privacy validation of the captured held-await response, lifecycle attempt ownership and cleanup, and compatibility with the installed final-tail and stale-projection protections. The approved source contract is unchanged. Browser tests use invented data and isolated hosts; no affected chat is opened or reconnected.

All 16 lifecycle/model-reopen unit tests pass. The held-await browser test passes 25 assertions across metadata, display read, detached draw, catch-up, provider open, event drain, second metadata read and option refresh, including repeated reads that neither advance the await nor change its phase-entry time. All six registered Go diagnostic tests and the incomplete-projection checkpoint test pass. The registered snapshot handler validates a browser-captured held-provider-open response, hashes its chat identity and preserves its phase and attempt fields. These checks cover the page and registered backend boundaries; they do not claim a diagnostic read from either affected installed window.

The existing diagnostic capture browser suite passes, including capture ownership, bounds, observer cleanup and the synthetic main-thread stall. The installed final-tail regression passes with diagnostics present. All five cases in an external copy of the supplementary final-tail suite pass, covering held reads, detached drawing, burst coalescing and scrollback preservation without adding that unrelated test supplement to this candidate. The delayed/incomplete-projection painted regression passes as well. Every browser run reports zero page errors.

Build receipts, test output and scope inventory are retained at `<temp>/dinah-restore-diagnostics-update-20261203`. The exact frozen source pin and production executable hashes accompany the handoff. Integration and release acceptance remain separate from preparation, and a new installation requires approval.
