# Late answers to chat asks

Approved by Dinah Team Lead, 30 Nov 2026

The cross-project `Architectural Principles.md` at `%USERPROFILE%/OneDrive/Documents/Architectural Principles.md` remains the architectural reference. This proposal extends the existing local host and bus. It adds no screen or network endpoint.

## Capture ownership

Sessionhost should own an answer capture for each accepted ask, independently of the broker's 300-second wait. The host records the workspace-qualified invocation ID, owner chat ID, original caller bus identity, target chat identity and question message ID before publishing the question. The request carries this opaque capture identity through queuing and confirmed steering. Caller-supplied names or IDs cannot bind another capture.

Only a request positively started in a turn or confirmed as delivered steering keeps its capture after the deadline. A queued request expires and is withdrawn as today. The live capture belongs to the owned turn/session lifetime; expiry releases the invocation's waiter without cancelling that capture. It starts no additional turn and acquires no further authority. The turn's existing restriction on asking other chats remains in force.

## One publication

The capture owner writes the complete answer and a pending outbox record together before considering capture complete. Reconciliation waits for the broker's terminal decision. A done invocation uses the existing completion path; a timed-out invocation with a completed capture uses the late-answer path. Cancellation suppresses publication. These outcomes are mutually exclusive under the capture record's ownership lock.

The late path should enqueue one ordinary direct bus message, with host provenance and an explicit body beginning `Late answer to ask <invocation ID> from <chat title>`. It must never be attributed to the person or sent to a workspace. Its reply target is the answering chat; replying to a host-delivered answer must not default to the person. A narrow host-only bus insertion method should reuse the existing host-result idempotency pattern while inserting a normal text message. The stable key includes the workspace-qualified invocation ID and the late-answer purpose. The bus commits the key, message and delivery atomically. Reconciliation checks that key before resolving a caller continuation or marking the outbox published, so a crash between stores cannot duplicate or retarget an already published answer.

A closed caller receives the message through normal background opening. A valid continuation may inherit the caller's saved bus identity. A removed caller produces a retained, undeliverable record for operator review; there is no workspace fallback. Host provenance carries no agent hop chain because this completes an already accepted ask, matching existing host completion semantics.

## Cancellation and restart

Explicit cancellation should suppress an unpublished late answer and release its capture subscription. It does not promise to stop the target's underlying work. Cancellation must also reach the capture after the broker invocation has timed out; today's Cancel returns immediately for a terminal invocation, so this needs a host lifecycle hook. The publication lock decides a cancellation race. Once the bus has committed the message, cancellation reports that publication already happened and cannot retract a message the caller may have read.

After restart, completed outbox records are reconciled by their stable keys. Incomplete captures are marked interrupted and produce one caller notice explaining that the answer capture was lost and the target's work may have continued. No ask or agent turn is replayed, and no external transcript recovery is assumed. The original deadline notice must therefore promise a later message only if the turn completes while capture remains available, and must name cancellation or restart as possible interruptions.

## Review recommendation

The wizard preparation calls, due 1 December 2026 at about 18:45 Singapore time, take priority. Late-answer implementation follows their handoff and begins with a failing test. Verification must cover the answer/deadline race, cancellation before and after bus commit, lost acknowledgements, restart on both sides of publication, queued expiry, closed and removed callers, and caller continuation. The proposed path is additive; the honest deadline wording remains in effect until it exists.
