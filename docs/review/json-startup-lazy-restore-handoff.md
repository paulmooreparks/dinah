# JSON startup lazy restore

The candidate defers construction of chat views that are covered when the saved layout opens. Exposed chats finish their JSON restore and rendering before the existing startup cover lifts. Window identities, placement and saved scroll state remain in the restored layout. Later-created windows retain their existing policy.

The implementation starts from `3de74de5`. Its production-source checkpoint is `ca897e32`; subsequent comparator and documentation changes through `655f2b86` do not change the embedded production frontend. The branch is `frontend/json-startup-lazy-restore`. No merge, publication or installation is included in this handoff.

## Evidence

All nine focused browser scripts passed at `655f2b86`. They cover reference normalization and incorrect-target rejection, picture readiness, complete initial JSON restore, startup stability, saved restore and mentions, lossless closed reopen, scroll restoration, rich content and closed-event parity. Logs are under `%TEMP%/fe-json-scroll-final-655f2b86/browser-logs`.

The compiled headless pair used thirty invented chats, each with four hundred text messages and two pictures. Both captures waited two idle minutes. Eager restore initialized thirty chats, read thirty histories and built 12,000 rows. Lazy restore initialized one chat, read one history and built four hundred rows; the other twenty-nine chats remained unbuilt after the idle period.

| Build | Renderer private memory |
| --- | ---: |
| Eager, `3de74de5` | 0.389267456 GB |
| Lazy production source, `ca897e32` | 0.140931072 GB |
| Difference | 0.248336384 GB |

These are headless Edge renderers serving the compiled desktop frontend, rather than populated native WebView2 renderers. The binaries and isolated profiles are retained under `%TEMP%/fe-json-startup-compiled-ca897e32`; the final captures and hashes are under `%TEMP%/fe-json-headless-final-612a60ae`.

Both captures contain four hundred matching text rows and identical picture sources, alternative text and intrinsic dimensions. Their initial strict comparison found two differences. The startup-visible picture changes from `loading="lazy"` to `loading="eager"`, which explicitly starts its request before decode is awaited. The offscreen first picture row initially retained a cached height estimate of 172px versus 171px. Exposing that row settled its measured estimate to 172px in both builds. The comparator does not exclude measured height estimates.

The final scroll comparison has identical cross-build geometry. Both builds reached the middle anchor at scrollTop 36725 with a 100px anchor offset, then the bottom at scrollTop 72992. Both stayed at that bottom when the test attempted a programmatic return while following mode remained active. The script reported its stricter same-build round-trip condition as failed in both modes. This does not establish that the return gesture succeeded; it establishes matching behavior between the builds. The cross-build geometry is accepted for this handoff. A PageUp variant that leaves following mode before returning is retained as a non-blocking follow-up.

The complete final transcript and picture parity hashes match after the identified startup-visible loading policy is canonicalized. Every row and named reference still participates in comparison. The final captures, geometry and the script's full result are under `%TEMP%/fe-json-scroll-final-655f2b86`. The non-blocking return-gesture variant is under `%TEMP%/fe-json-scroll-gesture-655f2b86`.

The comparator preserves literal empty fragments such as the hidden usage command's `href="#"`. It continues to validate every named target and rejects references that point to a different element. The scoped loading-policy option accepts only the image indexes identified as exposed at startup. Changing an offscreen picture's loading policy still fails its regression test.

## Native limitation

The release's hidden test mode deliberately leaves its native WebView empty while another browser drives the application. An empty native renderer was excluded from all memory evidence. An isolated diagnostic build added one browser debugging argument through the pinned WebView dependency's browser-options field. The owned-process record confirms that the browser and renderer received the argument, but no debugging endpoint appeared. Native populated-page memory, text/picture rendering and background exposure confirmation remain outstanding.

The diagnostic source copies, dependency replacement and executables remain outside this branch and must not ship. Their evidence is under `%TEMP%/fe-json-native-612a60ae` and `%TEMP%/fe-json-native-debug-probe-612a60ae`. The backlog requirement is [Populated hidden native test mode](../backlog/populated-hidden-native-test-mode.md).

## Runtime limits and scale

Only viewport-exposed pictures participate in startup readiness. Offscreen pictures remain lazy, rejected decodes settle the wait, and a ten-second safety limit logs pending picture indexes. Saved picture blocks have no dimensions, so the candidate preserves current thumbnail sizing and eager restore's late-picture behavior. It does not add fixed picture boxes or a new layout.

A counter-only live sample contained thirty-eight windows, 140,805 connected elements, 8,794 transcript rows and 3,347 tool rows, with sixteen pending and sixteen blocked render jobs. Startup chat views that are not exposed would contribute no initial controllers, transcript rows or view render jobs under this candidate. Several simultaneously exposed chats still initialize, and other applet kinds retain their current behavior. The aggregate sample does not identify the exposed-chat count, so the fixture's GB saving must not be extrapolated directly to that instance.

The candidate does not implement a store, page service or later-reopen preparation. Independent clean-clone receiving and the hosted combined master gate remain required before release.
