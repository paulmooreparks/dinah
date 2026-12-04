# Heap profile ranking selection

The Diagnostics profile action accepts sampleIndex with values inuse and alloc. Omitted input keeps the existing inuse_space ranking. Alloc selects alloc_space, which measures cumulative sampled allocation rather than retained memory. Both choices return the same bounded numeric fields and retain the existing privacy filtering.

A contention capture applies the selected ranking only to its final heap snapshot. Mutex and block sections retain their existing window-delta ranking. An unavailable requested sample type produces an explicit unavailable section instead of silently selecting another metric. No raw profile or new UI is exposed.

Local go build ./... and go vet ./... passed. Focused tests passed under the shared test lock, admitted at 22:14:51 with immediate start output. The tests use deliberately opposing live/allocation rankings to verify which stack survives a one-entry limit, check unchanged totals and invalid input, and exercise the action's schema and existing envelope privacy checks. Existing diagnosticprofile capture tests also passed. The profile/private guard passed without a skip. The runtime action still requires a receiving build before it is available in the installed application.
