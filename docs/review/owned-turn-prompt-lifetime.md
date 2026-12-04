# Owned turn prompt lifetime

An owned turn keeps a caller-side Prompt value for reply waiting, cancellation identity and question removal. The native runner receives a separate Prompt value before its goroutine starts. Rebinding may replace the runner's value with blocks for the current attachment without writing the caller's value.

Both values retain the same reply pointer. Capture uses the conversation mutex, and the reply completion channel publishes the terminal result. This change does not copy the reply mutex or capture buffer. The existing admission reservation, dispatch receipt and shutdown join still govern the owned call.

The rebinding regression exercises native dispatch with replacement content, reply completion and cancellation after dispatch. The desktop service-turn regression exercises successive owned calls and busy refusal through the application boundary. Race detection must cover both paths because successful sequential output alone does not establish safe prompt ownership.

## Diagnostic scope

The original race report identified a write in TurnIO.run when assigning a rebound Prompt and concurrent reads in TakeTurnStoppable. The source correction gives the runner its own value while preserving shared reply identity.

The Windows unwind failure was observed during race-instrumented diagnostics. One unchanged ordinary service-turn run without a debugger or race detector passed. That single comparison does not establish that every ordinary execution is immune to the tooling failure. It establishes only the tested outcome; original diagnostic failures remain retained separately.
