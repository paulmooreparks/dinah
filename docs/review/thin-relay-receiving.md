# Thin relay receiving

The receiving branch starts at `50138f83`, on top of `c374db61`. It retains the existing terminal helper modes. The idle service and CLI front door are excluded from this change. Nothing is installed as part of receiving.

## Windows client

The client opens its pipe with `FILE_FLAG_OVERLAPPED`. Reads and writes each own a manual-reset event, an `OVERLAPPED` structure and a buffer pinned until completion. Each direction serializes its own requests while permitting the other direction to run. Closing prevents new requests, requests cancellation, waits for every issued operation and closes the handle afterward.

This follows the documented [overlapped pipe contract](https://learn.microsoft.com/en-us/windows/win32/ipc/synchronous-and-overlapped-input-and-output), [completion wait](https://learn.microsoft.com/en-us/windows/win32/api/ioapiset/nf-ioapiset-getoverlappedresult) and [cancellation contract](https://learn.microsoft.com/en-us/windows/win32/api/ioapiset/nf-ioapiset-cancelioex). Cancellation alone does not establish completion, so pinned memory and events remain live until the operation returns.

Local `go build ./...` and `go vet ./...` passed. The locked profile suite passed with the private forbidden-terms guard enabled. The focused race run passed the client tests and actual bus and applet MCP exchanges, including chat-route revocation, retired-opening revocation, descriptor access control and protocol refusal. The desktop linker printed the existing resource-manifest warning and returned success after running the tests.

## Memory comparison

`scripts/measure-relay.cjs` uses the existing hidden desktop harness and invented provider. It opens 20 chats and measures the legacy and relay cases in one test-lock lease. Both cases use the same desktop and command binaries; only the presence of the relay executable changes. The process receipts record executable paths, start times, parent PIDs, private memory and working sets. The driver checks ancestry back to the desktop it started and stable process identity between samples.

The Windows comparison passed with all 20 helpers connected and alive in both cases, with no helper errors. Each helper's path, ancestry and start time were verified. The final private-memory samples were as follows.

| Case | Mean helper bytes | Total helper bytes | Desktop bytes |
| --- | ---: | ---: | ---: |
| Legacy | 69,180,621 | 1,383,612,416 | 88,616,960 |
| Relay | 13,060,506 | 261,210,112 | 93,949,952 |

The mean helper fell from 66.0 MiB to 12.5 MiB. Including the desktop's increase gives a net reduction of 1,117,069,312 bytes across 20 chats. This measures one bus helper per invented chat; it does not establish a complete provider's total process cost. These production binaries were built from `50138f83` with the Windows client patch, before the persistent registration migration. Both cases used identical desktop and command binaries.

The measured relay's SHA-256 is `11ea264be405f43da5f2510a3e02329dbe732bf40526eff4dd477141e653bff4`. The local evidence includes `summary.json`, the two hidden-instance receipts, `measured-source.patch` and `build-receipt.json`. The last receipt records all program hashes and the patch hash. Raw process paths and IDs remain in local evidence.

The inherited driver's sample fields say `At8s` and `At28s`. Those are waiting intervals rather than elapsed timestamps because process ancestry checks add time between samples. The comparison above uses the final samples and makes no claim about their elapsed time.

## Provider registration

The persistent provider entry now selects the relay when it is installed, passing an absolute descriptor path and the applets service in its arguments. The provider's preparation starts the host before launching the provider. Ownership checks recognize both the earlier state-directory arguments and the relay descriptor arguments, while retaining refusal of foreign state directories, other services and extra fields or arguments.

The migration and refusal tests passed under the race detector, as did two-product isolation. The complete guard script passed every Go guard, npm audit and lint, and all 69 browser guard suites. Vulnerability-guard and workflow syntax tests passed before any workflow changes.

## Remaining receiving

Native Linux race tests passed for admission, route revocation and isolation, joined shutdown, protocol mismatch and the import guard, using the existing build image with no network and read-only source and module-cache mounts. Dedicated tests also passed with numeric UID/GID 65534, without creating or modifying accounts. The container owner was root, and the receiving script required all six permission, credential, dial and host tests to pass with no skipped tests.

The private directory test required `EACCES` from a raw socket connection. A separate fixture explicitly permitted traversal and socket access so the server credential test could prove rejection through `SO_PEERCRED`. The actual host rejected the foreign UID even with a valid fixture route capability, before invoking its handler; the owner then reached that same route and exchanged bytes. The dial-side check rejected a server with a different UID. These checks use the documented [Linux Unix socket credential and permission contracts](https://man7.org/linux/man-pages/man7/unix.7.html) and Go's [child process credential setting](https://go.dev/src/syscall/exec_unix.go). The native gate also passed focused build and vet checks before the race tests. macOS execution remains unverified.

Release packaging must include the relay on every platform and preserve checked update and rollback behavior. The import guard permits the Unix socket transport on Unix while retaining the restriction against server, database and rendering imports.
