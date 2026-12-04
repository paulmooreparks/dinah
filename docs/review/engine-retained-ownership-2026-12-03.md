# Engine retained ownership implementation

This phase replaces provisional source-deletion refusal with the contract in `foundation-retained-history.md`. It follows schema boundary `d5ffc9a3` in the owned Engine worktree.

## Implemented behavior

Continuation activation atomically creates the destination, inherited ownership references and original-recipient head. The source remains a visible historical stage and loses head status. The resolver reads ordered explicit ownership metadata, validates original edges and fences, and rejects missing or inconsistent ancestry. Recipient lookup validates the resolved head's history before returning a route.

Source deletion hides the chat and releases its ownership references. Surviving descendants keep their fenced references to original rows. Scoped text, picture and provider-attribution reads require a visible owner and the expected segment fence. Ordinary chat/session/directory reads cannot expose history-only ancestors. Org Chart inventory includes only visible heads, while ordinary directory/history navigation can retain surviving historical stages.

Head deletion promotes the nearest visible ancestor or leaves the original recipient without a head. History-only ancestors never revive. The same transaction marks every newly unreferenced hidden segment for reclamation and removes obsolete edges. Deleting a hidden middle stage followed by the leaf clears the surviving source's outgoing edge, allowing another continuation.

The reclamation worker reads indexed pending metadata and performs one bounded SQL erasure batch per segment visit, then uses existing artifact cleanup. Its cancel/join closure belongs to `startFoundationStorageServices`; that owner ends before database close. Front End's reserved Store display field and Close hunks remain untouched. The restart fence now validates the original recipient separately from the current chat ID.

The physical deletion fallback checks for ownership changes after entry-point selection and returns a changed-state error if a newly shared segment needs the retained path. It cannot silently erase another chat's inherited segment. Ordinary non-shared deletion keeps its existing lifecycle.

## Verification

All commands used the shared wrapper in the owned worktree.

- The six deletion orders for a three-chat chain, repeated continuation, source freeze, exact-fence authorization and last-owner reclamation passed in 2.183 seconds.
- The owned worker completion/join checks passed with the deletion matrix in 2.622 seconds.
- The tagged recipient test passed in 1.521 seconds, including hidden-root routing, head-only Org Chart inventory and retirement after the last visible chat is deleted.
- The tagged storage-lifetime, recipient and existing production provider-switch checks passed in 6.288 seconds.
- The final complete foundation suite passed in 8.598 seconds after the physical-deletion race guard was renamed and made a changed-state error.

The first complete run with the picture fixture failed because the fixture added a picture after completing its message. The fixture now captures text and picture before completion. The immutability guard was preserved. The focused picture/provider test passed in 0.801 seconds, and subsequent full runs passed. All content is invented.

## Remaining work and gates

Streaming exports and bounded briefs still need to consume the ownership resolver, including hidden ancestors, without recursively acquiring the switch serializer. Production workspace preview/allocation/publication entry points remain disconnected. Their tests must verify destination authority filtering, stale previews, gated bus delivery and exclusive runtime recipient membership.

Front End still owns the integrated projection-backed reader and its schema initializer. `display_schema_placeholder.go` remains explicitly non-shipping until that initializer is composed. Schema-5 rollout and the offline exclusion boundary remain separately gated. No live profile was opened for upgrade, and no app launch, installation, reset or restart occurred.
