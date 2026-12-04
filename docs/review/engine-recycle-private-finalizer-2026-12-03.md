# Private finalizer and owned-file erasure

The private closed-chat finalizer records each owned native outcome before local erasure. Known attachments use recorded creation order; unknown legacy order remains explicit. Unsupported or failed documented native deletion preserves that copy while local finalization proceeds. Oversized failure reasons retain an explicit truncation marker within the durable result bound. An erasing retry reports unavailable discarded native details without inventing success or calling the provider again.

Recipient handling uses a bounded retained-segment plan. A historical source changes no recipient. A finalized head restores its address closed for an active ancestor, keeps it binned for restorable ancestors, or permanently forgets it when neither survives. The host applies the action before local ownership release under the cleanup mutex. The existing bounded storage/reclamation path then handles final ownership and physical erasure.

Local cleanup removes selected pins, drafts, notifications, stable-chat native runtime keys, queue files and all three chat-log rotations. QueueStore.Erase propagates errors and removes its known pending/quarantined files; ordinary Forget preserves its previous scope. Chatlog.Erase closes the selected writer and reports errors deleting its bounded rotations. Unrelated logs, document drafts and queues remain intact. Foundation cleanup reads no legacy transcript archive or migration rollback copy.

Tagged native-policy and local-retry tests passed in 1.473 seconds through the shared wrapper. Invented provider stand-ins prove supported success removes the native copy, unsupported/failure retain it, all permit local completion, and a local log-erasure failure preserves finalizing plus the native result so retry does not replay native deletion. Focused foundation route/bin tests passed in 3.332 seconds, queue tests in 0.977 seconds and chat-log tests in 0.303 seconds. Tagged vet passed.

The configured private forbidden-terms guard passed over the staged source in 18.136 seconds without a skip.

Public cleanup stays guarded. Live disposal, startup recovery, expiry scheduling and independent receiving remain unfinished. The retained-branch continuation blocker is separately reproduced and proposed for correction in foundation-continuation-branches.md at 793e0072. This private phase is not complete Recycle Bin/continuation parity and must not be integrated as shipping clearance. No live profile, installation, reset or restart was touched.
