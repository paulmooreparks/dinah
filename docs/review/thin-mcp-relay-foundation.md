# Thin helper implementation handoff

The transport foundation is committed separately from provider integration. Its design is `docs/design/thin-mcp-helpers.md`. The current changes do not alter any provider launch, installed program or terminal command.

## Implemented and verified

The thin command in `cmd/dinah-mcp-relay` accepts connection environment variables or an absolute host descriptor with version, endpoint and applets/idle capabilities. It forwards standard input and output without parsing MCP. The host in `internal/mcprelayhost` issues random routes, bounds incomplete admissions, revokes connections independently and joins handlers on shutdown. `internal/relaywire` bounds the admission prelude and leaves pipelined MCP bytes untouched. `internal/localstream` supplies the Windows named pipe and Unix stream socket implementations.

The Windows foundation passed Go race tests for fragmented admission, invalid offers, preserving following MCP bytes, unknown routes, revocation isolation, cancellation and joined shutdown. The command and Windows transport compiled in that run. Native Linux/macOS execution, complete provider MCP parity, production lifetime behavior and installer integration remain unverified. The local memory prototype was separate from this source and exercised invented byte exchanges only.

The prototype used the same Go toolchain as the product. Full-helper private memory was 69,410,816 bytes after GC, versus 14,925,824 for a minimal relay. The full helper's live Go heap was 5,360,840 bytes; imported font/lexer/pattern initialization and a large writable image section explain why heap alone does not describe process commitment. A 32 MiB linked cryptographic scratch symbol does not prove that many physical pages are resident. The thin executable avoids those imports. Do not change cryptographic runtime policy to obtain the saving.

## Remaining integration

1. Expose an MCP transport seam in `internal/mcpserver.Server`, preserving the existing Run method and terminal channel transport. Each admitted stream needs its own SDK server/session. Keep applet admission limits per connection, with cancellation and ping outside the work queue.
2. Give App sole ownership of the relay host. Start it before managed provider registration needs the descriptor, and close/join it before closing bus or applet dependencies. Applet tool calls retain the existing current-context resolver, session binding and revocation. The generic persistent applet route must never gain bus-session selection authority.
3. Bind a bus route to the host's registered bus identity. Pass its capability through the managed server environment. Attach route cleanup to the existing lifecycle ChannelCapability, so failed opening and provider loss revoke it. A provider-switch candidate needs a separate route until adoption commits; do not revoke the old chat's route merely because the candidate registered the same bus identity.
4. Change managed applet/bus commands to the installed small executable. The persistent Devin applet registration needs a host-file service route, since it exists before the provider returns a native session ID. Update only product-owned registrations, retaining current checks for competing user configuration. Claude, Codex and Ollama keep their existing stdio transport.
5. Preserve the installed CLI path with a small front door. A window-hosted `mcp` delegates to the host's idle/redirect service, retaining hook steering behavior. Genuine terminal MCP delegates to the full backend and still works without a window, including session hooks, channel wakeups and heartbeat. Other CLI operations dispatch to that backend. The front door must avoid importing the full programs package if it brings rendering or cryptographic initialization back in.
6. Extend every platform's build, installation, update, identity and rollback paths to ship the relay, CLI front door and backend together. Existing CLI self-copy installation assumes the running executable is the full command program and must be corrected. Preserve old helper entry modes for compatible older registrations until their owned registration is updated.

A connection failure ends the relay without reconnect or request replay. Its input-copy goroutine may wait on provider stdin until process exit after host EOF. Verify process EOF, pending response behavior, cancellation and owned-child joining through actual provider launches before accepting this lifetime behavior. The host's route admission is infrastructure; existing per-chat authority remains enforced by the MCP server and applet context. No raw profile, capability or customer content belongs in a release record.

## Scope and sizing

The earlier census of 46 applet/bus helpers suggests roughly 2.2–2.4 GB gross reduction at a 13–17 MB relay allowance, before added host state. A later census found nine legacy copies belonging to this window, so the additional front-door saving attributable here is only about 0.35–0.37 GB at 54 MB per old copy. Copies belonging to another installed product require that product's separate packaging and receiving. Genuine terminal MCP retains a full backend and earns no claimed saving.

The original estimate was 5–7 engineering hours for integrated applet/bus relays and another 3–4 for the CLI front door and packaging, before platform receiving and queue delays. The successor should size the remaining work independently after reviewing this foundation. The Codex per-thread configuration defect remains with Engine and is a separate commit; it is not part of this transfer.

The initialization-only shortcut was skipped because the dominant font and lexer setup runs in imported packages before main. Moving it requires dependency changes or this executable split. No upstream fork or user-level provider configuration change is proposed.
