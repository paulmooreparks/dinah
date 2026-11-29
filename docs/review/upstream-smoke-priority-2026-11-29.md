# Upstream smoke set and lock priority

The browser runner now accepts `-Set upstream`. The named list in `cmd/dinah-desktop/frontend/e2e/suite-sets.json` contains keyboard, host-menus-order, startup-stable, ui-state, and the twelve content/editor/document integration suites. `-AdditionalSuites name1,name2` adds coverage named by the upstream changelog. Unknown suite names fail before a lease is taken. The smoke set cannot be combined with Only or Shard, which prevents an install check from accidentally running only part of it. List prints the complete selection without taking the lock.

Run the set from the e2e directory with:

```powershell
pwsh ./run.ps1 -Set upstream -AdditionalSuites media-viewer -Out <evidence-folder>
```

Omit AdditionalSuites when the changelog calls for no additional suite. The existing full-run, Only and Shard interfaces, recorded-time balancing and failure handling remain in place.

## Queue contract

An upstream set receives the next available machine-wide lease ahead of queued normal runs. It does not interrupt the current holder. Priority peers keep allocator-order FIFO; normal peers keep their existing FIFO order. Direct suites and Go gates retain normal priority. A valid inherited batch ticket is still borrowed rather than queued again.

The wire format remains the existing nineteen-digit number and thirty-two hexadecimal characters. Upstream tickets reserve number zero and encode their allocated sequence in the hexadecimal portion. Older worktrees compare only the number, so they also wait behind upstream work. Updated readers compare the complete name, preserving priority FIFO. Sequence recovery reads both forms. The same exclusive OS lock, held queue handles, cancellation and abandoned-ticket cleanup remain responsible for exclusion and recovery.

## Verification

The sixteen-suite upstream set passed in 114 seconds at eight suites in parallel, including keyboard and host-menus-order. Selection contract tests cover the complete named list, changelog additions, duplicate removal, unknown names and rejection of partial smoke selections. The isolated lock contract covers exclusion, crashes, inherited leases, FIFO, priority without preemption, allocator recovery and a numeric-only reader representing older worktrees. It opens no browser and uses a temporary lock rather than the shared production lock.

Evidence is retained under the temporary folder dinah-upstream-smoke-first. No installed program, UI, release, tag or hosted run changed during this work.

The first candidate exposed a null-array regression when Only was omitted. Selection now removes null before testing its count. Added contracts compare the default list against every suite file and verify that all eight shards partition the complete inventory once. Existing smoke selection contracts also pass. This repairs the default/full-run path without changing suite assertions or executing another hosted run.
