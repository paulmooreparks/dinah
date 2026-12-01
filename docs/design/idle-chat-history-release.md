# Idle chat history release

The first candidate builds on master f50b34e1 and uses JSON persistence. It releases decoded history after five idle minutes while leaving the conversation, provider connection, page and event log alive. The store port follows separately. Bounded main-history stage 1 remains parked.

The implementation follows the shared Architectural Principles document at `C:\Users\paul\OneDrive\Documents\Architectural Principles.md`.

## Ownership

Each conversation owns one history residency controller. Callers acquire a lease before taking the shared transcript mutex. Concurrent reloads coalesce behind the controller; the file is read outside the transcript mutex. A lease pins both transcripts and their tool and message indexes until its caller finishes. Accessors that already require the transcript mutex keep that requirement and must be reached through a leased entry point.

Eviction uses the same controller as reload. It refuses leased histories, replay, unfinished turns, pending prompts or steering, configuration, background work, subagents, active tools, incomplete capture and failed persistence. It rechecks eligibility while holding the transcript and conversation mutexes in their existing order. Starting a turn either prevents eviction or reloads before capture begins. A timer is only an opportunity to inspect eligibility; elapsed time never proves that work has finished.

The idle threshold has one named constant. Leased history access refreshes its idle timestamp, so repeated reads can keep a chat resident. Title and earlier-person queries peek at the resident copy or read the saved file without making a released chat resident or refreshing its clock. An applet-context title on a released chat therefore requires a disk read on each title lookup; a derived-title cache is a possible follow-up if measured list latency warrants it. Eviction clears saved and replay transcripts together with every map keyed by either transcript. Small stream fences and residency metadata survive.

A caller can retain an already-positive lease count atomically without taking the owner gate or the shared transcript mutex. Eviction first closes admission with a compare-and-swap from zero to a negative state, then checks eligibility. Every refused release reopens admission. Cold acquisition still uses the owner gate, so a provider notification cannot race an eviction into using an unloaded history.

Completed calls retain only cloned call identifiers and first/last row positions after turn or replay completion. Their raw accumulators are released even when the chat remains resident. The saved row carries the added layout block specified in [the late-update review](idle-history-late-tool-updates.md), so late updates can operate on its canonical visible projection after reload. A shortened or redacted finished result cannot prevent eviction. Open calls remain pinned.

## Reload and failure

Reload restores the persisted transcript without running session initialization, rewriting the file, starting a provider replay or resetting its log fence. Historical message indexes rebuild through their existing restoration paths. Unfinished tool accumulators prevent eviction because the file alone cannot reconstruct them. Legacy rows without supported layout metadata remain readable and have a separately reported hold until their next successful save adds metadata.

After a sweep releases at least one chat, the cleanup worker calls the documented `runtime/debug.FreeOSMemory` once, outside all registry, conversation and transcript locks. A sweep that releases no chat makes no such call. Its duration is logged separately; it is a process-wide garbage collection and OS-memory-return request, so receiving measures its cost as well as the retained heap.

A failed reload returns an explicit error. It cannot become a new empty transcript, acknowledge an unrecorded update or start a provider prompt without capture. Deletion and reinitialization must serialize with reload so a file read begun before deletion cannot republish the old transcript.

Consumers that receive a copied transcript may retain immutable text until their own work ends. They cannot retain mutable row or tool-map pointers beyond a lease. Receiving must prove that released transcripts and indexes become unreachable after these consumers finish.

## Receiving

The candidate needs store-off lifecycle, race and desktop receiving, including simultaneous reloads, turn admission during eviction, updates during reload, replay exclusion, pending and failed captures, deletion during reload, cancellation and corrupt files. Existing transcript bytes, tool update ordering and stream fences must remain unchanged.

The paired memory run uses the same invented thirty-chat corpus and active subset on baseline and candidate. It reports live heap and private memory before eviction, after eviction and after reopening an evicted chat, together with first-access latency for the largest history. It must distinguish retained copies and runtime page retention from live decoded history. No customer content is committed.

The master-only candidate target is 1 December 2026 at 23:00 SGT, including queue time and one repair pass. Store receiving repairs take priority. The short idle CPU investigation follows this candidate and uses a separate hidden invented-data instance through the shared test lease.
