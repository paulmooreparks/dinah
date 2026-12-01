# History residency observation

The session-host report and the bounded desktop gather are independent of the profile action. The action owner supplies its transport and profile envelope. Neither method is a page bridge method.

`Conversation.HistoryResidencyReport(now)` returns opaque identity, provider, loaded/unloaded/busy/unknown state, saved/replay row counts, logical payload/container estimates, coverage, active leases and local hold reasons. It never calls AcquireHistory, changes an access timestamp, runs a release check that mutates admission, reads a file or queries another service. It tries the existing owner locks in gate, transcript, conversation order. Any unavailable lock returns busy immediately.

`App.historyResidencyReport(maxChats)` snapshots at most 256 conversation references under a nonblocking registry acquisition, then inspects outside that lock. The default is 64. One cooperative 20 ms deadline covers the registry snapshot and all records. Go scheduling and lock-release scheduling can exceed elapsed wall time; there is no claim of hard real-time preemption. Counts, partial/busy states, elapsed time and budget remain visible.

Payload estimates sample at most 32 evenly spaced rows from each saved/replay message and parent array, then extrapolate logical string lengths. Nested parts and map entries share a 128-item inspection cap. Row/container structs and backing-array capacities contribute to container estimates. Map entry storage is modelled without runtime bucket overhead; sampled map payload is a lower bound when incomplete. Shared strings and aliased backing arrays are not deduplicated, so logical estimates can exceed physical allocation. Omitted components are named. These values must remain separate from measured heap totals.

The report does not inspect permissions, invocation storage or every subagent/tool layout. Coverage says local-state-only and identifies incomplete checks. No absence of a local reason authorizes release. An unloaded history's row counts are unknown, explicitly indicated by rowCountsKnown=false. IDs retained outside the saved/replay bodies can still contribute estimated bytes while unloaded. Error messages and title or row content never enter the output.

Focused tests cover nonblocking locks, content-free serialization, unchanged history admission/access, no reload even after the saved file is removed, a 100,000-row bounded sample, and bounded registry references/deadlines. The desktop action adapter and assembled profile response need their own receiving tests after composition.
