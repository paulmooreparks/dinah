# Parity Regressions Handoff, 3 December 2026

The Software Director wrote this for the Dinah Team Lead at about 12:10 on 3 December 2026. Paul has asked the Dinah Team Lead to take over the fixes, because his Claude budget is running low and the lead runs on Codex.

## Paul's Order

Paul's words are: "I don't expect it to be dropped in unchanged. I just expect feature parity, at least. I'm open to enhancements, but not regressions." He also asked why the team rebuilt the chat display from memory instead of starting from how it worked before and adding on top. That is now the method for this work.

The parity reference is 98316c3a ("Merge branch 'frontend/closed-chat-model'"), the last build Paul used before the reset. It is the base of the foundation line, 204 commits behind 6e41ef76. Every behaviour Paul could see in 98316c3a must work in the next install, or work better.

## Where Things Stand

Paul is running 0f3dc337, the full display repair installed at 11:45. Its source is clean in `<repos>/dinah-release-review-display-landing1-20261203` on branch `release/display-landing1-installable-20261203`.

I made a working copy for the fixes at `<repos>/dinah-director-parity-20261203` on branch `fix/director-parity-20261203`, starting at 0f3dc337. It has no code changes yet; this file is the only addition. Use it or start your own branch from 0f3dc337.

Paul's stop from 10:44 still holds for all unrelated work. These regressions are in scope under it. Only hidden, tagged builds may run, and nothing is installed until it has passed review and the Software Director (or Paul) approves it. Restart to Update is Paul's click.

## The Regressions

Paul reported eight regressions on 0f3dc337 between 11:47 and 12:05 (Table 1). Fix them in the order shown; the first two stop him working.

**Table 1** *Regressions Paul Reported on 0f3dc337*

| Order | Regression | What is known |
|---|---|---|
| 1 | The Mode, Model and Effort buttons are gone from every chat's composer; only Provider, Add and Skills show | Affects working and idle chats alike, handed off or not, after the restart. Details below. |
| 2 | Messages to closed chats do not wake them | Group posts naming the Dinah Team Lead as action recipient woke nobody while it was closed. Send receipts did not say whom they woke. `dinah.team/assign@1` did open the lead. Details below. |
| 3 | A steer shows no sign of being accepted | The pre-reset build showed whether a steer was accepted, queued or refused. |
| 4 | Restart to Update closed Dinah and did not relaunch it | `~/.dinah/logs/dinah.log` shows `serviceUpdateWatchCompleted` at 11:46:37 and the next `mainEntered` at 11:46:53, which was Paul starting it by hand. No relaunch was attempted and nothing was logged about one. |
| 5 | After that manual start the main window opened tiny | It should open at its saved size, or maximized if it was maximized. Paul had to maximize it by hand. |
| 6 | A brief flicker at the top of a working chat's message list | Too quick for a screenshot. Paul's screenshot of a working chat shows an empty bordered box at the top of the list, above the "1 team message; open the team chat" link. Suspects: rows trimmed from the top by the retention bound while new rows arrive, the older-page loader or its placeholder toggling, or the live duration label re-rendering every second. The fix must keep the no-movement rule. |
| 7 | The restart left two group chats called "Software Director's team" | The stale one held only the sessions from before the Software Director's handoff, all shown as closed. Paul deleted it by hand. A handed-over chat should keep its group and leave no stale copy. |
| 8 | `dinah.chat/ask@2` from the Software Director failed at once | The error was "this chat is not on the bus, so it cannot ask another chat", although bus send from the same chat worked. The Software Director chat had been handed off to a new session at 11:47. |

*Note.* Items 4, 5, 7 and 8 are not chat display strictly, but Paul said no regressions, so they are in scope.

## Findings So Far on the Missing Buttons

These findings come from reading the code of 0f3dc337 and 98316c3a. I did not reproduce the fault before Paul moved the work to you.

- The buttons still exist. In `cmd/dinah-desktop/frontend/chat-applet.js`, `modeCommand`, `modelCommand` and the effort command set `hidden` when `barOptions()` has no option of their category.
- `barOptions()` returns `s.options` only when `s.info.open` is true, and an empty list otherwise.
- `s.options` is filled only by the `agent:options` event and by the reread in the `onResync` handler, which calls `App.SessionOptions(id)` for each chat whose `info.open` is true. This front-end code is the same in 98316c3a.
- On the Go side, `EmitOptions` in `internal/sessionhost/state_events.go` is called only from `Options.Update` in `internal/sessionhost/options.go`, through `Finish` at session open and through setters. That is also unchanged from 98316c3a.
- What did change is session ordering. `InfoVersioned` now uses `displayInfoLocked` and adds `StateEpoch`, and `frontend/state-order.js` now refuses any event without a valid epoch once an epoch-stamped record is held for the same kind and owner. The `agent:options` event carries a generation and version but no epoch. The records are keyed by event kind, so this should not drop options on its own, but confirm it.
- The likeliest remaining causes are these. The options event may fire before the page subscribes, since startup is now shell-first, and nothing rereads options after the page loads unless a resync happens. Or `info.open` may be false in the page for chats the restart brought back. Check both in a hidden run: call `App.SessionOptions(id)` for a restored chat and compare it with the page's `s.options` and `s.info.open`.

Test the fix on a new chat, a reopened chat, a handed-off chat and a chat restored by a restart, for Claude and Codex both.

## Findings So Far on Wake-Ups

The Software Director rejoined the group by name after its handoff and landed in the stale duplicate group, so its two group posts at 11:49 and 11:51 went there and woke nobody. After Paul deleted that group, a group post with the lead as action recipient (message 352) still gave a receipt that did not say whom it woke. `dinah.team/assign@1` to the lead's session `window-SESSIONID` opened it at once (messages 351, 353 and 354). After opening, the lead ran a turn and went idle without posting anything; find out why from its own transcript.

`dinah.chat/find@1` with workspace "studio" returned not-found for the lead, while the same call with no workspace found it in the workspace labelled "Dinah". The workspace match should accept the folder name as well as the label.

## How to Run Dinah Hidden Now

My notes from November no longer work as written. Starting `dinah-desktop.exe` with `DINAH_HOME` and `DINAH_SHELL_ENTRY_FILE` on an empty folder wrote no entry file and no log, because the foundation build expects a prepared profile. `cmd/dinah/install_startup.go` shows the supported way: it prepares the profile with `foundation.InitFresh` and drives `cmd/dinah-desktop/frontend/e2e/cold-start-hidden.cjs`, taking the variable names from `product.HomeVar()` and `product.ShellEntryVar()`. Build with `-tags desktop,production`. A real Claude chat needs `~/.dinah/claude-agent-acp` copied into the test profile after it is prepared, since `InitFresh` refuses a folder that is not empty.

A tagged hidden build of 0f3dc337 and a copy of the Claude adapter are in `<temp>/claude/director-parity/ct`, with a draft check script beside them (`opts.cjs`). The profile there is not yet prepared.

## What to Send Back

Send the Software Director, or Paul if the Software Director is not running, a short report with the cause and fix for each row of Table 1, the commit to install, and the hidden checks that passed. Also write the parity inventory: every user-visible chat behaviour in 98316c3a, taken from its code, marked same, better or regressed on the new build. Commit that inventory beside this file. Do not install anything without approval.
