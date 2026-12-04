# Rehearses a packaged installation in local mode on a disposable machine.
#
# Local mode means the installation is pointed at an explicit profile folder
# and an explicit program folder through DINAH_HOME and DINAH_PROGRAMS. The
# installation guide promises that such a copy leaves the person's PATH,
# shortcuts and document associations alone, and this script measures whether
# a real packaged installation keeps that promise.
#
# It measures by comparing the machine before and after, and it says so in
# the receipt. The installer's own record of attempted operations is the
# stronger measure, and it does not exist yet, so the receipt names it as
# not available and the rehearsal does not claim the isolation gate.
#
# Run it only on a disposable machine. It starts the installed program, and it
# must never be pointed at a person's own profile or program folder.
#
#   pwsh ./local-mode.ps1 -PackageDir <extracted package> -Work <new empty folder> -Receipt <new file>
[CmdletBinding()]
param(
  [Parameter(Mandatory)][string]$PackageDir,
  [Parameter(Mandatory)][string]$Work,
  [Parameter(Mandatory)][string]$Receipt,
  [int]$TimeoutSeconds = 180
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

foreach ($p in $PackageDir, $Work, $Receipt) {
  if (-not [System.IO.Path]::IsPathRooted($p)) { throw "Every path must be absolute: $p" }
}
if (Test-Path -LiteralPath $Receipt) { throw 'The receipt already exists and is never replaced.' }
if ((Test-Path -LiteralPath $Work) -and @(Get-ChildItem -LiteralPath $Work -Force).Count -gt 0) { throw 'The work folder must be new or empty.' }
if ($env:CI -ne 'true' -and $env:DINAH_REHEARSAL_DISPOSABLE -ne 'yes') {
  throw 'Refusing to run: this script installs a program and runs on a disposable machine only. Set CI=true on a hosted runner.'
}

$onWindows = $IsWindows
$profileDir = Join-Path $Work 'profile'
$programs = Join-Path $Work 'programs'
$live = Join-Path $Work 'live-standin'
New-Item -ItemType Directory -Force -Path $profileDir, $programs, $live | Out-Null

# An invented stand-in for programs that are already installed and running. A
# local-mode installation must never touch the real ones, so the rehearsal
# checks a set of files it made itself.
foreach ($n in 'dinah-desktop', 'dinah', 'dinah-mcp-relay') {
  Set-Content -LiteralPath (Join-Path $live $n) -Value "invented live program $n" -NoNewline
}

function Get-TreeHash([string]$path) {
  if (-not (Test-Path -LiteralPath $path)) { return 'absent' }
  $lines = Get-ChildItem -LiteralPath $path -Recurse -Force -File -ErrorAction SilentlyContinue |
    Sort-Object FullName | ForEach-Object { '{0}|{1}|{2}' -f $_.FullName.Substring($path.Length), $_.Length, (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash }
  $text = ($lines -join "`n")
  $bytes = [System.Text.Encoding]::UTF8.GetBytes($text)
  -join ([System.Security.Cryptography.SHA256]::HashData($bytes) | ForEach-Object { $_.ToString('x2') })
}

function Get-EnvironmentState {
  $state = [ordered]@{}
  $state.liveStandIn = Get-TreeHash $live
  if ($onWindows) {
    $state.userPath = (Get-ItemProperty -LiteralPath 'HKCU:\Environment' -Name Path -ErrorAction SilentlyContinue).Path
    $state.startMenuPrograms = Get-TreeHash (Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs')
    $classes = Get-ChildItem -LiteralPath 'HKCU:\Software\Classes' -ErrorAction SilentlyContinue | ForEach-Object { $_.PSChildName } | Sort-Object
    $state.userClassKeys = ($classes -join ',')
    $state.userClassKeyCount = @($classes).Count
  } else {
    $state.userPath = $env:PATH
    $state.applications = Get-TreeHash (Join-Path $HOME '.local/share/applications')
    $state.userApplications = Get-TreeHash (Join-Path $HOME 'Applications')
    $state.shellProfiles = (@('.profile', '.bashrc', '.zprofile', '.zshrc', '.bash_profile') | ForEach-Object {
        $f = Join-Path $HOME $_
        if (Test-Path -LiteralPath $f) { '{0}={1}' -f $_, (Get-FileHash -LiteralPath $f -Algorithm SHA256).Hash } else { "$_=absent" }
      }) -join ';'
  }
  $state
}

# The packaged programs go into the explicit program folder, as an extracted
# release does. Their hashes are taken first, so a changed program is caught.
$packaged = [ordered]@{}
foreach ($f in Get-ChildItem -LiteralPath $PackageDir -File | Sort-Object Name) {
  Copy-Item -LiteralPath $f.FullName -Destination $programs
  $packaged[$f.Name] = (Get-FileHash -LiteralPath $f.FullName -Algorithm SHA256).Hash
}
$window = Get-ChildItem -LiteralPath $programs -File | Where-Object { $_.BaseName -eq 'dinah-desktop' } | Select-Object -First 1
if (-not $window) { throw 'The package has no window program.' }
if (-not $onWindows) { chmod +x (Get-ChildItem -LiteralPath $programs -File).FullName }

$before = Get-EnvironmentState

$startInfo = [System.Diagnostics.ProcessStartInfo]::new($window.FullName)
$startInfo.ArgumentList.Add('--install')
$startInfo.Environment['DINAH_HOME'] = $profileDir
$startInfo.Environment['DINAH_PROGRAMS'] = $programs
$startInfo.RedirectStandardOutput = $true
$startInfo.RedirectStandardError = $true
$startInfo.UseShellExecute = $false
$startInfo.CreateNoWindow = $true
$process = [System.Diagnostics.Process]::Start($startInfo)
$stdout = $process.StandardOutput.ReadToEndAsync()
$stderr = $process.StandardError.ReadToEndAsync()
$finished = $process.WaitForExit($TimeoutSeconds * 1000)
if (-not $finished) { $process.Kill($true); $process.WaitForExit() }
$exit = if ($finished) { $process.ExitCode } else { -1 }

$after = Get-EnvironmentState
$changed = @($before.Keys | Where-Object { "$($before[$_])" -ne "$($after[$_])" })
$programsAfter = [ordered]@{}
foreach ($f in Get-ChildItem -LiteralPath $programs -File | Sort-Object Name) { $programsAfter[$f.Name] = (Get-FileHash -LiteralPath $f.FullName -Algorithm SHA256).Hash }

$receipt = [ordered]@{
  version            = 1
  scenario           = 'local-mode-install'
  platform           = if ($onWindows) { 'windows' } elseif ($IsMacOS) { 'macos' } else { 'linux' }
  commit             = $env:GITHUB_SHA
  measure            = 'machine state before and after'
  attemptedOperationRecord = 'not available: the installer does not write one yet, so the isolation gate is not claimed'
  timedOut           = (-not $finished)
  exitCode           = $exit
  environmentChanged = $changed
  packagedHashes     = $packaged
  programFolderAfter = $programsAfter
  profileFolderEntries = @(Get-ChildItem -LiteralPath $profileDir -Force -ErrorAction SilentlyContinue).Count
  output             = 'withheld; see the log artifact'
}
New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Receipt) | Out-Null
$receipt | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $Receipt -Encoding utf8
Set-Content -LiteralPath ($Receipt + '.log') -Value ("exit=$exit`n--- stdout`n" + $stdout.Result + "`n--- stderr`n" + $stderr.Result) -Encoding utf8

if ($changed.Count -gt 0) { Write-Error ('Local mode changed the machine: ' + ($changed -join ', ')); exit 1 }
if (-not $finished) { Write-Error 'The installation did not finish in time.'; exit 1 }
Write-Host "Local-mode installation finished with exit code $exit and changed nothing outside the explicit folders."
exit 0
