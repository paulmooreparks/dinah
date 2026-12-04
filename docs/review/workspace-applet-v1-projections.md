# Workspace applet version 1 projections

The applet response boundary now uses explicit version 1 types instead of returning desktop resource and mount structs after clearing selected fields. Desktop fields can be added without silently expanding the applet contract. Existing strict action schemas remain unchanged.

## Failure evidence

The original helpers cleared size, modified time, writable and local fields. A fully populated invented resource or mount still emitted missing/unavailable state, creation capability, glyph, status, changed state and counts. All twelve resource/mount action cases failed their real output schemas on the corrected foundation baseline. The failing test is preserved at the pre-correction test commit.

## Response boundary

Resource items return only reference, title, kind, directory, revision, URL and actions. Mount items return path and the same descriptive fields, with an optional reference. The reference itself has an explicit workspace ID, source ID and relative path allowlist. Page and read responses also have dedicated types, including the nested item projection.

Both source listings and child resource listings use the resource-page projection. Resource reads use the resource-read projection. Mount list, stat and read use their corresponding projections. Files and Terminal aliases reuse the mount handlers and schemas, so they receive the same boundary without separate response implementations.

The projections allocate their own pages, action slices and optional reference copies. They preserve item order and pagination, and they do not mutate shared desktop values. Nil arrays become empty arrays as required by the action schemas. An absent optional mount reference remains absent. Text, format and read revision are copied without alteration.

Desktop ResourceItem/MountItem types, listing services and Save As source selection remain unchanged. Creation capability, glyph, status and counts remain available to desktop callers. The version 1 applet schemas do not admit those presentation fields.

## Verification contract

The populated fixture assigns every desktop struct field a nonzero value; a future field addition requires updating the fixture. Tests validate item/page/nested-read responses against the actual twelve action output schemas, including Files and Terminal aliases, and check identity, actions, revision, URL and pagination.

A separate invented provider supplies status, counts, glyph and creation capability through the real resource and mount services. The test invokes each real applet handler through the registry, preserving input/output schema validation and scope enforcement. Desktop controls verify that agent calls leave the listing intact and retain creation capability for Save As. Existing local path, status/count and creation-capability tests remain part of the affected selection.

The change uses a separate worktree from corrected foundation source. It includes no customer workspace access, custom schema relaxation or UI changes. Independent receiving and comparison with the reviewed companion implementation remain separate steps before inclusion in a shipping foundation composition.

## Companion behavior comparison

The companion development implementation uses the same item/page/read allowlists and fixes shared page-entry mutation. Its first development pin still retained nil action arrays, shared action slices and a shared optional reference. The companion lead confirmed those differences and agreed that nil/empty actions must serialize as empty arrays, present references must use detached explicit fields, absent references must stay omitted, and mutation must be isolated in both directions. Independent companion review was still pending at comparison time.

The regression matrix includes nil and empty actions, required false/empty values and optional empty/absent references against every real schema. Slice-backed and map-backed caller fixtures test both projection mutation and later caller mutation. The reviewed companion result must be compared again when available; agreement on the required behavior does not itself constitute independent clearance.

The retained-shape follow-up gives each resource/mount item, page and nested read its own fresh map-backed fixture with actions `[read,list]` and an invented reference. It verifies the three reference values are scalar strings, mutates caller actions and every reference scalar while retaining the projection, then mutates the retained projection's actions/reference and compares the caller again. The control also proves that the projection itself changed. This supplements the original source-page non-mutation case rather than replacing it.
