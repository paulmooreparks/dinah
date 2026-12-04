# Packaged installer rehearsal

This document describes the workflow that rehearses Dinah's packaged installer on disposable GitHub-hosted Windows, Linux and macOS machines. It uses only invented data and contains nothing that belongs to a downstream product. The workflow is owned by the integrator, and the installer seams it exercises are owned by the engine team. It was started on 4 December 2026 and is a design with a first scaffold, not a working rehearsal, because the seams it depends on are still being built.

## What the rehearsal proves

The rehearsal runs the real installer entry point on a machine that nobody uses, and checks that an installation either completes with converted data intact or leaves the previous programs and store exactly as they were. It never runs against a person's own profile or installed programs. Hosted runners are the only place it runs, and the invented data is generated on the runner.

Table 1 lists the scenarios, the platform each applies to, and what each one must show.

**Table 1** *Rehearsal Scenarios and Their Required Evidence*

| Scenario | Platforms | Required evidence |
|---|---|---|
| Successful conversion of a large invented history with pictures | All three | Converted content matches the invented source by an independent check; new programs hash to the packaged hashes. |
| Interruption at each named phase | All three | The previous programs and store are recovered; recovered content and program hashes match the pre-install snapshot. |
| Low disk space | All three | The installer refuses or recovers; nothing is left half converted. |
| Corrupt backup | All three | The installer refuses to proceed or recovers; the bad backup is never used as the recovery source. |
| Forced recovery of the matched previous programs and store | All three | After recovery, programs and store hash to the snapshot taken before the installer started. |
| Local mode with explicit profile and program-copy folders, success | All three | Zero attempted operations on PATH, registry, shortcuts, file associations or live installed programs. |
| Local mode, forced failure through completed rollback | All three | The same zero attempts, through to the end of the rollback. |
| Ordinary install, positive control | Each platform where the operation applies | The operation is attempted, which shows that the zero-attempt result above is a real measurement. |

*Note.* Windows applies to PATH, registry, Start menu shortcuts and document associations. Linux and macOS apply only to the operations that exist there. The platform applicability of every operation is recorded in the evidence, and an operation that does not apply is recorded as not applicable rather than as passed.

## Isolation gate

The isolation result rests on the installer's own record of every operation it attempted on the person's environment, not on inspecting the machine afterwards. Inspecting the machine can miss an attempt that was made and undone. The gate therefore needs three things from the installer, and the rehearsal fails without any of them.

1. A machine-readable record of attempted operations, one entry per attempt, naming the operation kind (PATH, registry, shortcut, association, live program) and its outcome.
2. A positive control that runs the ordinary install on the same runner and shows the record contains the applicable entries, so an empty record means something.
3. A zero-entry result for the successful rehearsal and for a forced failure, read after the rollback has completed.

The rehearsal also checks the machine before and after as a second, independent measure. It hashes an invented stand-in for the live programs, lists the user PATH, the shortcut folders and (on Windows) the user environment and association keys, and requires them to be unchanged. A disagreement between the record and the machine is itself a failure.

## Interface dependencies

The workflow cannot be completed until the engine team supplies the items in Table 2. None of it is assumed.

**Table 2** *Interfaces the Rehearsal Depends On*

| Dependency | Needed for |
|---|---|
| The real installer entry point inside a release archive | Running the packaged installer rather than `dinah install` from source. |
| Options or variables for an explicit profile folder and program-copy folder | Local mode. `DINAH_HOME` and `DINAH_PROGRAMS` exist today. |
| The attempted-operation record and its schema | The isolation gate. |
| Named phases, a JSON receipt per phase and exit codes | Interruption scenarios and recovery checks. |
| Documented fault hooks for interruption, low space, a corrupt backup and forced recovery | Injecting faults without private data. |
| An independent verification command or manifest for store content and program hashes | Checking recovery from outside the installer. |
| Platform support for exclusive store access on each system | Deciding which scenarios run where. |
| A neutral generator for large invented histories and pictures | Fixtures. |
| A frozen source commit | Pinning what is rehearsed. |

## Ownership

The work is split by ownership. The engine team owns the callable installer and the shared migration stages: detection, backup, conversion, verification and recovery. The integrator owns the inclusion of the engine team's installer entry in every release package, the platform layout adapters, the rehearsal workflow, the fixtures and the platform assertions. The conversion gate must invoke the real entry from the extracted package, so a job that installs by any other route is labelled as a smoke check and never counts as the gate.

