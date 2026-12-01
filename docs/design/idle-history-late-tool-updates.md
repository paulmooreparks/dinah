# Late tool updates after capture retirement

This source review covers the five providers in `internal/providers/providers.go` on the master-based idle-history branch. It treats a notification as late when it names a tool call whose turn or replay has completed. No correctness argument assumes that an external adapter stops notifying after a prompt response.

| Provider | Sources that can reach a finished call | Capture rule |
| --- | --- | --- |
| Claude | The external ACP adapter sends tool calls and updates through `internal/claudeagent/claudeagent.go`'s prefix handler and `internal/acp/conn.go`'s reader. The host does not filter tool updates by a completed-turn identity. Replay also supplies merged tool rows. | Keep the finished call's ID and first/last row positions. Reload before a late update. Apply terminal result rows at that call's ending position; preserve or update its visible header and apply nonterminal output to the canonical saved projection. A new call event with a reused ID starts a new call generation. |
| Codex | `internal/codexagent/events.go` translates command output deltas, item-started and item-completed notifications. Command output deltas have no completed-turn check. Tool item handling also lacks the text-turn admission guard used for agent-message deltas. Thread replay emits completed tool snapshots through the same item translator. | Keep the finished call's ID and row position. Reload before applying a late delta or full result. Complete snapshots replace that row; output deltas extend its canonical projected output while retaining the disclosed truncation. A new call event starts a new generation. |
| Ollama | `internal/ollamaagent/conn.go` emits call start and terminal result around tool execution. `internal/ollamaagent/tools.go` streams command-output callbacks before `cmd.Run` returns. This owned path joins the command before its terminal result, but the host still handles any update reaching a finished identity. | Generic capture already appends each tool event as its own row. Reload and append every late update. Count it using an ID-only finished-call record. |
| Devin | The external ACP program reaches the common reader and handler. The local product contains no adapter rule that excludes post-response tool notifications. | Reload and preserve each late event through the existing generic row capture. Count every event naming a retired call. |
| Antigravity | The external ACP program reaches the common reader through the shared prefix handler. The local product contains no adapter rule that excludes post-response tool notifications. | Reload and preserve each late event through the existing generic row capture. Count every event naming a retired call. |

The common ACP reader calls notification handlers synchronously, whereas a prompt response releases its waiting caller. This preserves notifications preceding that response in the reader, but it provides no exclusion for a later notification. The idle release cannot infer completion from a timer or from that scheduling behavior.

## Retirement and visible projections

Turn and replay completion retire finished-call raw accumulators regardless of whether eviction is enabled. The finished-call map keeps cloned IDs and row positions only. Open calls remain pinned. No finished chat may be held because a completed result was shortened or redacted.

The saved row is the canonical text after retirement. Small structured layout metadata attached to that row must identify its displayed header, output projection and omitted-byte count without retaining raw text. This allows a late update to change a row without parsing ambiguous user-supplied headings or retaining a second output copy. Reconstructing raw text hidden by earlier redaction or truncation is impossible from the current JSON and is not a valid design assumption. A later full snapshot supplies its own replacement content. A delta extends the canonical visible projection and preserves a truthful omission notice.

Every late event increments diagnostics by provider and event kind, including a duplicate terminal event. Diagnostics contain no result text or private tokens. Reload failures remain visible failures and cannot silently acknowledge an update.

Differential receiving compares eviction disabled and enabled after the same retirement boundary. It includes Claude merged and Codex snapshot results that are shortened, results that are redacted, terminal corrections, output deltas, title changes and ID reuse. It compares the visible rows and persistence, checks that no completed payload remains reachable through the finished-call map, and records every unreleased chat with its reason.

## Added saved field

The optional message field is `toolLayout`. Its version 1 shape is shown below. Every number is a nonnegative integer. Title, status and body ranges are UTF-8 byte offsets into the existing `text` field; `bodyEnd` excludes the generated omission notice. `statusStart` and `statusEnd` delimit the complete displayed status line, including `Status: `. Empty ranges are valid. `omittedBytes` counts bytes absent from the canonical projection. `contentParts` preserves separators for merged output, and `hasContent` distinguishes an empty content item from no content item.

```json
{"toolLayout":{"version":1,"titleEnd":0,"statusStart":0,"statusEnd":0,"bodyStart":0,"bodyEnd":16,"omittedBytes":0,"contentParts":1,"hasContent":true}}
```

This field is required in the subsequent store port, including its field/chunk encoding, snapshot reconstruction and receiving. All existing fields retain their meaning and their rendered text. An older reader ignores the optional block; compatibility receiving must run the actual older reader against a file containing it. If an older writer removes it, the new reader still renders the existing text verbatim. It can hold that chat with a separate legacy-layout reason until the next successful capture save adds a block. Existing opaque tool text receives an opaque layout on that save, without guessing its header or changing text. Unknown versions remain readable and prevent eviction until supported metadata is available.

Streamed-save byte and hash parity includes messages carrying the new block. The paired memory report lists legacy-layout holds separately from active work or failed capture. A finished chat with no open call and current metadata cannot be held.
