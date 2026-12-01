# Populated hidden native test mode

The desktop release does not currently offer a hidden native window that loads its application page. Setting `DINAH_SHELL_ENTRY_FILE` hides the native window and exposes the application through an isolated HTTP entry point, but the native WebView itself receives an empty document. Tests that drive that entry point in a separate browser therefore cannot use the native renderer's memory as evidence for the populated application.

A future test mode should keep the native window hidden while loading the application in exactly one native WebView. It should use an isolated profile and an ephemeral service port, expose bounded inspection and interaction through a documented interface, and identify every process it owns. Shutdown must join those processes before releasing the test lease. The test mode must not show a window, take focus, contact providers, or connect to another running desktop instance.

Native startup, store migration and bounded-history checks should be able to verify complete text and pictures, deferred view construction, renderer memory and same-profile relaunch through that mode. An empty native page must fail its populated-page precondition. The existing separate-browser mode should retain its current behavior until its consumers are migrated explicitly.

The pinned WebView loader clears external debugging environment variables and registry overrides. A temporary diagnostic build can pass a debugging argument through its browser-options field, but that build is not a shipping test interface and must remain outside release artifacts.