## Platform layouts

Windows and Linux packages hold three programs, which install side by side in the program folder. The macOS package holds the signed application bundle `Dinah.app` and a separate standalone command-line program. The bundle contains the window program (named by `CFBundleExecutable`), the relay and a copy of the command line inside `Contents/MacOS`, and it carries an ad hoc signature made with `codesign --deep`. An installation and a recovery on macOS must therefore copy the bundle in a way that keeps its symbolic links, permission bits, extended attributes and signature, and the proof of that is a signature check plus an inventory comparison, not the presence of the files.

The layout adapter is the boundary between the shared stages and these layouts. It tells the stages which items a package holds and where each installs, copies the installed program set to a backup and back, compares the installed set with a backup, and reports the paths that must launch afterwards. The engine team agreed on 4 December 2026 that this package stays in the integrator's branch, as `internal/installlayout`, and that its inventory and verification operations stay independently usable. The interface is built and tested, but the engine team's stages do not call it yet, and the entry name `dinah install-package` is only proposed. The engine team asked that no packaging requirement for that command be added until its implementation is frozen, and that signature verification be part of the macOS checks, which it is.

The adapter copies a macOS bundle with `ditto` when it runs on a Mac, and with a portable copy that keeps links and permission bits elsewhere. A restore refuses a backup that no longer matches the inventory recorded when it was made, before it touches the installed programs, and a backup of a first installation restores to the state with nothing installed. Its tests pass on Windows, and its Linux and macOS paths run for the first time on hosted machines.

The ordinary macOS destinations are the approved layout described below, and the rehearsal uses explicit stand-in folders for them.

## The prior program set and its set-aside copies

The full previous release includes the stand-alone editor when it is installed. The editor is a copy of the window program under a name of its own, so a recovery that restored the window program but not the editor would run new editor bytes against the previous data. The adapter therefore captures the actual prior set and not a fixed list: the programs named by the profile, any further programs the caller names (the editor and the other document applications, which only the product knows), and the launchables an installation generates outside the program folder. Each item is captured with its prior presence or absence, and the backup's record lists the exact items captured, so a recovery restores that set even if the layout is configured differently later. A launchable that the installation added is removed by the recovery, and one that it rewrote is put back.

The installation sets the programs it replaces aside as `.old-` copies, and the sweep and the Settings page remove every such copy except the newest of each program. The copies of one installation carry their own timestamps and nothing records which belong together. A copy that has the bytes of a backed-up program is therefore only interchangeable with it. The match cannot show that the copy belongs to the installation the backup was made for, because two installations can set aside programs with identical bytes, so the adapter retains matching copies and claims no membership.

Retention has to be in place before anything is replaced, because the copies do not exist until then, and a retention placed afterwards leaves a gap in which an interruption could let a sweep remove them. A transaction therefore calls `HoldRecoveryCopies` first, which makes the set-aside service keep every copy of the layout's programs, including copies the replacement is about to make. After the replacement it calls `PinRecoveryCopies`, which pins the matching copies by name, and then releases the hold. The functions `programs.HoldSetAside`, `programs.PinSetAside`, `programs.ReleaseHold` and `programs.UnpinSetAside` keep these records in `.recovery-pins.json` beside the programs. The set-aside service never removes a held or pinned copy, by sweep or by a person's selection, until the generation is released. Every service made for that folder reads the file, so the installer's last step, the window's sweep at start and the Settings page all honor it. A pin file that cannot be read stops all removal, and an interruption between the hold and the pinning leaves the hold in place with everything retained. The rules for releasing a generation and the format of its identifier are not decided and belong to the engine team's transaction. Copies that no generation holds or pins, including unrelated older copies, follow the ordinary rules.

The recovery authority is the verified backup of the observed active release and store, and not these copies. The backup holds a full copy of every item and a restore refuses a backup that no longer matches its record, so a recovery works with every set-aside copy gone. The copies are retained as a cheaper second route, and keeping an identical copy that no recovery needed is the safe error.

## Exclusive access

The adapter copies and replaces programs, and a copy of programs that something is using, or of a store that something is writing, can look successful and be wrong. Establishing that nothing else is using them is the engine team's transaction, and neither a count of running processes nor a copy that succeeded can establish it. The adapter therefore refuses every operation that copies or changes programs, which are a snapshot, a restore and the retention operations, unless the transaction has supplied an exclusion that says exclusive access is held, and it refuses again if the exclusion is withdrawn. Reading operations, which are checking a backup and verifying installed programs, need none. The rehearsal tools supply an exclusion that is true only because the machine is disposable, and they say so. It proves nothing for a real installation.

