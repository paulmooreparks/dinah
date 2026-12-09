# Wizard Host Contract

Status: accepted. Paul accepted this proposal on 28 November 2026, through Software Director, with the words "1 - 5, per your recomendation". His answers to the five questions it raised are recorded under Decisions.

This document is the design of the host calls that a linear set-up wizard uses to create a workspace, its files and its team of agents on the person's authority. Paul asked for it through Software Director on 28 November 2026. It covers two mechanisms: creating a team when no chat is calling, and a durable record of a creation operation that Resume and Stop can rely on. It also describes a plain Dinah workspace wizard built on the same calls. Nothing here is built, and no product code follows from this document.

The template format itself stays in docs/design/workspace-template-contract.md. This document replaces that draft's sections on team creation and resumable operations with a concrete call surface, and the last section lists what changes in it.

Any wizard screen, whether Dinah's own or a downstream product's, needs a PUDL mockup that Paul approves before it is built. This document decides no screen, layout or wording.

## Rules the Contract Keeps

The contract keeps a short set of rules, and every call below is checked against them (Table 1).

**Table 1** *Rules Every Call Keeps*

| Rule | How the contract keeps it |
| --- | --- |
| No reliance on undocumented behaviour | A chat's existence is settled only by a documented success boundary of the agent protocol (docs/design/recorded-session-allocation.md). When the outcome cannot be known, the item is recorded as unknown and waits for the person. |
| The person's word before any write | Only a confirmation made on Dinah's trusted page path starts or resumes an operation. A caller's copy of a plan is never authority. |
| Nothing written to an external service | Dinah writes local settings, local files and its own bus database. Publishing anything anywhere is the caller's business and needs its own confirmation. |
| Deterministic import | Planning and applying read only the package, the person's choices and the computer's current state. No model is asked anything during an operation. |
| No chat histories or credentials | The template rules of docs/design/workspace-template-contract.md (its Table 5) apply unchanged. |
| No overwrite by default | A stock file is written only with an exclusive create. Replacing a file needs the person's choice and a matching digest at the moment of writing. |
| Illegal actions are absent | The operation's representation lists only the actions that are legal now, each with a token bound to the record's revision, as `OrgChartActions` already does (`org_chart_actions.go`). |

## Mechanism 1: Creating a Team With No Calling Chat

### What Exists Today

Dinah can already make members under a lead, record a remit and walk a tree of any depth, but only an open chat can ask for it (Table 2). The gap is an entry point whose authority is the person and that leaves the new chats idle.

**Table 2** *Team Creation Code on Master*

| Piece | Where | What it does today | Use in this contract |
| --- | --- | --- | --- |
| `teamCaller` | `cmd/dinah-desktop/applet_team.go:74` | Refuses any invocation whose owner is not an open chat on the bus. Every `dinah.team` action starts with it. | Not used. The team actions keep their rule. |
| `teamStart` | `applet_team.go:128` | Requires a title and a brief, starts the chat with `NewSessionWithProviderAt`, calls `bus.SetLeadWithRemit`, writes a start line and posts the brief with `SendMentioning`, which wakes the member. | Its bus step is reused. Its start path and brief are not, since they keep no operation record and always start a turn. |
| `followModel` | `applet_team.go:221` | Sets a model only when the program offers it, and otherwise leaves the program's default with no report. | Not used, because the wizard must never substitute silently. |
| `checkTeamOptions`, `applyTeamOptions`, `permittedModes` | `team_duplication.go:318-420` | Check settings against the program's saved option list and list refusals in `notApplied`. All three take the calling chat's session. | A variant with no caller, which refuses every `mode` setting outright. |
| `bus.SetLeadWithRemit`, `checkTeamLead`, `InTree` | `internal/bus/teams.go:94, 260, 65` | Make a chat a member with its remit in one transaction, refuse a cycle, and allow a tree of any depth. A lead's team room is made with its first member. | Used as they are. |
| `newChatDefaults` and the lifecycle's `Defaults` hook | `session_lifecycle.go:83`, `internal/sessionhost/session_lifecycle.go:289` | Give every new chat the person's saved defaults for its program, then the provider row's own. | This is how "each program's defaults" are applied. Nothing new is needed. |
| `SessionLifecycle.NewRecorded` | `internal/sessionhost/session_lifecycle.go:191` | Starts a fresh session for an operation whose intent is already durable, and reports dispatch, the provider's session ID and setup completion through callbacks. | The only way a role's chat is made. |
| Task host `OpenChat`, `UseModel` | `task_host_operations.go:63` | Opens a chat through `NewRecorded` with a source digest of service, workspace, task and operation IDs, and keeps the chat's runtime open for the task (`holdTaskChat`). | Used for every role. |
| `bus.ImportGroup` | `internal/bus/imported.go:208` | Joins a group of the same title or makes one. | Not used, since a person's own group with the same title would be joined by mistake. |
| `SetTeamBudget` | `team_budget.go:187` | Sets a lead's allowance, which warns and stops nothing. | Used for template budgets. |

### What Is New

The new host function is `CreateTeam`, which runs only as steps inside an operation (Mechanism 2), so that a team has the same record, receipts, Stop and Resume as everything else. A wizard that only wants a team in an existing workspace starts an operation of kind `team`.

The person is the requester. Each role's chat is made through the task host's `OpenChat`, so its allocation receipt is the role-to-chat receipt, and the program's defaults come from the lifecycle hook that every new chat already uses. The chat is then given its model when the role asks for one, given its other settings, and placed in the tree with `SetLeadWithRemit`. No message is posted to any group and no turn is started, so every new chat is idle until someone gives it work. A protocol `session/new` request creates a session without a prompt, which is the documented boundary this relies on.

The top role reports to the person, so it has no `team_members` row. A lead-only team is therefore a single chat with no team room, and an empty team section makes no chats at all. A role whose `lead` is another member becomes a nested lead, which `checkTeamLead` already allows at any depth.

### Validation Before Anything Is Made

The plan validates the whole team before the person confirms, and any failure blocks the team items while leaving the rest of the plan intact (Table 3). An explicitly chosen "no team" never needs a program.

**Table 3** *Team Validation Checks*

| Check | Error code |
| --- | --- |
| Role IDs are unique and follow the template's ID rule. | `duplicate_role` |
| Exactly one role has no `lead`, and it is the template's `lead`. | `no_lead`, `two_leads` |
| Every `lead` refers to a selected role. A role whose lead the person left out is refused until its lead is selected or it is moved under another selected role. | `unknown_lead` |
| The relation has no cycle. | `cycle` |
| Each selected role's program is offered by this build. | `program_unavailable` |
| A requested model is in the program's last saved option list. | `model_unavailable` |
| No setting has the category `mode`. | `mode_setting` |
| Each other setting is in the program's last saved list. A program with no saved list is marked `unchecked`, and the setting is tried after the chat exists. | `setting_unavailable` or `unchecked` |
| Each group's members are selected roles, and its title is not empty. | `unknown_member`, `empty_title` |

*Note.* "Offered" means `product.Offers`, as `checkTaskProgram` reports it (`task_host_inspection.go:47`). Dinah has no documented way to know before allocation that a program is installed and signed in, so that failure surfaces as the role's own item outcome.

### Role-to-Chat Receipts and Idempotency

Each role produces one receipt in the operation record, and the receipt is what makes a retry safe (Table 4). The task host operation ID for a role is `role:<roleID>`, inside a task whose ID is the operation ID, so the allocation source digest is stable for the life of the operation.

**Table 4** *Fields of a Role Receipt*

| Field | Meaning |
| --- | --- |
| `role` | The role ID from the plan. |
| `state` | `pending`, `running`, `succeeded`, `failed`, `unknown`, `declined` or `skipped`. |
| `chat` | The canonical chat ID, once the provider has returned it. |
| `busId` | The chat's bus identity, once it has one. |
| `lead` | The role ID and chat ID of its lead, or `person`. |
| `teamRoom` | The key of the team room it joined, when it reports to a role. |
| `effective` | The program, model and settings the chat actually has, read back after the steps ran. |
| `notApplied` | Each requested model or setting the chat refused, with the reason. A refused model is listed here and never replaced quietly by another one. |
| `allocation` | The task host receipt ID for `role:<roleID>`. |

A retry of a role never allocates a second chat. A receipt that is `succeeded` is left alone. A receipt that is `running` or `unknown` is settled first through the task host's own receipt, and only a receipt that proves no session was made (`AllocationNotCreatedError`) lets the step allocate again. Any other unknown outcome waits for the person, who either picks the chat that was made from a list of chats in the workspace made after the intent was written, or says that no chat was made, or leaves the role out.

## Mechanism 2: The Durable Operation Record

### What Exists Today

Dinah has a durable journal for chats, turns and actions, but nothing records workspace creation, sources or files, and the journal is not switched on in Dinah's own build (Table 5).

**Table 5** *Operation Code on Master*

