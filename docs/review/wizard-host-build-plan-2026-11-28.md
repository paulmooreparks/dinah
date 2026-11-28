# Wizard host build plan

The accepted contract is `docs/design/wizard-host-contract.md`, received on master `77b85cd4` from contract head `46adbb2d`. Implementation belongs on `engine/wizard-host` in the adjacent `dinah-wizard-host` worktree. The contract remains the source of authority; this record sizes its implementation and does not change it.

## Delivery dates

Both proposed handoff dates are feasible on the reviewed source. Stage A targets 1 December 2026 at 18:00 Singapore time. Stage B targets 3 December 2026 at 18:00 Singapore time. These are handoffs with calls and verification evidence; integration and installation follow the receiving procedure. The schedule reserves time for restart/recovery testing and correction before each handoff.

| Stage | Deliverable | Estimated implementation and verification effort |
|---|---|---|
| A | Template/package validation, durable operation record, Plan, Begin, Read, List, Stop and Resume for workspace, folder, stock-file and source items; trusted personal confirmation; revision-bound actions; conflict and update guards. | 20 to 26 focused working hours, including host integration and interruption tests. |
| B | Setup window-service binding, CreateTeam with idle role allocation and receipts, keyed group creation, budgets, Settle and the confirmed-plan task-host bridge. | 17 to 22 focused working hours, including allocation uncertainty, restart and no-turn tests. |

The estimate assumes these host calls remain the next implementation priority after file-search design review. It includes no wizard screen, template-authoring UI, automatic research turn or product-specific workflow.

## Stage A sequence

1. Define typed package, plan and operation representations and the deterministic digest. Validate archive limits, duplicate/safe entries, stock-file hashes, unknown-field preservation and forbidden template content before side effects.
2. Implement the journal through `internal/statefile`, revision compare-and-set, target admission, legal-action tokens and personally confirmed plan receipts. Keep the intent durable before every write and the outcome durable before admitting the next item.
3. Add the workspace/source adapters and local folder/file steps using current registry matching, `localfs.Folder.MakeFolder`, exclusive `CreateFile` and revision-checked `WriteText`. Persist `createdBy` and applied-template metadata with the workspace update. Binary conflicts offer an exclusive incoming-beside write, never replacement.
4. Reconcile interrupted local steps, implement Stop admission/cancellation and Resume's fresh plan/confirmation, and expose the six Stage A App calls without a new screen. Required team/group items cannot be marked complete by the Stage A build; they remain explicitly unsupported until Stage B.
5. Verify stale digests/tokens, two operations on one target, reused operation IDs, interruption before and after each write, restart recovery, changed source identity, unchanged versus edited stock files, unreadable paths and no rollback claims.

The first checkpoint is the parser/plan and journal boundary on 29 November. The second checkpoint is a real-host workspace/file/source create and resumed update on 30 November. The final Stage A gate and handoff are due on 1 December.

## Stage B sequence

1. Register the setup window service and bind its task review to the already confirmed plan permits. Reuse `OpenChat` through `SessionLifecycle.NewRecorded`, with `role:<roleID>` keys and the existing provider-default hook. No brief or turn is dispatched.
2. Apply requested model/settings, read effective values and preserve refusals. Keep mode settings refused. Place roles top-down through `SetLeadWithRemit`, including a lead-only or empty team, and set budgets through existing host operations.
3. Add a transactional group-origin key alongside group creation and membership. Equal group titles must never join an unrelated room, and retries must return the original keyed room.
4. Implement Settle's first-wins revision check and its offered `use-chat`, `not-made` and `leave-out` choices. Reconcile task-host receipts before any allocation retry. Only a proven not-created receipt permits another allocation.
5. Verify unknown allocation, provider refusal, reconnect, shutdown between each receipt boundary, expiration of a review, deadline renewal, nested teams, equal-title groups, optional-item finish and a settled operation after restart. Prove no created chat takes a turn.

The first Stage B checkpoint is the role-receipt and keyed-group path on 2 December. Settlement/restart verification and the final gate run on 3 December.

## Reuse and schedule risks

The source audit confirmed existing support for durable allocation receipts, task-host review and recovery, window-service registration, filesystem containment, exclusive file creation and text compare-and-set. There is no existing template/operation engine to extend, so Stage A includes that engine. The operation JSON journal must not become a second owner of chat allocation receipts; it stores the task-host receipt references.

The highest-risk boundary is an interrupted write whose outcome is not yet journalled, followed by a retry. The local steps settle by current registry identity or file hash, while chat steps settle through task-host receipts. Neither boundary can be replaced by a timeout or an assumption about provider behaviour. Source checking uses the registered kind's documented callbacks and must not invent network credentials or fetch extra material.

The reviewed task host limits a review to 256 operations and a task deadline to the next 24 hours. Stage B must partition large permitted sets under the same confirmed operation and obtain a new current review on Resume; it must not silently increase those host limits or ask for a second confirmation for work already covered by the accepted plan. An unresolved contract issue is raised before changing authority.

Focused tests run first in the touched packages, followed by the required Go gate and staged-file/commit guards before handoff. Any registered command, menu or shortcut change additionally runs `keyboard` and `host-menus-order`; none is planned for these host-only stages. A failing check expected to hold delivery for more than fifteen minutes is reported before another attempt, with its relevance, risk, options and recommendation. No failure is waived by this estimate.

## Current status

The accepted contract and relevant reuse points have been read. This commit records sizing only. No wizard host call, journal, registration or product screen has been implemented or tested yet. The next implementation step is the template parser and a failing journal/restart test for Stage A.

## Conditional reorder assessed on 28 November

The following order is feasible if the person chooses it: Stage A on 1 December at 18:00 Singapore time, the two preparation calls on 2 December at 18:00, and Stage B on 4 December at 18:00. This is an alternative estimate only. The active dates above remain unchanged until that choice is recorded.

Preparation fits the twenty-four-hour slot after A at its estimated 10 to 14 focused working hours, including its tests. Target-free validation reuses A's parser and validator. Inventory reads existing team relations and saved settings; it does not depend on B's CreateTeam, group creation or settlement. Its work therefore need not wait for B.

Stage B retains the same forty-eight-hour interval and its estimated 17 to 22 focused working hours. The reorder adds no implementation scope. An overrun in A or in preparation would consume B's reserve, so the preparation boundary must include the forbidden-field, identity and no-write checks before handoff. The 29 November parser/journal checkpoint is unchanged. No gate or recovery test is removed to fit these dates.