## Host integration

An ordinary installation writes outside the program folder, and a recovery that restored the programs and left those writes would leave the machine half converted. Table 3 lists the writes, which were read from the installer's code and are asserted against measurement.

**Table 3** *What the Ordinary Installation Writes Outside the Program Folder*

| System | Write | Where |
|---|---|---|
| Windows | The program folder replaces the earlier folder on the user PATH, keeping the value's type | `HKEY_CURRENT_USER\Environment`, value `Path` |
| Windows | The document application's ProgID, its program under Applications with the kinds of file it supports, and its entry in Open With for each kind | `HKEY_CURRENT_USER\Software\Classes` |
| Windows | A Start menu shortcut for the window and one for the editor | The person's Start menu programs folder |
| Windows | Other shortcuts there that start the program an earlier installation put in the home folder's bin are rewritten to start the new one | The same folder |
| Linux | A desktop entry for the document application | The applications folder under `XDG_DATA_HOME`, or under `~/.local/share` |
| macOS | Nothing is registered, and the installation step refuses to finish except from its program folder, which the window program inside an application bundle is not | None |

*Note.* The installer does not write the agent programs' settings. It reports the entries that still name the earlier folder and leaves them for the person. Programs moved out of the home folder's bin are a second program location that a recovery from an earlier layout would also have to restore, which this rehearsal does not cover.

The method does not depend on that list. The package `internal/hostintegration` snapshots watched scopes, which are a registry key tree or a folder of files, before the installation and again after it, and the difference between them is the installer's actual writes. The rollback inverts that difference and nothing else. An entry the installation did not touch is never touched, which the tests check by recording every write. A value the person changed after the installation is left as the person left it and is reported as preserved. A key the installation created that now also holds the person's entries is left. A prior absence is restored by removing what was added, and a prior presence by putting back the value with its original registry type, so an expandable PATH stays expandable. Every step converges, so a rollback interrupted at any point, which the tests exercise at every step, finishes when run again without undoing what it already did.

A snapshot difference attributes every change between two snapshots to the installer, and that is wrong whenever something else writes while the installer runs. A person who edits a shortcut during the installation, or another program that registers itself, makes a change the installer did not make, and inverting the difference would undo it. A test pins this: a rollback built from the snapshot difference reverts an independent writer's edit. The authority for inversion is therefore the installer's own journal of its targeted operations, and the snapshot difference stays as an observation, to see what an installer did and to check that its journal is complete. A `Recorder` in `internal/hostintegration` is an applier through which an installer makes its host writes. For each write it records, and syncs, an intent that holds the state of the target just before the write and the value to be written, then applies the write, then records its completion. `RollbackJournal` inverts those operations and no others, newest first, by comparing the target now with what was written and with what was there before. A target that still holds what the installer wrote is inverted. A target that already holds what was there before is left, which is how an operation that was journaled and never applied, or one whose inversion already ran, looks. A target that holds anything else was changed by somebody else and is left. The state recorded before a write includes any earlier edit by a person, so an edit made before the installer's write is restored and not lost. The registry keys an operation had to create are journaled too, so exactly those are removed, and only when nothing else is in them. A process that stops anywhere, even after a write and before its completion is recorded, leaves a journal from which the rollback finishes with no final scan of the machine. The tests kill a real subprocess at ten such points, with an independent writer editing an unrelated file between the installer's writes, and interrupt the rollback itself once. The journal has a limit that no value comparison can remove. It cannot know who wrote a value, so an independent writer that happens to write exactly the value the installer wrote is indistinguishable from the installer, and the rollback inverts that write too. A test pins that behavior so nothing claims more. Establishing the historical owner of a write would need an identity the system records with the write, and neither the registry nor a shortcut file records one. The installer does not journal its writes yet. Routing them through a recorder is a change to the installer's code, which the engine team owns, and it has been asked. Until it is made, the check below measures by snapshot difference and is an observation of the real installer's writes and not an inversion authority.