| Piece | Where | What it does today | Use in this contract |
| --- | --- | --- | --- |
| Task host window | `internal/taskhost/window.go` | Persists an intent before native work, keeps typed receipts, refuses a reused operation ID for different work, blocks renewed execution while a receipt is `prepared` or `in_progress`, and marks such receipts `unknown` at shutdown. A review allows at most 256 operations, expires after 5 minutes, and binds the task to a deadline within 24 hours. | Owns every chat step. |
| Task scope | `task_host.go:207` | Resolves a task's workspace by an existing workspace ID. | The task for the team steps begins only after the workspace exists. |
| Window services | `internal/services/window.go:76-80` | `RegisterWindow` and `RegisterWindowNamed` exist. Only tests call them, so Dinah's build has no window service. | Dinah registers one service, `dinah.workspace-setup`. |
| Room operations | `task_host.go:46` | Refused, because the desktop sets no room adapter. | Not used. Groups use a new bus call. |
| `statefile` | `internal/statefile` | Writes a file so that an interruption leaves the old or the new content. | Stores the operation record. |
| `ImportWorkspace`, `PlanWorkspaceImport` | `workspace_export.go:239, 341` | Plan and import an export, add only missing sources and pins, and find a workspace by its main folder with `workspaces.IndexAt`. | Its record creation and source matching are reused. |
| `localfs.Folder` | `internal/resource/localfs` | `MakeFolder` and `CreateFile` (exclusive) inside an `os.Root`, `WriteText` with an expected revision, and `CleanPath`. | Every directory and stock file step. |
| `workspaces.Record` | `internal/workspaces/workspaces.go:53` | Has no field for an operation or an applied template, and no `Extra` map. | Gains two fields (Table 8). |

### What Is New

The operation record is a JSON file at `<configDir>/operations/<operationID>.json`, written through `statefile`. It is the one place that says what an operation intended and what it did. The task host keeps the receipts for chat steps, and the record keeps their receipt IDs beside its own receipts for every other step, so there is still one receipt owner for each kind of step (Table 6).

**Table 6** *Fields of an Operation Record*

| Field | Meaning |
| --- | --- |
| `id` | The operation ID the caller chose. It is the idempotency key for the whole operation. |
| `kind` | `create`, `team` or `update`. |
| `rev` | An integer that grows with every write. Every transition is a compare-and-set on it. |
| `state` | `running`, `stopping`, `stopped`, `needs-attention` or `finished`. |
| `target` | The main folder path for `create`, or the workspace ID for `team` and `update`. |
| `workspace` | The workspace ID, once the workspace exists. |
| `template` | The template's `id`, `revision` and `digest`, and the caller's opaque origin record of at most 4 KiB. Empty when the person started with no template. |
| `plans` | Each confirmed plan revision in order, with its digest, the person's choices and the confirmation's time. A Resume with changed choices adds a revision. |
| `items` | One entry for each source, directory, stock file, role, group and budget, with its item ID, plan revision, key, precondition, state, produced resource and classified error. |
| `confirmedBy` | `person`, and the trusted page path's confirmation receipt. |
| `started`, `updated`, `finished` | Times. |

*Note.* The record never contains a token, a password, a chat transcript or a source's content. A classified error contains a code and Dinah's own reason text.

Only one operation may run against a target at a time. A second `Begin` for the same main folder or workspace is refused with `busy` while the first is `running`, `stopping` or `needs-attention`.

### The Order of Steps

An operation runs its steps in a fixed order, and each step writes its intent before it acts and its receipt after (Table 7). The order puts the cheapest steps to undo by hand first and the chats last.

**Table 7** *Steps, Keys and How Each Is Settled on Resume*

| Order | Step | Key | Settled on resume by |
| --- | --- | --- | --- |
| 1 | Preflight | The plan digest | Re-reading every precondition. A changed one stops the operation before any write. |
| 2 | Register the workspace (`create` only) | The main folder path | `workspaces.IndexAt` and the record's `createdBy` field, written in the same settings write as the record itself. |
| 3 | Attach a source | Item ID, then kind and locator | The workspace record's `template.items`, then `sameWorkspaceSource`. |
| 4 | Make a directory | Relative path | Whether it exists inside the main folder's `os.Root`. |
| 5 | Write a stock file | Relative path and SHA-256 | Whether the file there has that SHA-256. |
| 6 | Make a role's chat | Operation ID and `role:<roleID>` | The task host receipt. |
| 7 | Place a role in the tree | Member chat and lead chat | `bus.LeadOf` returning the planned lead, and the stored remit. |
| 8 | Make a group | Operation ID and group item ID | A new bus table `room_origins` written in the same transaction as the room. |
| 9 | Set an allowance | Lead chat | Reading the allowance back. |
| 10 | Record the applied template | Operation ID | The workspace record's `template.operation`. |

*Note.* The workspace step creates the main folder only when the person chose Create It Now, as import does today. Whether a synchronising service will later bring a file to a path is not something a documented interface can tell Dinah, so the plan treats only what is on disk at apply time as true.

The chat steps run under a task host task whose scope is the new workspace. That task can begin only after step 2 has a receipt, while the person confirmed the whole plan before step 1. The service's `Confirm` hook therefore accepts the team steps' review only when every permit in it appears in the plan the person already confirmed for this operation. Paul approved that rule on 28 November 2026 (Decisions, item 1).

### Source Identity During Updates

A label-only change keeps the attached source's ID; its public alias follows the changed label under the existing namespace rules. A change to the locator or source kind creates a new source ID and replaces the old attachment atomically. When the label is unchanged, the mount alias stays. A local alias-ordering key survives the replacement, so equal-label sources retain their suffixes even though the routing ID changes. A simultaneous label change follows the existing label-based alias policy. The old source ID becomes invalid. A resource opened against that old ID therefore fails its identity check instead of saving to the replacement destination. The operation emits the existing source-removal and source-attachment notifications after the registry write.

The replacement and the template item's source ID, intended-field revision and operation receipt are written in the same registry transaction. Resume uses that receipt to establish that the replacement happened, including when a later personal edit or removal changed what is currently attached. Without that receipt, matching a locator alone cannot prove that a planned rename or replacement completed. An unchanged prior source can be retried only after the remaining plan is confirmed; any other unproved outcome remains unknown.

The person must select a source change explicitly. The default keeps the current attachment, and personal sources remain outside template ownership. These rules apply to the Stage A host calls and are part of the contract downstream callers integrate against.

### Stock Files and Conflicts

A stock file is classified in the plan and checked again at the moment of writing. A file that exists is never replaced unless the person chose to replace it and its SHA-256 still matches the plan.

- `new`: written with `CreateFile`, which fails when a file has appeared since the plan.
- `same`: already present with the same bytes, and recorded as applied without a write.
- `conflict`: a different file is there. The default is Keep Local. The person may choose Save Incoming Beside It, written with `CreateFile` to `<name>.r<revision><ext>`, and a file already at that name is reported as a further conflict.
- `unchanged-since-applied` (update only): replaced only by the person's choice, through `WriteText` with the expected revision.
- `edited-locally` (update only): Keep Local or Save Incoming Beside It.

### Stop, Resume and Finish

Stop closes admission, cancels any running task host operation and waits until every step in flight has a receipt. Its report lists each item as done, not done or unknown, and it never claims that anything was undone. Nothing is rolled back.

Resume first reconciles every `running` and `unknown` item by its key (Table 7). It then plans the remaining items against the computer as it is now, and the person confirms that remaining plan on the trusted page path. Unknown chat steps that cannot be settled stay in `needs-attention` until the person settles them, and nothing after them runs. A restart between steps behaves the same way, since the task host marks interrupted receipts `unknown`.

An operation finishes when every required selected item has succeeded. Declined and skipped optional items are kept in the record with their reasons, and an operation with an optional failure finishes only on the person's word through `finish-without`.

## The Calls

### Call Surface

The wizard makes seven calls, all on the `App` and bound to the page (Table 8). A downstream product built from this source calls the same Go methods. Every call that writes needs a confirmation made on Dinah's trusted page path, so an agent can plan but cannot begin.

**Table 8** *Calls the Wizard Makes*

| Call | Input | Output | Idempotency |
| --- | --- | --- | --- |
| `PlanWorkspaceOperation` | `kind`; `target`; optional template package bytes and origin; `choices` (per item: include, conflict choice, program and model for a role); `operation` when re-planning an existing one | A plan with its `digest`, each item's classification and check result, team validation, blockers and the legal actions | A pure read. The same input on the same computer state gives the same digest. |
| `BeginWorkspaceOperation` | `operation` ID, `planDigest`, confirmation token | The operation's representation (Table 9) | Same ID and digest returns the existing operation. Same ID with another digest is refused with `operation_reused`. |
| `ReadWorkspaceOperation` | `operation` ID | The representation | A read. |
| `ListWorkspaceOperations` | Optional `target` | Each operation's ID, kind, target, state and time | A read, used after a restart to find unfinished work. |
| `StopWorkspaceOperation` | `operation` ID, action token | The representation with the Stop report | Stopping a stopped operation returns it unchanged. |
| `ResumeWorkspaceOperation` | `operation` ID, the remaining plan's `planDigest`, confirmation token | The representation | Same digest twice returns the running operation. |
| `SettleOperationItem` | `operation` ID, item ID, `resolution` (`use-chat` with a chat ID, `not-made`, `leave-out`), action token | The representation | The first settlement wins. A second is refused with `stale`. |

`ListWorkspaceOperations` accepts an absolute main-folder path or a registered workspace ID. An omitted or empty target lists all operations. A folder query uses the same identity normalization as Plan: clean the path, resolve links in existing components, and apply Windows spelling normalization and case folding. Existing components must resolve to directories. Supported Windows short names therefore identify the same folder as their expanded spelling. A workspace ID resolves through the registered main folder and uses that same identity. Listing matches either the recorded target or its physical-folder admission identity, including update and team operations whose target is a workspace ID.

