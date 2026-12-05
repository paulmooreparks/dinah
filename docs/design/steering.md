# Steering active chats

Paul approved extending Claude's steering behavior to Codex, Ollama and Devin on 24 October 2026. This design follows the shared [Architectural Principles](Architectural%20Principles.md).

## Shared behavior

Provider capability checks use the current attachment's native session ID, as native steering delivery does. The stable Dinah chat ID remains the address for UI and ledger operations. Background observation and turn-end refresh also use the native session ID when calling the provider.

Ordinary keyboard and implicit form submissions steer active work when the selected provider and model report support. Otherwise those submissions queue. The explicit Queue and Steer controls retain their named action. Hook delivery is eligible only after session binding, and attachments require a native delivery path.

Steer adds guidance while preserving active work. Stop and Steer cancels the turn before sending a replacement prompt. An adapter that cannot deliver a steer during the active turn leaves the input queued for a later turn, including its attachments. A new steer never silently selects the cancellation path.

Each submission has an identity and visible state. Pending means that the input awaits a delivery boundary. Accepted means that a native runtime acknowledged the input; it does not establish that the model consumed it. Delivered means that Dinah inserted the input into Ollama's history or handed it to a hook. Queued means that the input awaits a later turn, while sent means that the later turn has begun. A failed submission whose delivery cannot be confirmed remains visible as unconfirmed and is never retried automatically.

The host serializes steering submission with turn settlement. A submission that reaches the host after a turn finishes is sent through the ordinary idle-chat path. A submission accepted into an adapter's local queue must either receive a delivery callback before that turn ends or return to host ownership for later delivery. The adapter must not retain an undelivered copy for another turn.

## Provider mechanisms

| Provider | Mechanism | Boundary |
|---|---|---|
| Claude | Existing bus queue and hosted hooks | PostToolUse adds context; Stop supplies follow-up instructions. |
| Codex | Native app-server `turn/steer` | The request includes the expected active turn ID and preserves the turn. |
| Ollama | Dinah's local steering queue | Dinah inserts user messages after a complete model response and its tool results, before the next model request. |
| Devin | Command hooks connected to the bus queue | PostToolUse adds context; Stop supplies follow-up instructions. |
| Antigravity | Workspace command hooks in `.agents/hooks.json` connected to the bus queue | PreInvocation injects a system message before the next model call; Stop continues the turn with the guidance. |

Codex and Ollama implement the internal `acp.Steerer` capability. The capability is an in-process interface and introduces no invented ACP wire method. Claude, Devin and Antigravity share the bus hook delivery implementation. A chat's hooks must bind the agent session to the window's bus session before the host uses hook delivery.

Codex's expected turn ID prevents a late request from changing a different turn. A lost or failed RPC response is reported without an automatic resend because the host cannot establish whether the runtime accepted the input. The existing prompt conversion handles text, images and supported embedded context for both ordinary prompts and steers.

Ollama's running generation and tools finish normally. Dinah then appends queued guidance to the conversation and persists it before reporting delivery. A steer arriving during a final response causes another model exchange in the same host turn. Input cannot be accepted after the adapter closes that turn's steering boundary. Existing round limits still apply; insertion into history does not promise another exchange if a limit or cancellation ends the turn.

Devin's project hooks file receives an idempotent command entry for UserPromptSubmit, PostToolUse and Stop, preserving existing hook entries. The installed `dinah steering-hook` command reads documented hook input and emits documented hook output. The Devin subprocess receives Dinah's state directory through DINAH_HOME so that the command opens the same bus database. Devin hook session IDs are namespaced separately from Claude's IDs. The hook entry is the bare command, since the hooks file belongs to the project and may be read on another computer. The window starts Devin with the folder of the command program installed beside it first on PATH, so the hook runs that program whether or not the person's PATH has the folder, and whichever other program of the same name is on it. A window with no command program beside it, such as a test build, needs the command on PATH.

Antigravity's workspace hooks file (`.agents/hooks.json`) receives an idempotent `dinah-steering` entry for `PreInvocation` and `Stop`, preserving existing hook entries. The `agy acp` subprocess receives the same environment with `DINAH_HOME` and the command folder first on `PATH`. On `PreInvocation` and `Stop`, `dinah steering-hook` reads only the documented fields of Antigravity's camelCase JSON input (`conversationId`, `hookEventName`, `lastUserInput`). The first conversation bound to a host turn is the only one that takes the chat's steering, so another conversation in the same turn, such as a subagent's, takes nothing even when its input repeats the turn's marker. The hook binds the prefixed conversation session on `PreInvocation`, and emits `injectSteps` (`systemMessage`) on `PreInvocation` or `{"decision":"continue","reason":...}` on `Stop`.