The earlier layout installed the programs in the home folder's bin, and an installation moves them, with the set-aside copies there and a notices file, into the program folder. A recovery that put back only the program folder would leave the programs in the wrong place. A layout therefore either covers that folder, so a snapshot captures the programs and copies found there and a restore puts them back and removes what the move put into the program folder, or a transaction refuses before changing anything when the folder holds programs the layout does not cover. The moved-in set-aside copies stay in the program folder after a restore, where the hold retains them. A verification reports such copies separately as retained copies. They never count towards the comparison, so an identical copy lying beside a different active program does not make an inexact recovery pass, and a recovery is exact when the backed-up active set is back. Whether a recovery should remove them is not decided and belongs to the engine team's cleanup policy.

The tool `tools/hostcheck` runs the real window program with `--install` in ordinary mode on a disposable machine and measures it this way. It seeds unrelated entries and a real shortcut to the earlier program location, observes before and after, asserts that the writes in Table 3 are present and that no seeded entry was touched, adds later changes of the person, rolls back with an interruption halfway and again to the end, and requires the machine to be as it was apart from the later changes. It refuses to run unless the machine is marked disposable, and it refuses if the home or program folder variable is set, since the installer then leaves the machine alone and the check would measure nothing. Writes outside the watched scopes are not observed. The check has run on no machine yet, because running it on the integrator's own computer would change that computer.

## What is not covered

The list of host writes in Table 3 has not been established as exhaustive. It was read from the installer's code by one reader and checked by measurement in watched places only, and an ordinary installation needs a complete review of its mutation paths before a migration can be admitted. The agent programs' settings are not written by the installer and are not covered. Programs in the home folder's bin that the installer moves are not covered. Writes outside the three Windows scopes and the one Linux folder would not be seen. On macOS there is no ordinary installation to measure until the installation step can run from the approved destinations. Until the installer writes its attempted-operation record, the local-mode scenarios can only assert that these places were not touched.

## Forced rollback rehearsal

`tools/recoverycheck` rehearses the recovery side with the real placement and set-aside code. It lays out a previous release from a package as shipped, with the editor as a copy of the command line, backs up the programs and an invented store as a pair, simulates an installation that replaces every program and the editor with different real programs' bytes and adds a launchable, simulates a conversion by changing a picture file in the store, and confirms the independent verifier then fails. It pins the generation's set-aside copies, runs later installations so those copies are older than the newest, sweeps, and confirms the pinned copies survive and that a manual removal of one is refused. It then forces the rollback of both halves of the pair and checks: the programs and the store match their previous inventories, the independent verifier passes on the restored store, the restored editor has the previous bytes and not the new ones, the restored launchable is the previous one, the added launchable is gone, every launch path is present and executable, and the restored command line starts, identifies itself and leaves an empty home folder empty. Releasing the generation returns its copies to the ordinary rules. No executable is edited, so no signature breaks.

It simulates the installation and the conversion and says so in its receipt, which labels its evidence as simulation. The simulated editor is a copy of the command line, because that is a real program with a valid signature that differs from the programs that replace it. The real packaged gate must use the editor the installer makes, which is a copy of the window program, and the simulation's results are never presented as that gate. The check places the hold before the replacement, shows that a sweep between the replacement and the pinning removes nothing, pins, and releases the hold. It does not run the real installer entry, which does not exist, and it does not start the graphical window program. On macOS a separate step starts the packaged command line from the unpacked package with an empty home folder, which changes nothing, and records that the graphical launch is not claimed.

## Approved macOS layout

This section records the macOS layout with the documentation it rests on. The basis is quoted from Apple's archived File System Programming Guide, Core Foundation Bundle Programming Guide and Technical Note TN2206 as they were read on 4 December 2026. The two Foundation search-path pages, which would say what the system's application and application support directories resolve to for the user, returned only their titles, so nothing here rests on them. The layout is implemented in the layout adapter and the build script, and it has not run on a hosted Mac yet.

**Table 4** *Approved Destinations on macOS and Their Documented Basis*

| Item | Destination | What Apple documents |
|---|---|---|
| Application bundle | `~/Applications/<product>.app`, replaced and restored as one unit | Under the home directory, "Applications: Contains user-specific apps." The system `/Applications` is where one "install[s] apps intended for use by all users of a computer", and a person without administrator rights cannot change the local domain. |
| Relay program and command line | Inside the bundle, in `Contents/MacOS`, built before the bundle is signed | TN2206 lists `Contents/MacOS` among the standard locations for code in a bundle, for "Helper apps and tools". |
| Standalone command line | Kept in the distribution beside the bundle, for existing callers | Not an installed item; the distribution contract is unchanged. |
| Recovery copies of the bundle | `~/Library/Application Support/<bundle identifier>/recovery` | That directory is for "all app-specific data and support files", "by convention ... a subdirectory whose name matches the bundle identifier". |

