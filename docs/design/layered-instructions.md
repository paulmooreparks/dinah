# Layered Standing Instructions

Every turn of every chat in Dinah's window carries the same standing block inside the person's message: the applet guidance and the chat communication rules. The block is about 6,000 characters, roughly 1,500 tokens, and it stays in the chat's history each time, so a long chat holds dozens of copies. This design moves the standing text into the agent's system prompt once per session, by a route the agent's own documentation describes, and leaves only what changes from turn to turn in each message. It also adds two places for the person to write standing instructions of their own, one for every chat and one for a team, alongside the role description each chat in a team already has. Paul approved the approach on 9 December 2026; nothing is built until he approves the mockup in `docs/mockups/layered-instructions/`.

The names in this document follow `names.md`: a chat is what the person talks to, a team is a group of chats with a lead, a role is a chat's job in its team, and an agent is the AI program in a chat.

## What a Long Chat Carries Today

I measured the standing block in the Dinah Team Lead chat's own transcript for 9 December 2026, a chat that ran all day and was compacted seven times. Each turn's block was 5,995 characters, and one context window, the stretch between two compactions, held up to 37 copies (Table 1). At about four characters to a token, that is 55,000 tokens of repeated text in the context at once, a little over a quarter of a 200,000-token window.

**Table 1** *Standing Text in One Long Chat, Today and After the Change*

| Measure | Today | After the change |
| --- | --- | --- |
| Standing text per turn | 5,995 characters, about 1,500 tokens | About 160 characters, about 40 tokens |
| Copies in the busiest context window | 37 | 1, in the system prompt |
| Standing text in that window | About 55,500 tokens | About 1,500 tokens in the system prompt and 1,500 in the turns, about 3,000 in all |
| Over the whole day (163 turns) | About 244,000 tokens sent | About 6,500 tokens in turns, plus 1,500 at each session start |

*Note.* Tokens are estimated at four characters each, since the measurement read the transcript and not the provider's tokenizer. The per-turn figure after the change is the applet context line, the chat identity line and the turn marker. Prompt caching lowers what the repeated text costs, but not the room it takes in the context window, which is what shortens a chat between compactions.

The communication rules are also sent twice today. They are part of the dinah-bus MCP server's instructions (`internal/mcpserver/server.go`, `windowDelivery`), which the agent may place in its system prompt, and they are repeated in every turn's applet context (`cmd/dinah-desktop/applet_mcp.go`, `appletPromptContext`).

## The Layers

A chat's standing instructions are made of Dinah's own standing text followed by the person's layers in a fixed order (Table 2). The layers for every chat, every team lead, and a team are plain text the person writes. The role layer already exists as the role description a lead gives a chat when it starts it, which the bus keeps as the chat's remit, and this design delivers it by the same route instead of only as the lead's first message.

**Table 2** *The Layers of a Chat's Standing Instructions*

| Order | Layer | Where it is set | Stored in |
| --- | --- | --- | --- |
| 0 | Dinah's standing text: the applet guidance and the communication rules | Dinah's code | `communication.Window` and the applet guidance, without the per-turn token |
| 1 | Instructions for every chat | Settings, Chat tab, "Instructions for Every Chat" | The settings file, as `instructionsForEveryChat` |
| 2 | Instructions for every team lead (chats that lead a team only) | Settings, Chat tab, "Instructions for Every Team Lead" | The settings file, as `instructionsForEveryTeamLead` |
| 3 | Instructions for this team | The team group window's toolbar, "Team Instructions", beside Team Allowances | The bus, keyed by the lead's chat, as team allowances are |
| 4 | The role | The role description given when the chat is started, or edited from "Role Instructions…" on the chat's team bar, its `Chat › Team` menu, and its Org Chart actions menu | The bus's `team_role_remits` and `team_members.remit` |

*Note.* Each layer is at most 8,000 characters. An empty layer is left out entirely, so a chat outside any team gets layers 0 and 1 only. A non-lead chat omits layer 2. A chat in a nested team receives layer 3 for every team above it as well as its own, outermost first, as Paul decided (Table 4).

Each layer is introduced by a short heading line, so the agent can tell them apart and a later layer can narrow an earlier one: "Instructions from the person for every chat", "Instructions from the person for every team lead", "Instructions for your team", "Your role in your team". Dinah's own text comes first and is not editable; the person's instructions cannot remove it, and where they conflict with it the agent is told that Dinah's rules about the bus and applets still hold.

## How the Text Reaches Each Agent

The standing text goes in once per session, by the route each agent's documentation gives for adding to its system prompt or developer instructions (Table 3). Where no such route is documented, Dinah sends the text with the session's first prompt, as a block of its own after the person's words and the applet context, and never relies on behaviour the vendor has not documented.

**Table 3** *Delivery Route by Agent*

| Agent | Route | Documentation |
| --- | --- | --- |
| Claude | ACP's `systemPrompt` field on `session/new`, `session/load` and `session/resume`, in `append` mode, sent only when the agent advertises `sessionCapabilities.systemPrompt` at `initialize`. The claude-agent-acp adapter supports it from 0.92.0; Dinah pins 0.101.0. | agentclientprotocol.com, Session Setup, "System Prompt" |
| Codex | The `developer_instructions` configuration key in the `config` of `thread/start`, and again on `thread/resume`. Dinah's Codex adapter advertises ACP's `systemPrompt` capability in append mode and passes the text on as that key. | Codex configuration reference, `developer_instructions` |
| Devin | The session's first message, unless Devin advertises ACP's `systemPrompt` capability, in which case that field. | No system-prompt route is documented for Devin today. |
| Antigravity | The session's first message, unless Antigravity advertises ACP's `systemPrompt` capability, in which case that field. | No system-prompt route is documented for Antigravity today. |
| Ollama | Dinah's own adapter advertises ACP's `systemPrompt` capability in append mode and adds the text to the system message it builds (`ollamaagent`, `system()`). | Dinah's own code. |

