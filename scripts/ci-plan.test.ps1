# No GitHub call is made: this process supplies the metadata and artifact.
$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ('dinah-ci-plan-test-' + [Guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($root) | Out-Null
$head = (& git rev-parse HEAD).Trim()
$tree = (& git rev-parse 'HEAD^{tree}').Trim()
$env:GITHUB_EVENT_NAME = 'push'
$env:GITHUB_REF = 'refs/heads/master'
$env:GITHUB_REPOSITORY = 'owner/repo'
$env:GITHUB_RUN_ID = '999'
$env:RUNNER_TEMP = $root
$env:GITHUB_EVENT_PATH = Join-Path $root 'event.json'
@{before=$head;after=$head} | ConvertTo-Json | Set-Content $env:GITHUB_EVENT_PATH -Encoding utf8
function gh {
  $argv = @($args); $global:LASTEXITCODE = 0
  if ($argv[0] -eq 'api') {
    $endpoint = $argv[1]
    if ($endpoint -match '/commits/main$') { return @{sha=('a' * 40)} | ConvertTo-Json -Compress }
    if ($endpoint -match '/runs\?') {
      $source = if ($env:CI_PLAN_TEST_SCENARIO -eq 'fork') { 'other/repo' } else { 'owner/repo' }
      return @{workflow_runs=@(@{id=123;conclusion='success';event='pull_request';head_repository=@{full_name=$source};pull_requests=@(@{head=@{repo=@{id=$(if($env:CI_PLAN_TEST_SCENARIO -eq 'fork-pr'){2}else{1})}};base=@{repo=@{id=1}}})})} | ConvertTo-Json -Depth 8 -Compress
    }
    if ($endpoint -match '/artifacts$') { return @{artifacts=@(@{name='ci-tested-tree';expired=($env:CI_PLAN_TEST_SCENARIO -eq 'expired')})} | ConvertTo-Json -Compress }
    throw "Unexpected fake API endpoint $endpoint"
  }
  if ($argv[0] -eq 'run' -and $argv[1] -eq 'download') {
    $destination = $argv[[Array]::IndexOf($argv,'--dir') + 1]
    [IO.Directory]::CreateDirectory($destination) | Out-Null
    $value = @{policy=1;repository='owner/repo';tree=$(if($env:CI_PLAN_TEST_SCENARIO -eq 'wrong-tree'){'b' * 40}else{$tree});extensionSha=$(if($env:CI_PLAN_TEST_SCENARIO -eq 'wrong-extension'){'c' * 40}else{'a' * 40});fullAppearance=$true;vulnerabilities=$true;checks=@{go=$(if($env:CI_PLAN_TEST_SCENARIO -eq 'skipped-test'){'skipped'}else{'success'});browser='success';guards='success';linuxGuards='success';coldStart='success'}}
    $value | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $destination 'tested-tree.json') -Encoding utf8
    return
  }
  throw 'Unexpected fake gh command'
}
try {
  foreach ($scenario in @('same-tree','wrong-tree','fork','fork-pr','expired','wrong-extension','skipped-test')) {
    $env:CI_PLAN_TEST_SCENARIO = $scenario
    $env:GITHUB_OUTPUT = Join-Path $root ($scenario + '.txt')
    & (Join-Path $PSScriptRoot 'ci-plan.ps1')
    if ($LASTEXITCODE -ne 0) { throw 'A completed plan must return zero, including a proof miss.' }
    $output = Get-Content $env:GITHUB_OUTPUT -Raw
    if ($output -notmatch '(?m)^vulnerabilities=true\s*$') { throw 'Every master run must scan, including reused trees.' }
    $want = if ($scenario -eq 'same-tree') {'true'} else {'false'}
    if ($output -notmatch "(?m)^reuse=$want\s*$") { throw "Unexpected reuse result for $scenario : $output" }
  }
  $env:GITHUB_REF = 'refs/heads/gate/test'
  $env:GITHUB_OUTPUT = Join-Path $root 'gate.txt'
  & (Join-Path $PSScriptRoot 'ci-plan.ps1')
  $output = Get-Content $env:GITHUB_OUTPUT -Raw
  if ($output -notmatch '(?m)^vulnerabilities=false\s*$' -or $output -notmatch '(?m)^reuse=false\s*$') { throw 'An unchanged gate branch must not force scans or reuse master proofs.' }
  'PASS same-tree reuse, different-tree fallback and foreign-repository rejection with no hosted run'
} finally {
  $absolute = [IO.Path]::GetFullPath($root)
  if (-not $absolute.StartsWith([IO.Path]::GetFullPath([IO.Path]::GetTempPath()), [StringComparison]::OrdinalIgnoreCase)) { throw 'Unexpected fixture path' }
  [IO.Directory]::Delete($absolute, $true)
}
