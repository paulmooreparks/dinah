# Chat parity inventory, 3 December 2026

Sunday commit `432a5566` is the reference for display stability. The earlier source inventory below used `98316c3a` and candidate `0f3dc337`; those historical coverage entries do not establish stability against Sunday. The current comparison includes `432a5566`, `98316c3a`, reported build `e632bb23` and the repair candidate. Preserve the current build's memory and speed improvements rather than restoring Sunday's implementation wholesale.

The live comparison gate is in `docs/guides/merge-and-install.md`. The combined correction at `87cc9915` repairs stale projection admission and a detached renderer writing to the visible live-work dock. The latter has failing-before and passing-after painted-frame evidence. Equivalent real-Claude tool workloads change viewport height 3 times on Sunday, 3 times on the intermediate build, 110 times on the reported build and 2 times on the combined correction. Clean-clone builds, recorded frames, incoming event measurements and limitations are recorded in `TASK.md`. The lead retains integrated review and acceptance; installed-process receiving is not claimed.

Each row classifies the inspected implementation as **same**, **better** or **regressed**. The evidence column distinguishes source inspection from execution. A retained code path is evidence of implementation coverage; it does not establish receiving on every provider. The review must not turn source coverage into a claim that every behavior was exercised in the installed application.

## Reported regressions

| Behavior in the reference | Candidate | Cause and repair | Evidence and remaining limits |
|---|---|---|---|
| Mode, Model and Effort remain available on an open chat after reload. | same | Foundation restoration skipped reconnect and option recovery. Restoration now rereads options; closed chats reconnect after showing saved history. Reads cannot replace newer options events. | The baseline failure was reproduced in hidden Claude. Browser fixtures cover Claude and Codex, live and closed chats, reload and a delayed read. Actual Codex receiving remains pending. |
| A handed-off chat gets its new provider's options. | same | Activation changed runtime options without publishing them. Activation now emits the target option snapshot. | Backend switch checks and browser provider switching cover the path; receiving remains subject to review. |
| An addressed group post wakes a closed chat. | same | The new conversation created for a stored-chat handoff lacked its bus identity. Activation now joins the runtime conversation to the stable logical recipient. | A production-path test posts an invented group request to a closed lead and verifies delivery. |
| A group-post receipt names the requested recipients. | same | The receipt distinguished passive posts but omitted explicit recipients. It now lists the eligible recipients and says completion is asynchronous. | The receipt test checks the named recipient; budgets, holds and external-window notes retain their existing branches. |
| A steer reports acceptance or delivery. | same | A bounded display rebuild replaced the local row and lost its receipt label. Delivered prompt metadata now retains the steering identity and actual delivery category. Both presenters restore it. | Native and hook identities are retained; the browser checks acceptance through replacement, close, reopen and reload. Pending receipts survive a stored refresh, and queued receipts retain their labels. Refused and uncertain delivery retain the original recovery checks. |
| Restart to Update relaunches the application. | same | Foundation shutdown returned before the legacy relaunch call. It now invokes the shared restart launcher after successful teardown and records the attempt. | Restart unit checks pass. No restart of Paul's application was performed. |
| The main window retains its normal size and maximized state. | same | The foundation constructor omitted the saved native-window state. It now loads and validates that state with the existing reader. | The constructor test preserves geometry and the maximized flag. A visible native restart is not claimed. |
| Team traffic does not flash open during a live display refresh. | better | Replacing the bounded history exposed unfolded cards until the next animation frame. The replacement is now folded before it is exposed. | The regression test failed with visible unfolded cards before the change and passes afterwards. It also checks the visible response's position. This reproduces one concrete flicker mechanism; the original screenshot alone cannot exclude another. |
| A handed-off lead retains its team group. | same | Logical identity and group membership must survive runtime replacement. Activation now restores the runtime's stable recipient. No group is recreated as part of activation. | The closed lead receiving test retains the automatically created team group. The deleted historical duplicate cannot be reconstructed from this test, so its original cause remains unconfirmed. |
| A handed-off caller can use the asynchronous chat ask action. | same | The ask path checks runtime bus membership, while relay sends use their bound recipient directly. The missing runtime membership explains why send could work while ask refused. | The reopen regression checks the runtime identity; existing ask tests remain part of the gate. |
| A chat can be found by workspace label or folder name. | better | Workspace matching accepted only the display label or ID. It now also accepts the execution-folder name and full path. | Directory tests cover label, ID, folder name, full path and ambiguous chat names. |

