# JSON startup lazy restore

The implementation is merged at `4bc64e91`, based on idle-history release `dd9937d9`. Its final production-source checkpoint is `92ab877a`; `4803c044` and `89dfd6cb` correct only browser assertions. This record changes documentation only. Installation and hosted verification remain separate from the local evidence below.

## Behavior

Quiet covered chat pages remain unbuilt until exposure. Startup work uses the restored-open IDs from Dinah's saved layout after `dinahUIState.ready`, without consulting PUDL's unsettled window state. The owning package answers `StartupChatWork` for queued and interrupted chats without loading transcripts or exposing content or paths. The store port must preserve this query and its page-method registration.

The startup cover waits for visible saved chat display, never agent reconnect or document previews. A chat without a saved copy shows its normal reopening state. The whole cover wait has a ten-second upper limit. Visible pictures decode within that limit; offscreen pictures stay lazy and rejected decodes settle normally. Current picture sizing is preserved.

When a covered chat receives traffic, its title, attention and notifications update without constructing its page. Bus wake and queued or interrupted restart work reconnect without exposure. Active chats may prepare zero or one page early; quiet hidden chats remain deferred.

Exposure holds the transcript behind its loading state until the saved copy and live journal catch-up are drawn. The first visible frame includes earlier history and unfinished live traffic once, in order. If journal catch-up stays pending for ten seconds, the saved rows appear and catch-up continues behind them. This failure path logs the constant `Startup chat catch-up wait expired` through the native UI log. Late appended live rows are possible only after that safety limit.

## Local verification

A fresh clean clone of `92ab877a`, with independent dependency `44412958`, ran the startup preflight, all eight browser shares and `go test ./... -count=1 -timeout=15m`. The run finished at 15:54:13 SGT on 1 December 2026. Logs and per-phase completion records are under `%TEMP%/fe-startup-ready-complete-92ab877a`.

The browser run found two test faults. Consecutive user deliveries are grouped into one row, so occurrence and order checks now use transcript text. Queued and interrupted chats may remain unbuilt, so their page count accepts zero or one while retaining wake and answer checks. A fresh clean clone of `89dfd6cb` reran both changed scripts, `startup-hidden-wake` and `startup-unbuilt-traffic`, successfully at 15:54:34. Logs are under `%TEMP%/fe-startup-precheck-4803c044`; that folder name predates the second test correction. Product code is unchanged from the full gate.

The full Go gate's only failure was the set-aside CPU-timing family `TestPageQueryCostBudgets`: BusGroupMessages measured 8.300781 ms against 8 ms. These timing budgets require replacement with work counts. Two reconnect provider-menu audits also remain narrowly flagged as existing master defects, with evidence in [the backlog](../backlog/reconnect-provider-command-audit.md).

## Renderer evidence and limits

The earlier compiled headless pair used thirty invented chats, each with four hundred text messages and two pictures, after two idle minutes. Eager `3de74de5` used 0.389267456 GB of renderer private memory; lazy `ca897e32` used 0.140931072 GB. Eager built thirty controllers and 12,000 rows; lazy built one controller and four hundred rows, with twenty-nine pages still unbuilt. Complete text, picture and named-reference parity matched after the documented visible-image loading policy and unmeasured height estimates were normalized. Captures are under `%TEMP%/fe-json-scroll-final-655f2b86` and `%TEMP%/fe-json-headless-final-612a60ae`.

Those figures are historical evidence from before the readiness corrections, not a measurement of `92ab877a`. A fresh pair is prepared but has not run. Populated native WebView rendering and memory evidence remain outstanding. Blank hidden native pages are excluded from all evidence; the required test mode is recorded in [the backlog](../backlog/populated-hidden-native-test-mode.md).

A counter-only live sample contained thirty-eight windows, 140,805 elements, 8,794 transcript rows and 3,347 tool rows. Quiet covered chats contribute no initial page controllers, transcript rows or page render jobs under this implementation. Exposed chats, active startup work and other applet kinds still consume memory. The sample does not identify how many chats were exposed, so the fixture saving cannot be extrapolated into a GB estimate for that instance.
