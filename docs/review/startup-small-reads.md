# Startup metadata reads and set-aside sweep

The candidate starts from 42b2efe1a485403600d7d967e50c1e1a2b5e2acc. It removes the system-wide mapped-module inventory from automatic set-aside sweeps and replaces whole-transcript reads used for links and startup routing with metadata reads.

## Sweep safety

Sweep scans only the configured program directory. It retains installer-owned name selection, newest-copy protection, stable file identity and size checks, the shared removal mutex, and the fallback recheck while holding the deletion handle. Manual listing and selected removal retain their process inventory.

The deletion path remains ordinary `SetFileInformationByHandle(FileDispositionInfo)` with a true deletion flag. It does not use POSIX disposition. [Microsoft's DeleteFile documentation](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-deletefilew) documents refusal when files have other handles open for normal I/O or memory mapping and distinguishes POSIX deletion. The running-image regression executes an invented helper from the isolated program directory, calls Sweep while it is running, and requires an in-use result with no error and no deletion. The existing test for a process started after the last snapshot also remains enabled.

The removed inventory allocated a 32,768-element UTF-16 buffer for each mapped module in every process. Automatic sweep no longer calls that inventory, including through its removal batches.

## Transcript reads

ConversationLinks reads fields before the final messages field. The reader retains only selected scalar metadata and keys, each limited to 256 KiB, and uses a 4 KiB read buffer. It skips earlier payloads without materializing their strings or arrays. Files written with parentHistory before deleted still require streaming across that inherited history, with memory bounded independently of its size.

Workspace routing stops after the session identity and workspace. Ordinary native opens inspect the pending-handoff header only when the native record has never been prompted. Pending-handoff recovery still loads the full transcript before inspecting its messages and recovering it. Restart fallback and waiting-chat recovery use the workspace reader.

These helpers read metadata from the existing persisted field order, where messages is last. They do not validate the message body or replace full-history readers used for recovery, mutation or confirmation. A damaged message body can therefore still supply listing metadata; subsequent full-history operations retain their existing validation. No stored format, transcript write order or public history API changes.

## Verification

Focused verification covers prefix reads bounded to 4 KiB with an 8 MiB body, legacy inherited history before deleted, escaped payload delimiters, invalid metadata, field size limits, mismatched session identity, link cache invalidation, waiting routes, pending-handoff recovery, restart notifications and set-aside deletion safety. Build and vet cover all packages. The final command log is retained outside the repository as startup-small-reads-check.log in the temporary directory.

The final focused suites, build and vet passed. The 8 MiB message-body header benchmark measured 5,152 bytes and 26 allocations per read, taking 5.17 microseconds per operation over 100 iterations. The bounded-prefix test requires at most 4 KiB of input to be read. These are invented local fixtures; startup allocation on an installed profile has not been remeasured.

The first local run passed the header and set-aside suites. Its desktop test selection was broader than intended, so its owned wrapper was interrupted and the child process exited. The final run uses explicitly named recovery tests. This candidate has no hosted gate or installed-profile acceptance, and no install or push is requested tonight.