Attachments use native delivery where the adapter and model support their content. The host checks image support before choosing automatic delivery. Codex uses the selected model's documented inputModalities catalog field, and Ollama uses its model capabilities. Missing attachment capability information selects Queue. Hook paths cannot carry attachments, so those submissions stay queued for the next turn.

## Provider changes during active work

Changing providers remains unavailable while a chat is working, reconnecting, or holding queued messages, for every provider. Session snapshots returned when a chat opens update the same working and queue state as live events. Reopening a running chat must not temporarily enable the provider dropdown while waiting for another turn-state event. Partial metadata updates preserve the last known working state.

## Verification

Protocol tests exercise Codex's expected turn ID, native acceptance and rejected requests. Ollama integration tests hold a generation open, submit steering, and verify ordering after both tool results and final responses, including persistence without duplication. Host tests cover accepted delivery, pending delivery, unavailable adapters, turn-boundary fallback and ambiguous errors without cancellation. Hook tests exercise Devin's session binding, context output, Stop continuation and single delivery. Registration tests preserve existing hooks and reject malformed input. The browser suite checks pending, accepted, delivered, queued, sent and unconfirmed labels.

The fixture tests use controlled protocols. An additional opt-in live test passed against the installed Devin ACP runtime on 24 October 2026: UserPromptSubmit bound the session, the queued guidance reached a lifecycle hook, and the same prompt response included a token supplied only through that guidance. The live test uses an isolated workspace and state database. The installed Codex CLI 0.162.0 also exports the expected turn/steer schema, including expectedTurnId. Codex and Ollama steering have fixture coverage; no live model test is claimed for them.

## External contracts