*Note.* The quotations are from the File System Overview and Library Directory Details pages of the File System Programming Guide, the Bundle Structures page of the Bundle Programming Guide, and TN2206. The guides are archived documents.

The macOS package therefore holds the signed bundle with the window program, the relay and the command line inside it, and the separate standalone `dinah` command line that existing callers use. The build script builds the command line into the bundle before it signs, because TN2206 says that "bundles should be treated as read-only once they have been signed", that signatures made in Mavericks and later "always seal all files in a bundle", and that "it is thus no longer possible to exclude parts of a bundle from the signature". Nothing is ever added to an installed bundle for the same reason, so set-aside copies and recovery copies live under Application Support, and the bundle's identifier is read from its property list to name that folder. The rehearsal's macOS job still adds a file to a copy of the real bundle and requires the signature check to fail, as a measurement that the documented rule holds for this bundle.

The adapter replaces the bundle as one unit. It copies the new bundle beside the old one under a temporary name, requires the signature check to pass on that copy, moves the old bundle aside, renames the new one into place and removes the old one. A bundle that fails its signature is refused and the installed bundle is not touched. Two renames cannot be one step, so a process stopped between them leaves no bundle at the installed place, and the recovery from the backup taken before the replacement restores the previous bundle whole. The replacement requires the transaction's proof of exclusive access, which the engine team owns.

The installer shows the person the installed command line's path and the directory to add to the PATH, and it does not edit any shell file. The rehearsal records that note and runs both command lines, the one inside the restored bundle and the standalone one, with an empty home folder, requiring that each identifies itself, that they report the same version and that neither changes anything. The rehearsal records the signature checks of the previous, new and restored bundles and the recovery folder it used. No macOS default is wired into the installer by this work. The engine team still needs to make the installation step accept a window program inside a bundle, to resolve each program's path on macOS from the bundle, and to register tool servers by the path inside the restored bundle so that a recovery restores a program at the same path.

## Inventory and build record

`tools/packageinventory` lists a folder as JSON and compares two lists. Each entry has a forward-slash path, a kind (file, folder or symbolic link), the permission bits where the system has them, a size, a SHA-256 and a link target. It records links and never follows them, so a link that points outside the folder cannot pull foreign files into the list. A comparison names the reason for each difference. The same tool makes the inventory before an installation and after a recovery, so the recovered content is checked independently of the installer.

`scripts/installer-rehearsal/build-record.ps1` writes a record of the source commit, the pinned public extension commit, the platform and the SHA-256 of the archive and of every file in a package. Every job quotes one. An input that is not known is written as unknown and listed, so a record cannot look complete when it is not.

## Workflow shape

The workflow is started by hand and publishes nothing. It has one job per platform, built from the same matrix used by the build workflow, and it requests read access to the repository contents and nothing more. Third-party actions are pinned to a full commit, as the existing workflows do. Each job builds the packaged programs, generates the invented fixtures on the runner, runs the scenarios in Table 1, and uploads a receipt and a log. A final job collects the per-platform receipts into one summary.

Artifacts and logs are public. They are written by code that knows no downstream names, and they hold only counts, hashes, exit codes and platform facts about invented data. The private list of forbidden terms cannot be on a public runner, so the integrator scans each downloaded artifact with the repository's commit scanner before any of it is quoted or kept in a record, and a hit stops the report.

## Publication dependency

A hosted run needs the source on GitHub. The workflow runs when its named rehearsal branch is pushed, and it can also be started by hand from any branch once the workflow file is on the default branch. It publishes nothing, and its artifacts hold only counts, hashes, exit codes and platform facts about invented data.

## Status

Nothing in this document has run on a hosted machine. The worktree contains this design, the neutral fixture generator and its verifier, the inventory tool, the build-record script, the layout adapter with its exclusion requirement and retention hold, the host integration observer and rollback, and a workflow with labelled jobs: a fixture integrity check and the layout tests on all three systems, an install smoke check in local mode and a measurement of the real ordinary installer's host writes on Windows and Linux, and a macOS layout check of the unpacked bundle and command line. None of them is the conversion gate. The conversion scenarios are written as the engine team's interfaces arrive, and each scenario is added only with a passing hosted run as its evidence.