List does not run Plan's creation eligibility checks. It can find an operation after creation has registered the workspace, even when another create plan for that folder would be refused. When a folder has not yet been created, its identity can still be recovered from its resolved existing parent and a matching operation record. This permits recovery of an operation interrupted before its folder step.

An invalid path, unavailable parent, broken link, or non-directory component returns `invalid_target`. A missing folder without a matching operation also returns `invalid_target`, rather than an empty list. An existing resolved folder with no matching operation returns an empty list. Path spelling is resolved at the time of the call; the journal does not retain link aliases. A valid link retargeted to another directory queries that directory. If an alias itself has been removed, callers can use the recorded resolved target or list all operations; List cannot infer the former destination of a removed link.

*Note.* A digest is the SHA-256 of the plan's JSON as Go's `encoding/json` writes it, which sorts map keys and fixes field order by the struct. Templates keep their own digest, the SHA-256 of `template.json` as stored.

### The Representation

Every call except the list returns the same representation of an operation (Table 9). The actions array contains only what is legal now. Resume is absent while a chat step is unsettled, Stop is absent once the operation has stopped, and so on.

**Table 9** *The Operation Representation*

| Field | Content |
| --- | --- |
| `id`, `kind`, `state`, `rev`, `target`, `workspace`, `template` | As in Table 6. |
| `items` | Each item with its state, produced resource, `notApplied` list and classified error. |
| `roles` | The role receipts of Table 4, keyed by role ID. |
| `summary` | Counts of done, not done, unknown and declined items. |
| `actions` | Each legal action (`stop`, `resume`, `settle`, `finish-without`) with a token bound to `rev`, and for `settle` the item and its offered resolutions. |

### Errors

Every error has a stable code and a reason the person can read (Table 10). A plan reports item-level errors in the plan and fails as a call only when the package itself cannot be read.

**Table 10** *Error Codes*

| Code | Raised by | Meaning |
| --- | --- | --- |
| `invalid_template` | Plan | The package breaks a format rule. |
| `unknown_version` | Plan | The format's major version is not known here. |
| `reused_revision` | Plan | Another package with the same `id` and `revision` was applied with a different digest. |
| `forbidden_content` | Plan | The package contains something in the template contract's Table 5. |
| Team codes of Table 3 | Plan | The team cannot be made as chosen. |
| `path_refused` | Plan | A path fails `CleanPath` or the write policy. |
| `folder_in_use` | Plan, Begin | The main folder already belongs to a workspace. Re-applying to it is an `update`. |
| `stale` | Begin, Resume, Settle | The plan or the token no longer matches the computer or the record. |
| `operation_reused` | Begin | The operation ID was used for a different plan. |
| `busy` | Begin | Another operation is running against the same target. |
| `not_authorized` | Begin, Resume | No confirmation from the trusted page path. |
| `unknown_outcome` | Resume | An unsettled item blocks further work. |

## A Plain Dinah Workspace Wizard

**Not planned, 28 November 2026.** Paul said, "None of what's designed for workspace setup and creation is for Dinah at all, except in an infrastructure role." The section and Table 11 below are retained as the earlier proposal, not a product plan. Dinah supplies the host infrastructure only.

Dinah itself can offer a workspace wizard on the same calls, which is also the proof that the contract does not depend on any downstream product. Dinah's build registers no source kinds, so in Dinah alone a template's sources show as Not Available Here and its useful parts are directories, stock files and a team. Each step maps to calls already listed (Table 11).

**Table 11** *Steps of the Plain Wizard and the Calls Behind Them*

| Step | What the person does | Calls |
| --- | --- | --- |
| 1 Start | Choose a template file, or start empty. | `PlanWorkspaceOperation` with or without a package. |
| 2 Sources | Review the template's sources and their check results. | `PlanWorkspaceOperation` again with the choices. |
| 3 Your Own Sources | Add sources of their own, including local folders. These are plan items with no template item ID, so they stay personal. | The same. |
| 4 Folder | Choose the main folder, and whether to create it. | The same. |
| 5 Team | Keep, leave out or add roles, and choose an offered program and model for each. | The same. |
| 6 Review and Create | Confirm the plan. Progress, Stop and Resume stay on this step. | `BeginWorkspaceOperation`, `ReadWorkspaceOperation`, `StopWorkspaceOperation`, `ResumeWorkspaceOperation`, `SettleOperationItem`. |
| 7 Done | See what was made and what was left out. | `ReadWorkspaceOperation`. |

Re-applying a template later is an operation of kind `update`. Its plan compares the applied template kept under `templates/<digest>.json`, the new package and the workspace as it is now, and lists the changes in the categories of the template contract's Table 13. The person chooses each change, and nothing in their own work changes without a choice. An update never deletes a chat, a conversation or a file, and it never starts a turn.

## Changes to the Workspace Template Contract

The template draft of 25 November needs these edits now that Paul has accepted this document (Table 12).

**Table 12** *Edits to docs/design/workspace-template-contract.md*

| Section | Edit |
| --- | --- |
| Team Creation, Table 10, Groups row | Replace `ImportGroup` with a new bus call that makes a room and a `room_origins` row in one transaction. `ImportGroup` matches by title and the `rooms` table has no column for a tag. |
| Team Creation, Table 10 | Point to this document's Mechanism 1 for the host function, the validation and the receipts. |
| The Team, Table 4 | Say that a member's `lead` may be any role, which makes nested teams, and that an absent team section or a lead with no members is valid. |
| The Team, model | Say that a requested model the program does not offer blocks the role at plan time and is reported in `notApplied` if it disappears before creation. |
| The Lead's First Research Turn | Move out of the first build. Creation and update never start a turn, and Table 12's two brief rows go with it. A first turn becomes a separate operation later. |
| Resumable Create and Update | Point to this document's Mechanism 2, and add the confirmation rule across the workspace step (Decisions, item 1). |
| Record of an Applied Template, Table 6 | Add `createdBy`, the operation ID, written in the same settings write that registers the workspace. |
| Host Integration Points, Folder | Note that Replace uses `WriteText` and so works for text files only until a byte-level compare-and-set exists. |
| Questions Open With Paul, question 2 | Done. Mark it as answered by this design for the first build, since creation never starts the lead's first turn (Decisions, item 3). |

## Decisions

Paul answered the five questions this proposal raised on 28 November 2026, through Software Director, and took the recommendation on each with the words "1 - 5, per your recomendation".

1. One confirmation covers the planned chat steps. The setup service's `Confirm` hook accepts the team steps' task host review on the strength of the person's earlier confirmation of the whole plan, when every permit in that review is in the plan. The person is never asked a second time in the middle of an operation about something already approved.
2. Replace of a stock file does not work for binary files in the first build. `WriteText` is the only compare-and-set write Dinah has, and Save Incoming Beside It covers binary files safely.
3. Creation never starts the lead's first turn, which matches the downstream proposal that defers all research. The format keeps the `brief` field for a later operation.
4. The person cannot create a workspace on a main folder that already belongs to one. That case is a re-apply, which has its own plan and change list, and `create` refuses it with `folder_in_use` so that it stays free of merging rules.
5. The calls are built first, with their tests, and the plain Dinah wizard follows once its mockup is approved. The calls alone are enough for a downstream wizard to proceed. **Superseded in part on 28 November 2026:** Paul's words, "None of what's designed for workspace setup and creation is for Dinah at all, except in an infrastructure role," replace the clause that the plain Dinah wizard follows. No plain Dinah wizard is planned. The calls are still built first, with their tests.

## What in the Code Disagrees With This Design

Several things in the code or the documents disagree with the design, or with each other, and the build has to deal with each (Table 13).

**Table 13** *Disagreements Found While Reading the Code*

| Where | What disagrees |
| --- | --- |
| `followModel`, `applet_team.go:221` | A model the program does not offer is dropped with no report, and `start@2`'s `notApplied` does not include the model. That is a silent substitution in the existing team actions too. |
| `teamStart`, `applet_team.go:131-210` | A member cannot be made without a brief, and the brief always wakes it, so there is no idle creation path today. |
| `ImportGroup`, `internal/bus/imported.go:208`, and `rooms` in `internal/bus/store.go:149` | The template draft says groups are made with `ImportGroup` keyed by operation. `ImportGroup` matches by title and a room has nowhere to keep a key. |
| `checkTaskProgram`, `task_host_inspection.go:47` | It reports only whether this build offers a program. It cannot say whether the program is installed or signed in, so a plan can pass and the chat step still fail. |
| `taskWorkspace`, `task_host.go:207` | The task host needs a workspace that exists, so it cannot cover the workspace step, and a single task host review cannot cover a whole `create`. |
| Task host review limits, `internal/taskhost/window.go:111-160` | At most 256 operations, a 5 minute review and a deadline within 24 hours. A team of more than about 120 roles, each needing two operations, would need more than one review, and a Resume after a day needs a new review. |
| `internal/services/window.go` | No production code registers a window service, so the setup service would be Dinah's first. |
| docs/design/org-chart-team-lead-change.md | It says a current lead cannot be assigned to another team. `checkTeamLead`, the comment in `org_chart_actions.go:230` and docs/design/team-hierarchy.md all allow any depth. The wizard builds top-down and never moves a current lead, so this does not block it, but the document is out of date. |
| `workspaces.Record` | No `Extra` map and no field for an operation or an applied template, so two fields are added and older builds will drop them on a settings write. |

## Addendum: Read-Only Template Preparation

