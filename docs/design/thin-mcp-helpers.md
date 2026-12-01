# Thin MCP helpers

The window will own the MCP servers for its chats. A separate executable will forward each provider's standard input and output over a local stream to a fresh server connection in the window. The provider configuration remains stdio, including providers whose adapters do not support HTTP. Each connection keeps the current server namespace, schemas, limits and cancellation behavior.

The helper must import only the local transport and relay protocol. Importing the desktop package would initialize diagram fonts, syntax lexers and compiled patterns before mode selection. Go specifies imported-package initialization before main. Moving that work behind desktop mode selection requires changing upstream dependencies or splitting the executable. The separate executable is the chosen split; no dependency fork is planned.

The Windows transport uses a byte-mode named pipe with an explicit current-user SID access list and rejection of remote clients. Linux and macOS use a pathname Unix stream socket inside a newly created owner-only directory. Both Unix endpoints check the peer's effective user through documented socket credentials. A process belonging to the same OS user still needs a host-issued route capability. OS identity alone does not select a bus session.

Each host instance creates fresh route capabilities. A bus route binds one server to one registered bus session. Applet calls retain their existing context capability, binding and revocation checks. A relay connection cannot supply another bus session ID. Revoking a route closes its admitted connections and cancels their work. Host shutdown closes admission, closes active streams and joins handlers before closing the bus or applet services.

The relay protocol starts with a bounded versioned admission line and a short acceptance reply. No MCP bytes are forwarded until admission succeeds. After that, the stream carries the provider's newline-delimited MCP bytes unchanged. The helper does not parse tool arguments, retain transcripts or open the bus database. A broken connection ends the helper. It never retries requests or reconnects transparently, because a lost reply may follow a completed mutation.

The installed command front door will remain at the existing CLI path. Window-hosted `mcp` will use the small relay. Terminal `mcp` must continue to serve the real bus without a running window, including hook binding, channel wakeups and heartbeat. Other commands will dispatch to the full backend. Installation must ship and check both executables together. A real terminal backend remains part of its memory cost.

The delivery order is the applet and bus relay, followed by the CLI front door and its installer changes, followed by deferred startup history loading. The initialization-only shortcut is omitted because changing imported initialization exceeds its bounded scope. These changes require independent verification and do not extend transcript-store receiving clearance.

## Verification

Transport tests must cover owner admission, invalid capabilities, protocol mismatch, fragmented input, immediate MCP traffic after the prelude, cancellation, EOF, host shutdown and revocation during a call. Parallel chat connections must remain independent. MCP comparisons must cover initialization, tools, notifications, large replies and cancellation through each namespace. Provider configuration tests must cover Claude, Codex, Devin and Ollama. Terminal tests must run with no window and confirm that hooks and channel wakeups still work.

An isolated Windows prototype measured about 69.4 MB private memory for the full applet helper and 14.9 MB for a thin named-pipe relay after garbage collection. The full helper retained about 5.4 MB of Go heap. Its executable also contains a large writable image section, including a 32 MiB runtime cryptographic scratch symbol. Symbol size does not prove physical residency. Production memory comparisons must include additional state retained by the host; Linux and macOS memory remain unmeasured.

## API contracts

The transport uses documented [Windows named pipes](https://learn.microsoft.com/en-us/windows/win32/ipc/named-pipes) with explicit [pipe security](https://learn.microsoft.com/en-us/windows/win32/ipc/named-pipe-security-and-access-rights), [Linux Unix socket credentials](https://man7.org/linux/man-pages/man7/unix.7.html), and macOS local socket credentials. The Go MCP SDK's IOTransport supplies the same newline-delimited framing as StdioTransport. The helper does not depend on provider-specific undocumented options.
