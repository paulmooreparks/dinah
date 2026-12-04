# Workspace continuation recipient audit

Engine inspected the foundation and bus paths on `00425e33` before changing recipient resolution. The original chat ID remains the recipient, and the latest committed destination owns that recipient. The root's bus home workspace is retained, matching `98316c3a`. The destination's execution workspace comes from foundation metadata. Bus message IDs and team/group membership do not change.

## Required application changes

| Path | Required behavior |
| --- | --- |
| `bus_chats.go`: `busSessionID`, `busIdentityOf`, `saveBusSession` | Resolve and validate the committed original recipient instead of comparing it directly with the destination chat ID. |
| `bus_chats.go`: `busChat` | Resolve a historical picker reference to its current chat before registering or returning the recipient. |
| `bus_chats.go`: `chatOfBus` | Accept only the original recipient ID and return its current destination; a destination ID is not a second bus identity. |
| `bus_chats.go`: `moveBusSession` | Validate the committed foundation edge and recipient without writing legacy transfer settings. |
| `foundation_metadata.go`: `chatRecipientLocked` | Expose recipient ownership only on the current destination; validate the bus home against the root workspace. Detached metadata projections inherit this mapping. |
| `bus_wake.go`: `SavedBusIdentity` | Resolve chat to recipient. The previous call to `chatOfBus` reversed that direction and happened to work while both identities were equal. |
| `waiting_chats.go`: `waitingRoute` | Resolve the destination before selecting provider, title and execution workspace. Retain the original recipient for delivery. |
| `team_views.go`: `currentStageOf` | Follow the committed destination. Existing team/group projections use `chatOfBus` and retain the same group IDs. |
| `bus_inbox.go`: sender-title fallback | Resolve the original sender recipient to its current chat only when a historical title was not captured. |
| `foundation_switch_app.go`: provider-only allocation and activation | Keep applet binding on the logical destination chat, but use its original recipient for the bus server and `JoinBus`. |

The implementation applies these changes without editing Front End's capture, display or projection files. The two recipient hunks in `foundation_switch_app.go` do not change its reopen method. Engine notified Front End of those hunks in message 439.

## Remaining continuation application work

The new workspace operation must prepare the target applet binding against the destination ID while retaining the original recipient on its bus server. Its activation must release the source's runtime membership before joining the destination, without ending the shared recipient. The source becomes historical and cannot receive provider runs. A failed or uncertain activation must not authorize source delivery or automatic submission retries.

The existing switch host hard-codes its source ID into target allocation, runtime publication and capture. It cannot be reused unchanged for workspace continuation. This requires a separately reviewed adaptation of target preparation/publication. Same-chat provider switching must retain its current attachment and generation contract.

`RegisterSession` and `KnowSession` do not relocate an existing recipient. No relocation is assumed or added. Warm-up may start from the original bus workspace, but the wake route must replace that path with the committed destination's execution workspace before opening a provider.

The foundation deletion lifecycle ends a live bus session without deleting its recipient or team membership. Removing a leaf continuation can therefore expose the surviving source as the current owner again. The leaf's incoming edge is removed only at final successful erasure. Source deletion with dependent descendants refuses before draining its runtime; its typed dependency error names the dependent chat and workspace. The shared display contract still needs a navigation control for that target.

## Verification scope

The new recipient test constructs a committed continuation through the storage operation, publishes a destination runtime, and checks original-recipient ownership, team membership, group identity, historical-reference resolution and destination wake routing. It does not exercise the unfinished production workspace entry point or a provider handoff. Those receiving checks remain required.

The tagged recipient, existing team-identity, registered-identity and closed-metadata checks passed in 2.988 seconds through shared ticket 9110. The first ticket 9098 never started its test: unquoted PowerShell build tags produced a nested argument array that the supervisor rejected. The retry quoted `desktop,production` as a single argument. No product assertion was changed.

The existing production provider-switch checks also passed in 1.795 seconds through the shared wrapper. Those checks cover the same-chat host path whose bus-server and activation recipients now use the resolver. They do not replace production workspace-continuation receiving.

This recipient phase resolves the current provisional visible-chat edges. It does not yet support history-only ancestor rows or the revised retained-owner deletion policy. Those changes belong to the reviewed schema-5 replacement contract and must compose before a complete repair can be accepted.