The template contract's Table 7 assigns neutral workspace-to-template preparation to Dinah. The seven operation calls above apply a package; they do not supply the inventory and independent validation that a person needs before producing one. Two additional App calls fill that gap. They are bound to the trusted page path with the person's authority, require no calling chat and perform no writes. They do not expose or weaken `teamCaller` or the chat-scoped team actions.

| Call | Input | Result |
| --- | --- | --- |
| `InventoryWorkspaceTemplate` | Explicit registered workspace ID; optional selected lead and source handles; relative folder cursor and page size. | A bounded, revision-stamped inventory with template-shaped source and role candidates, relative folder/file choices, item IDs, omissions and findings. It reads local saved state and the selected workspace's local folders; it opens no chat, runs no turn and performs no provider history discovery or remote access check. |
| `ValidateWorkspaceTemplate` | Package bytes, with no target folder or workspace. | The shared package validator's template digest, item IDs and findings. This is a pure call: it reads no target, checks no site, allocates no operation and issues no confirmation token. |

The explicit workspace ID binds Inventory to one workspace; changing the selected workspace in the page cannot retarget an in-flight call. The private response envelope may carry opaque selection handles and a freshness stamp, but the template-shaped projection contains no session, bus, logical chat, workspace or source registry IDs, no absolute paths and no contents forbidden by the template contract's Table 5. Inventory is not a workspace export. It never reads conversation bodies, bus messages, trusted links, credentials or agent instruction files to build the projection.

Source candidates are selected explicitly by the person. Local folder sources are omitted from the portable template; the main folder is chosen when applying it. Registered kinds serialize through their existing Export/Read rules, projecting only the template's locator, connection identifier and other allowed fields. Unknown kinds or kinds unable to produce a permitted representation return an omission/finding instead of unchecked opaque data. Personal or unselected sources do not enter a completed template. Free text still needs the publisher's review, as Table 5 already states; Inventory cannot prove that a title or remit contains no secret.

The folder chooser enumerates source-relative paths only, using the existing containment, hidden/link and stock-file write-policy rules. It does not read file bodies merely to list candidates. Enumeration is paged at 200 entries, capped at depth 8 and 2,000 candidate entries per inventory, with an explicit truncated finding and cursor rather than a complete-tree claim. Stock-file selection and any later byte read must revalidate the reference and resource revision under the package's existing size limits. None of these preparation calls saves or publishes a package.

Roles reuse `describe@1`'s local traversal and saved-settings readers behind a separate person-authorised boundary, without calling its complete response builder. Only stored remits are included; legacy remits recoverable only from group messages are omitted with a finding. They are projected into template role IDs, lead-role relations, titles, remits, program, model and permitted non-mode settings. Runtime identities, permission modes, task receipts and conversation state are omitted. A workspace with multiple independent teams offers explicit lead selection; it never silently joins those teams. A foreign-workspace relation, cycle or unresolved role produces a finding and cannot become a valid projected team. Item IDs stay stable across revisions of the same inventory and are preserved by package validation and planning; registry identities never become template item IDs.

Validation and Plan use one package decoder and structural/item validator, including archive bounds, hashes, safe paths, forbidden content and team topology. For identical package bytes they return identical item IDs and package-level findings. Plan adds target/precondition findings and explicit source checks; those environment-dependent findings are not claimed by target-free validation. A validation result neither reserves a destination nor authorizes Begin.

A registered source kind's existing `Check(context.Context, ExportSource)` can be called directly by a host adapter that already holds that kind and its source representation; this addendum adds no checking call, adapter or access-check machinery.

Preparation returns bounded findings to the trusted page only. It logs no package bodies, folder inventory, credentials or raw source response. A normal agent invocation cannot obtain person authority by supplying a workspace ID or a copied response. All writes remain behind the accepted Begin/Resume confirmation and the operation record. No publication, template storage policy or product-specific classification is added by this addendum.

### Preparation Delivery Estimate

The two calls add an estimated 10 to 14 focused working hours between Stage A and Stage B. Inventory's sanitized source/team projection and freshness checks account for most of the new work; Validate reuses Stage A's decoder and validator. Verification covers no-write behaviour, cross-workspace refusal, forbidden-field omission, multiple teams, stable item IDs, paging/truncation, stale inventory and cancellation. Pure validation must make no access-check, resource-provider or filesystem callback, and comparison tests must prove its shared findings match Plan.

Paul approved the reordered plan on 28 November 2026 with the words, "Yes, approved. Go with the reordered plan." The working order is Stage A handed over by **1 December at 18:00 Singapore time**, the two preparation calls by **2 December at 18:00**, and Stage B by **4 December at 18:00**. Each stage is due to be installed by **21:00 on its handoff day** through the integration procedure. The 29 November parser/journal checkpoint stands. This supersedes the earlier preparation handoff of 4 December and Stage B handoff of 3 December. The handoffs contain tested host calls; a preparation screen and package save/publish workflow are outside them. No preparation call is implemented by this documentation change.

## Preparation File Reads and Inventory Wire Types

The existing `ReadWorkspaceResource` and `ReadWorkspaceMountExpected` page calls return text representations. The internal local resource provider can read binary blobs, but there is no person-authorised page call that binds such a read to an inventory selection and its freshness evidence. Those text calls cannot package arbitrary stock files safely under this contract.

The preparation surface therefore adds `ReadWorkspaceTemplateFiles`. It reads only explicitly selected local stock files from a current inventory, returns their binary bytes and portable identity, and writes nothing. Inventory and Validate remain as specified above. This addition supplies no package storage, publication or remote source access.

### Inventory Request and Result

The following Go types freeze the JSON envelope for the first preparation implementation. The source and role declarations use the template format's field names and types from Tables 2 and 4 of `workspace-template-contract.md`. In the types below, `TemplateSource`, `TemplateRole`, `TemplateGroup` and `TemplateTeam` mean those portable declarations, including their additive unknown-field preservation; they contain no runtime registry identities. This contract uses `[]byte` for binary data, which Go's JSON encoding represents as base64 strings.

```go
type TemplateInventoryRequest struct {
    WorkspaceID    string   `json:"workspaceId"`
    InventoryID    string   `json:"inventoryId,omitempty"`
    Freshness      string   `json:"freshness,omitempty"`
    SourceHandles  []string `json:"sourceHandles,omitempty"`
    LeadHandle     string   `json:"leadHandle,omitempty"`
    FolderCursor   string   `json:"folderCursor,omitempty"`
    PageSize       int      `json:"pageSize,omitempty"`
    PrepareFiles   []string `json:"prepareFiles,omitempty"`
}

type TemplateInventory struct {
    Version        int                       `json:"version"`
    InventoryID    string                    `json:"inventoryId"`
    WorkspaceID    string                    `json:"workspaceId"`
    Freshness      string                    `json:"freshness"`
    Sources        []TemplateInventorySource `json:"sources"`
    Teams          []TemplateInventoryTeam   `json:"teams"`
    Team           *TemplateTeam             `json:"team,omitempty"`
    Files          []TemplateInventoryFile   `json:"files"`
    ListingIncluded bool                     `json:"listingIncluded"`
    FolderRevision string                    `json:"folderRevision"`
    PreparedFiles  []TemplateInventoryFile   `json:"preparedFiles"`
    NextCursor     string                    `json:"nextCursor,omitempty"`
    Truncated      bool                      `json:"truncated"`
    Findings       []TemplateInventoryFinding `json:"findings"`
}

type TemplateInventorySource struct {
    Handle         string         `json:"handle"`
    Selected       bool           `json:"selected"`
    Source         TemplateSource `json:"source"`
}

type TemplateInventoryTeam struct {
    Handle         string `json:"handle"`
    Title          string `json:"title"`
    Selected       bool   `json:"selected"`
}

type TemplateInventoryFile struct {
    Handle         string `json:"handle"`
    ItemID         string `json:"itemId"`
    RelativePath   string `json:"relativePath"`
    Directory      bool   `json:"directory"`
    Size           int64  `json:"size"`
    ModifiedAt     string `json:"modifiedAt,omitempty"`
    Selectable     bool   `json:"selectable"`
    Prepared       bool   `json:"prepared"`
    Revision       string `json:"revision,omitempty"`
}

type TemplateInventoryFinding struct {
    ItemID         string `json:"itemId,omitempty"`
    Code           string `json:"code"`
    Reason         string `json:"reason"`
}
```

Version is 1. Arrays are present even when empty. `Team` is present only for an explicitly selected valid lead. The Teams list supplies choices without exposing logical chat IDs. Sources contains permitted candidates; only selected candidates may enter a completed template. File rows refer only to the selected workspace's primary local folder, so RelativePath has one unambiguous portable root. The wrapper's WorkspaceID and opaque handles are private UI state and are never serialized into the portable template. Source candidate names and team titles are display text, never identity.

An initial call supplies WorkspaceID. Later paging, selection and preparation calls supply the returned InventoryID and Freshness. Cursors bind the inventory, workspace, primary local folder mapping and folder-listing revision. Source and team selections are separate from that listing identity. PageSize defaults to 200 and is limited to 200. The existing depth 8 and 2,000-candidate limits remain. A later page does not invalidate earlier candidate handles. A selection change returns a new freshness stamp and preserves item IDs and handles for unchanged candidates; callers use the latest stamp for subsequent calls.

