# Foundation Recycle Bin parity regression

Paul's decision of 15 November governs Delete Chat. Ordinary removal moves a chat to the Recycle Bin for 30 days. Restore is available during that period. Final erasure occurs only after expiry or through Delete Now or Empty Recycle Bin on Clean Up Chats. A provider's copy is untouched until final deletion, and then only its documented deletion capability may be used. The source contract is docs/design/chat-cleanup.md and the Org Chart contract is docs/plans/org-chart-view.md.

## Installed behavior and correction

Installed source 6023ae48 routes Chats Delete through RemoveChat to foundationRemoveChat, which performs immediate storage deletion. Foundation ListChatCleanup refuses the profile, cleanupRecord returns no record, and sweepChatCleanup returns without work. The foundation path has no working 30-day Recycle Bin. The earlier inventory classification based on retained commands and lower-level erasure tests was wrong.

The lead's attempt to make Org Chart Delete use permanent foundation deletion at 9f4e3f44 was also wrong. It was committed to the integration branch but never installed. It is reverted in 46e82e8a. Mechanical source clearance did not establish compliance with the deletion contract. No receiving result can authorize that discarded behavior.

Public foundation RemoveChat now refuses safely until the bin exists. DeleteSession, HideSession and batch removal share that guard. Org Chart action queries skip the unsupported legacy cleanup listing, keep other actions readable and report Delete Chat unavailable with a plain reason. They offer no permanent-delete action. This is an interim safety measure, not restored parity or an installable completion.

## Ownership and verification

Engine owns foundation bin storage and lifecycle alongside retained history and schema migration. Ordinary recycling retains history, provider attachments, media and history ownership; it stops provider/bus activity and removes active visibility without reclaiming data. Restoration, expiry and explicit final deletion must follow the existing contract, including pins, drafts, team semantics and crash recovery. Only final deletion can release ownership and enqueue bounded last-owner reclamation. Recycled chats are excluded from active background projection work.

Front End's bounded display erasure statements run before raw erasure only during final deletion. History reclamation uses the application's foundationServices lifetime, with cancel and join before database close. There can be no unbounded foreign-key cascade or provider call during schema initialization.

The production-path guard test verifies that OrgChartActions remains readable, no delete action is offered, the unavailable reason is present, public removal aliases and a forged chart deletion refuse, and stored chat metadata remains unchanged. It and the existing OrgChartActions suite pass in 3.208 seconds. The browser fixture verifies disabled Delete alongside working title navigation, status and matching Actions/right-click menus, with zero page errors.

Quality must rerun the production-created chat's Open and other Actions on the guarded source without dispatching Delete. Restoring and receiving the actual bin is a release blocker. Existing foundation tests that assume immediate public deletion are not evidence of parity; the final restoration must test staging separately from final erasure without weakening either safety contract. No installation, reset or restart occurred.

Release cleared 7814ce3a as an interim safety guard only. Quality's guarded receiving on the same clean source passes title opening, real Working status and matching completed Actions/right-click menus. The backend supplies no delete token, Delete remains disabled with its reason, and no deletion was attempted. Evidence is `<temp>/dinah-quality-org-guard-20261203/RESULT.md` and `receiving2/receipt.json`. The successful run reports zero page errors and confirmed owned-host exit. Its earlier teardown failure remains retained. These results supersede the pending guarded-menu receiving requirement above without clearing the missing bin.

Engine's retained-owner phase 12103d8e remains outside integration. Its deletion matrix is final-erasure coverage only. Ordinary Recycle Bin staging must retain ownership and cannot enqueue physical reclamation. Source review of retained-segment mechanics cannot authorize a permanent public Delete action.