- [Codex app-server steering](https://learn.chatgpt.com/docs/app-server#steer-an-active-turn)
- [Ollama chat requests](https://docs.ollama.com/api/chat)
- [Devin hook configuration and output](https://docs.devin.ai/cli/extensibility/hooks/overview)
- [Devin lifecycle hooks](https://docs.devin.ai/cli/extensibility/hooks/lifecycle-hooks)
- [Antigravity lifecycle hooks](https://antigravity.google/docs/hooks)

ACP v2's revised prompt lifecycle remains a draft. This change does not migrate Dinah's ACP v1 client or assume that Devin accepts concurrent v1 prompt requests.

## Delivery failures and recovery

Paul approved closing the recovery and delivery gaps on 24 October 2026. Before dispatching a steer, the host saves its original text, document reference, attachment bytes and prepared content blocks in the bus database. Delivery receipts update that record. A pending record survives a lost response or application restart without authorizing an automatic resend. Queued fallback records remain pending while their later prompt runs, so a crash between starting that prompt and receiving its result cannot erase the recovery evidence.

Opening an idle chat shows unresolved submissions with Copy to Draft and Dismiss controls. Copying appends to an existing draft and preserves attachments. It does not send. A document-context conflict requires clearing the existing selection first. A definite local rejection restores an empty composer; if the person has already typed another draft, the failed submission remains available through Copy to Draft. An uncertain native response stays visibly unconfirmed and requires an explicit copy before another send. Dismissing a recovered submission and deliberately dropping a queued fallback remove it from recovery suggestions.

Ollama propagates conversation-write failures and acknowledges insertion only after the history save succeeds. A failed transaction during insertion may still leave a recoverable file transaction, so it produces an unconfirmed delivery result instead of an automatic fallback. The turn stops on persistence errors. Cancellation immediately closes the adapter's steering boundary. Guidance submitted while an approval is outstanding neither answers the approval nor bypasses its tool result.

## Hook turn ownership

Each hosted hook turn receives a fresh random marker. The bus records the active marker before the prompt starts, and UserPromptSubmit may bind only that active marker. Settlement closes delivery before withdrawing pending messages. Pending guidance carries its turn marker, preventing old rows from leaking into a later turn.

Devin's helper also passes the documented prompt_id through binding and delivery. Events from a previous prompt cannot consume a current prompt's guidance, and an old UserPromptSubmit cannot replace a newer binding. Claude continues using its existing synchronous hosted hooks and session identity. Dinah does not invent a Claude prompt_id or assume that one exists. Its host-turn marker protects binding and delivery windows; it cannot identify an arbitrary delayed Claude event after a newer binding solely from a session ID.

Regression coverage includes restart recovery of attachment payloads, explicit dismissal, delayed Devin events, closed hook turns, cancellation, unresolved persistence without replay, model image capability, and guidance submitted while an approval is unanswered. Browser coverage checks recovery controls, preservation of newer drafts, rejected submissions, uncertain delivery, and attachment restoration.

## Subagents

Paul reported on 19 November 2026 that a steering message could reach an agent's subagent and not the agent he was looking at. The PostToolUse hook that hands a steer over as context also fires for a subagent's tool calls, and what it returned went to whichever called next. While a subagent works, that is the subagent. A message for a chat outside the window is handed over by the same hook and had the same fault.

Claude Code documents `agent_id` on hook input from a helper, and its absence on the main thread. `agent_type` cannot distinguish them because the main thread can also have an agent type. The command form of PostToolUse receives the complete JSON on standard input. `dinah hook` rejects helper calls before reading any waiting guidance, and lets a parent call deliver even while the bus records running helpers. Delivery leaves those observations unchanged. This applies to hosted steering and external bus messages.

The older MCP PostToolUse entry does not carry caller identity. It retains the conservative guard while any helper is recorded. Installing a new program does not edit existing hook settings. Until the person replaces that entry, delivery can still wait for the last helper to stop or the parent's Stop hook. The bus count is therefore no longer a delivery gate for the command transport, but remains a safety gate for the legacy transport. A helper is refused by the command transport even if its SubagentStart was never recorded.

The SubagentStart and SubagentStop entries remain MCP hooks. They track helper observations for background-work status. Their lifetime rules are described in [Background work](background-work.md). The delivery repair neither changes those observations nor assumes that every stopped task fires SubagentStop.

### Existing hook settings

Only the PostToolUse entry changes. In the examples below, `<dinah-executable>` means the same absolute executable path already used by the SessionStart command hook. Preserve other hooks in this event and all other events. Applying the replacement is a separate person-authorised step; neither installation nor `dinah setup` writes the settings file.

Before:

```json
"PostToolUse": [{
  "hooks": [{
    "type": "mcp_tool",
    "server": "dinah",
    "tool": "hook_deliver",
    "input": {
      "session_id": "${session_id}",
      "event": "PostToolUse",
      "cwd": "${cwd}"
    }
  }]
}]
```

After:

```json
"PostToolUse": [{
  "hooks": [{
    "type": "command",
    "command": "<dinah-executable>",
    "args": ["hook"]
  }]
}]
```

Exec form passes the executable and argument separately, including paths with spaces. The full input avoids depending on MCP substitution for an absent field. The old MCP handler remains distinct, so it does not need to inspect settings or guess which transport called it.

Paul approved this change to his own settings on 29 November 2026, through Software Director (message 13628). The integrator makes it after the steering fix is installed, keeps a dated backup of the settings file beside it, and sends Software Director the before and after. Each Claude chat picks up the new entry when it next starts.

### Delivery boundaries and verification

A hook cannot inject guidance during uninterrupted thinking or writing. PostToolUse runs after a tool finishes; Stop runs when the response ends. The native Claude adapter advertises `_session/steering`, but its injection receipt does not establish which agent consumes guidance during helper work or promise interruption of a model response. This repair does not switch a bound hook session to that path or send through both paths.

Paul accepted this limit on 29 November 2026, through Software Director (message 13628). A steer for a Claude agent that is writing or thinking without a tool call is delivered at the agent's next tool boundary, or at Stop, and Dinah uses no undocumented route to deliver it sooner. A request to Anthropic for a documented way to put guidance into a running response goes through Software Director. If such a way is documented later, this section changes before the code does.

| Provider | Delivery path inspected | Verification and remaining limit |
|---|---|---|
| Claude | Bound hooks take precedence over native steering. | Command-hook regressions cover parent delivery with a running helper, refusal of tracked and untracked helpers, and single delivery. Existing MCP guard tests remain. Tool-free generation still has no hook boundary. |
| Codex | The host submits native `turn/steer` with the expected active turn ID. | Protocol tests cover active-turn submission and acknowledgement without interruption. Host tests cover busy bus delivery and question submission. This investigation has not reproduced a separate Codex defect or proved live model consumption timing. |
| Devin | The command hook supplies guidance at PostToolUse or Stop. | Existing hook tests cover binding and single delivery. It does not use Claude's helper-count guard and has no hook boundary during tool-free generation. |
| Antigravity | The command hook supplies guidance at PreInvocation or Stop. | Command-hook and host tests cover binding, subagent refusal, stale turn-token refusal, single delivery, and `.agents/hooks.json` registration. Tool-free generation still waits for Stop. |
| Ollama | The local adapter inserts guidance between completed responses and the next model request. | Existing controlled-response tests cover insertion and fallback. A running response finishes before guidance is inserted. |

The regression first failed because the command did not accept PostToolUse and hosted command calls stood down. After the repair, both hosted and external parent calls deliver while a helper observation remains live. These tests exercise the command handler and bus with invented content. They do not claim a live Claude run or a change to the person's settings.

The documented caller fields and command transport are in [Claude Code's hook input reference](https://code.claude.com/docs/en/hooks#common-input-fields) and [command hook fields](https://code.claude.com/docs/en/hooks#command-hook-fields). The adapter's installed SDK type declaration also defines `agent_id` as absent on the main thread, including sessions started with `--agent`.

Devin's steering hooks are a different program's and are unchanged.
