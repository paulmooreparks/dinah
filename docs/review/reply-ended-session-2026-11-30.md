# Replies to closed chats

## Cause

Reply target selection required the original sender session to have no ended timestamp. A closed desktop chat therefore lost its direct recipient identity, and its reply was addressed to the workspace. Direct sends already retain a closed desktop chat through its stable window-session identity.

## Repair

Reply target selection retains an existing, unremoved session when it is live or has a desktop window-session identity. The normal delivery and background wake paths handle that recipient. The resolver starts no process and changes no wake, hop, trust or admission rule. Group and person replies keep their existing routing.

A removed or binned recipient, an absent session, or an ended external session still falls back to the original workspace. An external session has no desktop identity through which the host can reopen it. A restored recipient is available again; a new reply clears the dormant recycle marker through the existing delivery trigger, just as a direct send does.

## Verification

The regression was written before the repair. Both ordinary and thread replies failed on unchanged code because the stored target was the workspace instead of the ended sender session.

The repaired regression checks the stored direct target, the background wake candidate, delivery after reopening, and absence of delivery to a peer in the same workspace. It also covers a restored recipient. Separate cases verify workspace fallback for ended external, removed and binned recipients.

The initial focused regressions passed, followed by the full bus package in 51.919 seconds. Review then found that restored recipients must remain eligible while their retained queue is dormant. The eligibility check was aligned with RecipientAvailable and the existing new-delivery trigger, and a restored-recipient regression was added. The final package gate is recorded in the handoff.

No UI, desktop process, user database or installed program was changed. Verification uses isolated temporary bus databases and the existing Waking API; no live agent was launched.
