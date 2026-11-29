# Location picker review

This picture shows the existing picker in a location-selection variant. The variant keeps the remembered dialog size, the folder tree, breadcrumbs, list, resize handle and Cancel button. The caller supplies the title and confirmation label; the example uses Choose Location and Use This Folder.

The variant has no File Name field or computer button. It reserves the old field area's height for the eligibility explanation so that the browser and dialog bounds stay unchanged. An ineligible folder disables confirmation and shows the existing neutral explanation in that area. The proposed implementation will reuse the existing parent eligibility gate.

The variant returns the chosen parent only. It has no New Folder or Rename action, since those would write. Navigating and confirming a selection must not create, rename or save anything. Files remain visible as context and cannot be confirmed as locations.

The light.png and dark.png captures were rendered on 29 November 2026. The render.cjs driver opens the existing Save As picker with invented resource fixtures and changes its rendered DOM for this review. It does not implement a new picker mode. geometry.json records identical dialog and browser bounds before and after the visual variant. The driver passed its three checks and reported no page errors in a single hidden headless run.

The Director confirmed these pictures on 29 November 2026: "The location mode matches what Paul approved for the wizard." The implementation follows this confirmed variant. The implementation adds the location-mode contract and regressions for omitted controls, caller labels, eligible and ineligible parents, stale eligibility and selection-only output. The covering run passed location-picker, files, files-menus, files-renames, keyboard and host-menus-order. The implementation record is docs/review/location-picker-2026-11-29.md.
