# Native prompt dispatch translation

Claude and the shared ACP prefix wrapper distinguish host session IDs from native IDs. Their ordinary Call methods translate outbound session fields and restore host prefixes in responses. An inherited PromptWithDispatch previously bypassed those wrappers and sent a host-prefixed session ID to the native endpoint. Wire regressions reproduce the discrepancy for both wrappers while retaining identical resource-link fields.

PromptWithDispatch now uses the same internal call path as Call, including existing session translation, response mapping and error propagation. The underlying ACP connection still reports dispatch once after a successfully written request. Cancellation or a closed transport before submission produces no callback. The resource URI, name, MIME type and file-handoff representation are unchanged. No store, permission or adapter-package modification is involved.

The existing client error type exposes code and message. Both call paths retain that behavior; optional JSON-RPC error data remains available in the diagnostic wire trace. The regression compares the supported error fields and separately verifies that the full error payload remains in the trace.

The [ACP prompt-turn protocol](https://agentclientprotocol.com/protocol/v1/prompt-turn) associates a prompt with an established session. The pinned Claude adapter checks its session map before converting prompt content. Its resource_link conversion formats the URI as a text reference. These source findings and invented wire controls do not establish the exact transmitted request of a receiving failure without its outbound trace. Actual resource consumption remains an integrated receiving requirement.

## Diagnostic trace launch

Claude protocol tracing is disabled by default. Set DINAH_CLAUDE_ACP_TRACE=1 only in the environment of the diagnostic desktop child process before launching the reviewed frozen binary. The option is read when launching a Claude connection; changing it cannot change an already-running connection. It adds no persistent setting or visible control.

For example, a harness using Node's documented child_process.spawn API can preserve its existing environment and add the isolated profile and trace selection:

```js
const { spawn } = require('node:child_process');
const child = spawn(frozenDesktop, [], {
  windowsHide: true,
  env: {
    ...process.env,
    DINAH_HOME: testHome,
    DINAH_SHELL_ENTRY_FILE: receiptPath,
    DINAH_NATIVE_STARTUP_PROBE: '1',
    DINAH_CLAUDE_ACP_TRACE: '1'
  }
});
```

Existing provider login environment remains in place. The profile, scratch workspace, receipt and all artifacts belong to the diagnostic run. Use the existing hidden harness readiness and owned-process cleanup; this example only specifies child environment selection.

The destination is <test DINAH_HOME>/logs/acp-trace.log. It uses the existing buffered rotating writer with a 32 MiB file limit and four retained backups, acp-trace.1.log through acp-trace.4.log. Existing protocol redactors and registered channel/API-key secrets remain active. Diagnostic prompt, resource and response data can still be private. Preserve the trace files privately after normal owned-child shutdown flushes the writer. Record any rotation or dropped-data notices; an incomplete trace cannot establish an unobserved request.

For timing runs, launch a fresh owned process with DINAH_CLAUDE_ACP_TRACE absent or set to 0. Confirm that the launch metadata records tracing disabled. The same frozen binary is used in both modes. Traced timings are diagnostic evidence and do not count toward acceptance timing. Do not alter the frozen executable or resend a preserved failed handoff to obtain a trace.