## Composer and commands

The reference command inventory comes from `chatCommandTable` and its provider, mode, model, effort, attachment, skill and subagent command builders in `cmd/dinah-desktop/frontend/chat-applet.js`.

| User-visible behavior | Candidate | Evidence |
|---|---|---|
| New Chat starts in the chosen workspace. | same | The command, workspace guard and provider-specific creation path remain. |
| Rename Chat uses the existing dialog and F2 command. | same | The rename command and host rename path remain. |
| Continue in Another Workspace preserves the source chat and confirms the destination. | regressed | The host explicitly refuses this operation for fresh chats in `continuation.go`. Paul accepted restoration as the next repair phase in decision 357, recovered from answer 364 after its automatic delivery stalled. Restoration and release gates remain outstanding. |
| Pin to Workspace is available only in the chat's workspace. | same | The existing pin command and workspace guard remain. |
| Start a Group Chat and Add to a Group Chat use the selected chat. | same | Both commands and group picker bindings remain. |
| Delete Chat moves the chat to the 30-day Recycle Bin; restoration and final deletion use Clean Up Chats. | regressed | Foundation RemoveChat immediately erases storage, ListChatCleanup refuses foundation, restore has no bin record and the sweep is disabled. Earlier source-coverage classification was wrong. Public deletion is temporarily guarded and Org Chart Delete is unavailable until Engine restores the bin under docs/design/chat-cleanup.md. No permanent action is accepted. |
| Provider offers installed providers and explains unavailable choices. | same | `providerCommand`, provider facts and capability guards remain. |
| Provider switching confirms what is carried and preserves window identity and draft. | better | Foundation switches keep the logical chat and use the captured-history handoff. The existing foundation switch suite checks confirmation and in-place behavior. |
| Mode displays the current mode and the offered choices. | same | The original command builder remains; option recovery is repaired. |
| Model displays its current selection and favorite choices. | same | The original command builder remains; option recovery is repaired. |
| Choose the Model and All Models open the full model list. | same | The model dialog and command remain. |
| Model favorites, provider defaults and model pricing retain their menus. | same | Their existing option, preference and price paths remain. |
| Effort offers only provider-supplied levels and shows the selected level. | same | The existing effort builder, fixed control width and provider timing note remain. |
| An option requiring reopen performs that operation on the same chat. | same | The foundation path now consumes the reopen request, creates a new attachment with the chosen option, and preserves other settings. Backend and browser tests pass. The Claude allocation parameters use the chosen model when deciding whether to request thinking summaries. |
| Add offers supported files, pictures, documents and chat references. | same | Existing attachment command builders, provider limits and file guards remain. |
| Pasting and dropping files use the same attachment handling. | same | The paste/drop handlers and shared composer path remain. |
| Image input capability follows the selected provider and model. | same | The existing image capability query, hints and limits remain. |
| The current document can be attached or cleared. | same | The document context and Clear the Document command remain. |
| Skills offers the current provider and workspace catalog. | same | The skill catalog, provider facts and scope filters remain. |
| Slash completion selects a skill and opens any required fields. | same | The shared skill form and composer bindings remain. |
| My Templates inserts a selected reusable prompt. | same | The template command and template controller remain. |
| Prompt History opens this chat's prior prompts. | better | Foundation history uses bounded prompt references and text ranges. |
| Up and Down recall prompts while preserving the unsent draft. | same | The foundation remote-history implementation keeps the shared composer key contract. |
| Draft text, selected mentions and resource references survive restart. | same | The existing draft keeper remains; file bytes retain the reference's in-memory-only boundary. |
| Closing and reopening a view retains its in-memory draft and attachments. | same | The closed-view draft handle, resource ownership and view reconstruction remain. |
| Send queues during work; Steer and Stop and Steer remain distinct operations. | same | The command table, automatic capability choice and host admission paths remain. |
| The configured send shortcut and IME composition rules remain effective. | same | The shared composer keyboard handler remains. |
| Stop supports Escape outside composition and a repeated stop request. | same | Both command and keyboard handlers remain. |
| Queued messages are visible and can be dropped. | same | Queue snapshots, the queue presenter and Drop the Queued Messages remain. |
| Failed or uncertain steering preserves recoverable text and attachments. | same | The steering recovery browser suite passes, including explicit copying into a newer draft. |
| Team membership checks gate sending while their result is unknown. | same | The team panel's pending guard and command filtering remain. |

