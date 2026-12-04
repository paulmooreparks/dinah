# Restore phase diagnostics

The loading investigation needs to distinguish a saved-history read from a draw, event catch-up, provider open or option refresh without changing the affected window. The original design began at integration commit `6471c5fd2937d3904049d26ab4ec5acf3a06d3f8`. This diagnostics-only update applies that implementation to installed repair `5911ce0e4f5b24d4875a4e946424b6fa20e5d95b`. Front End owns the frontend restore instrumentation, diagnostic producer and schema/tests in this branch. Engine retains native reopen, and Relay retains steering. The frozen repair branches are unchanged.

## Contract

The existing `dinah.diagnostics/snapshot@1` action gains an optional `chatId` filter of 1 to 256 characters. It filters only restore progress; the existing process counters and timing capture remain unchanged. The page snapshot includes `restoreProgress` even when the conversation module is unavailable. An empty measured result means that no retained restore is active for that filter. It does not prove that a provider or window is ready.

The page retains at most 256 active restore records, with no DOM references, promises, errors, conversation text, prompts or provider options. The exported chat identifier uses the existing process-salted diagnostic hash. A filtered request therefore identifies its one requested chat without revealing a raw identity in the result. The whole diagnostic response is capped at 1 MiB, and the schema rejects unlisted fields and phases.

Each row contains an attempt ID, attempt count, phase, phase-entry UTC timestamp and monotonic phase-entry time. The attempt ID combines a random page-lifetime nonce and a monotonically increasing safe integer. It changes for every admitted attempt, including replacement of the session record. The attempt count belongs to the retained in-memory chat record and saturates at the maximum safe integer. Replacing an active record carries its current count forward; replacing an already retired record may restart the count. Attempt identity, rather than the count, controls ownership.

The phase vocabulary covers metadata read, display read, draw, catch-up, `OpenSessionAt`, `ReopenSessionWith`, event draining and option refresh. A phase is entered immediately before the corresponding await. Repeated reads of diagnostics return the same entry timestamp while that await remains unresolved. Joining an existing restore does not create an attempt. Legacy saved restores report the awaits they own; a separate background reconnect started after their completion is outside that completed restore attempt.

Completion and error remove the active row only when the finishing token still owns it. An older attempt cannot advance or remove a replacement attempt. Capacity or identity-limit omissions increment a cumulative, saturating `omittedAttempts` counter and make `truncated` sticky for the page lifetime. They never stop restoration or evict an older active record. Attempt-number exhaustion omits subsequent diagnostic records rather than reusing an ID. If a page nonce cannot be generated, restore progress reports unavailable and restoration continues normally.

## Verification boundary

Tests must hold each relevant await unresolved, read its phase through the page diagnostic request, and prove that the read neither releases the await nor changes its timestamp or attempt count. Completion, failure, joined requests, stale replacement attempts, capacity and privacy rejection need separate checks. Backend tests must exercise the registered applet action, its raw-page validation and salted output. Existing diagnostic capture ownership, busy/unavailable behavior and rate limits remain covered.

No debugger attaches to the installed application. No script is injected into the person's windows, no affected chat is opened or reconnected, and no installation or restart occurs. This feature will describe future instrumented restores after a separately approved release; it cannot retrospectively recover the awaited phase of an already running uninstrumented attempt.

## Results

The lifecycle and model-reopen unit suites passed all 16 tests. They hold each Foundation await, distinguish joined and subsequent attempts, exercise model reopen, and cover failed awaits, synchronous legacy failure, obsolete attempt completion and the 257th concurrent attempt. The registry retains 256 rows and reports the omitted attempt while allowing all restores to complete.

The isolated Edge test `frontend/e2e/restore-diagnostics.js` passed 25 assertions through the existing `page:ask` diagnostic handler with no page errors. It held metadata, display read, draw, catch-up, provider open, event drain, the second metadata read and option refresh in sequence. Two snapshots at each held await returned the same attempt and entry time without calling the next operation. Explicit fixture release alone advanced restoration. Completion removed the row. The initial test run stopped because its output directory was absent; the runner now creates that directory before launching the browser, and the complete run passed.

All six Go diagnostic tests passed, including the registered snapshot action with the browser-captured provider-open response. The action exports the salted identifier while preserving the held phase. Its contract tests cover invalid filters, unlisted fields/phases, identifier length, invalid count, timestamp and monotonic time, and the 257-row response. A rejection test exposed that the schema validator does not enforce the date-time format annotation, so the bridge now parses every phase-entry timestamp with RFC3339Nano before exporting it. Existing cancellation, busy/unavailable, page-size and rate-limit tests remain intact. The existing browser diagnostic capture suite also passed, including the real synthetic main-thread stall and observer cleanup.

The retained browser example is `cmd/dinah-desktop/testdata/diagnostics-restore-page.json` (1,152 bytes). It contains invented identities and numeric telemetry only. Additional raw phase snapshots and the existing capture output are retained outside the repository at `<temp>/dinah-restore-diagnostics-20261203`. The test adapter uses no real provider session.

The tracked-file private-term guard and both source literal guards passed with the configured private term list and no skips. The diff whitespace check passed.

The original saved-view hang remains unresolved. These diagnostics supply the missing observation for a future approved instrumented run. They do not identify which await is held in an older installed window. Integration and release acceptance remain with the lead and the person.
