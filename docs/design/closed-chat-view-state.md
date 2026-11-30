# Closed-chat view ownership

Closing a chat releases its page and controller while retaining its current logical rows and complete draft. Reopening uses this retained state and does not reread the saved transcript. This first release does not impose the later store-backed text budgets.

## Retained state

The retained model owns the existing row window, tool output at the current 32,768-character cut, message identities and completion markers, group membership, timestamps, draft attachment bytes, mentions, document context, filled skill parameters, selection and scroll position. Provider events update this model while the chat has no view. They do not create a controller or accumulate a second event queue.

Each unchanged row also carries a presentation cache made from its already-rendered markup. This cache preserves disclosures and rich-content state without retaining DOM nodes, callbacks or the old controller. A changed semantic row invalidates its cache and is rendered from the model. SVG drawings are serialized separately as XML and reconstructed through the diagram module's XML parser; they never pass through the HTML parser. Large-message page positions are separate values that the bounded-text renderer restores.

Presentation caches are transient page memory. They are never written into a transcript or used as a new history format. The later page-budget release must account for their strings and media backing alongside semantic text.

An already-loaded picture also retains its decoded pixels as ImageData, with a charge of four bytes per pixel. A new canvas paints those pixels synchronously during preparation and covers the replacement image until its documented decode promise succeeds. This avoids depending on a browser image-cache hit for the first frame. A failed decode leaves the retained picture visible. Closing again captures or reuses the pixels and detaches the old image and cover, so an outstanding decode cannot retain their former page through the parent chain. The temporary capture canvas resets its dimensions after reading the pixels. These operations use the [HTML canvas and image-decoding contracts](https://html.spec.whatwg.org/multipage/canvas.html#pixel-manipulation), without retaining a DOM node in the model.

An update waiting for the render scheduler remains authoritative at close. Capture marks that row for synchronous rendering from its current text during preparation, while preserving its settled rich blocks and any loaded image backing. Recovery rows retain their submission payload and restore both Copy to Draft and Dismiss. A dismissal that completes while closed removes the retained row.

Pending failed-step summaries keep plain data even if their transcript rows leave the row window. Turn costs use shared account facts, and a closed turn clears the prior reply suggestion. These metadata updates do not construct a chat view.

## Preparation and adoption

The workbench declares the documented PUDL 0.114.0 `pudlWindows.prepare(context)` callback before the window script loads. It routes preparation to the registered item kind. The callback builds a complete detached surface for a closed chat from its retained state. It does not publish a controller, consume the model or modify the draft.

Only successful adoption activates the controller and transfers the retained state into its new bindings. Both applet initialization and the post-commit window-open handler can request activation; activation is idempotent and does not depend on which listener runs first. If preparation of a later restoration target throws, every retained model remains owned by the closed chat and the prior arrangement remains unchanged.

A disconnected backend reconnects behind the retained display. Reopening does not replace that display with the saved projection. A saved read or display copy that was already in flight when close occurred can finish into a data-only model. If the window reopens during that operation, preparation rebuilds its retained display and keeps the replay separate until normal finalization.

The PUDL contract is retained in the verified 0.114.0 archive under `review-artifacts/pudl-v0.114.0-release/extracted/pudl-0.114.0/docs/WINDOW-PREPARATION.md`. Dinah uses its pre-adoption preparation and post-commit notification guarantees. It does not infer a paint boundary from requestAnimationFrame or microtask timing.

## Release gates

The original close-eight fixture must show no closed transcript DOM and no DOM growth from closed events. Product reopen fixtures must cover Dinah's own open call, direct links and Back with saved placement, including tool output longer than 4,096 characters and a complete unsent attachment. A multi-target preparation failure must preserve the prior arrangement and both retained drafts.

Live and closed event streams must reconstruct the same row kinds, content and actions. Rich-content checks must cover diagram and image controls, long-message paging, disclosure state and first-show geometry. Close during history loading, pending file completion, continued-chat ownership and repeated close/reopen remain required lifecycle checks. Passing the narrow reopen fixture does not clear these gates.

A pending attachment read follows an immutable draft identity across close, reopen and session rekey. Its owner resolves the current attachment array on completion, because Send replaces that array. The retained callback never holds an old controller or page root. A completed file therefore belongs to the current draft even when the first prompt has already created the session.

Opening a retained closed chat selects quiet reconnect before any window operation can consume its closed state. Provider replay builds separately, while the complete retained display remains visible. Reading position is reapplied synchronously after the rebuilt controller has refreshed its connected layout, and again when the applet attaches it. The first-frame regression checks the actual reading target rather than accepting a later correction.