Listing candidates reads metadata only. Size and ModifiedAt do not prove a content revision. To prepare selected stock files, the person calls Inventory again with their handles in PrepareFiles. For those selections only, the host reads bounded bytes and records their SHA-256 revisions and workspace-relative identities, returning Prepared=true and Revision. It retains the evidence and hashes, not the file bodies. Preparation revalidates the workspace/source mapping and contained relative path, and refuses a file that is now missing or unavailable. Content revision is established at this preparation read, rather than inferred from timestamps. Enumeration alone supplies no earlier content revision to compare. The first explicit selection therefore establishes the version the person is selecting; a later selection must match its previously prepared revision or be inventoried again.

PrepareFiles accepts at most 200 handles and reads at most 100 MiB in one call, with each file limited to `resource.MaxFile` (currently 50 MiB). A caller can prepare further batches without narrowing the supported file formats or the package's aggregate limits. A refused batch reports findings and supplies no successful preparation for its refused selections. Folder rows, hidden/system entries, links, agent instruction files and paths refused by the stock-file policy cannot become prepared file handles. Cancellation leaves no successful prepared result for incomplete reads.

### Inventory Listing Continuity

Changing the selected sources or team does not restart the local folder listing or invalidate FolderCursor. Those selections cannot change the primary local folder being enumerated. Preparing file batches likewise leaves the folder-listing revision unchanged. Inventory Freshness covers the complete reviewed selection and prepared evidence, while FolderRevision covers only the folder listing. The host validates both bindings when a request carries a cursor.

A listing revision changes when the host detects a candidate-tree change or the workspace's primary folder mapping changes. The listing is bounded enumeration with revalidation, rather than a filesystem snapshot. No cursor promises a stable live filesystem. File preparation and byte reads still perform their own containment, mapping and content checks.

**Table 19** *Inventory Identity and Continuation Rules*

| Value | Lifetime and caller rule |
| --- | --- |
| InventoryID | The ID identifies one host-held inventory. Selection changes, paging and preparation retain it. A replacement inventory has a new ID and cannot inherit cursors or handles from the old inventory. |
| ItemID | A file or folder's ID is worked out from its primary-folder-relative path and kind alone, so every inventory of the same folder gives it the same ID, in any run of the program and on any machine. That keeps a starter's file item IDs across its revisions, as the template contract requires. A changed content revision keeps the item ID but invalidates its prepared evidence. Source, role and group IDs are kept across inventories only when the caller gives the previous package, as Item IDs Kept From a Previous Revision says. |
| File handle | The opaque handle stays valid for an unchanged candidate within that inventory. It is never a portable item ID. A changed mapping, removed candidate or changed prepared content invalidates the handle and any associated read authority. The host returns a replacement handle only after fresh validation. The caller replaces the handle associated with an item ID; it never merges old handles into a new revision. |
| FolderCursor | The cursor belongs to InventoryID and FolderRevision, independently of source/team selection. It cannot move between inventories, workspaces or primary-folder mappings. |

A supplied cursor that is malformed, belongs to another inventory or names an obsolete folder revision returns a `folder_cursor_invalid` or `folder_cursor_stale` finding, as appropriate, together with the fresh first listing page for the explicitly requested authorised workspace. The response has ListingIncluded=true, the current FolderRevision and that page's NextCursor. The caller replaces its accumulated listing and continuation cursor. The host never follows the workspace identity encoded in an invalid cursor. An unauthorised workspace, invalid request shape or unavailable root remains a refused call or an explicit availability finding; cursor recovery cannot manufacture an empty successful listing for an unreadable root.

ListingIncluded distinguishes a listing update from an omitted listing. When it is true, Files, NextCursor and Truncated describe the returned page, including a genuinely empty page. When it is false, Files is empty and NextCursor is omitted; the caller preserves its existing page and cursor while adopting the response's current Freshness. PreparedFiles contains the requested preparation results independently of the listing. A preparation-only response normally has ListingIncluded=false, so preparing selected files does not accidentally clear the chooser. If preparation detects a stale listing or root mapping, the response instead supplies the finding and replacement first page, or reports that the root is unavailable.

Arrays remain present even when empty. FolderRevision is always present. A changed source/team selection may therefore update Sources, Team and Freshness without changing the listing the person was browsing. These rules replace the earlier cursor binding to the selected source and lead; they add no filesystem watch or remote source check. Verification must cover selection changes during paging, preparation-only responses, empty replacement pages, changed content under a stable item ID, stale and foreign cursors, and replacement inventories refusing old handles.

### Inventory Selection Updates

The preparation implementation uses the following selection semantics for an existing inventory. A non-null SourceHandles array replaces the complete source selection and LeadHandle together. An empty array clears the source selection, and an empty LeadHandle in that same update clears the selected lead. The host validates and applies this combined update atomically.

Omitted or null SourceHandles preserves the existing source selection. With that omission, a nonempty LeadHandle changes only the lead, while an empty or omitted LeadHandle preserves it. Paging and preparation calls that omit both selection fields preserve the complete selection. To clear only the lead, the caller resubmits the current source set with an empty LeadHandle.

For example, `{"sourceHandles":[],"leadHandle":""}` clears both selections, `{"leadHandle":"lead-handle"}` changes only the lead, and `{"prepareFiles":["file-handle"]}` preserves both selections while preparing the named file. These examples omit the required workspace, inventory and freshness fields for readability. A Go request encoder preserves non-nil empty source slices as explicit JSON arrays despite the field's omitempty tag; nil remains omitted. Tests exercise actual encoding and decoding of omitted, null, empty and populated arrays.

Only an effective selection change creates a new Freshness value. It preserves FolderRevision, stable candidate identities and a valid FolderCursor under the listing-continuity rules above. This clarification changes no frozen request fields or types.

### Selected File Read

```go
type ReadWorkspaceTemplateFilesRequest struct {
    WorkspaceID    string   `json:"workspaceId"`
    InventoryID    string   `json:"inventoryId"`
    Freshness      string   `json:"freshness"`
    FileHandles    []string `json:"fileHandles"`
}

type ReadWorkspaceTemplateFilesResult struct {
    InventoryID    string                    `json:"inventoryId"`
    Freshness      string                    `json:"freshness"`
    Files          []WorkspaceTemplateBytes  `json:"files"`
    Findings       []TemplateInventoryFinding `json:"findings"`
}

type WorkspaceTemplateBytes struct {
    ItemID         string `json:"itemId"`
    RelativePath   string `json:"relativePath"`
    Size           int64  `json:"size"`
    SHA256         string `json:"sha256"`
    Data           []byte `json:"data"`
}
```

This call is bound to the trusted page path, with no calling chat or applet action. It accepts at most 200 distinct prepared file handles and returns at most 100 MiB of decoded bytes per call. It keeps the same per-file limit, stock-file exclusions and containment policy as preparation. It accepts neither arbitrary paths nor a caller-provided expected hash in place of the host's saved evidence.

Before reading, the host checks the workspace, primary source and root mapping against the inventory, then resolves the selected relative identity through the same contained resource access. It reads the bytes under the size bound, verifies SHA-256 against the prepared revision, and revalidates the workspace/source mapping and path policy before accepting the result. A missing, changed-content, unavailable or forbidden file is refused with a finding. If any selected file fails, Files is empty for that batch; no partial bundle is represented as successful. Revision means SHA-256 of the observed bytes, as in the existing resource contract. A byte-identical replacement has the same content revision. This call does not promise an atomic filesystem snapshot against arbitrary concurrent external writers, or a history of deletion and recreation between reads.

A stale or unknown inventory returns `stale_inventory`; a file not prepared returns `file_not_prepared`; other per-item codes are `file_changed`, `file_missing`, `path_refused`, `file_unavailable` and `limit_exceeded`. Findings contain host-owned text and no raw provider errors. Restarting the window invalidates its opaque inventory handles and requires a new inventory. Package validation subsequently checks the returned stock bytes and their declared hashes again.

The response contains no absolute path, source registry ID or chat identity. Neither preparation nor the selected read logs file bodies or returns them to a chat, export or diagnostic bundle. The caller assembles the portable package from the selected declarations and returned bytes in its own person-authorised flow. Dinah creates no central copy.

### Effect on Delivery

The selected-read addition is estimated at one to two focused working hours, reusing Stage A's bounded file inspection and hashing. It consumes the preparation stage's remaining reserve. The current handoff targets remain Stage A on 1 December 2026 at about 02:45 Singapore time, preparation on 1 December at about 18:45, and Stage B on 2 December at about 20:45. Stage A's scope is unchanged. The preparation gate adds binary round trips, changed or removed selected files, root retargeting, stale handles, batch limits and no-write tests. Any loss of the remaining reserve is reported immediately.

## In-Process Preparation Port

There is no existing Go entry point that combines binary stock-file reads with the inventory's prepared handles and personal confirmation. `localfs.Folder.ReadBlob` supplies bounded local bytes, and registered window services receive host ports today, but neither is authority to read the person's selected inventory files. `App.CallService` forwards an ordinary context and JSON arguments; it does not carry such a confirmation.

The preparation implementation adds one host-owned read service. The page-path binding and trusted Go adapters both use that service and its existing checks. A registered consumer receives this narrow port through trusted window-service composition:

The complete `TemplatePreparationFiles` interface, including grant redemption and session reads, is defined under Single Redemption and the Go Port below.

The result's Data fields remain `[]byte` in Go. Only the page bridge serializes those fields to base64 when a page explicitly requests bytes. A Go publication adapter calls this port directly and does not send file bodies through the page. The port is bound by the host to the registered consumer's service identity; that identity is not supplied in the read request or taken from a chat.

