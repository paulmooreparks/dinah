# A missing or invalid success proof runs tests. It never grants a bypass.
param()
$ErrorActionPreference = 'Stop'
function Read-Api([string]$Endpoint) {
  $json = & gh api $Endpoint
  if ($LASTEXITCODE -ne 0) { throw 'GitHub metadata could not be read.' }
  ($json -join "`n") | ConvertFrom-Json
}
$policy = (& node (Join-Path $PSScriptRoot 'ci-policy.mjs')) | ConvertFrom-Json
if ($LASTEXITCODE -ne 0) { throw 'Change selection failed.' }
if ($env:GITHUB_REF -eq 'refs/heads/master') { $policy.vulnerabilities = $true }
$tree = (& git rev-parse 'HEAD^{tree}').Trim()
if ($LASTEXITCODE -ne 0 -or $tree -notmatch '^[a-f0-9]{40}$') { throw 'The checked-out tree is unavailable.' }
$extension = Read-Api 'repos/paulmooreparks/dinah-extension-go/commits/main'
if ($extension.sha -notmatch '^[a-f0-9]{40}$') { throw 'The extension revision is unavailable.' }
$expected = @{ repository = $env:GITHUB_REPOSITORY; tree = $tree; extensionSha = $extension.sha; fullAppearance = [bool]$policy.fullAppearance; vulnerabilities = [bool]$policy.vulnerabilities }
$folder = Join-Path $env:RUNNER_TEMP ('ci-proof-' + [Guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($folder) | Out-Null
$expectedFile = Join-Path $folder 'expected.json'
$expected | ConvertTo-Json -Depth 5 | Set-Content $expectedFile -Encoding utf8
$reused = ''
if ($env:GITHUB_EVENT_NAME -eq 'push' -and $env:GITHUB_REF -eq 'refs/heads/master') {
  try {
    $runs = Read-Api "repos/$env:GITHUB_REPOSITORY/actions/workflows/build.yml/runs?status=success&per_page=20"
    foreach ($run in $runs.workflow_runs) {
      if ($run.id.ToString() -eq $env:GITHUB_RUN_ID -or $run.conclusion -ne 'success' -or $run.head_repository.full_name -ne $env:GITHUB_REPOSITORY) { continue }
      # A fork PR cannot supply a reusable proof, even when its tests are green.
      if ($run.event -eq 'pull_request' -and (-not @($run.pull_requests).Count -or @($run.pull_requests | Where-Object { -not $_.head.repo.id -or -not $_.base.repo.id -or $_.head.repo.id -ne $_.base.repo.id }).Count)) { continue }
      $artifacts = Read-Api "repos/$env:GITHUB_REPOSITORY/actions/runs/$($run.id)/artifacts"
      $proofArtifact = @($artifacts.artifacts | Where-Object { $_.name -eq 'ci-tested-tree' -and -not $_.expired })
      if ($proofArtifact.Count -ne 1) { continue }
      $destination = Join-Path $folder $run.id.ToString()
      & gh run download $run.id --repo $env:GITHUB_REPOSITORY --name ci-tested-tree --dir $destination 2>$null
      if ($LASTEXITCODE -ne 0) { continue }
      $proof = Join-Path $destination 'tested-tree.json'
      if (-not (Test-Path -LiteralPath $proof)) { continue }
      & node (Join-Path $PSScriptRoot 'ci-policy.mjs') matches $proof $expectedFile
      if ($LASTEXITCODE -eq 0) { $reused = $run.id.ToString(); break }
    }
  } catch { Write-Warning 'No usable prior proof was available. Tests will run.' }
}
@{
  tree = $tree
  extension_sha = $extension.sha
  reuse = $(if ($reused) { 'true' } else { 'false' })
  reused_run = $reused
  full_appearance = $policy.fullAppearance.ToString().ToLowerInvariant()
  vulnerabilities = $policy.vulnerabilities.ToString().ToLowerInvariant()
}.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" | Out-File $env:GITHUB_OUTPUT -Encoding utf8 -Append }
Write-Host $(if ($reused) { "Reusing passed tree $tree from run $reused, with extension $($extension.sha)." } else { "Testing tree $tree with extension $($extension.sha)." })

# A rejected candidate is a cache miss, not a failed planning step.
exit 0
