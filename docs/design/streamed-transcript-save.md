# Streamed transcript save

The legacy transcript writer emits history rows into its existing temporary file instead of allocating one encoded buffer for the complete history. This change starts from master 98316c3a and has no transcript-store dependency. The architectural guidance remains in `C:\Users\paul\OneDrive\Documents\Architectural Principles.md`.

The writer asks encoding/json to serialize a shallow transcript copy whose nonempty history and queue arrays contain one placeholder element. A JSON decoder identifies those array value spans in the resulting object. The writer copies the surrounding bytes unchanged and replaces each placeholder array with the real elements, marshalled individually. encoding/json therefore continues to determine field order, omitted fields, string escaping and nil versus empty representation. No independently maintained list of header fields or string encoder is introduced.

The largest temporary encoding remains proportional to the largest individual row or scalar header, rather than the combined history. Images inside a row remain part of that row's encoding. This change does not claim a fixed memory bound for an arbitrarily large individual message or summary, nor does it change retained runtime history.

The existing temporary path, mode and rename publication remain in use. A 64 KiB buffer groups small writes. SHA-256 receives the bytes successfully written to the temporary file, and the confirmation cache is updated only after flushing, closing and renaming succeed. A failed temporary-file operation leaves the published transcript and its cached hash unchanged. The change adds no fsync or durability acknowledgment and retains the existing caller serialization requirement.

Every fixture in the differential corpus compares the helper output, actual published file and cached SHA-256 against json.Marshal of the original transcript. The corpus exercises every current transcript field, inherited and current rows, nil and empty arrays, queue identities, bus provenance, images, control characters, HTML escaping, Unicode, invalid UTF-8 and a large individual row. Seeded byte fixtures extend the escaping coverage. Separate checks cover incremental row-sized writes, sink errors, short writes and a failed temporary file without publication.

The optional BenchmarkTranscriptSaveEncoding compares encoding and hashing at 128 KiB and 81 MiB. It measures no file IO, capture lock or retained-memory behavior. Package and race receiving must run from a clean clone of the committed candidate with its own pinned sibling dependency; source guards must pass without SKIP. Store receiving and the native host probe retain queue priority.

The initial differential and file-failure tests pass in the worktree. Exact-commit receiving and benchmark results remain pending, so this document provides no integration or installation clearance.
