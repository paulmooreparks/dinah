# Recycle Bin host preparation

Foundation cleanup listing now reads active chat metadata and token-scoped bin metadata with bounded attachment inventory pages. It no longer reports that foundation deletion is permanent. It loads no transcript bodies and performs no provider discovery or RPC. Counts remain explicitly unknown until a bounded count source is available. Stable chat identity remains the cleanup target; program-copy rows identify its recorded provider attachments. Every removal and Restore control remains disabled while host mutation and recovery integration are unfinished.

UI-state saves retain a recycled composer's draft and exclude a finalizing, erasing or tombstoned chat's draft. Full replacement and incremental saves share the existing cleanup mutex and filtering path. Filtering copies the caller's map, preserves unrelated composer/document drafts and layout, and propagates database errors before writing UI state.

Tagged host tests passed through the shared wrapper in 1.310 seconds. They cover closed metadata listing with no provider RPC, the public mutation guard, unknown counts, bin dates, subsecond activity ordering, retained staging drafts and stale full/incremental saves after finalization. These are invented fixtures, not actual-provider receiving.

Focused foundation bin and projection-demand checks passed in 12.610 seconds through the shared wrapper. Listing rejects duplicate active/bin identity observation through the existing bounded inventory-retry path.

After adding that duplicate-identity check, the final tagged listing/draft checks passed again in 0.410 seconds.

The bin contract records Front End's RefreshDisplayOwner hook for use after visibility commits. The hook's implementation remains Front End-owned. This phase does not wire bin mutation, provider disposal/deletion, startup phase recovery, expiry scheduling or restore notifications. Public deletion remains guarded and no live-profile change, install or restart occurred.
