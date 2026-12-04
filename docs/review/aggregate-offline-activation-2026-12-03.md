# Offline activation of the installed aggregate

The installed product is e632bb2331c666407a1681662673523652f60a14. The subsequent commits add verification records and tests only. Populated conversion and interrupted-conversion resume passed through the real composed migration with injected writer facts. The actual CLI refused running writers without changing the invented fixture. Successful real process-census acceptance has not yet occurred.

The operator must save work, close all Dinah windows and standalone YAVC programs, let their agent/relay processes finish, and prevent automatic or concurrent launches throughout backup and conversion. Do not force termination. Use an independent, interactive PowerShell window, because closing Dinah also closes this coordination surface. Do not launch PowerShell with a command line containing the profile path; the helper correctly treats that as a possible writer.

In that interactive shell, make a new full backup after all writers have closed:

```powershell
$profileRoot = 'C:\Users\example\.dinah'
$backupRoot = Join-Path $env:USERPROFILE ('dinah-backup-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
if (Test-Path -LiteralPath $backupRoot) { throw 'Backup destination already exists.' }
robocopy $profileRoot $backupRoot /E /COPY:DAT /DCOPY:DAT /R:0 /W:0 /XJ
if ($LASTEXITCODE -ge 8) { throw 'Backup failed. Do not upgrade.' }
```

Before conversion, verify every regular source file has an identical SHA-256 in the backup. A source junction or symbolic link requires separate inspection; do not accept an incomplete backup. Preserve empty directories. Keep the backup outside the profile and retain the previous installed-program fallback.

Then run the installed helper from the same interactive shell:

```powershell
& "$env:LOCALAPPDATA\Programs\Dinah\dinah.exe" foundation-upgrade --profile $profileRoot --confirmed-offline
if ($LASTEXITCODE -ne 0) { throw 'Upgrade did not complete. Keep Dinah closed.' }
```

A refusal naming running writers requires closing those writers and retrying. A failure after marker publication requires resuming with this helper, not downgrading the marker or starting an old binary. Start the installed desktop only after successful conversion. Verify the running build and existing-history availability before declaring activation complete.

No backup, live conversion or restart has been executed by this record.
