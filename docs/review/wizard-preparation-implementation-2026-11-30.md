# Wizard preparation implementation boundary

The preparation implementation starts from 16feb38c. The accepted host contract remains docs/design/wizard-host-contract.md. Inventory, validation, selected-file preparation and reads, and the planning port do not read or change conversation storage. No preparation screen or publication flow belongs to this change.

## Trusted composition

A new preparation-aware window factory receives a typed bundle containing only workspaceops.PlanningPort and TemplatePreparationFiles. Existing task and chat registrations keep their current signatures. The new factory receives neither App nor workspaceops.Service, and a Go adapter cannot issue file-read grants or acquire the private person context. The host constructs each port for one registered consumer; requests cannot choose or replace that identity.

The page inventory and validation bindings share the common preparation service and Stage A package decoder. The page planning binding and injected planning port share one application planning function and operation service, so returned reviews resolve through the same later Begin and Resume bindings. Context cancellation never grants execution authority. Package bytes are size-checked before an owned copy is made.

The host confirmation dispatcher resolves an existing preparation registration to its host-created consumer record, then validates current inventory freshness and the complete prepared selection. Consumer selects that registration and is checked for equality; it does not supply authority. The bridge supplies no pane identity or applet-origin identity. This mechanism retains the existing whole-page trust boundary and cannot authenticate an individual pane or distinguish page automation. The injected ports close over the same host-created record.

The grant is unpredictable, single-use and redeemable within five minutes. Redemption reserves it atomically and opens a session whose fixed deadline is thirty minutes. Each handle is reserved atomically during a batch and consumed only when the complete successful result is ready. A failed or cancelled batch returns no bytes and releases reservations. A lost successful response requires fresh confirmation.

Window shutdown closes admission first, revokes that consumer's grants and read sessions, cancels in-flight work and joins it before disposing the service. New plans and reads fail after admission closes. No preparation registry or returned body survives restart.

The window is services.Window, which has the desktop App's lifetime. Closing an applet pane or chat does not close this window or revoke its consumer. Per-pane revocation would require a separate lifecycle contract. A failed service constructor closes admission and revokes its partially constructed consumers before cancelling and joining any work they admitted. The service never retains returned file bodies; bytes already transferred to the caller remain that caller's property after expiry or shutdown, as the accepted contract specifies.

## Proposed aggregate admission budgets

The implementation proposes at most eight active inventories per host window, each with the contract's 2000-candidate limit, and at most 16 MiB of retained inventory metadata across that window. The bound includes paths, portable projections, findings, hashes, handles and cursors. File bodies are never retained by these registries. Existing inventories are not silently evicted to admit a new one; admission returns busy or a bounded-limit finding until an inventory is explicitly replaced, released or the window closes.

The host admits at most 32 outstanding grants and 16 active file-read sessions per window. Each keeps only references to at most 2000 confirmed handles in its inventory; it does not copy portable payloads or file bodies. Grant/session bookkeeping shares a 4 MiB metadata ceiling. Expired or completed entries release capacity. Admission and reservation happen under the service's own lock, and byte reads happen outside that lock. Four byte-reading or preparation batches may run concurrently, with at most 100 MiB per batch and 400 MiB of reserved aggregate returned-byte capacity. These limits bound concurrent work without reducing the contract's per-file or per-batch format support.

Planning retains Stage A's existing five-minute and 64-review bounds. Its larger retained package-byte budget is an existing separate concern and will be measured explicitly rather than described as part of the preparation registry ceiling.

Engine reviewed this composition boundary against the bridge, services.go, task_host.go and services/window.go on 30 November 2026. All registry and in-flight byte ceilings apply across the host, shared by every registered consumer. Adding consumers cannot multiply those ceilings. In-flight reservations end when returned bytes transfer to caller ownership; the preparation service cannot bound the caller's later retention.

## Verification

Tests first establish pure validation parity with Stage A, inventory no-write and forbidden-field omission, stable item/handle/cursor semantics, filesystem containment and changed-content refusal. Authority tests cover forged and cross-consumer grants, concurrent redemption, handle reservation and consumption, expiry, window close and cancellation. Composition tests prove that the narrow interfaces cannot execute operations and that old factory registrations still work. Budget tests measure actual retained metadata and concurrent byte reservations under the proposed limits.

The handoff deadline is 12:08 Singapore time on 1 December 2026. Sampling the running desktop remains higher priority. Product preparation code is in progress and has not been handed over.

## Implementation checkpoint

The independent pure-validation slice is implemented but not handed over. Tests first failed because ValidateTemplate was absent. The shared decoder now supplies digest and stable item IDs without target callbacks, and the page query delegates to it without initializing operation state. Cancellation is preserved separately from invalid-package classification. Workspaces and workspaceops package checks passed, followed by the focused desktop validation checks. Inventory, preparation registries, file-read sessions and narrow composition remain to implement. No commit or integration readiness is claimed for this checkpoint.

A replacement desktop was observed at 06:30:24. The fresh post-fix resource series is TEMP/quality-resource-20261130/process-post-fixes-0630.jsonl, owned sampler PID 119772. The first comparison is due around 06:46. The earlier series belongs to the old running build and is not evidence of the installed fixes.

The admission contract finalized at 56e87fab supplies the encoded and decoded 128 MiB limits, a shared 512 MiB serialized-plan-plus-package review charge, and two simultaneous plans above 16 MiB. Engine owns that documentation branch. The implementation keeps the general workspace archive limit unchanged. It preflights all inflated entry sizes before reading bodies, counts every declared materialization before cloning, and preserves classified refusals through validation and planning.

The shared operation service admits at most four plans in total, with immediate planning_busy refusal rather than an unbounded waiting queue. Large plans also require one of the two shared large-plan slots. Both slots cover copying through retention admission. Review accounting releases expired charges and refuses new reviews without evicting unexpired ones. The cache copies the plan separately from its owned package bytes, avoiding a redundant package-wide JSON/base64 round trip.

The narrow planning binding now owns cancellation and admission closure and joins admitted calls. Caller context values do not cross into trusted host context. The page and Go callback use the same App planning function and operation service. The factory injection and preparation consumer registry are still outstanding. Focused workspaces/workspaceops checks passed, as did planning-binding/admission race checks and the desktop page/Go review parity test. The parity test also verifies that caller input mutation after return cannot change a review subsequently executed through the page's private confirmation path. The inventory wire types are present, but inventory behavior and file-read sessions are not implemented.

The second resource counter sample ended at 07:01:22. Desktop reads were 17.03 MB/s during that interval, while private memory rose to 3.137 GB. Renderer private memory fell to 2.490 GB. At 07:03:31 the separate diagnostics snapshot showed a 1.915 GB Go heap and 166494 page elements across 38 windows. The 60-minute report remains due around 07:31. No CPU or heap profiler has been attached; Front End owns the separately approved profiling endpoint.

The inventory primitives now enumerate metadata through resource.Lister only, enforce the 2000-candidate and depth-eight limits, and apply the shared stock-file path policy. The binary batch primitive enforces the file and batch bounds, verifies prepared hashes, checks mapping before and after reads, and returns no partial file bundle. Tests cover instruction-file refusal, truncation, cancellation, changed bytes, missing files and a mapping change after bytes were read. The host inventory registry, cursor handling and authority session state are still outstanding.
