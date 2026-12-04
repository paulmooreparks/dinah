# Replay delivery lookup cost

Replay restoration must preserve the first exact normalized delivery prompt match, including duplicate groups and Unicode whitespace. Existing settlement at the first non-user update and at replay completion remains unchanged. Replay numbering is outside this change.

The current replay restoration scans and normalizes saved delivery groups for every held user prompt. It also capacity-clamps the replacement append, copying the accumulated replay prefix, and drops the entire identified-message cache. A later identified message then rebuilds that cache from the transcript. The change builds a compact candidate lookup once for the saved replay baseline, verifies candidate words exactly, reuses replay capacity, and invalidates only discarded suffix rows. The index retains group spans and hash keys rather than another normalized copy of prompt text. It is cleared at replay completion, replacement, deletion and replay restart.

A growing-history fixture measures restoration followed by an identified-message snapshot, so repeated prefix copying and cache rebuilds remain visible in the baseline. Local results and matched Diagnostics replay and active-turn evidence will be recorded separately. A local benchmark cannot establish the required allocation-rate and mutex-wait reduction for the application.

## Deferred ingress receiving

The applet relay currently serves MCP with MaxLineLength set to -1. A single relayed line remains unbounded and belongs to the separate streaming-ingress work. The localstream package has dedicated Linux credential tests but no Windows tests of its own; Windows relay integration and pipe access-list tests provide the current coverage. Neither limitation is changed by this replay lookup fix.

## Local receiving

Local build and vet passed. The private profile guard passed, followed by focused replay, delivery, identified-message and history tests under the race detector. The focused run also passed existing settlement-before-flush and metadata-boundary checks. Numbering and redaction code were unchanged.

The same benchmark ran before and after the change with three 100 ms samples per size. Median allocated bytes per restoration plus identified-message snapshot were as follows.

| Saved delivery groups | Before bytes/op | After bytes/op |
| --- | ---: | ---: |
| 100 | 57,204 | 1,581 |
| 1,000 | 551,138 | 1,584 |
| 5,000 | 2,416,891 | 1,597 |

At 5,000 groups, the allocation reduction is about 1,513 times. The fixed path reports 23 allocations per operation at every size. Index construction occurs once for the fixture's replay baseline and is amortized across its lookups. This fixture measures the identified root causes; it does not replace the combined build's hidden Diagnostics capture at chat load and during a tool-heavy turn. That application proof remains pending.
