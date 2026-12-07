# Runs go test for a package-wide or full gate under the machine-wide lock the browser suites use, so no two gates
# overlap whoever starts them. It waits for the lock, printing who holds it every five seconds, runs `go test` with
# the arguments it is given, releases the lock, and exits with go test's exit code. A single-test run may skip it.
#
#   pwsh scripts/go-gate.ps1 ./cmd/dinah-desktop ./internal/... -count=1
#   pwsh scripts/go-gate.ps1 -Guard on ./internal/... -count=1
#
# -Guard says whether the tests run kept inside a test root (internal/places):
#   off     (the default) runs as it always has.
#   on      makes a folder under the temporary folder, puts the person's home, configuration, application data,
#           temporary and program folders, and the product's home and program variables, inside it, sets the test
#           root variable to it, runs go test, and removes the folder. A test that works out a folder outside it
#           is refused. The Go toolchain's own cache and module folders stay where they are.
#   report  is on, except that nothing is refused: each folder that would have been refused is written, with the
#           test that asked, to a file whose path is printed, and the number of tests it lists is printed. The folder
#           is removed; the file is not.
#
# Run from the repository root. A run inside a browser batch (which passes its ticket in DINAH_BROWSER_TEST_TICKET)
# borrows the batch's lock instead of waiting on it.
[CmdletBinding(PositionalBinding = $false)]
param(
  [ValidateSet('off', 'on', 'report')][string]$Guard = 'off',
  [Parameter(ValueFromRemainingArguments = $true)][string[]]$GoTestArgs
)
$ErrorActionPreference = 'Stop'
if (-not $GoTestArgs -or $GoTestArgs.Count -eq 0) { [Console]::Error.WriteLine('Usage: go-gate.ps1 [-Guard off|on|report] <go test arguments>'); exit 2 }
. (Join-Path $PSScriptRoot '../cmd/dinah-desktop/frontend/e2e/lib/browser-lock.ps1')
$lockPath = Get-DinahBrowserLockPath
$borrowed = Test-DinahBrowserTicket $lockPath $env:DINAH_BROWSER_TEST_TICKET
$lease = $null
if (-not $borrowed) {
  $lease = Enter-DinahBrowserLock $lockPath ('go test ' + ($GoTestArgs -join ' ') + ' in ' + (Get-Location).Path)
}
# Loaded machines and the hosted runner can take more than ten minutes for the
# desktop package. Match CI's finite package budget, preserving caller overrides.
if (-not ($GoTestArgs | Where-Object { $_ -match '^-{1,2}timeout(?:=|$)' })) {
  $GoTestArgs += '-timeout=30m'
}
$root = $null
$report = $null
$saved = @{}
$code = 1
try {
  if ($Guard -ne 'off') {
    # The toolchain's folders are read before the person's are moved, so that the build and module caches are kept.
    # GOENV is the file `go env -w` writes to, under APPDATA, so a run keeps the person's GOFLAGS and GOPRIVATE.
    $toolchain = [ordered]@{}
    foreach ($name in 'GOCACHE', 'GOMODCACHE', 'GOPATH', 'GOENV') { $toolchain[$name] = (& go env $name).Trim() }
    $root = Join-Path ([IO.Path]::GetTempPath()) ('dinah-test-root-' + [Guid]::NewGuid().ToString('N'))
    $folders = [ordered]@{
      HOME = 'home'; USERPROFILE = 'home'; APPDATA = 'appdata'; LOCALAPPDATA = 'local'
      DINAH_HOME = 'state'; DINAH_PROGRAMS = 'programs'; TEMP = 'tmp'; TMP = 'tmp'; TMPDIR = 'tmp'
      XDG_DATA_HOME = 'xdg-data'; XDG_CONFIG_HOME = 'xdg-config'; XDG_CACHE_HOME = 'xdg-cache'
    }
    $values = [ordered]@{ DINAH_TEST_ROOT = $root }
    foreach ($name in $folders.Keys) {
      $folder = Join-Path $root $folders[$name]
      New-Item -ItemType Directory -Force $folder | Out-Null
      $values[$name] = $folder
    }
    foreach ($name in $toolchain.Keys) { $values[$name] = $toolchain[$name] }
    if ($Guard -eq 'report') {
      $report = "$root.report.tsv"
      $values['DINAH_TEST_GUARD_REPORT'] = $report
    }
    foreach ($name in $values.Keys) {
      $saved[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
      [Environment]::SetEnvironmentVariable($name, $values[$name], 'Process')
    }
  }
  & go test @GoTestArgs
  $code = $LASTEXITCODE
} finally {
  foreach ($name in $saved.Keys) { [Environment]::SetEnvironmentVariable($name, $saved[$name], 'Process') }
  if ($root -and (Test-Path -LiteralPath $root)) { Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue }
  if ($lease) { $lease.Stream.Dispose() }
}
if ($report) {
  if (Test-Path -LiteralPath $report) {
    $lines = @(Get-Content -LiteralPath $report)
    $tests = @($lines | ForEach-Object { ($_ -split "`t")[0] } | Where-Object { $_ } | Sort-Object -Unique)
    "The guard would have refused $($lines.Count) folders asked by $($tests.Count) tests. The list is in $report"
  } else {
    "The guard would have refused nothing. No report was written."
  }
}
exit $code