The authority flow has four steps:

1. The trusted page submits the inventory ID, freshness stamp and prepared file-handle set that the person confirms. The host validates the current inventory and prepared revisions before issuing an unpredictable opaque grant token.
2. The host keeps the grant in its private window-scoped registry, bound to the registered consumer, workspace, inventory revision and confirmed handle set. It returns only the token to the trusted page. Confirmation is a separate person action; Inventory, Validate, ordinary CallService, agent requests and a copied result cannot issue a grant.
3. The page forwards that token when invoking its registered adapter. The adapter redeems it through its injected Go port for a bounded read session. The port looks up the host's registry entry and checks the bound consumer and selected set. Supplying a string, a boolean, a claimed person identity or a copied receipt never creates authority. A token absent from the host registry is refused.
4. The common read service revalidates the workspace/root mapping, prepared handles, hashes, exclusions and bounds already specified above. A token permits only the confirmed local reads. Publication, external writes and package storage retain their own authority requirements.

The page and Go bindings redeem the same kind of grant and then pass the read session separately from the ReadWorkspaceTemplateFilesRequest body. A read without a valid session returns no bytes. A grant issued for another consumer, workspace, inventory revision or handle set cannot be redeemed. The five-minute redemption deadline and the started session's thirty-minute lifetime are specified below. A new inventory freshness stamp requires a fresh confirmation. Ordinary paging does not change the stamp or revoke a valid grant or session.

One read session covers bounded batches within the grant's confirmed handle set. Each batch repeats the freshness and hash checks. Consumed handles cannot be retried, as specified below. The service keeps grant metadata and hashes only; it does not cache returned file bodies. Concurrent calls cannot extend a grant or use it through another registered consumer. Product code can forward a host-issued token but cannot mint a grant by constructing request data. No agent-facing capability or arbitrary-path Go port is added.

This port is part of the selected-file read implementation, rather than a second reader. Its additional effort is estimated at less than one focused hour and stays within the preparation work's current one-to-two-hour allowance for the selected-read addition. Preparation remains targeted for 1 December 2026 at about 18:45 Singapore time. Tests add the Go binary path, missing or forged grants, consumer/workspace/handle mismatch, expiry and revocation, and parity with the page read's checks. Stage A is unchanged.

## Confirmation and Bounded Read Sessions

This section refines the grant lifecycle above. One confirmation covers the complete selected set. Its grant is redeemed once to open a read session; it is not reused as a token on individual read calls. The five-minute limit is the deadline to open that session. A started session has its own fixed thirty-minute deadline and ends earlier when all its handles have been returned successfully. These rules replace the earlier statement that each batch uses the original grant for five minutes.

### Grant Issuance

The exact page call is `ConfirmWorkspaceTemplateFileRead`. It is available only through the trusted page confirmation path and has the following request and result:

```go
type ConfirmWorkspaceTemplateFileReadRequest struct {
    Consumer       string   `json:"consumer"`
    WorkspaceID    string   `json:"workspaceId"`
    InventoryID    string   `json:"inventoryId"`
    Freshness      string   `json:"freshness"`
    FileHandles    []string `json:"fileHandles"`
}

type WorkspaceTemplateFileReadGrant struct {
    Grant          string `json:"grant"`
    InventoryID    string `json:"inventoryId"`
    Freshness      string `json:"freshness"`
    RedeemBy       string `json:"redeemBy"`
    SelectedCount  int    `json:"selectedCount"`
}
```

Consumer is a registered trusted service identity with the injected preparation port. The host validates it against the confirmation path's registered consumer binding. It never takes a consumer identity from an agent invocation or a claimed person field. All handles must be distinct, current and prepared within that inventory. The selected set is bounded by the existing 2,000-candidate inventory limit and the package's aggregate limits, rather than by one read call's 200-handle or 100 MiB limits. Invalid input issues no grant. RedeemBy is the host-recorded UTC RFC 3339 deadline, five minutes after issuance; callers cannot supply or extend it.

The person's activation of a confirmation control in the trusted page is the authority. A single Continue action after selecting stock files can confirm the whole selected set. There is no prompt for each file or batch. The host-owned confirmation handler issues the grant for that action; page load, timers, selection changes or ordinary scripted calls do not confirm anything. No request field named confirmed, person or equivalent is accepted as evidence. Ordinary agent, applet and service-call surfaces expose no grant issuer. The Go read port cannot issue a grant.

This is the application's trusted-page authority boundary. It does not claim to prove that operating-system input was physically generated by a human rather than automation. No browser event flag is treated as that stronger proof. Product code implementing the trusted confirmation handler remains inside the trust boundary, as it does for the existing person-only page operations.

### Single Redemption and the Go Port

The exact page call to redeem a grant is `BeginWorkspaceTemplateFileRead`. The injected Go port has the same method, preserving typed results without page serialization:

```go
type BeginWorkspaceTemplateFileReadRequest struct {
    Grant          string `json:"grant"`
    WorkspaceID    string `json:"workspaceId"`
    InventoryID    string `json:"inventoryId"`
    Freshness      string `json:"freshness"`
}

type WorkspaceTemplateFileReadSession struct {
    Session        string `json:"session"`
    InventoryID    string `json:"inventoryId"`
    Freshness      string `json:"freshness"`
    ReadBy         string `json:"readBy"`
    Remaining      int    `json:"remaining"`
}

type TemplatePreparationFiles interface {
    BeginWorkspaceTemplateFileRead(
        ctx context.Context,
        request BeginWorkspaceTemplateFileReadRequest,
    ) (WorkspaceTemplateFileReadSession, error)

    ReadWorkspaceTemplateFiles(
        ctx context.Context,
        session string,
        request ReadWorkspaceTemplateFilesRequest,
    ) (ReadWorkspaceTemplateFilesResult, error)
}
```

Redemption atomically changes the private grant from issued to redeemed and returns an unpredictable session token bound to that same consumer and exact handle set. Two consumers or concurrent requests cannot redeem it twice. A repeated redemption returns `grant_used`; an unissued, expired or mismatched grant returns `not_authorized`. The host never takes a session deadline or an extended selection from the caller. ReadBy is fixed at thirty minutes after successful redemption, expressed in UTC RFC 3339. Expiry of RedeemBy after successful redemption has no effect on the session.

The page binding and Go adapter pass the returned session token separately from the existing read request. Every read contains at most 200 handles and at most 100 MiB of decoded bytes. The common service checks that every handle belongs to the confirmed set and has not already been read or reserved by an in-flight batch. It reserves the batch atomically, revalidates the inventory, source/root mapping, file exclusions and prepared content hashes, and returns Files only if the whole batch succeeds. A successful batch marks every returned handle consumed before returning. A consumed handle returns `already_read`; a handle in another active batch returns `busy`. Handles outside the confirmed set are refused. No caller value resets these states.

A failed batch returns no bytes and consumes no successful handle. Cancellation releases its reservations. A stale inventory, changed source/root mapping or explicit withdrawal revokes the session. A failed file freshness check requires renewed inventory and confirmation for that file; no failure silently refreshes its hash. If a caller loses a successful response after handles were consumed, those handles cannot be read again through that session. The caller needs a fresh confirmation; the host does not retain file bodies to replay a response.

Completion, thirty-minute expiry, withdrawal or window close ends the session. The session and grant are private window state, are not exported or included in diagnostics, and cannot survive a restart. Reads check the fixed host deadline and remaining handles on every call. The service keeps only metadata, hashes and consumed/reserved handle state, never returned file bodies.

### Ownership of Returned Bytes and Delivery

After a successful read, the Go caller owns the returned byte slices and the SHA-256 hashes Dinah checked. The caller may retain those bytes unchanged for later package assembly or publication. Expiry or revocation of a grant or session does not withdraw bytes already returned, and the caller must not silently replace them with a later reread. Publication remains a separately authorised operation. This read session grants no external write authority.

The session model supports a selection larger than one read call without extra prompts. It adds no file-format restriction and changes no Stage A work. The preparation target remains 1 December 2026 at about 18:45 Singapore time; the selected-read estimate includes the bounded host-owned session bookkeeping. Verification adds concurrent redemption, concurrent or repeated handle reads, fixed expiry, successful-byte retention and multi-batch selection. This section supersedes incompatible grant retry or lifetime wording earlier in the addendum.

## In-Process Planning Port

A registered Go adapter needs to plan a package it has already retrieved and verified without sending its bytes through the page. Stage A has an internal Go planner, but its application binding is currently page-only. The preparation implementation supplies a narrow window-scoped port through trusted host composition. It shares the operation service used by that window's page.

The following interface belongs in `internal/workspaceops`, alongside the existing `PlanRequest` and `Review` types:

```go
type PlanningPort interface {
    PlanWorkspaceOperation(
        ctx context.Context,
        request PlanRequest,
        packageBytes []byte,
    ) (Review, error)
}
```

The request and result are the existing operation types without a parallel schema. `Review` embeds `Plan` and contains `Actions []Action`; each `Action` has `Kind string` and `Token string`, serialized as `kind` and `token`. The ordinary plan fields, digest, findings and action tokens retain their page representation. This interface adds no Begin, Resume, Stop, confirmation or file-read method.

The host injects an implementation into the registered adapter when composing its window service. The adapter receives neither the application object nor `*workspaceops.Service`, whose larger method set includes execution. No agent-facing registry entry or caller-selected service identity grants access to this port. A port belongs to its host window and becomes unavailable when that window closes.

