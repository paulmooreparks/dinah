# Foundation operation admission

Prompt registration, switching and deletion use the existing per-chat store serializer. A provider RPC runs after registration releases that serializer. This closes the interval in which an unregistered worker could pass an application check and submit after deletion or target activation.

`WithChatAdmission` requires the expected active session ID and generation. It reads the available chat while holding the serializer, rejects changed or deleting identities, and invokes a local registration callback. That callback validates the runtime attachment and increments its provider-run count. It must not make provider calls or reenter serializer-taking store methods. An error propagates to the caller without starting a provider turn.

`DeleteChatWithLifecycle` uses the same serializer for durable identity validation and lifecycle drain. Normal deletion requires an available chat; explicit retry requires an existing deletion marker. Both require the current generation before calling the application. The callback gates local admission, cancels permission waits as needed, joins provider runners through final capture commit, and joins admitted handlers before detaching the runtime. The store holds no SQL transaction during that work. Callback failure prevents tombstone publication and erasure for a normal delete, and preserves an existing retry marker.

After successful drain, the store commits the deletion marker and releases the operation serializer. Bounded erasure continues under the existing deletion lock. Pending admission then observes the durable marker or missing row and cannot register. The storage-only `DeleteChat` entry remains available for isolated fixtures and callers without a live runtime; application entry points must use the lifecycle entry.

Switch already holds the operation serializer across its four steps. Its first controlled handoff must use the held scope rather than recursively calling admission. Runner final commit and incoming-handler completion must never acquire this serializer, because deletion and switching wait for them while excluding new admission.

The application must undo only transient state it owns on failure. It must not clear a pre-existing deletion marker or another operation's runtime gate. A callback receives no authority to change transcript contents or active provider identity.

## Verification

Focused tests exercise stale generation and attachment rejection before registration, registration before deletion drain across independent Store handles, waiting admission after deletion, waiting admission after switch activation, and callback failure before normal deletion or during retry. A single-connection test appends captured content from the drain callback, proving that the store does not hold a SQL transaction across it.

These tests cover the store boundary. Application receiving must separately prove pending registration, concurrent switch and stale retry, and the actual provider-writer and handler completion barriers on the final composition.
