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

Release packaging includes the relay on every platform and retains the existing checked replacement and fallback behavior. The import guard permits the Unix socket transport on Unix while retaining the restriction against server, database and rendering imports.

## Release packaging and replacement

Windows and Linux archives contain the command, window and relay programs together. The macOS build places the relay inside Dinah.app, beside the window executable, before signing the bundle. Its universal build combines arm64 and amd64 relay binaries, while a native build selects the corresponding architecture. The standalone Linux build also produces the relay. The blocking source vulnerability scan includes the relay on every published platform.

The source installer requires the relay build whenever the product profile names it. It checks every artifact's compiler identity and the startup receipt before replacing any program. It places the command and relay before the window, whose replacement is the update notification boundary. Replacement uses the existing per-program set-aside and restoration behavior. This does not add a transaction spanning all installed programs.

The isolated receiving checks cover startup failure preserving all three installed programs, a missing relay artifact refusing placement, an installed relay selected by persistent registration, idempotent registration, and protection of the retained relay fallback. They also exercise the existing program replacement and restoration tests. No real installation, update or rollback was performed.

The packaging gate passed workflow syntax checks, vulnerability-guard tests, focused registration and fallback race tests, every Go guard, npm audit and lint, and all 69 browser guard suites. The final installer ordering composition passed build, vet, the profile/private-term guard, command tests and workflow guard tests. Relay compilation passed for Windows, Linux and macOS on amd64 and arm64. A local Windows archive contained all three expected executables. The relay source scan reported no called vulnerabilities with Go 1.26.11. The local archive was assembled with PowerShell; the hosted archive commands remain unexecuted here. Native macOS build, signing and execution remain unverified.

## Windows launch receiving

The Windows source installer and release workflow build the relay with the GUI subsystem, so launching it does not allocate a console window. The receiving fixture verifies the PE subsystem and exchanges actual MCP initialization, tool-list and tool-call messages through both Go exec.Cmd and Node child_process.spawn with piped standard handles. The Node child explicitly leaves windowsHide false. Closing the host ends both relay launch paths. This uses the documented [CreateProcess standard-handle contract](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-createprocessw) and [Node stdio pipe contract](https://nodejs.org/api/child_process.html#optionsstdio).

The focused race gate passed both launch paths, chat-bound bus exchange and revocation, retired-route revocation and applet registration. A separate test built the existing command program and ran its mcp entry against a fresh isolated bus, without a relay descriptor or window. It served its bus MCP tools successfully. Command, relay and workflow guard suites also passed, and GUI relay builds succeeded for Windows amd64 and arm64. Local build, vet and the profile/private-term guard passed before this gate.

The earlier memory comparison remains tied to its original measured binaries, before the GUI-subsystem build setting. It does not establish a measurement of the final GUI-subsystem binaries. Those binaries and hashes are retained separately in local receiving evidence. No installation or publication occurred. The macOS build explicitly sets the relay's executable mode before signing; native macOS build, signing and execution remain unverified.