Both the existing page PlanWorkspaceOperation binding and this port call one shared application planning function. That function performs the same target normalization, observes the same current workspace state, and calls the existing planner and template reader. A caller's prior verification does not replace Dinah's package validation. There is one validator implementation and one set of conflict and freshness checks. No second validator, package handle registry or new package staging store is required.

The caller passes a complete immutable byte slice and must not mutate it during the call. The host checks the encoded-package admission limit in the 30 November 2026 addendum below before copying it, takes an owned copy, and uses that copy for validation and planning. Its existing review cache retains an independent package copy and plan, with the existing five-minute expiry and 64-review bound. The adapter may release or change its own bytes after the call returns. No package bytes appear in the Review result, and planning creates no durable operation or target files.

The review reaches the page through the existing service result path:

1. The trusted page calls its registered adapter through CallService to retrieve and plan the package. The adapter obtains its bytes in Go and invokes its injected PlanningPort.
2. The host returns the normal Review to the adapter. The adapter returns that value as its service result, optionally inside its own result envelope. CallService serializes the review to JSON for the calling page. The package bodies remain in Go.
3. The page displays that review and retains its digest and action token. Only the person's separate Begin or Resume action on the trusted page invokes the corresponding host page binding. The adapter cannot confirm or begin by returning a review, constructing a context, or presenting the token to PlanningPort.
4. Begin or Resume checks the host-held review, its expiry and digest, revalidates current state, and obtains confirmation through the existing private person path before admitting execution. An expired or stale review requires a fresh plan and review by the person.

A plan token identifies a reviewed package and choices; it supplies no execution authority. The Go caller's context carries cancellation only and is never promoted into the private person context. The host also cancels planning when its window closes. The trusted page path remains the accepted authority boundary; this interface makes no claim to distinguish a physical click from page automation.

The shared operation service admits at most four planning calls at once across page and Go consumers. A further call receives `planning_busy` immediately. This bound includes packages at or below 16 MiB and plans without a template package. Packages above 16 MiB also require one of the two large-plan slots specified by the admission addendum. The total-plan check runs first, so `planning_busy` takes precedence when both limits are full. No waiting queue is created by Plan.

For either `planning_busy` or `large_plan_busy`, the wizard offers the person's Plan Again action and performs no automatic retry. A retry can be admitted after the relevant active call returns, including after its cancellation or failure releases its slot. A large package needs capacity under both limits. The same package and choices may be submitted again; admission does not promise that validation, target checks or review retention will succeed. A refused call produces no review and grants no execution authority.

Errors use the existing operation Problem codes and public error filtering, including invalid_target and invalid_package. Closing the bound window returns not_authorized before starting a new plan. The implementation gate covers the binary Go path, equivalent page and Go reviews for the same inputs and state, malformed and oversized packages, target normalization, retained-byte independence, cancellation, window closure, token expiry and refusal of execution without the person path. Returned tokens must resolve in the same operation service that receives the page's later Begin or Resume.

This addition is estimated at less than one focused working hour because the planner, review cache and service-result transport already exist. Stage A's handed-over implementation is unchanged. The preparation handoff remains 1 December 2026 at about 18:45 Singapore time, followed by Stage B on 2 December at about 20:45. Any implementation finding that threatens those dates is reported immediately.

### Portable Team Allowance Sets

Dinah Team Lead decided this addition on 30 November 2026. Each object in TemplateTeam.Budgets has the following shape:

```json
{"lead":"lead-role","allowances":[{"provider":"example-provider","allowance":10}]}
```

The lead resolves to a portable role ID in the same template. Providers are unique within each allowance set. Each allowance is a required nonnegative whole count, including zero, in that provider's effective unit when applied. An empty allowances array represents an empty set. The portable object contains no machine-local chat ID or stored provider unit. Unknown fields in this frozen allowance object are refused, rather than preserved as opaque runtime metadata. Availability of a provider remains a separate planning finding.

The shared decoder accepts the valid object above when lead-role exists. Its negative fixtures include an unknown lead, duplicate providers within the set, a negative count, a fractional count, a missing count, a stored unit and a machine-local chat identity. Each fixture is rejected by the decoder. The previous test-only amount field established no public allowance schema and is replaced by this explicit object.

### Portable Plan Item Identifiers

This clarification freezes the identifiers already returned by validation and planning. A source, stock file, role or group uses its declared portable `id`. A directory uses `directory:` followed by its portable relative path. The nth object in `team.budgets` uses `@budget:<n>`, where n is its zero-based array index written as decimal without leading zeroes. For example, the first two allowance sets produce `@budget:0` and `@budget:1`. A budget plan item's `key` equals its `id`, and its kind is `budget`.

Each budget item identifies the whole portable allowance set, including its lead and all provider allowances. The individual provider entries do not have separate plan item IDs. The lead's portable role ID resolves the set's recipient, while provider names are keys within that set. Neither a bus session ID nor a stored provider unit contributes to an item ID.

These synthetic budget IDs are stable for an unchanged ordered `team.budgets` array. Validation and Plan return the same IDs for identical package bytes, regardless of target findings or a later plan revision for those bytes. The package digest and plan revision remain part of the caller's review binding. Reordering, inserting or removing allowance sets changes their index identity; callers must discard old item selections and reconcile against a fresh validation and plan for the changed package. The index is not a cross-package identity guarantee, and a consumer must not carry `@budget:0` into another package merely because the string matches.

When the template omits its team, validation and Plan emit no role, group or budget items. They do not synthesize a default lead, an empty budget item or an unavailable-team finding. Source, directory and stock-file items remain subject to their normal checks. This is the existing behavior of a no-team plan and requires no provider choice or program launch.

For a team-level inventory finding, Finding.ItemID equals that team's Team.Handle, including when the team is invalid and has no Team body. This is private picker state. The handle is opaque, valid only in the issuing inventory candidate revision, and never derived from a chat or session ID. Selecting an invalid handle is refused with that team's own finding. A replacement candidate revision invalidates the old handles. Team titles are never identity. The same-title fixture contains two invalid teams and verifies row-specific findings and refusal for both.

## Template Package Admission Limits

This addition was decided by Dinah Team Lead on 30 November 2026. It supplies the encoded-input and retained-memory admission rules required by the preparation and planning ports. It adds template-specific decoded limits without changing general workspace archive imports.

### Encoded and Decoded Package Limits

`MaxTemplatePackageBytes = 128 << 20` is the encoded package byte ceiling. `ReadTemplate` checks the input length at entry, before archive inspection or cloning. `PlanningPort` checks the same ceiling before taking its owned input copy. Equality is accepted. The existing 8 MiB template-document limit and 100 MiB selected-file read-batch limit remain independent. The page bridge's HTTP-envelope limit remains separate, including its JSON and base64 overhead; it is not a shared Go package limit.

`MaxTemplateContentsBytes = 128 << 20` is checked independently against both of these collections:

- The sum of every inflated archive entry, including `template.json`.
- The document bytes plus the decoded size of every declared stock file as materialized, counting repeated hashes and inline files for each file item.

Both checks use overflow-safe sums. The archive reader refuses an entry before allocating bytes that would cross its aggregate limit and retains the existing per-entry checks. The second check runs before the stock-file clone loop. Equality is accepted in both cases. Each collection is bounded to 128 MiB, roughly 256 MiB together. These limits are not a process-heap guarantee; encoded copies, plan representations, validation allocations and allocator overhead also consume memory.

The current reader holds inflated entries in memory and clones each declared stock file into its package. It does not stream those collections to disk. Counting each materialized file prevents multiple declarations of one archive hash from escaping the second bound. The general workspace archive retains its existing 16 GiB aggregate inflated-content limit; that constant is not the template memory safeguard.

### Review Retention and Concurrent Planning

All saved reviews in the shared operation service have one aggregate 512 MiB budget for package and plan bytes, alongside the existing 64-review count. The accounting charge for a review is its owned encoded-package length plus the UTF-8 byte length of its serialized Plan JSON. This is a deterministic content-byte charge, not a measurement of Go heap use. Admission, expiry accounting and insertion are synchronized so concurrent consumers cannot exceed the shared budget. A review that would exceed either retention limit is refused and is not inserted. No older unexpired review is silently evicted to make room.

At most two plans whose encoded packages are greater than 16 MiB may be in progress at once across consumers, including page and injected Go callers. A further large call is refused immediately when those two slots are occupied. The slot covers owned copying, validation, planning and review-retention admission, and is released on every success, refusal, error or cancellation. Equality at 16 MiB does not consume a large-plan slot.

The two-large-plan limit bounds concurrent large-plan work. The decoded-content limits alone are per-package bounds; smaller encoded inputs still remain subject to the host's bounded admission and the same decoded checks. None of these limits promises a whole-process memory ceiling.

### Classified Refusals and Retry

The shared reader and planning surfaces expose the following distinct findings. Planning preserves their classification through the public error path instead of reducing all size refusals to an undifferentiated `invalid_package`. Every refusal retains no new review.

