# Disabled ACP trace cost

The transport now returns before constructing a protocol trace prefix or header when its trace writer is nil. The writer is fixed at connection construction. Enabled tracing retains its existing formatting, redaction and writer path. Diagnostic error redaction remains active independently of protocol tracing.

The provider launch paths differ. Codex passes nil and disables ACP protocol tracing. Claude also defaults to nil; a launch-only diagnostic opt-in is documented in [Claude prompt dispatch](claude-prompt-dispatch.md). Devin and Antigravity provide the rotating trace writer. Ollama uses a separate transport. The disabled transport fast path remains unchanged.

The large traceLine entry in the invented multi-chat profile came from enabled Devin tracing. This guard does not remove that enabled-path cost. The fixture's raw profile is useful for shared transport allocation attribution but does not imply the same trace policy for every provider.

## Verification

The change is based directly on 7e2f2ef69720d3822b21ca59648cd1c1899bd05d. Build and vet passed. Locked ticket 8151 acquired at 22:12:54 SGT on 1 December 2026, within three minutes, and passed the private profile guard and focused ACP trace, refusal-redaction and malformed-protocol tests.

The new regression requires zero allocations for disabled full and header trace preparation, including direct traceLine calls, and fails if a disabled trace invokes a redactor. A full-output assertion complements the existing exact header-output and credential-redaction tests.

The per-line benchmark used a 4 KiB invented text payload, the existing applet-context redactor and an io.Discard sink. It excludes rotating-file buffering and disk costs. Each case ran 1,000 iterations on Windows amd64.

| Mode | Bytes per line | Allocations per line | Nanoseconds per line |
| --- | ---: | ---: | ---: |
| Disabled, full | 0 | 0 | 3.8 |
| Disabled, headers | 0 | 0 | 3.9 |
| Enabled, full | 14,784 | 7 | 3,878 |
| Enabled, headers | 229 | 6 | 227.5 |

These figures are local measurements of the trace preparation and redaction path. They do not establish an enabled-tracing policy or an application-wide performance result. The shared multi-chat allocation comparison will use the separately supplied transport/replay candidate.
