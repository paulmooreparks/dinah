# Codex window-session legacy MCP suppression

A user-level legacy MCP entry starts a helper that redirects a window chat back to its bus. Removing that entry globally would also remove the service from chats launched outside the window.

The window's Codex adapter now reads the user configuration before launching its app-server process. It adds `-c mcp_servers.dinah.enabled=false` only when the user file defines that server. Missing configuration leaves the launch arguments unchanged. Unreadable or invalid TOML stops preparation with a generic error that includes no configuration text. The file is never written. The parser handles quoted keys and inline tables; it uses go-toml v2.4.3, with regenerated license notices.

The documented configuration switch disables a server without removing its definition. CLI overrides take precedence over user configuration and apply to the invocation. The change does not replace the server table, suppress any other inherited entry or alter the existing bus and applet injection.

- [Codex configuration reference](https://learn.chatgpt.com/docs/config-file/config-reference)
- [Codex configuration precedence](https://learn.chatgpt.com/docs/config-file/config-basic)

Unit tests cover defined, absent, missing, quoted, inline, comment-only and invalid configurations, the default home and CODEX_HOME. They verify exact arguments, unchanged config bytes and the existing managed bus/applet entries. An opt-in installed CLI test starts an isolated app-server without a model turn and reads its effective configuration. Both cases preserve the external, bus and applet entries; only the defined legacy server becomes disabled. The test uses an invented configuration and no credentials.

Claude remains unchanged. Its documented project toggle persists state in the user file. The SDK documents disconnecting a named server after startup, but does not establish a session-only startup omission with a guarantee against persisted settings. Strict MCP configuration would also suppress unrelated inherited servers.

- [Claude MCP disable behavior](https://code.claude.com/docs/en/mcp#disable-a-server-without-removing-it)
- [Claude SDK toggle](https://code.claude.com/docs/en/agent-sdk/typescript#togglemcpserver)

This branch changes future window-owned Codex launches only. It does not restart any live session, change an installed program or modify user settings. The Integrator should receive it after the tool-cache memory repair and run the hosted gate. Focused validation, the guard and the commit scan results accompany the handoff.
