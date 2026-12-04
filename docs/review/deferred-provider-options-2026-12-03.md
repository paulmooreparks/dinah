# Deferred provider options work record

The backend repair is on `relay/deferred-provider-options-20261203` in `<repos>/dinah-relay-deferred-options-20261203`, based on `00a979667b67ee5a82e1d486052de58de885059c`. The contract is recorded in `docs/design/deferred-provider-options.md`.

Codex declares idle configuration through an owned adapter interface. Ordinary choices made while busy are held by option ID. The host applies them after the prompt returns and before selecting or starting queued work. Selecting the active value cancels a held choice. Active options remain unchanged until the provider confirms application. Pending choices belong to one runtime, attachment and connection and are discarded on close, provider stop or replacement. They are not persisted for an application restart.

The desktop bridge adds `SessionOptionState` for atomic versioned active/pending reads and `SessionPendingOptions` for pending-only reads. Options events always include a pending map. Frontend implementation belongs to its existing owner; this branch changes no frontend files. Native setting writes join the attachment drain count, and the start and completion boundaries share the configuration mutex with setters.

The full `internal/sessionhost` and `internal/codexagent` suites passed through the shared test lock after the ordering, catalog revalidation and lifetime tests were added. The tagged desktop focused checks also passed, including the Codex adapter bridge test. The final focused run passed after the combined getter and event snapshot refactor. `git diff --check` passed.

The verification commands were `scripts/with-test-lock.ps1 go test ./internal/sessionhost ./internal/codexagent -count=1` and `scripts/with-test-lock.ps1 go test '-tags=desktop,production' ./internal/sessionhost ./cmd/dinah-desktop -run 'Test(PendingOptions|Options|Recorded|ModelChoice|SessionOptions|StateEpoch)' -count=1`.

One initial wrapper command incorrectly passed a comma-bearing PowerShell argument as an array and did not start the test process. Quoting `-tags=desktop,production` fixed the invocation. One new desktop fixture initially assigned a pointer to the runtime value; the compile failure was corrected before the passing bridge run.

Browser regression and actual hidden Codex receiving remain required on the composed frontend/backend candidate. No browser acceptance, installation, application reset or restart is claimed. Integration and review belong to the lead, and the backend owner retains the patch until accepted.

## Page bridge classification correction

Independent review found that `SessionOptionState` and `SessionPendingOptions` were missing from the page-method inventory, so the new getters were not exposed to the page. A separate followup classifies both as queries beside `SessionOptions`. The followup leaves the trust-method entries untouched for composition with their separate removal.

`scripts/with-test-lock.ps1 go test '-tags=desktop,production' ./cmd/dinah-desktop -run '^(TestEveryPageMethodIsListed|TestPendingOptionsBridgeUsesCodexIdleAdapter)$' -count=1` passes after the correction. `git diff --check` also passes. Frontend receiving must preserve an apply-time options error as a one-shot visible error even when the trailing authoritative snapshot has no error field.
