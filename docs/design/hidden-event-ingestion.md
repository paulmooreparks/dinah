# Hidden-page event ingestion

Incoming agent events must advance the page's current state independently of animation frames. A hidden document must not accumulate an event history waiting for the person to reveal it. This change is separate from releasing closed-chat controllers, which depends on the lossless host view-history contract.

## Admission and rendering

The event pump applies hidden-page batches immediately in their existing order. On a transition to hidden it drains already admitted work without a frame. Visible admission is limited to 256 queued entries and 1 MiB of serialized payload; pressure drains admitted work before accepting more, and an oversized current batch is applied inline rather than retained for a later frame. Unnumbered text deltas are never coalesced or dropped. Resync's barrier therefore does not depend on a hidden document producing animation frames.

View invalidations still coalesce by their existing scheduler key. The existing transcript handlers create some row structure while applying events; this change does not claim a model-only DOM implementation or a global controller budget. Their existing per-chat row and tool-output bounds still apply.

On becoming visible, the scheduler finishes the active window's eligible dirty work before returning from the visibility handler. Other window-owned jobs wait until their window is shown, then finish from current state. The page does not replay each received delta over successive visible frames. Scroll preservation remains in the existing keep-place and follow-tail paths. The implementation must measure reveal time after 20,000 events distributed across sixteen chats and record it with the handoff. A reveal longer than roughly 100 ms must not synchronously finish every background window.

The browser foundation is the HTML Standard's event-loop processing model: tasks and microtask checkpoints precede rendering opportunities. The implementation uses normal synchronous handlers and animation-frame callbacks, without assuming a hidden frame cadence or timer deadline. See https://html.spec.whatwg.org/multipage/webappapis.html#event-loop-processing-model.

## Numbered-event cache

The out-of-order payload cache is limited to 256 entries or 1 MiB per chat, and 2,048 entries or 8 MiB across the page. Bytes count serialized payload bytes; entry limits additionally bound object overhead. A payload larger than its budget is not cached.

Under pressure, the affected chat releases held payloads and retains its generation, last applied checkpoint and highest observed event number. It recovers from ChatEvents instead of keeping an unbounded second event log. Events that arrive during that read advance the high-water number. Recovery continues from the newly applied checkpoint until it reaches that number. Generation changes invalidate older reads and release their cached bytes. Existing explicit loss reporting remains in force if the authoritative recovery log is truncated or unavailable. The page never pretends discarded text is current.

A recovery response that makes no progress gets one immediate retry, since its checkpoint may have been captured before a concurrent event. A second response without progress reports the existing loss warning and retains the checkpoint for a later event or resync. It does not start an unbounded read loop.

## Verification

The source-level regression reproduces 20,000 hidden events with no frames, hidden resync completion, visible admission pressure, out-of-order cache pressure and completion before the first visible frame. Browser checks exercise sixteen real frontend chat views, both following and read-back positions, final first-frame text, and fixed window, taskbar and anchor geometry. The handoff distinguishes source-level controlled visibility from a native hidden-window measurement.

Focused regression coverage includes hidden-event-ingestion, hidden-event-budget, render-scheduler, chat-sequence, chat-snapshot-sequence, chat-unread, chat-last-read, chat-scroll-place, chat-replay-isolation, chat-background-replay, ui-state, keyboard and host-menus-order. Full hosted checks run on the pushed branch under the integration guide.
