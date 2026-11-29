# Wizard host build plan

The accepted contract is `docs/design/wizard-host-contract.md`, received on master `77b85cd4` from contract head `46adbb2d`. Implementation belongs on `engine/wizard-host` in the adjacent `dinah-wizard-host` worktree. The contract remains the source of authority; this record sizes its implementation and does not change it.

## Delivery estimate pending renewed approval

The person approved starting on 29 November 2026 at about 20:43 Singapore time. Implementation is proceeding in the order below. The earlier calendar dates below are historical and are superseded by this estimate. T is 29 November 2026 at 20:45 Singapore time for scheduling, with uninterrupted implementation priority and the current focused local checks followed by hosted full checks.

| Handoff | Elapsed from T | Increment after previous handoff |
|---|---|---|
| Stage A | 30 hours | 30 hours |
| Two preparation calls | 46 hours | 16 hours |
| Stage B | 72 hours | 26 hours |

These are handoff estimates, not installation promises. Hosted queue time, a red master or a discovered contract gap is reported separately as soon as it threatens a handoff. The first checkpoint is T plus 8 hours, reporting the parser and journal tests and correcting the estimate from that evidence. The faster integration lane removes repeated full local gates; it does not remove recovery or authority checks. The implementation effort ranges remain below because no implementation has yet supplied evidence for reducing them.

| Stage | Deliverable | Estimated implementation and verification effort |
|---|---|---|
| A | Template/package validation, durable operation record, Plan, Begin, Read, List, Stop and Resume for workspace, folder, stock-file and source items; trusted personal confirmation; revision-bound actions; conflict and update guards. | 20 to 26 focused working hours, including host integration and interruption tests. |
| Preparation | Person-authorised inventory and target-free package validation, including template-safe source/file/team projection and shared findings. | 10 to 14 focused working hours, including no-write, forbidden-field and identity tests. |
| B | Setup window-service binding, CreateTeam with idle role allocation and receipts, keyed group creation, budgets, Settle and the confirmed-plan task-host bridge. | 17 to 22 focused working hours, including allocation uncertainty, restart and no-turn tests. |

The estimate assumes these host calls remain the next implementation priority after file-search design review. It includes no wizard screen, template-authoring UI, automatic research turn or product-specific workflow.

## Stage A sequence

1. Define typed package, plan and operation representations and the deterministic digest. Validate archive limits, duplicate/safe entries, stock-file hashes, unknown-field preservation and forbidden template content before side effects.
2. Implement the journal through `internal/statefile`, revision compare-and-set, target admission, legal-action tokens and personally confirmed plan receipts. Keep the intent durable before every write and the outcome durable before admitting the next item.
3. Add the workspace/source adapters and local folder/file steps using current registry matching, `localfs.Folder.MakeFolder`, exclusive `CreateFile` and revision-checked `WriteText`. Persist `createdBy` and applied-template metadata with the workspace update. Binary conflicts offer an exclusive incoming-beside write, never replacement.
4. Reconcile interrupted local steps, implement Stop admission/cancellation and Resume's fresh plan/confirmation, and expose the six Stage A App calls without a new screen. Required team/group items cannot be marked complete by the Stage A build; they remain explicitly unsupported until Stage B.
5. Verify stale digests/tokens, two operations on one target, reused operation IDs, interruption before and after each write, restart recovery, changed source identity, unchanged versus edited stock files, unreadable paths and no rollback claims.

The first checkpoint is the parser/plan and journal boundary at T plus 8 hours. A real-host workspace/file/source create and resumed update precede the Stage A handoff at T plus 30 hours.

## Preparation sequence

1. Reuse Stage A's package decoder and validator for target-free ValidateWorkspaceTemplate, proving matching item IDs and package-level findings without target or access-check callbacks.
2. Add InventoryWorkspaceTemplate through the trusted person path, with source selection, bounded relative file choices and existing-team projection. Omit forbidden content, runtime identities and permission modes; read no conversations or legacy remits recovered from messages.
3. Verify stale inventory, stable IDs, multiple teams, paging, cancellation and no writes before the preparation handoff at T plus 46 hours. This work does not wait for CreateTeam or Settle.

## Stage B sequence

1. Register the setup window service and bind its task review to the already confirmed plan permits. Reuse `OpenChat` through `SessionLifecycle.NewRecorded`, with `role:<roleID>` keys and the existing provider-default hook. No brief or turn is dispatched.
2. Apply requested model/settings, read effective values and preserve refusals. Keep mode settings refused. Place roles top-down through `SetLeadWithRemit`, including a lead-only or empty team, and set budgets through existing host operations.
3. Add a transactional group-origin key alongside group creation and membership. Equal group titles must never join an unrelated room, and retries must return the original keyed room.
4. Implement Settle's first-wins revision check and its offered `use-chat`, `not-made` and `leave-out` choices. Reconcile task-host receipts before any allocation retry. Only a proven not-created receipt permits another allocation.
5. Verify unknown allocation, provider refusal, reconnect, shutdown between each receipt boundary, expiration of a review, deadline renewal, nested teams, equal-title groups, optional-item finish and a settled operation after restart. Prove no created chat takes a turn.

