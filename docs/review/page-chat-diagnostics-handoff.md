# Page chat diagnostics receiving

The page-side chat-residency operation is implemented on frontend/page-chat-diagnostics. Product code is unchanged since c9075b8d. The final fixture at 442c7e33 models a live session with a matching saved checkpoint and empty journal, so its initial history can draw without an agent replay.

The response reports bounded scalar metadata for existing chat windows. It never constructs a view or reads history. Unknown visibility remains null; inspection overflow returns null counts and partial state. Opaque IDs are limited to 512 characters, requests to 256 chats, and node inspection to 10,000 elements per chat and 20,000 total. The Go envelope owns salted ID hashing and the external response cap.

Gate 8029 on c9075b8d passed agent-diagnostics, startup-hidden-wake and startup-unbuilt-traffic. Its new counter fixture failed before assertions because its fake live session omitted the checkpoint. That failed run remains recorded under the temporary directory fe-page-chat-diagnostics-c9075b8d. No product change was made to address the fixture.

The corrected fixture passed locally and then from a clean clone at 442c7e33 through scripts/with-test-lock.ps1. All twelve counter assertions and the page-error audit passed. Before admission, that clone passed go build ./..., go vet ./..., ESLint on the three changed product scripts and node --check on the fixture. The clone and dependency are preserved under the temporary directory fe-page-chat-diagnostics-442c7e33. This proves the page portion; integration with the Go Diagnostics envelope remains receiving work owned by Quality.

Quality should receive this branch and compose the page handler with the envelope. The PUDL visibility function remains optional, and current releases without its documented readiness return unknown visibility. Build attribution stays unknown when the construction path supplies no reliable cause. No live profile or live window was used.
