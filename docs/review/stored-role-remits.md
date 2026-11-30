# Stored role remit verification

The implementation adds an explicit remit edit action for a caller's own role and descendant roles. The authorization walk and both stored copies share the existing immediate bus transaction. The action registers `team.manage` and replay protection `once`; its implementation source participates in the bundled action digest.

The additive metadata relation survives membership deletion and replacement. Compatibility triggers mirror explicit legacy member writes, while empty relationship defaults preserve existing role metadata. Promotion writes the demoted lead's own remit into its new membership row. Permanent session deletion removes the independent record, while soft removal preserves it for restoration.

Preparation reads root remits with the existing bounded snapshot. The snapshot charges root text before materialization, including when a removed parent makes a role effectively independent. The inventory projection uses that explicit text and refreshes its revision when the remit changes. The existing read-session revalidation then refuses old confirmed authority.

## Verified behavior

Focused race checks passed for root and member authority, malformed text and Unicode length boundaries, concurrent last-commit behavior, legacy migration and mirroring, promotion, reparenting, retirement, removal and restoration, cycle refusal, rollback of both copies, and metadata admission. The new root-text boundary accepts exactly 16 MiB of aggregate selected metadata and refuses one additional byte.

The action and inventory checks passed under the race detector. They cover the trusted invocation context, capability and replay declarations, digest inclusion, absence of provider work, root description, and editing a real isolated bus followed by inventory refresh and selection. Existing legacy brief recovery remains covered by a fixture that removes both explicit stored copies.

The full bus suite passed in 199.732 seconds before the final root-accounting and permanent-delete refinements. Focused race checks passed after those refinements, including the root byte boundary in 8.405 seconds. The full desktop suite passed in 316.715 seconds after rebasing onto the integrated preparation host.

## Integration boundary

The receiving checkout must include the preparation change on which this branch is based. Source review and local verification are complete; receiving and release checks remain with the integration process. No live customer data, visible window interaction, installation or publication is part of these tests.
