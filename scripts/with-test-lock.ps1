# Run a test/build command through the shared FIFO queue with an owned hold budget.
# Wrapper options precede the command. All flags after the command belong to it.
param()
$ErrorActionPreference = 'Stop'
$commandLine = @($args)
$requestedLockPath = $null
$providedSupervisor = $null
$holdMinutes = 20
while ($commandLine.Count -ge 2 -and $commandLine[0] -in @('-LockPath', '-HoldMinutes', '-Supervisor')) {
  if ($commandLine[0] -eq '-LockPath') { $requestedLockPath = $commandLine[1] }
  elseif ($commandLine[0] -eq '-Supervisor') { $providedSupervisor = $commandLine[1] }
  else { $holdMinutes = [double]::Parse($commandLine[1], [Globalization.CultureInfo]::InvariantCulture) }
  $commandLine = @($commandLine | Select-Object -Skip 2)
}
if (-not $commandLine.Count) { throw 'Usage: with-test-lock.ps1 [-LockPath path] [-HoldMinutes minutes] [-Supervisor absolute-path] command arguments' }
if ([double]::IsNaN($holdMinutes) -or [double]::IsInfinity($holdMinutes) -or $holdMinutes -le 0 -or $holdMinutes -gt 1440) { throw 'HoldMinutes must be positive and at most 1440.' }
$Command = $commandLine[0]
$CommandArgs = @($commandLine | Select-Object -Skip 1)
$resolved = Get-Command $Command -ErrorAction Stop
if ($resolved.CommandType -notin @('Application', 'ExternalScript')) { throw 'The lock command must be an external program or script; functions and session-changing commands cannot run in the owned child.' }
. (Join-Path $PSScriptRoot '../cmd/dinah-desktop/frontend/e2e/lib/browser-lock.ps1')
$LockPath = if ($requestedLockPath) { $requestedLockPath } else { Get-DinahBrowserLockPath }
$previousTicket = $env:DINAH_BROWSER_TEST_TICKET
$lease = $null
$worker = $null
$workerStarted = $false
$scratch = Join-Path ([IO.Path]::GetTempPath()) ('dinah-test-lock-' + [Guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($scratch) | Out-Null
try {
  # Compile before admission so compilation cannot consume or strand a lease.
  if ($providedSupervisor) {
    if (-not [IO.Path]::IsPathFullyQualified($providedSupervisor) -or -not (Test-Path -LiteralPath $providedSupervisor -PathType Leaf)) { throw 'The supplied lock supervisor must be an existing absolute file path.' }
    $supervisor = $providedSupervisor
    [Console]::Error.WriteLine(('TEST_LOCK_PHASE supervisor_reused at={0:o}' -f [DateTimeOffset]::UtcNow))
  } else {
    $supervisor = Join-Path $scratch 'stressworker.exe'
    $buildClock = [Diagnostics.Stopwatch]::StartNew()
    $buildCode = 'not_returned'
    $compiler = $null
    $compilerStarted = $false
    [Console]::Error.WriteLine(('TEST_LOCK_PHASE supervisor_build_started at={0:o}' -f [DateTimeOffset]::UtcNow))
    try {
      $compileStart = [Diagnostics.ProcessStartInfo]::new((Get-Command go -ErrorAction Stop).Source)
      $compileStart.UseShellExecute = $false
      $compileStart.CreateNoWindow = $true
      $compileStart.RedirectStandardOutput = $true
      $compileStart.RedirectStandardError = $true
      $compileStart.Environment['CGO_ENABLED'] = '0'
      foreach ($argument in @('-C', ([IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))), 'build', '-o', $supervisor, './tools/stressworker')) { $compileStart.ArgumentList.Add($argument) }
      $compiler = [Diagnostics.Process]::new()
      $compiler.StartInfo = $compileStart
      if (-not $compiler.Start()) { throw 'Could not start the lock supervisor build.' }
      $compilerStarted = $true
      $buildOutput = $compiler.StandardOutput.BaseStream.CopyToAsync([Console]::OpenStandardOutput())
      $buildErrors = $compiler.StandardError.BaseStream.CopyToAsync([Console]::OpenStandardError())
      if (-not $compiler.WaitForExit(120000)) {
        $buildCode = 'timeout'
        [Console]::Error.WriteLine(('TEST_LOCK_PHASE supervisor_build_timed_out elapsedMs={0}' -f $buildClock.ElapsedMilliseconds))
        throw ('Lock supervisor build exceeded its 120-second budget after elapsedMs={0}.' -f $buildClock.ElapsedMilliseconds)
      }
      $buildCode = $compiler.ExitCode
    } finally {
      if ($compilerStarted) {
        if (-not $compiler.HasExited) { $compiler.Kill($true); $compiler.WaitForExit() }
        $null = $buildOutput.GetAwaiter().GetResult()
        $null = $buildErrors.GetAwaiter().GetResult()
      }
      if ($compiler) { $compiler.Dispose() }
      $buildClock.Stop()
      [Console]::Error.WriteLine(('TEST_LOCK_PHASE supervisor_build_finished at={0:o} elapsedMs={1} exitCode={2}' -f [DateTimeOffset]::UtcNow, $buildClock.ElapsedMilliseconds, $buildCode))
    }
    if ($buildCode -ne 0) { throw 'Could not build the lock process-tree supervisor.' }
  }
  $invocation = Join-Path $scratch 'command.json'
  @{command=$resolved.Source; args=$CommandArgs} | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $invocation -Encoding utf8
  $workerSpec = Join-Path $scratch 'worker.json'
  $result = Join-Path $scratch 'result.json'
  if (-not (Test-DinahBrowserTicket $LockPath $previousTicket)) {
    $lease = Enter-DinahBrowserLock $LockPath ($Command + ' ' + ($CommandArgs -join ' '))
    $env:DINAH_BROWSER_TEST_TICKET = $lease.Ticket
  }
  $started = [DateTimeOffset]::UtcNow
  [Console]::Error.WriteLine(('TEST_LOCK_PHASE lease_admitted at={0:o} borrowed={1}' -f $started, ($null -eq $lease)))
  $childCommand = Join-Path $PSHOME 'pwsh.exe'
  $childArgs = @('-NoProfile','-File',(Join-Path $PSScriptRoot 'test-lock-command.ps1'),$invocation)
  if ($resolved.CommandType -eq 'Application' -and [IO.Path]::GetExtension($resolved.Source) -eq '.exe') {
    $childCommand = $resolved.Source
    $childArgs = $CommandArgs
  }
  @{command=$childCommand; args=$childArgs; cwd=(Get-Location).Path; milliseconds=($holdMinutes * 60000); result=$result} | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $workerSpec -Encoding utf8
  $start = [Diagnostics.ProcessStartInfo]::new($supervisor)
  $start.UseShellExecute = $false
  $start.CreateNoWindow = $true
  $start.RedirectStandardInput = $true
  $start.RedirectStandardOutput = $true
  $start.RedirectStandardError = $true
  $start.ArgumentList.Add($workerSpec)
  $worker = [Diagnostics.Process]::new()
  $worker.StartInfo = $start
  if (-not $worker.Start()) { throw 'Could not start the lock supervisor.' }
  $workerStarted = $true
  $stdout = $worker.StandardOutput.BaseStream.CopyToAsync([Console]::OpenStandardOutput())
  $stderr = $worker.StandardError.BaseStream.CopyToAsync([Console]::OpenStandardError())
  $worker.WaitForExit()
  $null = $stdout.GetAwaiter().GetResult()
  $null = $stderr.GetAwaiter().GetResult()
  if ($worker.ExitCode -ne 0 -or -not (Test-Path -LiteralPath $result)) { throw 'The lock supervisor did not confirm process-tree exit.' }
  $outcome = Get-Content -LiteralPath $result -Raw | ConvertFrom-Json
  if (-not $outcome.treeExited) { throw 'The lock command process tree has not exited.' }
  if ($outcome.cutoff) {
    $ended = [DateTimeOffset]::UtcNow
    [Console]::Error.WriteLine(('lock hold limit reached: command={0}; started={1:o}; ended={2:o}; limitMinutes={3}' -f ($commandLine | ConvertTo-Json -Compress), $started, $ended, $holdMinutes))
    exit 124
  }
  exit ([BitConverter]::ToInt32([BitConverter]::GetBytes([uint32]$outcome.code), 0))
} finally {
  if ($workerStarted) {
    # Closing the parent's pipe asks the supervisor to end its owned job.
    $worker.StandardInput.Close()
    $worker.WaitForExit()
    $worker.Dispose()
  }
  $env:DINAH_BROWSER_TEST_TICKET = $previousTicket
  if ($lease) { $lease.Stream.Dispose() }
  # Only this invocation's fresh scratch folder is removed, after its job exits.
  $scratch = [IO.Path]::GetFullPath($scratch)
  $tempRoot = [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetFullPath([IO.Path]::GetTempPath()))
  if ([IO.Path]::GetDirectoryName($scratch) -ne $tempRoot -or [IO.Path]::GetFileName($scratch) -notmatch '^dinah-test-lock-[a-f0-9]{32}$') { throw 'Invalid lock scratch cleanup boundary.' }
  for ($attempt = 0; $attempt -lt 20 -and (Test-Path -LiteralPath $scratch); $attempt++) {
    try { Remove-Item -LiteralPath $scratch -Recurse -Force }
    catch { if ($attempt -eq 19) { Write-Warning ("Could not remove this invocation's scratch directory: " + $scratch) } else { Start-Sleep -Milliseconds 100 } }
  }
}
