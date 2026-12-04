# Provider activity status investigation

The investigation uses foundation runtime checkpoint `18c86181c2e8bd81cebe6557c493f01db0d91f57`. The reported Antigravity screenshot remains unreproduced. The investigation changes tests and this record only.

## Current contract

Working means that a `session/prompt` request for the current provider attachment is outstanding. The initiator can be the person, a bus message or an applet request. Its terminal response ends that fact. Notifications outside a prompt remain recorded and displayed without changing status. This supersedes the earlier proposal to treat standalone provider notifications as an independent working claim.

The [ACP prompt-turn specification](https://agentclientprotocol.com/protocol/v1/prompt-turn) supplies the request/terminal-response boundary and permits session updates outside active prompts, including replay. The [Antigravity editor integration guide](https://antigravity.google/docs/ide/extensions/acp/) explicitly specifies protocol version 1. No undocumented standalone terminal association or idle heuristic is needed under this contract.

## Source map

`BusChats.Ring` acquires the submission gate, calls `ClaimDelivery` before prompt preparation, emits the session state, and starts the shared TurnIO runner. The source has no separate bus-only early release. Direct submission uses the same runner after its own admission.

`TurnIO.run` calls `Conversation.StartTurn` before the provider prompt RPC. `Activity.WorkingLocked` includes `Turns.promptActive`, so releasing an earlier mutable host reservation does not hide the outstanding prompt. `NextTurnLocked` clears this fact after the provider response and maintains the next queued claim when necessary. Terminal publication uses the existing session generation/version ordering.

The existing Working observation is broader than the revised contract: it also includes mutable admission reservations and configuration, while `WorkActivity` promotes switching, steering and queued work to a foreground reason. In particular, bus prompt preparation holds a working reservation before `StartTurn` sets the outstanding-prompt flag. This is a separate source discrepancy that can overstate Working; it does not explain the reported Idle during activity. Any correction should separate the status observation from the admission gates that currently use the broader owner, preserving exclusion and queue behavior.

`Handler.notifySessionUpdate` enters through a connection-bound attachment lease. Thought, response and tool notifications update capture and page events without changing the activity owner. That behavior agrees with the revised contract when no prompt is outstanding. Replay and rejected attachment events must remain excluded from the current-session fact.

`State.WorkActivity` is the shared backend observation. Window/directory execution status, Team views and bus member views derive status through `App.chatState` and `execOf`. Ordered session/chat-state events reach the page. Frontend work-group presentation separately finishes on `agent:turn`, so rendered receiving must compare presentation with the backend fact rather than treating a shared-owner test as a rendered result.

## Controlled reproduction

`TestProviderPromptStatusDirectAndBusResponseBarrier` holds the provider prompt response behind a channel. The bus case uses actual BusChats delivery and an invented private bus. Both cases send thought, file-tool and response updates through the real handler while the prompt remains outstanding. The test checks `Conversation.Working`, `Info.Working` and `State.WorkActivity`, including after a tool has completed and after an earlier mutable work claim is released. It then releases the terminal response, joins the runner and checks Idle. A subsequent standalone thought must leave that state idle.

The tagged `TestProviderActivityDiagnostic` separately records the notification-only behavior and its active-host-claim control. It does not represent a real Antigravity run. Neither test renders the desktop or proves the original screenshot's cause.

The response-barrier race test passed for direct and bus delivery in 1.828 seconds of package time (0.69 seconds for the test). The tagged notification probe passed in 1.379 seconds. Both ran as separate short FIFO jobs with a 60-second Go test timeout. No race detector failure occurred. These runs do not reproduce missing bus prompt registration in the shared owner.

`chat_directory.go` also copies legacy `Working` from an initial conversation snapshot, then fills `ChatState` later through `chatState`. A turn can end between those observations. This is a source-level candidate for disagreement within a directory response and needs an application-level barrier test before being called the cause of any reported discrepancy.

## Ownership and remaining receiving

Engine owns these sessionhost investigation tests. Any demonstrated production owner/lifetime correction must be coordinated before editing `activity.go`, `turn_io.go` or handler code. Front End retains application status projection, publication and frontend presentation. Connection attachment leases and state generation/version guards must remain intact.

Actual bus-triggered Antigravity receiving must observe the window badge, sidebar, Team and `find@1` from prompt submission through the terminal response, and inspect the between-turn interval. If the controlled core tests pass, the next investigation is the application projection/publication and current attachment agreement; passing core tests alone does not justify a product fix.

The proposed application investigation owns no new production edits yet. Front End should cover `chat_directory.go`, `chat_state.go`, `chat_state_events.go`, `bus_views.go`, `team_views.go` and the existing frontend session reducer. Engine can extend `conversation_state.go`, `conversation.go`, `activity.go` and `work_activity.go` only after agreeing an observation/admission split with Front End. Existing admission exclusion must survive that change. No screenshot cause or generation mismatch has been demonstrated here.

## Executed application projection probes

The test-only file `cmd/dinah-desktop/provider_status_projection_probe_test.go` demonstrates two contradictions against the revised contract. Its focused race selection passed in 4.563 seconds. The existing non-fatal linker manifest warning appeared; the test binary ran and the race detector reported no failure.

With an invented chat that has never started a provider turn, a reservation, an unsent queue entry and a switching flag each produce Working execution status on all five queried surfaces: directory, the actual find applet handler, Team, bus member view and status publication. Legacy `Working` is true for the reservation and false for the queue/switch cases. The queue/switch cases therefore disagree within the find/directory vocabulary as well as violating the prompt-only rule. These are executed false-positive status cases, separate from the reported false Idle.

The publication probe separates the existing compute/record/publication phases with channels. It retains an Idle projection, changes the native attachment to an invented generation-2 target, starts that target's prompt state, then records the retained projection and calls the real session publication helper. The resulting versioned session information has `Working=true` and cached execution `idle`. The recording path does not reject a projection captured before the attachment/turn transition. The test invokes those production phases explicitly rather than injecting a hook into the complete asynchronous sender, so it proves acceptance and publication of a stale projection, not the frequency of that schedule in a running desktop.

The proposed correction is for Front End to derive status from one captured current attachment/prompt observation, reuse it for both legacy and structured fields, and reject stale projections before recording or publication. Status observation must be separated from the broader reservation/queue/switch admission gates. A fresh publication stamp alone cannot validate a previously computed projection. No production correction is included in this investigation.

Actual Antigravity multi-surface receiving and the original screenshot cause remain unproved. The earlier directory mid-call transition candidate remains unexecuted as an end-to-end race; the static vocabulary disagreement and stale-recording phase contradiction above are the executed evidence.

## Backend correction contract

The correction owns the five backend projection files and the sessionhost display snapshot/publication helper. Front End retains runtime integration and page/reducer/UI files. The only coordinated runtime edit brackets the existing ownedCall/host.Call block in `turn_io.go`; it does not change registration, provider-run counts or RunSwitchPrompt.

The existing `turns.promptActive` flag spans preparation and finalization, so it cannot supply the requested display fact. A scoped prompt-status token instead brackets the native RPC itself. The token captures the current attachment and turn generation. Its terminal closure clears only that same token, so a delayed or duplicate completion cannot end a later target's request. Preparation is Idle, an outstanding response is Working, and blocked post-response hooks are Idle. Existing admission methods retain their broader lifecycle policy.

`ObserveStatus` captures the current attachment, request token and state together under the conversation mutex. Both vocabularies use this observation. Queue and switch reasons remain available as Idle reasons, while permissions/failures and independently reported background tasks retain their existing categories. Status does not infer activity from a tool completion or a quiet period.

Retained projections carry an internal observation token. Recording validates it under the same mutex as the cached state write. Versioned session publication uses the current prompt fact and replaces a cached projection from a different attachment/request epoch with a current minimal state. The aggregate sender numbers its snapshot before emission callbacks and discards a view invalidated before publication. It schedules the existing state pass rather than creating a new retry service.

Regression coverage must include preparation and blocked post-response barriers, cancellation, transport failure, stale/duplicate completion, and the previously reproduced projection contradictions. The original red phase assertions remain available at the preserved pre-correction pin. No actual-provider or screenshot clearance follows from these source tests.
