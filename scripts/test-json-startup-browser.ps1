param([Parameter(Mandatory)][string]$LogDirectory)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
[IO.Directory]::CreateDirectory($LogDirectory) | Out-Null
$cases = @('transcript-parity', 'startup-pictures', 'chat-json-startup-lazy', 'startup-stable', 'chat-saved-restore', 'chat-closed-reopen', 'chat-closed-scroll', 'chat-closed-rich', 'chat-closed-event-parity')
$results = @()
foreach ($case in $cases) {
  $caseLog = Join-Path $LogDirectory ($case + '.log')
  $failure = $null
  $code = $null
  try {
    & node.exe (Join-Path $root ('cmd/dinah-desktop/frontend/e2e/' + $case + '.js')) *> $caseLog
    $code = $LASTEXITCODE
    if ($code -ne 0 -or (Select-String -LiteralPath $caseLog -Pattern '^FAIL ' -Quiet)) {
      $failure = 'Browser assertions or process failed'
    }
  } catch {
    $failure = $_.Exception.Message
    $failure | Add-Content -LiteralPath $caseLog
  }
  $results += [pscustomobject]@{ case = $case; passed = ($null -eq $failure); exitCode = $code; failure = $failure; log = $caseLog }
  $results | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath (Join-Path $LogDirectory 'results.json')
  Write-Output (('{0}: {1}; log {2}' -f $case, $(if ($failure) { 'FAIL' } else { 'PASS' }), $caseLog))
}
if (@($results | Where-Object { -not $_.passed }).Count) { exit 1 }
exit 0
