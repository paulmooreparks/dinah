# JSON startup lazy restore

The startup candidate builds on 3de74de5 and uses the existing SavedConversation and ChatEvents interfaces. Architectural guidance remains in `C:/Users/paul/OneDrive/Documents/Architectural Principles.md`.

Saved chat windows retain their identities and placement when the layout is restored. Only exposed windows construct controllers and transcript DOM at startup. The existing startup cover remains in place until those initial chat views have finished restoring and drawing, including their saved scroll positions. The implementation does not introduce a page service, a second history representation or a new user interface.

The change covers startup. Later reopen preparation and changes to PUDL's prepare-before-show routes remain outside this candidate. Existing closed-chat event reduction and lossless reopen behavior must continue to pass their current checks.

The receiving check compares the complete rendered transcript of the first visible chat against eager restore after the restore and render promises settle. It also checks stable placement and scroll, rich content, event catch-up, and the absence of transcript DOM in unexposed startup windows. A corrected isolated parity measurement must pass before handoff. Store receiving keeps queue priority.

Startup picture readiness includes only images intersecting the chat's exposed viewport, including its scrolling ancestors. Those images start loading explicitly before decode is awaited. Rejected decodes settle the wait. A ten-second limit releases the cover and logs pending window/image indexes without image data. Offscreen pictures remain lazy. Saved picture blocks currently have no intrinsic dimensions, so this candidate preserves the existing thumbnail layout; it does not create fixed image tiles. The safety limit preserves eager restore's existing late-image behavior.

The parity fixture renumbers complete ID and reference tokens by order of first appearance. It rejects dangling references and tests that pointing at a different existing element changes the result. Pictures participate in the rich-content fixture, and a late picture with dimensions reserved in its markup must preserve the following row and the scroll position.

The initial estimate is four to six working hours plus queue time for implementation and clean-clone verification. The estimate includes the startup cover, JSON restore integration, complete transcript parity and the existing lifecycle regressions. It excludes implementation of later reopen preparation.

The first measurement used an unchanged 561f717e binary and a private startup-policy interception over thirty copied chats. Median settled headless-renderer private memory was 0.688 GB eager and 0.147 GB lazy, a 0.541 GB difference. Its early-window predicate observed partially drawn content and failed text parity, so its startup times do not establish complete first-frame readiness. The fixed cohort and headless renderer also do not quantify the fraction of a separate live renderer reading.
