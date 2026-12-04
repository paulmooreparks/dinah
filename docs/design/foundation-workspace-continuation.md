# Foundation workspace continuation

The Engine owns this repair on `engine/parity-continuation-20261203`, based on `1bee5d98a2e78e40c52477a0f1362e223034d244`. The canonical Architectural Principles at `Architectural Principles.md` apply. This contract restores the observable workspace continuation behavior of `98316c3a` while retaining foundation storage bounds. It does not authorize installation or restart.

The provisional deletion-refusal policy below was withdrawn by the lead in message 430. The concrete replacement proposal is `foundation-retained-history.md`, committed at `cc5224f2`. Retained ownership, strict hidden-ancestor visibility and schema-5 downgrade protection require review before integration. The existing storage core remains provisional and does not implement that replacement yet.

## Reference behavior

The reference creates a new chat in the destination workspace with the same provider. The source stays in its original workspace, links to the destination, and becomes superseded. The destination links back to the source. The existing window follows the destination. The confirmation covers the destination and source settings and is checked again after allocation. A changed confirmation aborts the operation.

The reference transfers the existing bus recipient to the destination, so team membership and pending messages follow the conversation. Only options outside the protocol's authority category are carried. The destination's configured authority applies. Legacy settings transfer records and copied JSON transcripts are unsuitable for the foundation implementation.

## Storage decision

The source and destination need distinct chat IDs because they have different workspaces and independently addressable history. A committed continuation edge will record the source ID, destination ID, and captured source sequence fence. Both chat records remain. The edge becomes visible in the same SQLite transaction that creates the destination and its initial provider attachment. No allocated destination is published before that transaction.

The original chat ID remains the conversation's bus recipient. The current destination is resolved from the committed continuation edges. This requires removing the foundation assumption that every chat ID equals its bus recipient. It does not require changing bus message IDs, group membership, or team IDs. Edges have unique source and destination keys. Traversal is bounded and rejects cycles; it reads metadata only.

Historical source content remains in its original message rows. Destination history reads and streaming exports traverse ancestor segments through their committed sequence fences. They never populate a destination with copies of the source messages. A history segment retains its original message key and provider attachment attribution. Paging must cover segment boundaries without widening the page or text bounds.

Deleting a source must preserve the reference behavior: the source disappears as a chat while surviving continuations retain the history they already inherited. Original message rows may remain as shared history segments owned by surviving descendants, without copying parent transcripts. Chat visibility, bus routing identity and retained history ownership must be distinguished. The final owner releasing a segment makes its rows eligible for the existing bounded erasure path. The storage core's provisional dependency refusal is a temporary guard and cannot ship as parity. No dangling edge may silently shorten a display or export.

## Preparation and failure decision

The preview revision covers the source attachment and generation, sequence fence, destination path, source option values and categories, and effective destination authority defaults. A running turn, queued send, pending approval or applet operation blocks confirmation. Continuing requires an open idle source, matching the reference.

The operation serializes against switching and deletion on the source. It gates new sends and drains capture, then checks the preview again. It streams an immutable full-history export at the captured fence, allocates a native session in the destination workspace, applies the permitted source options, and checks the preview before committing the destination and edge. SQL transactions never span native calls.

Preparation, export, allocation and validation failures leave the source usable and create no committed destination or edge. An uncertain activation commit sends nothing and preserves the prepared resource for inspection. Once activation is committed, a rejected or uncertain first submission leaves the destination readable with an explicit failure outcome. Opening it cannot resubmit automatically. An explicit retry uses the existing foundation handoff recovery path.

The exported file belongs to the destination's initial provider attachment. Its name, digest and size must satisfy the existing committed handoff reader. The brief uses the existing bounded selector over the ordered history segments. The allocation receives destination authority defaults plus source options whose declared category grants no authority. Unknown saved option categories cannot establish permission to carry a value.

## Application and display seams

The original recipient retains its bus home workspace, as the reference implementation did. `RegisterSession` and `KnowSession` refresh an existing recipient without moving its workspace. Execution and display resolve the destination workspace from foundation metadata. Recipient validation therefore checks the root chat's workspace, while waking and opening use the current destination's workspace. No bus relocation API or cross-database transfer is introduced.

The concrete segment API is `Store.HistorySegments(ctx, destination, through)`, returning at most 100 oldest-first `HistorySegment{ChatID, Through}` values. A zero request fence snapshots the current destination end. Every returned fence is inclusive and exact, including zero for an empty segment. Consumers skip empty segments rather than passing zero to the unfenced `WalkMessages` interface. `AuthorizeHistoryMessage(ctx, destination, originalKey)` checks ancestor text and picture requests against those fences after the caller authorizes the destination. It does not grant descendant or sibling access.