## Conversation display and navigation

The reference behavior is defined by the chat presenter, `chat-text.js`, `composer.js`, `transcript.js`, `chat-view-model.js`, and the per-chat window lifecycle. Foundation rows now use the ordinary message renderer when the message fits its bounded display contract.

| User-visible behavior | Candidate | Evidence |
|---|---|---|
| User, provider and context messages have distinct labels. | same | The ordinary card renderer and provider-name lookup remain. |
| Ordinary replies render Markdown paragraphs, emphasis, lists, tables and code. | same | The foundation display suite passes live, closed-view and reload reconstruction. |
| Copy, Quote and Edit retain their message-specific behavior. | same | The ordinary card controls and message actions remain. |
| Links and file paths resolve against the chat's workspace. | same | The existing link handlers use the owning chat's folder. |
| Images retain galleries, captions and the media viewer. | same | The foundation image references are restored into the ordinary gallery; source coverage is not a new native receiving claim. |
| Large messages remain readable without loading all their text at once. | better | Bounded text and source references replace eager whole-history reconstruction. The display suite checks no eager range reads. |
| Thinking can be shown or hidden and adjacent fragments join. | regressed | Fragment joining passes, but the person's live screenshot lacks Thinking. Codex now explicitly requests the documented automatic reasoning summary. A real provider turn remains required; historical empty summaries cannot be recreated. |
| Tool calls group by turn and attachment and show current status and output. | same | The foundation tool suite checks call updates, first-visible updates and attachment boundaries. |
| Failed tools show an error badge and retain their disclosure. | same | The ordinary tool presenter and failure summary controls remain. |
| Live work remains reachable separately from the scrolling response. | regressed | Incoming foundation refreshes recreated collapsed work cards. The new live-reading suite verifies preserved work and nested tool expansion. Active-work presentation and sustained tool-heavy histories still require receiving. |
| Work duration survives a stored display rebuild when authoritative timing exists. | better | The existing cache suite checks both event orders, zero seconds and stale identity rejection. |
| Historical work without recorded timing uses an untimed heading. | same | The approved fallback is retained; no duration is estimated. |
| Incoming and outgoing bus traffic retain sender, group and status. | same | Foundation rows pass through the bus-card presenters. |
| Team traffic folds into links without deleting export data. | better | The fold is prepared before bounded history exposure; ordinary team traffic behavior remains. |
| The reader's position survives streaming, trimming and team folding. | regressed | A delayed refresh could force the tail after the person scrolled back. The new test checks an actual upward wheel gesture during an outstanding read and unchanged position after admission is refused. Sustained tool-heavy receiving remains outstanding. |
| Following the tail and Jump to Latest remain separate from reading back. | regressed | Refresh admission now rechecks navigation after both asynchronous reads and rendering. The final unconditional tail jump is removed. The new race test passes; full receiving remains required. |
| Earlier history can be loaded without fetching the whole transcript. | regressed | A deferred refresh no longer replaces the visible page cursor before admission. Earlier loading passes after a refused refresh. The latest raw page can still consist almost entirely of updates for one tool, which crowds readable conversation out of the page. |
| Last Read and unread navigation remain per chat. | same | The retained transcript navigation and UI-state keys remain. |
| The most recent user prompt can be pinned, expanded, copied and revisited. | same | The existing pin controller remains. |
| Chat log export remains available independently from the visible page. | better | Foundation export walks the stored history rather than exporting only retained DOM rows. |
| Export Chat preserves the reference's save interaction. | same | The export command and foundation save path remain. |
| Show Failed Command Summaries remains a per-chat preference. | same | The failure controller and command remain. |
| Show the Chat Log opens the operational log. | same | The command still calls the existing host operation. |
| Current Subagents, Show All Subagents and Earlier Subagents remain separate. | same | The original command builders and archive controller remain. |
| Tool and transcript retention remain bounded for long chats. | better | The existing foundation row, DOM and text bounds remain; the tool/display regression suites pass. |
| A closed view reconstructs messages, tool groups, media and draft state. | same | The shared view model and media owner remain; display and tool tests cover close/reopen. |
| Covered windows avoid unnecessary layout work and preserve scroll state. | same | The existing coverage checks and closed-view materialization remain. |
| Turn completion, cancellation, refusal and step-limit explanations remain available. | same | Live turn handlers remain; historical foundation stop rows use the approved grouped-work presentation. |
| Continue after a step limit uses the ordinary send path. | same | The original Continue handler remains. |
| Context use, costs, subscription explanations and effort timing notes remain available. | same | The existing usage and provider-fact paths remain. |
| Permission and approval requests remain in the chat's approval surface. | same | The existing permission presenter remains; approval feature work is outside this repair. |
| Provider sign-in requirements and failure advice remain visible. | same | The existing auth, session-note and recovery handlers remain. |

