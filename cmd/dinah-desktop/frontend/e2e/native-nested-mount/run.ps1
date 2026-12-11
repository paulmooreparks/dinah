# Source-only native presentation regression. All builds and captured data stay in a fresh external directory.
[CmdletBinding()]
param(
  [Parameter(Mandatory)][string]$Out,
  [ValidateSet('Build','References','Compare','All')][string]$Stage = 'All',
  [string]$OriginalRevision = '67635a7e13c1fc082c18dff2884a2ee7cbd87712',
  [string]$CandidateRevision
)
$ErrorActionPreference = 'Stop'
$bundle = $PSScriptRoot
$repo = (& git -C $bundle rev-parse --show-toplevel).Trim()
if ($LASTEXITCODE -ne 0) { throw 'The regression needs a Studio checkout.' }
$repo = (Resolve-Path -LiteralPath $repo).Path
$root = [IO.Path]::GetFullPath($Out)
if ($root.Equals($repo, [StringComparison]::OrdinalIgnoreCase) -or $root.StartsWith($repo + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
  throw 'Choose an output directory outside the source checkout.'
}
if ($env:OS -ne 'Windows_NT') { throw 'Native WebView2 page-preview regression requires Windows.' }
function Run-Checked([string]$Program, [string[]]$Arguments) {
  & $Program @Arguments
  if ($LASTEXITCODE -ne 0) { throw "$Program failed with exit $LASTEXITCODE" }
}
function Copy-Overlay([string]$From, [string]$To) {
  $source = (Resolve-Path -LiteralPath $From).Path
  $target = (Resolve-Path -LiteralPath $To).Path
  foreach ($file in Get-ChildItem -LiteralPath $source -File -Recurse) {
    $relative = [IO.Path]::GetRelativePath($source, $file.FullName)
    # Go overlays remain inert in the checked-out repository.
    if ($relative.EndsWith('.go.fixture', [StringComparison]::OrdinalIgnoreCase)) { $relative = $relative.Substring(0, $relative.Length - '.fixture'.Length) }
    $dest = Join-Path $target $relative
    New-Item -ItemType Directory -Force (Split-Path -Parent $dest) | Out-Null
    if (Test-Path -LiteralPath $dest) { (Get-Item -LiteralPath $dest).IsReadOnly = $false }
    Copy-Item -LiteralPath $file.FullName -Destination $dest
  }
}
function Module-Directory([string]$Version) {
  $raw = & go mod download -json $Version
  if ($LASTEXITCODE -ne 0) { throw "Could not obtain pinned module $Version" }
  $receipt = $raw | ConvertFrom-Json
  if ($receipt.Error -or !$receipt.Dir) { throw "Pinned module unavailable: $Version" }
  return $receipt.Dir
}
function Prepare-Source([string]$Name, [string]$Revision, [string]$Wails, [string]$Edge) {
  $source = Join-Path $root "source-$Name"
  $archive = Join-Path $root "source-$Name.zip"
  Run-Checked git @('-C',$repo,'archive','--format=zip',"--output=$archive",$Revision)
  Expand-Archive -LiteralPath $archive -DestinationPath $source
  $destination = Join-Path $source 'wails-probe'
  Copy-Item -LiteralPath $Wails -Destination $destination -Recurse
  Copy-Item -LiteralPath $Edge -Destination (Join-Path $source 'edge-probe') -Recurse
  $frontend = Join-Path $destination 'internal/frontend/desktop/windows/frontend.go'
  (Get-Item -LiteralPath $frontend).IsReadOnly = $false
  Run-Checked git @('-C',$destination,'apply','--check',(Join-Path $bundle 'wails-preview.patch'))
  Run-Checked git @('-C',$destination,'apply',(Join-Path $bundle 'wails-preview.patch'))
  Copy-Overlay (Join-Path $bundle 'vendor-overlays') $source
  Run-Checked git @('-C',$source,'apply','--check',(Join-Path $bundle 'instrumentation.patch'))
  Run-Checked git @('-C',$source,'apply',(Join-Path $bundle 'instrumentation.patch'))
  Copy-Overlay (Join-Path $bundle 'repo-overlays') $source
  return $source
}
if ($Stage -in 'Build','All') {
  if (Test-Path -LiteralPath $root) { throw 'Build requires a fresh output directory.' }
  if (!$CandidateRevision) { $CandidateRevision = (& git -C $repo rev-parse HEAD).Trim() }
  $original = (& git -C $repo rev-parse "$OriginalRevision^{commit}").Trim()
  if ($LASTEXITCODE -ne 0) { throw 'Original revision is unavailable.' }
  $candidate = (& git -C $repo rev-parse "$CandidateRevision^{commit}").Trim()
  if ($LASTEXITCODE -ne 0) { throw 'Candidate revision is unavailable.' }
  New-Item -ItemType Directory $root, (Join-Path $root 'bin'), (Join-Path $root 'bin/peer-tool-tick') | Out-Null
  Push-Location $repo
  try {
    $wails = Module-Directory 'github.com/wailsapp/wails/v2@v2.13.0'
    $edge = Module-Directory 'github.com/wailsapp/go-webview2@v1.0.22'
  } finally { Pop-Location }
  foreach ($arm in @(@{Name='A';Revision=$original},@{Name='B';Revision=$candidate})) {
    # Prepare-Source emits only its source path on success.
    $source = Prepare-Source $arm.Name $arm.Revision $wails $edge
    Push-Location $source
    try {
      if ($arm.Name -eq 'A') {
        Run-Checked go @('build','-buildvcs=false','-o',(Join-Path $root 'bin/native-preview-seed.exe'),'./tools/native-preview-seed')
        Run-Checked go @('build','-buildvcs=false','-o',(Join-Path $root 'bin/dinah.exe'),'./cmd/dinah')
        $peerSource = Join-Path $root 'peer-source'
        New-Item -ItemType Directory $peerSource | Out-Null
        Copy-Item -LiteralPath (Join-Path $bundle 'peer/tool-tick/main.go.fixture') -Destination (Join-Path $peerSource 'main.go')
        Run-Checked go @('build','-buildvcs=false','-o',(Join-Path $root 'bin/peer-tool-tick/claude.exe'),(Join-Path $peerSource 'main.go'))
      }
      Run-Checked go @('build','-buildvcs=false','-tags','desktop,production','-ldflags','-H windowsgui -s -w','-o',(Join-Path $root "bin/dinah-desktop-presentation-nested-$($arm.Name).exe"),'./cmd/dinah-desktop')
    } finally { Pop-Location }
  }
  $hashes = Get-ChildItem -LiteralPath (Join-Path $root 'bin') -File -Recurse | ForEach-Object {
    $hash = Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256
    @{file=[IO.Path]::GetRelativePath($root,$_.FullName);sha256=$hash.Hash}
  }
  @{original=$original;candidate=$candidate;wails='v2.13.0';webview='v1.0.22';binaries=@($hashes)} | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $root 'build-receipt.json') -Encoding utf8
  Copy-Item -LiteralPath (Join-Path $bundle 'scripts/prepare-seed.cjs') -Destination $root
  Copy-Item -LiteralPath (Join-Path $bundle 'scripts/presentation-runner.cjs') -Destination $root
  $env:DINAH_NATIVE_FIXTURE_ROOT = $root
  $env:DINAH_NATIVE_FIXTURE_REPO = $repo
  Run-Checked node @((Join-Path $root 'prepare-seed.cjs'))
}
if ($Stage -in 'References','Compare','All') {
  if (!(Test-Path -LiteralPath (Join-Path $root 'build-receipt.json')) -or !(Test-Path -LiteralPath (Join-Path $root 'seed-layout.json'))) { throw 'Run Build first using this output directory.' }
  $env:DINAH_NATIVE_FIXTURE_ROOT = $root
  $env:DINAH_NATIVE_FIXTURE_REPO = $repo
  $runner = Join-Path $root 'presentation-runner.cjs'
  if ($Stage -in 'References','All') { Run-Checked node @($runner,'3-baseline-cold-nested-ref','3-baseline-cold-rail-ref') }
  if ($Stage -in 'Compare','All') { Run-Checked node @($runner,'38-baseline-cold-nested-A','38-baseline-cold-nested-B','38-baseline-cold-nested-A2') }
}
Write-Output "Native fixture artifacts: $root"
