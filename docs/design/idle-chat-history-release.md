# Idle chat history release

The first candidate builds on master f50b34e1 and uses JSON persistence. It releases decoded history after five idle minutes while leaving the conversation, provider connection, page and event log alive. The store port follows separately. Bounded main-history stage 1 remains parked.

The implementation follows the shared Architectural Principles document at `C:\Users\paul\OneDrive\Documents\Architectural Principles.md`.

## Ownership

Each conversation owns one history residency controller. Callers acquire a lease before taking the shared transcript mutex. Concurrent reloads coalesce behind the controller; the file is read outside the transcript mutex. A lease pins both transcripts and their tool and message indexes until its caller finishes. Accessors that already require the transcript mutex keep that requirement and must be reached through a leased entry point.

Eviction uses the same controller as reload. It refuses leased histories, replay, unfinished turns, pending prompts or steering, configuration, background work, subagents, active tools, incomplete capture and failed persistence. It rechecks eligibility while holding the transcript and conversation mutexes in their existing order. Starting a turn either prevents eviction or reloads before capture begins. A timer is only an opportunity to inspect eligibility; elapsed time never proves that work has finished.

The idle threshold has one named constant. Every history access refreshes its idle timestamp, so repeated reads can keep a chat resident. Eviction clears saved and replay transcripts together with every map keyed by either transcript. Small stream fences and residency metadata survive.

Completed tool indexes survive as call identifiers, row indexes, counters and offsets into the persisted row text, with a digest that rejects a changed row. They retain no tool-output strings or transcript pointers. Reload reconstructs their payload references from the decoded rows. A raw accumulator that cannot be represented by the persisted text prevents eviction, including a redacted or truncated prefix that the file cannot reconstruct. Paired measurements must report this refusal count, since it can reduce the achievable saving. Completion has its own flag because a merged call's first row keeps its original displayed status after a separate ending row is inserted.

## Reload and failure

Reload restores the persisted transcript without running session initialization, rewriting the file, starting a provider replay or resetting its log fence. Historical message indexes rebuild through their existing restoration paths. Unfinished tool accumulators prevent eviction because the file alone cannot reconstruct them.

A failed reload returns an explicit error. It cannot become a new empty transcript, acknowledge an unrecorded update or start a provider prompt without capture. Deletion and reinitialization must serialize with reload so a file read begun before deletion cannot republish the old transcript.

Consumers that receive a copied transcript may retain immutable text until their own work ends. They cannot retain mutable row or tool-map pointers beyond a lease. Receiving must prove that released transcripts and indexes become unreachable after these consumers finish.

## Receiving

The candidate needs store-off lifecycle, race and desktop receiving, including simultaneous reloads, turn admission during eviction, updates during reload, replay exclusion, pending and failed captures, deletion during reload, cancellation and corrupt files. Existing transcript bytes, tool update ordering and stream fences must remain unchanged.

The paired memory run uses the same invented thirty-chat corpus and active subset on baseline and candidate. It reports live heap and private memory before eviction, after eviction and after reopening an evicted chat, together with first-access latency for the largest history. It must distinguish retained copies and runtime page retention from live decoded history. No customer content is committed.

The master-only candidate target is 1 December 2026 at 23:00 SGT, including queue time and one repair pass. Store receiving repairs take priority. The short idle CPU investigation follows this candidate and uses a separate hidden invented-data instance through the shared test lease.
