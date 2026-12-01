# Startup readiness verification

The source checkpoint is `7fad73a7` on `frontend/startup-ready-master`, based on master `dd9937d9`. The worktree is `C:/Users/paul/source/repos/dinah-startup-ready-master`.

The candidate bounds the startup cover to saved visible-chat display work, excludes agent reconnects and document previews, and adds the owner-side `StartupChatWork` query. The query contract and active startup work limit are in [the design note](../design/json-startup-lazy-restore.md).

The hidden-wake checks pass bus reconnect, queued restart and interrupted-turn restart without exposing the chat. Queued and interrupted chats may prepare their pages early; quiet hidden chats stay deferred. The provider-menu audit has two narrowly filtered cases that reproduce identically on master, recorded in [the backlog](../backlog/reconnect-provider-command-audit.md).

The strengthened traffic case exposed a visible partial-history interval. Checkpoint `7fad73a7` keeps that transcript hidden with the normal loading state until its saved snapshot is ready. Its regression holds the snapshot read and requires the first transcript frame to include the earlier history and all received messages together. This checkpoint still requires verification.

The complete gate on `1d6e8867` is collecting all eight browser shares and the full Go suite under `%TEMP%/fe-startup-ready-final-1d6e8867`. Its startup preflight passed five suites and failed the earlier-history assertion. A fresh complete gate on `7fad73a7` is queued under `%TEMP%/fe-startup-ready-complete-7fad73a7`. Neither gate establishes clearance until its results have been collected.

The earlier renderer measurement was 0.389267456 GB eager versus 0.140931072 GB lazy after two idle minutes, with thirty invented chats and pictures. That measurement predates the startup fixes and is historical evidence. A populated native rendering check remains outstanding; the blank hidden WebView is excluded from evidence. The earlier handoff record must be updated after the new gates finish.

The superseded gate on 1d6e8867 was stopped at 14:05:31 SGT on 1 December through its owned wrapper. All forty captured processes exited. Browser shares 3, 4 and 5 passed (44, 50 and 52 suites); the remaining shares and the full Go gate were incomplete. Gate 8015 on 7fad73a7 remains queued behind another owner. The stopped gate provides no clearance for the new source.

Gate 8015 subsequently acquired the lease and completed at 14:26:53 SGT. Its queue log stopped at admission because child output bypassed PowerShell redirection; the completion records and phase logs establish that the run executed. Startup preflight and browser share 1 failed while waiting for the held saved-history read to begin. Shares 2 through 8 passed. The full Go gate failed only the OrgChart CPU budget at 37.11 ms against 35 ms. These results are under `%TEMP%/fe-startup-ready-complete-7fad73a7`.

Source inspection found that mounting the retained live-message model sets `retainedHistory`, causing `restoreChat` to return before reading the earlier saved copy. The correction bypasses that shortcut while `startupHistoryNeeded` is true and keeps the existing loading state until the saved transcript is drawn. The held-read and first-frame regression remains unchanged. The correction has not been built or tested during the restart hold; the next complete gate must use the new source commit.

The next source checkpoint also holds presentation through live-journal catch-up. Its regression keeps an unfinished response outside the saved snapshot, holds the snapshot read and journal read separately, and requires no visible transcript during either hold. The first visible frame must include the snapshot and unfinished response once in order. No builds or tests have run for this correction during the restart hold.

Startup live catch-up now has a ten-second safety limit. If its journal read remains pending, the saved rows are revealed and the original catch-up continues behind them. The limit logs a constant message without content. The regression includes a second fresh instance whose journal promise is never released and requires visible saved history within the bounded wait. This source remains untested during the restart hold.