*Note.* ACP says a client must send `systemPrompt` only to an agent that advertises it, and should send it again when a session is loaded or resumed. Dinah's `acp.AgentCapabilities` does not read that capability yet, and reading it is the first step of the build.

Claude Code's documentation says it records the system prompt at a session's first request and reuses that record until the session is compacted. A changed layer therefore reaches a running Claude chat at its next session start or its next compaction, whichever comes first, which the setting's help line covers by saying "from its next start".

The first-message fallback for Devin and Antigravity has one limit that the system-prompt routes do not. A long session's compaction may summarise that first message away. Dinah sends the standing text again whenever it starts or reopens the session, so a reopened chat has it in full, but within one long session it is only as durable as the agent's compaction makes it. Both agents document a `SessionStart` hook that can add context, and if that proves more durable it is a documented route Dinah could use later; this design does not depend on it.

## What Stays in Each Turn

Three short lines stay in every turn, because they change: the applet context token, which the applet server issues per chat and may replace; the chat identity line; and the turn marker that lets the agent's hooks find the chat for steering. Together they are about 160 characters. The sentences that explain how to use the token (pass it exactly, never repeat it, it replaces an older one) move into the standing text, since they do not change.

## When a Change Arrives

A change to any layer reaches a chat when its session next starts: when the chat is opened after Dinah starts, when it is reopened after being closed, when it reconnects to its agent, or when it changes agent. A running session keeps the text it started with, because no agent documents a way to replace its system prompt mid-session. Both settings say so in one line beside the box, as the mockup shows. Dinah does not restart chats to apply a change, since a restart ends any turn in progress.

A change to the team layer reaches every chat in the team, its lead included. A change to a role description reaches only that chat.

## Judgement Calls

Dinah's judgement calls (reply suggestions, titles and the like) give Claude their system prompt through `_meta.claudeCode.options.systemPrompt` (`internal/claudeagent/bare.go`). The adapter's documentation does not describe that field, which breaks the rule against relying on undocumented behaviour. The build moves judgement calls to ACP's documented `systemPrompt` field in `override` mode, sent only when the adapter advertises the capability, which it does from 0.92.0. Codex judgement calls already use the documented `baseInstructions` and do not change.

## The MCP Server's Instructions

For chats in Dinah's window, the dinah-bus MCP server's instructions keep their own delivery text but no longer repeat the communication rules, which now arrive in layer 0 by a documented route. Chats outside the window, which a Dinah launcher starts, keep the full instructions, because the MCP instructions are the only standing text they get.

## Interface

The mockup in `docs/mockups/layered-instructions/` shows the initial two settings. "Instructions for Every Chat" and "Instructions for Every Team Lead" are text boxes on the Chat tab of Settings. "Team Instructions" opens from the team group window's toolbar beside Team Allowances, and "Role Instructions…" opens the same dialog from a team chat's top bar, `Chat › Team` menu, and Org Chart actions menu. Each has one help line saying that a chat (or team lead) uses a change from its next start. The interface uses the names in `names.md` and never says "member".

## Building It

The build has four parts, in this order. The first reads ACP's `sessionCapabilities.systemPrompt` at `initialize` and adds the `systemPrompt` field to `session/new`, `session/load` and `session/resume`, and moves judgement calls onto it. The second assembles the layers per chat and delivers them by the routes in Table 3, and cuts the per-turn block down to its three lines. The third adds the two settings and their storage. The fourth removes the repeated communication rules from the window chats' MCP instructions. Each part is tested against a stand-in agent that records what it receives, and the real-path check measures one long chat's context again to confirm the saving in Table 1.

## Measured After the Build

I ran the real desktop program hidden, once built from master and once from this branch, each with a real Claude chat sent the same three short turns, and read what Dinah sent from its protocol trace (Table 5). The pinned adapter advertised `systemPrompt` with override mode, accepted the appended text at `session/new`, and Claude answered every turn.

**Table 5** *What a Real Claude Chat Was Sent, Before and After*

| Measure | Master | This branch |
| --- | --- | --- |
| Standing text in the session request | None | 6,387 characters, once |
| Added by Dinah to each prompt | 6,517 characters | 227 characters |
| Communication rules in each prompt | Yes | No |
| Over 37 turns, the busiest context window measured in Table 1 | About 241,000 characters, about 60,000 tokens | About 14,800 characters, about 3,700 tokens |

*Note.* Each prompt's own words were 52 characters in both runs and are not counted. The last row multiplies the measured per-turn figures out to 37 turns and estimates tokens at four characters each.

## Decisions

Paul approved the design and the mockup on 9 December 2026 and made three decisions (Table 4).

**Table 4** *Paul's Decisions of 9 December 2026*

| Question | Decision |
| --- | --- |
| Which team instructions does a chat in a nested team receive? | Those of every team above it as well as its own, outermost first. |
| How long may each layer be? | At most 8,000 characters. |
| The team group window's toolbar has a "Members" menu, against `names.md`. | It is renamed "Chats" in this build. The lead's own team bar had the same menu for the same list, so it is renamed too, to keep the two alike. |

On 10 December 2026 (Q69 and Q70), Paul approved adding **Instructions for Every Team Lead** on Settings > Chat directly below **Instructions for Every Chat** (delivered only to chats that lead a team under the heading `Instructions from the person for every team lead`), and adding **Role Instructions…** on the team bar, `Chat › Team` menu, and Org Chart actions menu to edit or clear an individual chat's role instructions in the same dialog as **Team Instructions…**.
