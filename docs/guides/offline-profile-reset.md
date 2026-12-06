# Offline Profile Reset and Rollback

This guide explains how to reset a Dinah profile to the fresh storage foundation (`foundation.db` with format marker version 5) and how to roll back to the preserved backup if needed. The procedure is strictly offline and lives outside the profile in `scripts/reset-foundation-profile.ps1`.

## Prerequisites

Close every Dinah desktop window, every standalone document editor window (`yavc-editor`) and any CLI or relay process (`dinah`, `dinah-desktop`, `dinah-mcp-relay`). Disable automatic launch before running the script.

The script refuses to run if any watched process is active, if any process command line references the target profile directory, or if process inspection fails. It never stops or kills processes. Supporting concurrent launch during reset is outside this offline procedure.

## Reset Procedure

Run the reset script from PowerShell 7 against an explicit literal local path. Supplying `-BackupPath` is optional; when omitted, the script chooses `<ProfilePath>-backup-<yyyyMMdd-HHmmss>` on the same volume.

```powershell
pwsh -NoProfile -File scripts/reset-foundation-profile.ps1 `
  -Action Reset `
  -ProfilePath C:\Users\<user>\.dinah `
  -BackupPath C:\Users\<user>\.dinah-backup-20261202-190000
```

The script performs five steps in order:

1. Validate that no shared-profile process is running, that both paths are literal local non-root paths on the same volume, that neither path nor its ancestors contain reparse points, and that the backup path does not exist.
2. Rename the existing profile directory to the dated backup path without deleting anything.
3. Create a fresh empty profile directory and copy only the explicit allowlist from the backup:
   - **Workspaces**: `workspaces.json` (preserving registry records, sources and non-chat resource pins; removing chat pins and session or team references; rewriting managed paths to the fresh folder) and each managed workspace's `workspaces/<id>/files` tree only.
   - **Appearance**: validated `appearance.json`, plus only the `pudl-theme` preference from `ui-state.json` (excluding window layouts, drafts and unknown keys).
   - **Provider defaults and approvals**: only allowlisted default options, executable choices, configured policies and presentation preferences from `settings.json` (excluding per-chat state, grants, native sessions, transfer records and unknown keys).
   - **Claude adapter programs**: the build's pinned `claude-agent-acp/0.101.0` root `package.json` and `package-lock.json`, installed dependency package payloads named by that lock, and existing command shims for the lock's declared commands. Adapter identity, pin, entry and dependency versions must match. Missing required packages, unsupported metadata, credential-bearing lock URLs and reparse points refuse the seed. Absent optional platform packages are allowed. Other releases, installation remnants, unlisted modules or shims, install caches and sibling data/settings/session/credential files are excluded. Reset performs no download, installation or package script execution.
   - **Registered extensions**: validated `extensions/registry.json` metadata and each registered `extensions/<id>/<version>/dinah-extension.json`, plus only its declared program files. Registry/package manifest metadata must agree, backend/view paths must belong to the inventory, and declared SHA-256 hashes must match. Unlisted files, `.hosts/`, `<id>/data/`, other versions, logs, queues, authorizations and unknown metadata are excluded or refused. The normal extension host retains signature verification.
   - **Private terms**: raw byte copy of `forbidden-terms.txt` when present, without reading, printing or logging its contents.
4. Validate all seeded JSON files and confirm no reparse points exist in the fresh folder.
5. Write `foundation-format.json` last with `{"format":"dinah-foundation","version":5}`. A fresh profile is made at the current format; a format-4 profile opens only after the separately authorized offline upgrade.

If any seeding or validation step fails, the script stops immediately without writing `foundation-format.json`. The backup remains intact, and the unmarked fresh folder is refused by Dinah on startup. Unknown files, `bus.db`, `conversations/`, `history.db`, `history.jsonl`, `history-archives/`, `logs/` and caches remain untouched in the backup.

## Program and State Boundaries

The profile folder is not the installed application folder. `internal/programs/folder.go` resolves the separately installed programs, which this reset does not move or reinstall. Node, Codex and Antigravity discovery continues through the existing provider paths and preserved executable settings. Existing provider sign-ins outside the profile stay in place; the reset does not inspect or copy credential stores.

The standard `bin` scripts and `lib` modules are installed from the binary's embedded system files by `installStandardFiles` on startup (`cmd/dinah-desktop/system_vfs.go`). Their profile trees may also contain personal modifications, so they are not copied wholesale. A fresh profile without a Claude adapter does not trigger installation for a person who never configured it (`catchUpClaudeAdapter` in `provider_claude.go`). The installed pinned program package therefore requires the explicit carryover above. If an adapter parent exists without that complete pin, reset refuses instead of choosing another version.

Built-in applets come from the binary's bundles (`applet_builtins.go`). The `applets` directory contains invocations and artifacts, `native-runtime` contains native-session recovery records, and `ollama` contains provider conversation state. Those directories are not program packages. Browser profiles, signing material, downloaded archives, history, drafts, queues and runtime descriptors are also excluded. No model or cache carryover is inferred from a folder name. An unrecognized top-level entry has no carryover authority and remains in the backup.

Each selected program file is checked for reparse points, hashed before copying and compared with both destination and source hashes afterward. Extension files must also match their registered inventory hash. This verifies the selected bytes and preserves the existing package trust boundary; it does not create new approvals or install credentials. The reset remains offline, with the same process refusal and final-marker publication rules.

## Rollback Procedure

Close every Dinah and shared-profile process before rolling back. Run the script with `-Action Rollback` and the backup path created during reset:

```powershell
pwsh -NoProfile -File scripts/reset-foundation-profile.ps1 `
  -Action Rollback `
  -ProfilePath C:\Users\<user>\.dinah `
  -BackupPath C:\Users\<user>\.dinah-backup-20261202-190000 `
  -PreservedFreshPath C:\Users\<user>\.dinah-fresh-20261202-191500
```

Rollback applies the same process and path checks, renames the current fresh profile to `-PreservedFreshPath` (defaulting to `<ProfilePath>-fresh-<yyyyMMdd-HHmmss>`), and renames `-BackupPath` back to `-ProfilePath`. It merges nothing and deletes nothing; chats created in the fresh profile remain preserved in the dated fresh folder.

After rollback completes, restore the matching previous Dinah executable through the supported installer while Dinah is closed, then start Dinah again.

## Verification Scope

Automated tests in `tools/foundationreset/` exercise reset allowlist seeding, exclusions, unchanged backup hashes, interrupted seeding without marker creation, both rollback renames, hidden owned-process refusal, inspection-failure refusal, and path and reparse-point refusal against invented profiles. Program fixtures include nested/optional dependencies, signed extension inventory, wrong metadata/hash/path and reparse refusals. An invented adapter starts through the normal Claude launch route without installer or network use. This does not establish real-provider readiness. Independent receiving must launch the reset-created isolated profile, start invented-data Claude, Codex and Antigravity chats and invoke an applet before the expanded reset procedure is accepted. Live profile execution still requires separate approval.