Engine owns continuation entry points, continuation storage, history segment lookup, bus recipient resolution, and backend tests. Front End owns capture and bounded display projection, including `internal/sessionhost/foundation_capture.go` and its current edits in `cmd/dinah-desktop/foundation.go`. Engine will not edit those files without coordinating the needed seam.

The existing continuation result returns the destination information and source ID. Foundation continuation views will expose parent and child IDs without returning an unbounded history array. The existing workspace UI must reconstruct the destination through bounded history, including after reload. The UI cannot assume every returned message belongs to the destination chat ID when it requests text or pictures.

The lead retains integration ownership. Before implementation changes the shared identity and paging contracts, the lead and Front End must resolve the seams below against their current repair.

## Lead integration decisions

Engine supplies a bounded ancestor-segment metadata API, including the source chat identity, committed sequence fence and traversal order. Front End owns the integrated display reader and its projection-backed paging across those segments. Engine must not create a second independent display reader. Each returned message retains its original `(chatId, seq)` key and provider attachment; text and picture requests use that key under the destination's committed ancestry authorization. Cursors include segment identity and fence, so local sequence values cannot collide across ancestors or widen the visible page's item/byte bounds. Both owners must agree the concrete API before editing the shared display entry points.

The lead withdraws the earlier acceptance of refusing source deletion. Engine correctly identified that this changes historical behavior. Engine owns the replacement contract for retained segment ownership, source-chat erasure and last-owner reclamation. The destination continues to own its inherited history after deletion of an ancestor, just as the reference retained that history in its destination copy. An ordinary delete must never erase another surviving chat's inherited history. Stronger whole-conversation erasure must not be inferred from deletion of one chat.

Engine owns the complete bus-recipient resolution audit, including foundation attachment activation, bus-to-chat lookup, wake routes, directory/group membership and identity publication. The current parity repair restores membership during activation using the stable chat ID; workspace continuation must substitute the original committed recipient there. `bus_chats.go` contains `chatOfBus`, `moveBusSession` and `busIdentityOf`; these must agree with the continuation edge resolution. Provider-only handoff still retains the same logical chat. No bus schema, message ID or group membership transfer can be inferred solely from a provider session ID.

Release must review these shared identity, deletion and ancestry decisions before they become an accepted implementation contract. Engine may continue isolated storage tests while that review runs; it must coordinate the Front End seam before changing the display entry points.

Release's review also requires authorization to check the committed sequence fence as well as ancestry for every text and picture read. Cursors include segment chat ID, fence and item cursor, and reject stale or non-ancestor segments. Incomplete or failed projection in any traversed segment propagates incomplete availability; older unprojected rows keep earlier-history availability true. The chain limit is 100 segments, with an explicit error on cycles, missing segments or depth overflow. Display and export use Engine's same resolver and cannot silently truncate.

Deleting an active leaf reverts the original recipient to its surviving source only if that source still exists as a chat. A deleted ancestor retained solely as history is never revived as a chat or bus recipient. Engine must specify route behavior for that case before code integration. Runtime recipient membership is exclusive during activation, and bus delivery shares the source send gate through fence capture and commit. Superseded sources cannot be double-counted in team or Org Chart head inventories.

Schema changes that establish new deletion or continuation invariants must prevent an older binary from reopening the database and violating them. Engine owns the bounded forward schema transition and downgrade refusal contract; Front End owns additive derived projection tables and must coordinate the shared schema entry point. Existing profile updates cannot require a reset, startup transcript scan or provider invocation.

## Historical integration questions

- Can the current display repair retain original message keys and page across ancestor segments, or should Engine provide a separate bounded segment-aware display reader?
- Which current lead changes assume foundation bus recipient ID equals chat ID and must compose with recipient resolution?
- Does the lead accept refusing source deletion while a descendant depends on its rows, or require a different explicit preservation policy?

## Verification required

Backend checks must cover stale previews after appends and option changes, source retention on every preparation failure, atomic links, repeated moves, stable recipient and team membership, closed destination wake, destination-only authority, giant fields and bounded export, and deletion dependencies. The application checks must exercise the production entry points and provider dispatch. Hidden tagged receiving must cover confirmation, moved window identity, historical links and destination reconstruction after reload. Installation and restart remain separately gated.

## Current state

The owned worktree is created and clean apart from this contract. No implementation or tests have run. The existing lead and Front End worktrees were not edited. Implementation is waiting for coordination of the shared identity, deletion and display contracts described above.
