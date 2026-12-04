# Foundation stage-1 fixture component

The component derives from design 5b05b33d08efb164bb48a29ef0bcb8646ea63344 and the foundation store checkpoint 0dc66eec16f877823ecda8633b92b4b5e8909770. It owns only test-tagged loaders, synthetic oracles and a copied-export helper. Production SQLite, capture adapters, native identity mapping and application integration remain with their implementation owner.

The Go command and helpers require `foundationfixtures`; normal builds omit them. The loader uses `InitFresh`, `CreateChat`, `AttachSession` and `AppendMessage`. It cannot discover a profile, load old JSON, migrate a database, install or restart the application. The command requires explicit owned TEMP paths and preserves a failed profile and report.

The source manifest's primary exports are copied without selecting its recent/conversation alternatives. The copy helper validates containment, rejects reparse points, preserves originals and verifies SHA-256 while holding source files open without write sharing. Copied filenames, source identity metadata, full text and raw measurements remain in private TEMP evidence. They are absent from this commit.

Each export becomes one opaque context message. Markdown headings and fences cannot reconstruct original roles. Structured synthetic fixtures separately verify ordered message paging, giant text and typed fields, scalar-safe chunks, encoded metadata budgets, incomplete append refusal and session-scoped fixture event identities. A test-only driver decorator counts range queries and consumed rows without recording SQL arguments or result text. A reentrant export sink verifies that queries close before caller code runs and that the sequence fence stays fixed.

## Required interpretation

The 80,000-message and copied-corpus oracles are explicit real-scale tests. Their default skip requires independent receiving to supply owned paths and run them at the approved scale. Fixture loading is measured separately from startup and chat open. Engine component results cannot establish a usable fresh-profile app, scroll geometry, live adapter correctness or 1/2/4-chat memory; independent receiving must measure those on the frozen composition.

foundation.db is the sole chat record. Reopening displays only stored pages. The fixture event IDs test the append API and provide no evidence that a provider's replay carries usable identities. Reattachment requires documented load/replay completion and a documented association with a new turn started by Dinah. Replay is discarded rather than copied into storage. Providers without that distinction require the later stage-2 handoff on the same stable chat, and stage 1 adds no early handoff path or parser changes.

An interrupted append remains incomplete, and a duplicate fixture event refuses without mutating its committed prefix. No provider replay repairs that history. The production integration report must list safely reattaching providers and handoff-only providers with primary contract references.

## Evidence ownership

The approved task directory contains the private corpus inventory, loader report, preserved fixture profile and ordered-read/hash oracles. The reproducible invocation and public fixture contracts are in `tools/foundationfixture/README.md`. Source and test pins, completed checks and any failed gates are supplied with the final component handoff. Stage 2 remains outside this component.

## Component verification

The tagged foundation and command suites passed with both explicit real-scale oracles enabled. Every copied primary round-tripped by byte count and SHA-256. The structured-message oracle visited every row in order and checked beginning, middle and end duplicate identities. The focused synthetic foundation race suite passed, as did tagged vet for both packages and the normal all-package build. Default package selection excludes all fixture Go files.

These checks used the foundation store checkpoint above. The final application composition still needs independent receiving. The private-list guard was not run by this component under the profile-access hold, and no privacy-clearance claim is made. All owned loader and test processes completed. Earlier exploratory evidence remains preserved; final oracle files are create-new records and label preloaded profiles explicitly.
