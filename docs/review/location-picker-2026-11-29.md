# Location selection in the shared picker

The picker now accepts location mode with required caller-supplied title, confirmation label and the existing parent eligibility gate. It resolves to the displayed eligible parent, or false on cancellation. It never calls the save callback. The contract is docs/design/file-picker.md.

The mode removes File Name, the computer button and resource-writing actions, including New Folder and Rename in entry and background menus. Files remain visible but cannot be returned. Confirmation rechecks eligibility and refuses stale answers after navigation or a revoked permission. Location resizing uses existing saved geometry without saving new preferences. Open and Save As retain their callback behavior.

The confirmed light and dark pictures are retained in docs/mockups/location-picker/. Their README records the confirmation date. The implemented views are location-picker/location-light.png and location-picker/location-dark.png beside this record. Exact bounds checks cover the dialog, browser and toolbar against normal Save As, and verify that the eligibility reason does not shift them.

The focused hidden headless run passed all six suites: location-picker, files, files-menus, files-renames, keyboard and host-menus-order. Per-suite predicate counts are in location-picker/results.json. The new regression covers caller labels, omitted controls and writing commands, the not-allowed mark, visible files that cannot be returned, selection-only output, zero resource writes, unchanged bounds, cancellation, missing required options, revoked eligibility, navigation during confirmation and zero size-preference writes. No page errors occurred.

The first race-fixture run paused both eligibility calls and released the wrong one. Its correction pauses only the confirmation call; the subsequent race assertion passed. No timer, tolerance or retry was added.

The forbidden-terms guard passed uncached without a SKIP line. The branch commit and patch scan passed with zero hits. This handoff contains local commits only, with no merge, push or install. The Integrator receives the branch for normal verification and adoption.
