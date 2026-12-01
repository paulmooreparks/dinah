# CPU, lock contention and bounded-allocation evidence

Quality owns profiling and the Diagnostics contract; Engine reviews session-host changes and owns per-chat residency. This design targets master 36a09a4c and follows C:\Users\paul\OneDrive\Documents\Architectural Principles.md. The reported 213 seconds of startup mutex wait and roughly one-sixth of a core at idle do not identify a lock. The [initial hidden capture](../review/cpu-lock-first-capture.md) identifies settings updates holding the application mutex in the reproduction. It does not yet attribute the live-instance wait or CPU.

## Evidence first

Add the documented on-demand `dinah.diagnostics/profile@1` action described in [its contract](diagnostics-profile-contract.md). It observes the running instance without reading chat content, loading histories, forcing collection, releasing memory or changing session state. It returns heap allocation-site, CPU, mutex and block summaries plus Engine's bounded residency estimates. Standard Go heap profiles do not provide a reliable live type inventory; the response declares that capability unavailable. Named session-host component estimates remain separate. Raw labels and filesystem paths never enter the response.

The first investigation uses a fresh exact clone, pinned clean dependency and isolated home with invented settings, histories and workspaces. It never attaches to Paul's process or reuses his browser profile. Fake providers exercise real turn/capture/publication paths and own watchers and joined shutdown. The ordinary hidden harness drives a headless renderer; its native WebView is blank, so browser results are labelled headless and cannot establish real-WebView behavior. Desktop runs use the queue after 17:35, with lease/first-output checks within three minutes and immediate failure reports.

First capture startup for 120 seconds, settled idle for 60 seconds, then five working chats for 60 seconds, on 38 chats with 20 open. Each worker emits four invented text/tool updates per second and ends a turn every 20 seconds. Capture an unprofiled control, then separate CPU, mutex and block runs to expose profiler overhead. Use 30-second CPU windows and before/after cumulative contention snapshots. Initial diagnostic sampling is one in five mutex events and one block sample per 1 ms blocked. The running-instance default and overhead limits are in the contract. A mutex profile identifies the holder's unlock stack; the block profile identifies waiters. Pair these with CPU stacks and source ownership before naming a culprit.

## Attribution and repair

Inspect App.mu, App.cmu, per-conversation history/publication ownership, inventory workers and database waits as candidates. If common stacks obscure the instance, use bounded, harness-only named acquisition/hold histograms without logging under locks. Confirm a cause by changing one workload dimension and reproducing the predicted wait/CPU change. For the measured owner, snapshot minimal metadata under lock, perform work outside it, and publish after a generation/ownership recheck. Replace repeated global scans with bounded dirty work or unrelated-chat serialization with per-chat ownership where evidence supports it. Preserve durability, cancellation and shutdown. Do not introduce unbounded queues, full-history snapshots or a speculative RWMutex conversion.

## Allocation and performance gates

The roots must avoid allocation rather than reclaim it later. Engine and Front End agreed the following proposed gates. These are limits to enforce, not measured savings. Cumulative allocation, retention and process private memory remain separate measurements.

| Owner/operation | Cumulative allocation limit | Retention or structure limit |
|---|---|---|
| Go metadata open | 2 MiB per open | No tail for hidden idle chat |
| Go admitted tail/page | 4 MiB per request | 2 MiB and 256 rows per tail; 48 MiB shared cache |
| Go working capture | Measured separately | 1 MiB additional per working chat |
| Go total history ownership | Measured separately | 128 MiB incremental, including overhead |
| Renderer hidden idle shell | Measured separately | 64 KiB transcript metadata; zero transcript DOM |
| Renderer visible page | 4 MiB JS payload admitted per page | 8 MiB JS transcript state; 160 rows; 6,000 transcript elements |
| Renderer working capture | Measured separately | 2 MiB additional per working chat, including hidden workers |
| Renderer shared decoded cache | Measured separately | 32 MiB total |

Renderer private memory has a separate provisional target of 16 MiB incremental per visible chat. Report actual visible count with 20 open/five working and include all 20 visible. Oversized rows and tool output require bounded subranges, with no full decode to display a slice. Provider/event state remains separate from history ownership. There is no derived total obtained by adding cumulative allocation to retention.
Enforce budgets with invented 100, 1,000 and 100,000-row histories prepared before measurement; compare 1/20/38 opens and 0/1/2/4/5 workers. Record TotalAlloc deltas through startup, open, metadata/title/count/tail reads and save, without GC or release in the operation. Require bounded decoded rows, bounded tool/message-map entries and no full-transcript read or whole-history marshal/copy for those operations. Compare 38 versus 152 previously touched chats with 20 open/five working. A 38-chat startup must stay within the per-operation allocation limits and the separately measured 128 MiB history-retention ceiling. Fixture generation and profiling allocations are accounted separately, never subtracted without disclosure.

Receiving repeats the main workload three times and reports per-PID private/working GB, Go heap/allocation rates, CPU cores, wait deltas, holder/waiter stacks and p50/p95/p99 admission/publication/input latency. Targets are below 0.02 main cores at settled idle, 80% less wait at the identified owner and no p95 regression above 10%. Unprofiled controls decide performance. Interim FreeOSMemory calls, startup sweeps and idle-release timers provide no acceptance credit; remove them when bounded ownership lands unless a separate reviewed need remains.

## Estimate and parallel work

Allow 3 to 4 elapsed hours plus queue for initial profiles and causal attribution; the smaller first fixture makes this possible. Phase one delivers heap/mutex/block snapshots plus residency and page counters in 4 to 6 elapsed hours plus queue, with Engine's 2 to 3-hour and Front End's two-hour shares parallel. Phase two adds requested CPU capture and cancellation in another 2 to 3 hours plus receiving. A measured single-owner repair adds 8 to 16 hours, revised after attribution. Broader ownership changes require a fresh estimate. Renderer/history/relay design and fixture preparation proceed in parallel; capture/publication changes require Engine review. Hourly progress continues overnight while work is active.
