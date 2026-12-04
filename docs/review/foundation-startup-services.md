# Foundation startup services

Foundation startup enters through App.startup, startFoundation and CompleteShellStartup. The shell readiness call admits deferred work once through shellServicesOnce and TurnIO.StartWork. No provider starts merely because maintenance starts. Legacy replay, migration and history reconstruction remain excluded.

The legacy baseline is App.startup in cmd/dinah-desktop/app.go:350-428. The foundation baseline is startFoundationServices and stopFoundation in foundation.go. The following inventory covers every operation in that startup block. Function names identify source locations without relying on line numbers after edits.

| Legacy operation and source | Foundation phase and disposition | Storage dependencies and lifetime |
| --- | --- | --- |
| fileAccessService/watchFileAccess, file_access.go | Deferred after shell readiness, already present. | file-access policy database and network subscription; closeFileAccess stops the subscription and closes the policy store. |
| a.ctx and pageask.Set, app.go/startFoundation | Bootstrap before shell. | No old chat storage; page callback uses the application context. |
| startDesktopProfile, desktop_profile.go | Deferred, already present. | Opt-in profiling server; closeDesktopProfile owns close. |
| startTaskServices, task_host.go | Deferred, already present. | Service/task stores and durable metadata projections; closeTaskServices joins admission and cleanup. |
| keepWhatsNew, whats_new.go | Restored unchanged as a joined deferred one-shot. | Notifications store only; completion must be joined before stores close. |
| startup log/logRestartWait, app.go/restart_pause.go | Restored unchanged during deferred service startup. | Restart record attribution, no history reconstruction. |
| moveProgramsToCurrentNames, program_names.go | Excluded from this focused patch; requires separate installation/migration disposition. | Renames installed binaries and rewrites earlier steering through knownChatFolders. It is not safe to enable as general maintenance. |
| resumePaused, restart_pause.go | Restored through startFoundationStorageServices; see foundation-startup-storage.md. | Restart/pause records include chat identities and legacy continuation behavior; must validate current durable attachment and avoid replay. |
| restoreTerminalShutdownNotice, terminal_shutdown.go | Restored unchanged as a joined deferred one-shot. | Reads terminal-shutdown receipt and writes a notification; no chat history import. |
| startHostNotices, host_notices.go | Restore unchanged after shell readiness. | Native notifier, disabled by existing configOverride test guard; notices.close releases it. |
| hearSourceChanges, workspace_source_changes.go | Restore unchanged after shell readiness. | Workspace source subscriptions and coalescing timer; stopSourceChanges unregisters callback and stops timer. |
| sweepDrafts, document_sweep.go | Restore unchanged as joined deferred one-shot. | Editor draft store and ui-state layout, not old chat history; completion precedes shared-store shutdown. |
| installStandardFiles, system_vfs.go | Restore unchanged as joined deferred one-shot. | System-file manifest, bin/lib and notifications; preserves changed files. |
| pruneAgentLogs, agentlogs.go | Restore unchanged as joined deferred one-shot. | Bounded diagnostic logs/chats retention, not the authoritative foundation message database. |
| sweepSetAsideAtStart, set_aside_programs.go | Restored unchanged as a joined deferred one-shot with the existing installed-location guard. | Installed executable identity and set-aside files; no chat migration. |
| catchUpClaudeAdapter, provider_claude.go | Restored unchanged as a joined deferred one-shot; the existing tested-release selection remains authoritative. | May download/install/prune provider programs and clear adapter preference. The startup hook adds no release override or new provider policy. |
| appletHostService.StartMaintenance, applet_host.go/internal/applet/host/service.go | Restore unchanged after shell readiness. | Applet broker/catalog subscriptions and invocation retention; host.Service.Close joins maintenance and callbacks before broker close. |
| busHost.Bus, bus_chats.go/internal/bushost/service.go | Deferred, already present. | Opens the bus database and performs supported schema checks; CloseHandle follows StopWatcher. |
| EndWindowSessionsSeenBefore, internal/bus/bus.go | Restored unchanged after bus open, before watcher startup. | Bus window ownership uses the existing window-prefix and last-seen-before-process-start predicate. |
| shortenTitles, chat_titles.go | Excluded legacy metadata maintenance. | Durable foundation titles are authoritative; do not rebuild from legacy title maps. |
| reconcileChatRemovals, chat_removal.go | Excluded legacy cleanup/reconstruction. | Legacy removal/recycle intent and saved history; foundation deletion has its own transactional boundary. |
| repinContinuedChats, chat_pins_follow.go | Excluded legacy continuation repair. | Legacy continuation links and pin aliases; stable foundation identities replace this. |
| removeHiddenChats, hidden_chats.go | Excluded legacy recycle migration. | Legacy hidden map and archived chat storage. |
| retireStaleAddresses, stale_addresses.go | Excluded legacy address reconstruction. | Legacy removal and continuation authority cannot retire durable foundation identities. |
| watchChatCleanup, chat_cleanup_lifecycle.go | Only the runtime resident-history release is restored by the joined storage facade; legacy removal sweep remains excluded. | Calls releaseIdleChatHistories and reconcileChatRemovals; context ends ticker but old cleanup reads legacy storage. |
| nameContinuations, continuation_names.go | Intentionally excluded; function already returns in foundation mode. | Legacy saved parent links and SessionTitles, replaced by stable durable chat title. |
| queueRestorer.Sweep, internal/sessionhost/queue_restore.go | Restored through foundation queue metadata projections in the joined storage facade. | Legacy Deleted/Head continuation projections move queue files; foundation admission must remain authority. |
| detectTeams, team_views.go | Restored unchanged as a joined deferred one-shot using current bus metadata. | Reads actual bus leads and enables team refresh; no legacy history import in this method. |
| busHost.StartWatcher, internal/bushost/service.go | Restore in deferred startup after successful bus open. | Single watcher owner; real rounds reconcile, deliver, and wake through normal admission. StopWatcher joins the current round before CloseHandle. |
| watchUpdates/watchPackageUpdates, update.go/package_updates.go | Restore unchanged after shell readiness under an owned stop/join boundary. | Installed build identity and registered package sources; package checks may perform bounded network work. No legacy history import. |
| startStartupHistoryRelease, idle_history.go | Restored through the storage facade with cancellation and startupHistory.stop join. | The current function frees only resident runtime histories after invocation/pending checks and never reloads old storage. |