## Chat directory, teams and windows

The reference list and window surfaces are implemented in `chat-browser.js`, `workbench.js`, `ui-state.js`, `teams.js`, `bus-applets.js`, and the native window and update host methods.

| User-visible behavior | Candidate | Evidence |
|---|---|---|
| Chat lists show title, workspace, provider, model and current state. | same | The versioned session projection and foundation directory retain those fields. |
| Search and workspace scope reach chats beyond the first page. | better | Server directory filtering and cursors precede the limit; the existing foundation directory suite covers traversal. |
| Closed chats remain discoverable without provider history reads. | better | The foundation directory reads logical chat metadata. |
| Working, idle, closed and background states update across visible surfaces. | same | The prompt-outstanding projection, owner epochs and existing status suites remain. |
| A chat's window keeps its identity, place and draft during provider handoff. | better | Foundation activation changes the attachment without changing the logical chat ID. |
| Reopening a removed chat closes stale restored windows with an explanation where required. | same | The existing removed-chat checks and foundation deletion guard remain. |
| Team lead, members, nested teams and retired members retain their controls. | same | The team panel, report, member tree and host projections remain. |
| Open Team and Open Own Team keep their separate destinations. | same | Both existing navigation commands remain. |
| Team group budgets and provider allowance reports remain available. | same | The existing budget and membership surfaces remain. |
| Passive group notices do not wake chats; explicit recipients do. | same | Existing addressed-wake policy remains; the new closed-lead test exercises a real addressed group post. |
| Asynchronous asks deliver a reply or a concrete failure to the caller. | same | The ask path remains; activation now restores its required runtime bus identity. |
| Window geometry, docking, stacks and restored drafts remain per window. | same | The existing workbench/UI-state controller remains; native outer-window geometry loading is repaired. |
| Restart waits for work or supports the person's immediate override. | same | Existing restart gates and target retention tests pass; the foundation shutdown now reaches the launcher. |

## Open parity findings

The additional reopen-required option regression is repaired and covered by backend and browser checks. The exact origin of the deleted duplicate team group is not established, even though the repaired stable-identity receiving test preserves the group. Continue in Another Workspace is explicitly unavailable for fresh chats and remains regressed. Restoring it requires a foundation continuation/storage contract. A scope decision has been requested while the eight reported repairs are prepared for review. Native visible restart receiving and actual Codex options receiving are also still pending.

The final empty-card check additionally suppresses foundation messages with no visible text, images or range reference. It preserves picture-only and ranged messages. This was reproduced in the real hidden restart screenshots and in an explicit zero-byte row in the invented test profile.

Final receiving of the reported controls is recorded against clean code candidate `cfff01bc` in `parity-repair-work-2026-12-03.md`. Actual Claude and Codex checks pass creation, reload, view reopen and process restart. Codex retains its reference behavior of offering Model and Effort without Mode. The final eleven-check hidden startup gate also passes. These receiving results supersede the earlier pending actual-provider entries, but do not clear the recorded workspace continuation regression, baseline test failures or independent review gate.
