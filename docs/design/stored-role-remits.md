# Stored role remits

This addition follows the preparation contract. A role may have an explicit stored remit whether it is an independent root, a lead, or a member. Missing remits remain visible as `missing_stored_remit` in preparation inventory, and the affected team cannot be selected. No remit is inferred from conversation history.

## Editing an existing role

The new action `dinah.team/set-remit@1` requires `team.manage` and replay protection `once`. Its request is `{ "member": "session ID", "remit": "explicit role description" }`. Omitting `member` selects the calling chat. Target resolution follows `describe@1`, including earlier session IDs belonging to the same logical chat. The trusted invocation context supplies the caller; request data cannot replace it.

The caller may edit itself or a nonremoved role in its own descendant tree. It cannot edit an ancestor, a sibling, an unrelated chat, or a removed chat. The bus checks the caller, target and complete parent chain in the same transaction that stores the remit. A concurrent tree change therefore cannot authorize a write using an obsolete relationship. Cycles fail closed.

The remit must be valid UTF-8, contain a nonwhitespace character, and contain at most 32,768 Unicode code points. The stored value preserves the supplied text verbatim. This action replaces an existing remit; it does not clear one. Empty and whitespace-only requests fail without mutation. Unknown request fields are refused. Success returns `{ "sessionId": "current session ID", "busId": "stable bus ID", "remit": "stored text" }`.

The action does not assign work, start a turn, wake a chat, post a group message, change a reporting relationship, or change provider settings. `assign@1` remains a task assignment action. `start@2` keeps its existing creation-time remit behavior. `describe@1` exposes a root's explicit remit as well as a member's; legacy brief recovery in that existing read action does not become stored metadata or a preparation input.

The action has no undo or clear operation. An agent corrects a wrong remit with another `set-remit` call. Concurrent edits serialize in the bus transaction; the last committed call determines the stored text.

## Storage and role changes

An additive `team_role_remits` relation associates explicit text with the stable bus session identity independently of `team_members`. Migration copies only existing explicit member remits. It never reads messages, saved transcripts, summaries or handoffs.

Legacy member-remit inserts and updates mirror nonempty explicit values into the independent relation. Empty defaults produced by relationship changes do not erase a known remit. The independent relation survives promotion, demotion, reparenting, retirement and soft removal. Removed chats cannot be edited or selected. A restored chat retains its explicit remit. Relationship replacement must place the old lead's own remit on its new member row, while the promoted lead retains its own remit. Remits never move from one role to another.

The new edit transaction writes the independent record and any existing legacy member record together. Migration and compatibility mirroring use transactional SQL. Correctness does not depend on delete triggers firing for SQLite replacement operations.

Permanent deletion of a bus session deletes its independent remit record in the same transaction. Soft removal retains the record for restoration.

The concurrency argument uses SQLite's documented [single-writer transactions](https://www.sqlite.org/lang_transaction.html), with the bus's existing immediate transaction configuration. Compatibility writes use documented row-level [AFTER triggers](https://www.sqlite.org/lang_createtrigger.html) and primary-key [UPSERT](https://www.sqlite.org/lang_upsert.html). The tests record committed edits transactionally rather than inferring commit order from goroutine completion times.

## Inventory refresh

Preparation reads explicit role remits in its existing bounded metadata transaction. Independent-root text counts toward the same 16 MiB aggregate text bound and 2,000-row collection bound. It does not open or decode history. A changed remit changes the projected metadata revision, so previously issued confirmation and read authority becomes stale under the existing contract.

After edits, the caller requests a fresh preparation inventory. The team becomes selectable only when every role has a valid explicit remit and all other eligibility checks pass. An edit does not automatically choose the team or issue confirmation authority.

## Verification

The regression suite will cover the following behavior.

- Root and member edits preserve exact text and enforce blank, UTF-8 and length boundaries.
- Foreign, ancestor, sibling, removed and cyclic targets are refused without mutation, and authorization shares the write transaction.
- Existing explicit values survive migration and legacy writes, promotion, demotion, reparenting, retirement and removal with restoration.
- The action uses the trusted caller, registers its capability and replay policy, and causes no assignment, message or provider turn.
- Root and member metadata reach a refreshed inventory, missing roles remain visibly unselectable, and old authority is invalidated after a remit changes.
- Metadata preflight includes root remits and preserves its equality and over-limit boundaries.
- Two calls racing on one role leave the text from the last committed call.

The implementation has no new screen or visible interaction. The preparation handoff remains an independent receiving change. This branch starts at that handoff and will identify its dependency when submitted.