The six shared-service restoration groups are host notifications, source forwarding, standard-file installation, draft/log maintenance, applet maintenance and update watchers. The storage-dependent adapters are integrated through startFoundationStorageServices with a stop-and-join callback registered before shared services. The installed-program rename boundary remains explicitly excluded. The original omission of shared services was not treated as intentional.

Shutdown must stop admissions before closing shared storage. Within restored shared services, callbacks unwind in reverse startup order, including explicit joins for one-shot maintenance, update watchers and applet maintenance. No callback may reopen a service after its close owner finishes.

The regression posts an invented addressed message, invokes actual foundation startup and shell readiness, and observes the corresponding native prompt through the normal bus watcher and admission path. It does not invoke delivery or start the watcher itself. A subsequent real watcher round is held while shutdown is required to join it. Provider-free regression coverage does not clear live wake or status receiving.

Service timing is a launch-only diagnostic option. Extra phase publications require both the native startup probe and `DINAH_STARTUP_SERVICE_TIMINGS=1`, captured once when the probe is constructed. Absent or `0` leaves service receipt writes disabled. The receipt records this immutable option. Normal readiness, the watchdog and the service logic retain their existing behavior. Diagnostic service-write measurements remain separate from the timing gates on the same binary with this option disabled.

Named phases distinguish launch calls, actual one-shot work, catalogue-loader callbacks and ongoing update watcher lifetimes. Watcher completion occurs at shutdown. The existing frontend `pageShown` and shell-directory readiness remain separate from service start/end. Bootstrap phases also identify crash reporting, frontend/theme preparation, probe preparation, native-host entry and shell-server construction before `shellListening`.

Every validated application start also records its first named phase boundaries as ordinary information lines in the existing rotating application log. These entries contain only the phase name and elapsed milliseconds. They use the existing mandatory-entry policy so they remain available when routine logging is off. The log opens after profile validation, records the earlier main-entry timestamp, and uses the existing buffer, rotation and shutdown flush. Pre-window boundaries and restored service start/end phases work with both diagnostic flags absent. The diagnostic receipt remains a separate opt-in publication and ordinary phase logging never creates one. No timing display is added to the page.
