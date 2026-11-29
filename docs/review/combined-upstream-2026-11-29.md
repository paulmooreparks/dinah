# Combined upstream adoption

The adoption command now accepts `-Library pudl+yavc -Version <pudl> -YavcVersion <yavc>`. It verifies both releases and all required attestations, retaining the tracked PUDL requirement. It requires the same bundled PUDL version and distribution inventory, then compares the verified payload files directly. Both payloads, records and regenerated notices are prepared in one temporary checkout before any live output changes.

A successful run makes one commit and emits one JSON receipt. The combined receipt retains the existing fields, adds yavcVersion, and represents previous versions, digests and attestation results as objects keyed by library. Dry run prepares the same bounded output without applying or committing it. Single-library commands retain their existing receipt and pin rules.

The 26 offline tests pass. The new combined tests use real temporary Git repositories and ZIP manifests, run both preparation paths and the staging/apply logic, and replace only network access and notice generation with deterministic fixtures. The matching case asserts one commit, updated records and a clean tree. The mismatched bundle, missing ZIP or manifest attestation for the distribution, and missing content archive or release-record attestation each assert that the source checkout, index and HEAD remain unchanged. Dry run verifies all four required attestation subjects and leaves those same boundaries untouched.

The initial combined fixture lacked the application's line-ending attributes, causing the existing staged whitespace check to reject generated CRLF text on Windows. The fixture now carries the same relevant attributes. The final run also covers the added direct byte comparison. No predicate was weakened or check bypassed.

The forbidden-terms guard passed uncached without SKIP, and the commit and patch scan passed with zero hits. No browser suites were run because the change affects release tooling only. No upstream adoption, push, merge or install was performed by this change. The Integrator receives the branch for its current-release dry run and the later paired adoption.
