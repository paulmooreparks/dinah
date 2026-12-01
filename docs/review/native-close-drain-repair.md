# Native admission preserves Close draining

The merged settings 1a candidate at 15358094 changed TurnIO.Close from draining admitted work to cancelling native admission. The retained hosted Windows log shows a provider session allocation with no prompt in the affected handoff tests. A deterministic test on that exact candidate blocked admitted work before the native hook and during the native hook. Both cases failed with zero provider prompts instead of one. The failure does not require owner-map contention or a slow disk.

Close now fences new StartWork admission and waits for admitted work without cancelling it. Native prompt contexts consult a separate shutdown flag, including when previously admitted work reaches the hook after Close has started. StopNativeAdmissions sets that flag and cancels existing native admissions. Its sole production caller is App.shutdown, immediately before lifecycle.StopAll and the existing Close drain. The direct test callers keep their existing drain semantics. No non-shutdown production caller depended on cancellation from Close.

The tests cover draining before and during the hook, shutdown cancellation at both boundaries, existing ordinary and owned cancellation, and admission cleanup after panic or Stop. Caller cancellation still prevents provider dispatch after the durable hook. The shutdown stop operation does not clear the conservative recovery marker.

The deterministic reproduction failed on the merged base in both positions. The repaired drain and existing admission tests passed five repetitions under race. Build, vet and internal/profile passed on the repaired source before queue admission. Repeated desktop recovery tests and the full native area remain pending; this record does not grant receiving or installation clearance.
