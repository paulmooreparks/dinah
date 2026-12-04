# Foundation native reopen

An ordinary reopen reconnects the active provider session stored on the chat. It retains the stable chat ID, provider-session row, native ID and attachment generation. Opening a window submits no prompt.

The application validates workspace ownership and the preceding handoff outcome before allowing the shared lifecycle to reconnect. A rejected or uncertain handoff still requires explicit continuation, because opening must not resend an uncertain submission. An already open conversation returns its current information.

The lifecycle selects ACP `session/resume` when the initialize response advertises it, or `session/load` when only load is available. Both are documented reconnect operations. Codex's adapter maps load to its documented `thread/resume`. Foundation discards replay updates through the existing handler and capture gates, preserving its durable history. Providers advertising neither operation return a capability error and leave the chat intact.

Reconnection binds the stored attachment to the actual provider connection and initializes capture with the stored generation before publishing the runtime. Later messages use the same admission and capture fences as a newly allocated session.

An ACP resource-not-found response can enter the existing Foundation continuation path on the same stable chat. Other errors, including timeouts and transport errors, leave the active attachment intact. No session listing, text matching or elapsed-time measurement establishes that a native session is missing.

The protocol contracts are the [ACP v1 session setup specification](https://github.com/agentclientprotocol/agent-client-protocol/blob/main/docs/protocol/v1/draft/session-setup.mdx) and the [Codex App Server documentation](https://developers.openai.com/codex/app-server/). Shared architectural guidance remains in `Architectural Principles.md`.
