# Installer mutation paths

This review traces everything that the installer entries and their descendants change on a computer, on each platform and in each mode, and maps each change to the party that must own it in a recovery transaction and to the evidence that a recovery restores it or the refusal that stops it before it happens. It was written by the integrator on 4 December 2026 for the engine team's sign-off. It reads the code at commit 4c8a7cc3 of the installed line, which the integrator's branch extends only in the programs package. It makes no change to the installer. Nobody else has reviewed it.

## Method and limits

The review followed each entry point from its first line to every function it reaches, and listed each place that writes, deletes, renames, registers, broadcasts or starts a process. It read the code and did not run the installer, because running it on the integrator's own computer would change that computer. Two measurements back it. A check built for the purpose measures the real installer's writes on a disposable machine, and it has not run yet. The set-aside and move behavior was exercised against the real functions in tests on Windows. The review covers the paths the code shows. Nothing here proves the list is complete, and the engine team has said an ordinary installation needs a complete review of its mutation paths before a migration can be admitted, so this document is a candidate for that review and not a substitute for the engine team's own reading.

## Entry points and what they start

Table 1 lists the six entries that change or can change the installed programs, and what each starts.

**Table 1** *Installer Entries, Their Triggers and the Processes They Start*

| Entry | Triggered by | Starts |
|---|---|---|
| `dinah install` | A person, from a source folder or from an installed command line | From a source folder: two `go build` processes, one `node` process that runs the hidden startup check (which starts the built window and a browser against a scratch home), then the window with `--install`. Elsewhere: nothing, since it copies only itself. |
| Window with `--install` | `dinah install`, `moveInstallation`, or a person | Nothing but in-process Windows shell calls (the Windows Script Host's shell object for shortcuts) |
| Window with `--document-install` or `--document-uninstall` | A person | Nothing but the same in-process shell calls |
| Window started from the earlier home folder's bin | A person, an old shortcut or an old pin | The new window with `--install`, at start, with no person's request |
| Window start sweep | Every start of the installed window, from two places | Nothing |
| Restart to Update | A person, from the window | The installed window, detached, which waits for the old one to end |

*Note.* The window start sweep is called twice, once in `app.go` and once as the program sweep among the foundation start-up services. Restart to Update changes no file. It starts a process.

## Modes and platforms

The installer has three modes that matter. In ordinary mode no home or program folder variable is set, and the installation changes the person's environment. In local mode one or both variables are set, and the finishing step skips the document applications, the Start menu and the PATH. In the source mode `dinah install` builds the programs, and in the packaged mode it copies only the command line, because the installer looks for the window's source file in the working folder and finds none. On Windows every step exists. On Linux the document application's desktop entry is written and the PATH step and the window shortcut are not built. On macOS nothing is registered, and the finishing step refuses to run unless the window is in the program folder, which a window inside an application bundle is not.

## The mutations

Table 2 maps each mutation. The owner column proposes a party and is not yet accepted, because the transaction wiring is not decided. The evidence column names what exists today and where it lives, and the integrator's code is on the integrator's branch and not in the installed line.

**Table 2** *Every Mutation of the Installer Entries, Its Failure Behavior Today and Its Recovery Evidence*

| Id | Mutation | Entry and mode | Failure and cleanup today | Recovery evidence or refusal | Proposed owner |
|---|---|---|---|---|---|
| M1 | Program folder created | `dinah install`, `moveInstallation`, `--install` (move step), all modes | None; an empty folder is left | Not tracked; harmless | Transaction |
| M2 | Compiler identity of each artifact read | `dinah install` | Refuses before any replacement | Existing pre-mutation refusal | Existing |
| M3 | Startup check in a temporary folder and scratch home | `dinah install`, source mode | Temporary folder removed, or kept on failure as evidence; refuses to replace programs | Existing pre-mutation refusal | Existing |
| M4 | The command line, the relay and the window placed in that order, each with the previous one set aside as a `.old-` copy | `dinah install`, source mode places three, packaged mode one | Each file is atomic (written beside, renamed in, the old put back if the rename fails). The set is not: a failure after the first leaves a mixed set and no rollback runs. | Adapter snapshot and restore of the full set, with refusal of a damaged backup; hold and pins for the copies; exclusion required | Transaction, adapter |
| M5 | Finishing step refuses unless run from the program folder | `--install`, all modes | Exits 2 before any change | Existing pre-mutation refusal | Existing |
| M6 | The editor placed as a copy of the window program under its own name, then registered | `--install` and `--document-install`, ordinary mode only | Placement failure is reported and the step goes on; a registration failure leaves the program installed and "the system not told" | Adapter captures the editor with its prior presence (supplied by the product); journal for registry and files; recovery of broadcasts is not covered (M15) | Transaction supplies names; journal owner |
| M7 | A product that offers no document applications has the earlier ones unregistered and their program files deleted | `--install` ordinary mode, `--document-uninstall` | Each failure is reported and the step goes on; deleted files are gone | Adapter captures the editor bytes before; journal for registry; the deletion is not journaled in the installer | Transaction, journal owner |
| M8 | Start menu shortcuts for the window and the editor written, and every other shortcut there that starts the earlier window program rewritten to start the new one | `--install`, Windows, ordinary mode | A failure is reported and the step goes on | Journal; snapshot difference observes; a person's later edit is kept by the journal | Journal owner |
| M9 | Programs, their set-aside copies, unfinished `.new` leftovers and a notices file moved from the earlier bin to the program folder; a program under its own name becomes an `.old-…-moved` copy; a cross-drive move copies then deletes | `--install`, all systems, and by `moveInstallation` at start | A file that cannot move is left and listed; a crash between copy and delete leaves both | Adapter covers the legacy folder and refuses when it is not covered; retained copies reported separately; case and `.new` handling matched to the move | Transaction |
| M10 | The earlier bin replaced by the program folder in the user PATH, keeping the value's type | `--install`, Windows, ordinary mode | Failure is reported and the step goes on | Journal; observation by snapshot difference | Journal owner |
| M11 | Older set-aside copies deleted, keeping the newest of each program and any copy in use | End of `--install` in every mode; every start of the installed window; the Settings page's removal | Failures are logged | Hold before replacement, pins after, a refusal of removal if the pin file is unreadable; these are on the integrator's branch only | Transaction, programs package |
| M12 | Sibling programs and the window placed in the program folder, and the finishing step run, when a window starts from the earlier bin | Window start, ordinary mode | Failure is logged and startup goes on; no person asked | None; no transaction wraps it | Transaction; refuse or defer |
| M13 | Agent settings files read for entries naming the earlier folder, and reported | `--install`, ordinary mode | None needed; nothing written | None needed | None |
| M14 | The installed window started detached | Restart to Update | Failure is logged | None needed | None |
| M15 | Notifications broadcast to running programs: that the environment changed (after a PATH edit) and that file associations changed (after a registration) | `--install`, Windows, ordinary mode | None | Not covered: a rollback writes registry values and does not broadcast, so running programs keep stale values until they restart | Journal owner |
| M16 | Temporary files in the program folder: the `.new` copy beside a program, and an empty reservation file for the set-aside name | Every placement | Removed on failure; a crash leaves a `.new` file, which the move later treats as an unfinished copy | Reported as retained copies; not an item | Transaction |

*Note.* All of these are reached only through the six entries in Table 1. The in-process Windows shell calls are not subprocesses.

## Findings

Table 3 lists what the trace found that is a defect, a hazard or an undecided point, with the evidence for each.

**Table 3** *Findings From the Trace*

| Id | Finding | Evidence | Effect |
|---|---|---|---|
| F1 | On every system but Windows, an ordinary installation reports itself unfinished and exits 1. | The PATH step returns "not built for this system", and the finishing step counts any error as a failure. `dinah install` then reports that the programs were copied but the installation was not finished. | A person on Linux or macOS is told an installation failed after its other steps ran. The integrator's host check asserts the exit code and the message, so a fix is noticed. |
| F2 | Placing the programs is not atomic as a set. | The three placements run in a loop that stops at the first error, and no step undoes the earlier ones. | A failure midway leaves the command line replaced and the window not, or the reverse. |
| F3 | Local mode with only the program folder variable set moves the person's real legacy programs. | The finishing step takes the earlier bin from the home folder, which follows the home variable, so with only the program variable set it is the real folder, and the move runs in local mode. | A check that sets only the program variable would move real files into a test folder. The integrator's local-mode script sets both variables. |
| F4 | A window started from the earlier bin installs itself without being asked. | `moveInstallation` places programs and runs the finishing step at start, and no transaction wraps it. | A person who starts an old shortcut triggers a full installation, with no backup, store pairing or exclusion. |
| F5 | The start sweep runs twice and deletes recovery material unless a hold or pin protects it. | Two callers in `app.go` and the foundation start-up services. | Today nothing protects the previous programs' copies except the newest-of-each rule. The hold and pins exist only on the integrator's branch. |
| F6 | The move takes unfinished `.new` leftovers and matches names without regard to case. | `movedName` and `MoveOut`. | The integrator's legacy capture missed both and has been corrected in this branch, with a test against the real move. |
| F7 | A product without document applications has the earlier ones deleted. | `removeEarlierDocumentApplications`. | A destructive path that a recovery must be able to undo. Undoing it needs the editor's name passed to the adapter, and only the product's code knows that name. |
| F8 | Registry restores and file restores cannot notify running programs. | Broadcasts are made only by the installer's own functions. | A recovered machine can show stale environment and associations until programs restart. |
| F9 | The finishing step and `moveInstallation` write nothing through a journal. | Direct calls to the registry, shortcut and file functions. | The journaled inversion needs the installer's operations to go through a recorder. That is a change to the installer's code and is not made. |
| F10 | Asking for the program folder creates it on Windows, including on a run that is then refused. | `userProgramFolder` passes `KF_FLAG_CREATE`. A refused run made the folder under an invented local application data folder. | The pre-mutation refusal is not entirely free of mutation. On a real computer the known folder exists, so the effect is nil there. |
| F11 | The home override alone makes the finishing step move into, and sweep, the default program folder. | By reading: the program folder is not overridden, and the move and the sweep run in every mode. A test for it runs on systems where an environment variable chooses the default program folder. On Linux in a hosted run it found no change, because the sweep removes nothing outside Windows and nothing was seeded to move, so the defect is not shown there and may remain on systems where the sweep works. | A check that sets only the home variable would change the person's installed programs. On Windows this case cannot be given an invented default folder, so the test checks only that a program run elsewhere is refused before it changes anything. |
| F12 | The start-time move has no protection but the overrides. | A test shows that with the home override alone, the program folder override alone, or both, the move changes nothing. With none set it acts, as F4 says. No transaction, deferral or confirmation exists in the code, the engine team has said the wiring is not decided, and the lead has assigned the unguarded move upstream. | Every check and rehearsal is safe from it. A person is not. |

*Note.* F3 is now confirmed by a test that runs the real window program with only the program folder override set, under an invented default home. The program reports moving four files out of that invented home.

## What is outside this review

Three things are adjacent and were read only enough to classify them. The offline `foundation-upgrade` command changes a profile's store and belongs to the engine team's transaction. The `setup` command prints hook text and writes nothing. The runtime provider integrations pass configuration on the command line or keep a backup of a tool server file when a chat of one provider opens, which is not an installation. The offline reset script and the going-back trial script were not traced. The macOS application bundle build was not traced beyond its signing step.

## What the engine team is asked to confirm

The engine team is asked to confirm or correct Table 2, to say which party owns each proposed-owner entry, to decide whether M12 is refused, deferred or wrapped in the transaction, and to say whether F1 is a defect to fix or a documented limit. The integrator will keep this document current as the answers arrive.
