# Native identity in steering capability checks

## Cause and scope

The capability check passed the stable Dinah chat ID to provider adapters. Codex keeps loaded sessions under native thread IDs, so a foundation chat with a separate stable ID returned false even when its native thread supported steering. SubmitSteer already passed the native ID for delivery. Background observation and turn-end refresh made the same identity mistake.

The correction uses the current native attachment ID for provider capability and background calls. UI events and steering ledger records retain the stable chat ID. The adapter interface and steering design now state this identity requirement.

## Reproduction

On e632bb2331c666407a1681662673523652f60a14, TestSteeringCapabilityUsesCurrentNativeAttachment failed its text and supported file checks with invented stable, old native and current native identities. The test also checks image support for the selected model and unsupported or missing session fallback.

TestBackgroundObservationUsesNativeSessionIdentity failed both the passive observation and turn-end refresh checks before correction. Both received chat-stable instead of codex:current.

The installed dinah.log had no matching LogQueueDefault entries during the bounded inspection. Its tail contained repeated background observation requires a loaded thread errors. These observations support the related background defect; the isolated tests establish the identity error without using customer history.

## Verification status

Focused verification passed through the shared test lock. The selected tests passed in internal/sessionhost (0.129 seconds), internal/codexagent (0.099 seconds), and cmd/dinah-desktop (0.875 seconds). They cover current native identity, selected model image capability, unsupported fallback, reached hooks, native Codex delivery and rejection, and background observation at both desktop call sites. The command exited with code 0. git diff --check also passed.

No installation, reset, restart or desktop interaction was performed.

The focused command is:

```powershell
./scripts/with-test-lock.ps1 go test ./internal/sessionhost ./internal/codexagent ./cmd/dinah-desktop -run 'Test(SteeringCapabilityUsesCurrentNativeAttachment|ReachedHooksRemainUsableWhenNativeSteeringIsNotAdvertised|BackgroundObservationUsesNativeSessionIdentity|DefaultSendingChecksTheSelectedRuntimeCapability|SteeringTargetsTheActiveTurnWithoutInterrupting|FailedNativeSteeringDoesNotAcknowledgeDelivery|SteeringChecksCancellationAndImageCapability|ClaudeHookWorkSurvivesTurnEndAndStopClearsIt)' -count=1
```

The tests use invented identities and controlled provider fixtures. They do not establish live rendered behavior or installed behavior after correction.

## Attachment replacement control

The capability test now checks the initial native attachment, replaces it with another native ID, and checks capability and submission against the replacement. It also verifies that saving the steering ledger still receives the stable conversation identity. This extends test coverage without changing product code.

The extended control and reached-hook fallback test passed through the shared lock with `go test ./internal/sessionhost -run 'Test(SteeringCapabilityUsesCurrentNativeAttachment|ReachedHooksRemainUsableWhenNativeSteeringIsNotAdvertised)' -count=1` (0.132 seconds, exit code 0).