Stage B first verifies the role-receipt and keyed-group path, then settlement and restart recovery before handoff at T plus 72 hours.

## Reuse and schedule risks

The source audit confirmed existing support for durable allocation receipts, task-host review and recovery, window-service registration, filesystem containment, exclusive file creation and text compare-and-set. There is no existing template/operation engine to extend, so Stage A includes that engine. The operation JSON journal must not become a second owner of chat allocation receipts; it stores the task-host receipt references.

The highest-risk boundary is an interrupted write whose outcome is not yet journalled, followed by a retry. The local steps settle by current registry identity or file hash, while chat steps settle through task-host receipts. Neither boundary can be replaced by a timeout or an assumption about provider behaviour. Source checking uses the registered kind's documented callbacks and must not invent network credentials or fetch extra material.

The reviewed task host limits a review to 256 operations and a task deadline to the next 24 hours. Stage B must partition large permitted sets under the same confirmed operation and obtain a new current review on Resume; it must not silently increase those host limits or ask for a second confirmation for work already covered by the accepted plan. An unresolved contract issue is raised before changing authority.

Focused tests run first in the touched packages, followed by the required Go gate and staged-file/commit guards before handoff. Any registered command, menu or shortcut change additionally runs `keyboard` and `host-menus-order`; none is planned for these host-only stages. A failing check expected to hold delivery for more than fifteen minutes is reported before another attempt, with its relevance, risk, options and recommendation. No failure is waived by this estimate.

## Current status

Stage A started after approval at about 20:43 on 29 November and is ready for receiving on 29 November at about 22:08 Singapore time. Its implementation is on `engine/wizard-host` in `../dinah-wizard-host`. The parser/journal foundation is `dff10330`; the final tested source revision is `1be31885`, rebased onto published master `ca5f3b2d`. The operation engine, contained local steps, durable plans and receipts, page-only confirmation boundary, and six desktop calls are implemented. The source-identity rule is recorded in docs/design/wizard-host-contract.md.

The covering command was `pwsh scripts/go-gate.ps1 ./internal/workspaceops ./internal/workspaces ./internal/statefile ./internal/resource/localfs ./cmd/dinah-desktop -count=1`. All five packages passed on the frozen source revision; the desktop package took 280 seconds. The guard passed uncached with no SKIP, and the unpublished scan found eight records with zero hits before this status-only commit. The final handoff scan includes this commit. No source changes followed that covering run.

Verification covers package paths, hashes, archive bounds, unknown-field preservation, deterministic plans, stale confirmation refusal, target admission across create/update, intent before effects, Stop at a receipt boundary, and restart recovery. Desktop checks use isolated real local files and registry state, including interruption after a workspace or source registry write but before its receipt. They also cover local edits, explicitly selected source changes, invalid old mount identities, stable duplicate-label aliases, label-only renames, suggested removals, corrupt template metadata and journal states, repeated Begin/Resume, and typed public refusals. A rename regression failed against the earlier recovery code and now passes. A covering run that overlapped those edits compiled that earlier code and failed the regression; it was not used as evidence for the final revision.

Stage A adds no screen, menu, registered UI command or shortcut. No installed program or personal settings were changed. Team, group, allowance and manual settlement execution remain Stage B work; such items are explicitly unavailable and cannot be reported as completed. An outcome without positive reconciliation evidence remains held rather than being retried. Unknown non-file outcomes that lack an atomic receipt still require the later settlement mechanism. Inventory, target-free Validate and the prepared binary read/grant/session surface remain the next stage. Their delivery estimate is unchanged at 1 December about 18:45, followed by Stage B on 2 December about 20:45.

The requested next action is to receive and integrate Stage A under the guide, with hosted full checks on the merged candidate. This handoff supplies host calls for the downstream wizard and requests no new Dinah UI. Engine retains ownership until the recipient accepts.

## Historical reorder assessment and approval on 28 November

The following assessment records the schedule before the stop. The estimate above now governs planning. The reorder was first assessed as a conditional alternative on 28 November. That approval established the implementation order and supersedes the previous Stage B handoff on 3 December and preparation handoff on 4 December.

Preparation fits the twenty-four-hour slot after A at its estimated 10 to 14 focused working hours, including its tests. Target-free validation reuses A's parser and validator. Inventory reads existing team relations and saved settings; it does not depend on B's CreateTeam, group creation or settlement. Its work therefore need not wait for B.

Stage B retains the same forty-eight-hour interval and its estimated 17 to 22 focused working hours. The reorder adds no implementation scope. An overrun in A or in preparation would consume B's reserve, so the preparation boundary must include the forbidden-field, identity and no-write checks before handoff. The 29 November parser/journal checkpoint is unchanged. No gate or recovery test is removed to fit these dates.