| Finding | Condition | Retry condition |
| --- | --- | --- |
| `encoded_package_limit` | The encoded package exceeds 128 MiB. | The encoded package must become smaller or the contract limit must change. Repeating the same input does not help. |
| `decoded_contents_limit` | Either decoded collection exceeds 128 MiB. | The selected decoded content or repeated materializations must decrease, or the contract limit must change. Recompressing identical content does not help. |
| `review_budget_exceeded` | The proposed review would exceed the shared 512 MiB retained-byte budget or the 64-review count. | Retained capacity must be freed through review expiry or a supported release, or the proposed review must become smaller. An unchanged immediate retry cannot succeed while capacity remains unchanged. |
| `planning_busy` | Four plans of any package size are active in the shared service. This check precedes large-package admission. | The person may choose Plan Again after any active plan releases its slot. A large package must also fit the large-plan limit. The wizard does not retry automatically. |
| `large_plan_busy` | Fewer than four plans are active, but two packages greater than 16 MiB already hold the large-plan slots. | The person may choose Plan Again after an active large plan releases its slot, provided total-plan capacity is also available. No package change is required, and the wizard does not retry automatically. |

Tests cover equality and over-limit boundaries through the decoder and Go port, padded ZIPs, both decoded collections, repeated hashes and inline files, and no retained review after refusal. A multi-consumer fixture verifies the shared retention budget and large-plan slots. Cancellation and failures must release reservations. Existing per-file and document limits continue to apply when all new aggregate checks pass.

## Stage B as Built

Stage B was built on 7 December 2026, on Software Director's instruction to build the smallest scope that lets a downstream wizard create a workspace with its team. This section records where the build departs from Mechanism 1 and Mechanism 2 above, and what it leaves for later. The calls, the representation and the error codes above are unchanged, except for the additions listed in Table 20.

**Table 20** *Stage B Departures From the Accepted Design*

| Design above | As built | Why |
| --- | --- | --- |
| Each role's chat is made through the task host's `OpenChat`, under a registered `dinah.workspace-setup` window service whose `Confirm` hook accepts the team steps' review. | Each role's chat is made directly through `SessionLifecycle.NewRecorded`, with the operation record as the receipt owner. The record writes the dispatch obligation before the program is asked for a session and the chat at the first documented success boundary, as docs/design/recorded-session-allocation.md permits for any durable owner. No window service is registered and no task host review is opened. | The task host added a second confirmation path, a review of at most 256 operations and a 24-hour deadline, none of which a team needs. There is still one receipt owner for each kind of step. The person's confirmation of the whole plan remains the only authority, as Decision 1 requires. |
| A role receipt's `allocation` holds the task host receipt ID. | The receipt (Table 4) is the item's `role` object: `dispatched`, `notCreated`, `chat`, `busId`, `lead`, `leadChat`, `teamRoom`, `program`, `model`, `notApplied` and `settled`. The representation's `roles` map repeats it by role ID. | The record owns the receipt, so it keeps the receipt itself. |
| Groups use a new bus table `room_origins`. | Groups and briefs use one bus table, `operation_origins`, keyed by operation ID and item ID, written in the same transaction as the room or the message. It is made when first used and changes no bus schema version, so an older build ignores it. | One keyed table serves both steps, and no migration is needed. |
| A role's requested model and settings are applied, and refusals are listed. | A role's model (the person's choice, or the role's `model`) is the plan item's `model`. It is applied once the role's chat is made, when the program offers it. Before the person confirms, a model missing from the program's last saved option list is listed in the plan item's `notApplied`, by name. It is never a blocker. The chat's own list decides at creation, and only a model the chat refuses is in the receipt's `notApplied`, by name, with the model the chat keeps. Per-role settings are not applied, and each one requested is listed in `notApplied` before the person confirms and again in the receipt. The role's program (the role's `provider`, or the person's choice) is honoured. | A program lists its models only for a chat, so the saved list is the best the plan can read (Software Director, 8 December 2026). Settings remain a scope cut. |
| Allowances are set from `team.budgets`. | Each allowance set is planned as a declined item with the reason "Team allowances are not applied in this build." | Scope cut. |
| Creation never starts a turn (Decision 3). | A role's brief may be sent once, after the team and the applied template are recorded, when the person asks for it with `choices[<roleID>].brief`. The plan item is `@brief:<roleID>`, kind `brief`. The send and its key commit together, so a retry never sends twice. | Paul approved the downstream wizard's first-research checkbox on 7 December 2026. The send is opt-in; without the choice, no turn starts. |

The additions to the call surface are `SettleOperationItem(operation, item, resolution, chat, token)`, a `settle` action with its `item` and `resolutions` in the representation, and the plan choice `brief`. Settlement is offered only for a role whose program was asked for a session and returned neither a session nor proof that none was made. Resume is absent until every such role is settled. `use-chat` accepts a chat of the operation's workspace that reports to no lead. `not-made` lets the next Resume allocate again. `leave-out` declines the role, and a member under it then fails with `lead_missing` until the person leaves that member out too.

A role whose chat was received but not yet placed is resumed with that chat. The next attempt renames it, places it and records it, and never asks for another session. A group whose title another group already has is refused with `group_title_taken` rather than joined. Two tests carry the correctness proof: one creates a workspace with a lead, a member, a nested member, a group and the lead's brief; the other interrupts the operation after a role's chat is received, after the group is made and after the brief is sent, and proves that Resume makes no second chat, group or brief.

The following remain for later: per-role settings, allowances, splitting a team across task host reviews, a chat picker for `use-chat` that lists only chats made after the intent was written, and tests for settlement and for a role whose program is not installed.

## Addendum: Item IDs Kept From a Previous Revision

The template contract says each item's ID is kept across a template's revisions, so that an update can tell a changed item from a new one. Preparation did not keep them. Source and role IDs depend on a key that is new at each start of the program, and a starter's next revision may be prepared on another computer where every local identity is different. Software Director approved this addition on 9 December 2026, so that the host keeps item IDs for every product and no product's package builder has to carry them over itself.

### The Previous Package in the Request

`TemplateInventoryRequest` gains two optional fields, `templateId` and `previousPackage`. The second holds the package bytes of the revision being replaced. Both are given together on the call that starts an inventory, the call with a WorkspaceID and no InventoryID. A later call on that inventory keeps the same previous package and may not give either field; such a call is refused with `previous_package_fixed`. To use a different previous package, the caller starts a new inventory.

```go
type TemplateInventoryRequest struct {
    // ... the fields above, unchanged ...
    TemplateID      string `json:"templateId,omitempty"`
    PreviousPackage []byte `json:"previousPackage,omitempty"`
}
```

The host reads the previous package with the shared package decoder and validator, under the admission limits in Template Package Admission Limits. A package that fails validation is refused with `previous_package_invalid` and no inventory is made. The host keeps only the previous package's item IDs and the facts used to match them, never its file bodies.

A previous package is accepted only when its `id` equals `templateId`. Otherwise the call is refused with `previous_package_mismatch` and no inventory is made. The host does not guess which starter a package belongs to. It cannot check which workspace a package was prepared from, because a workspace's ID is local to one computer and is never written into a package; the starter's own `id` is the identity that both revisions share, and it is the one the host checks.

### How Items Are Matched

Each item in the new inventory is matched against the previous package's items of the same kind, and a matched item takes the previous item's ID (Table 21). An item with no match keeps the ID the host would otherwise give it. Each previous ID is given to at most one new item, and a match is made only when it is unambiguous. When two new items could take the same previous ID, neither takes it.

Before any rule in Table 21, a source, role or group whose own ID already equals one of the previous package's IDs keeps it. That happens when both revisions are prepared in one run of the program, where the host gives the same item the same ID each time, and it stops a match by title from handing that ID to a different item.

**Table 21** *Matching Rules for Item IDs Kept From a Previous Package*

| Kind | Matched by | Not matched |
| --- | --- | --- |
| Stock file | The same relative path. | A file at a new path. Its ID is the path-derived ID in Table 19. |
| Directory | Nothing to carry. A directory's plan item ID is `directory:` and its path, which is already stable. | |
| Source | First the same kind and an equal locator, compared as canonical JSON. Then, among sources still unmatched, the same kind and name, when exactly one previous and one new source share them. | A source whose kind changed, or whose locator and name both changed. |
| Lead role | The previous package's lead. A team has one lead, so the lead always keeps its ID. | |
| Member role | Matched from the lead downwards. First a member with the same title under a lead that was itself matched to that member's previous lead. Then the same title anywhere in the team, when that title is unique on both sides, which covers a move. Then, under a matched lead with exactly one unmatched member on each side, those two members, which covers a rename in place. The three rules repeat until none matches anything more, so a matched member's own members can then match. | A member that was renamed and moved to a different lead at once. |
| Group | The same title, when unique on both sides. | A group whose title changed. |
| Allowance set | Nothing to carry. Its `@budget:<n>` ID is its position, as Portable Plan Item Identifiers says. | |

*Note.* Titles and names are compared after trimming spaces at the ends, and are case-sensitive.

A member role that was renamed and moved to a different lead in the same revision is not matched. The update reads it as one role removed and another added, and lists it under Suggested Removal and Added, where the person decides. The same holds for a source whose locator and name both changed, and for a group that was renamed. No other information in either package identifies these items, so the host does not guess.

An item of the previous package that matches nothing in the new inventory is not reported by the inventory. The update plan's comparison of the two revisions already lists it under Suggested Removal.

### What Does Not Change

The template format, validation, planning and the update categories are unchanged. The preparation roles port (List, Evidence and SaveRemit) keeps its own role IDs, which are how it finds each role's chat. Those IDs and the role IDs in an inventory's team are separate, and a caller must not pass one where the other is expected. An inventory started without a previous package behaves as before. The matched IDs are portable IDs that the previous package already contained, so no local identity enters the new package. A product that has carried IDs over in its own package builder can stop once its Dinah base contains this addition.
