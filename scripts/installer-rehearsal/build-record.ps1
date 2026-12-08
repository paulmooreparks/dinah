# Writes the build record of a package: the source commit, the pinned public
# extension commit, and the SHA-256 of the archive and of every file inside
# the package. A rehearsal receipt quotes this record, so a reader can tell
# exactly which source and which inputs produced the programs it exercised.
#
#   pwsh ./build-record.ps1 -PackageDir <folder of programs> -Out <new file> [-Archive <file>]
#
# The extension commit comes from EXTENSION_REF and the source commit from
# GITHUB_SHA. A missing value is written as "unknown" and the record says so,
# because a record that silently left it out would look complete.
[CmdletBinding()]
param(
  [Parameter(Mandatory)][string]$PackageDir,
  [Parameter(Mandatory)][string]$Out,
  [string]$Archive
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if (-not [System.IO.Path]::IsPathRooted($PackageDir) -or -not [System.IO.Path]::IsPathRooted($Out)) { throw 'Paths must be absolute.' }
if (Test-Path -LiteralPath $Out) { throw 'The record already exists and is never replaced.' }
if (-not (Test-Path -LiteralPath $PackageDir -PathType Container)) { throw 'The package folder does not exist.' }

$files = [ordered]@{}
foreach ($f in Get-ChildItem -LiteralPath $PackageDir -Recurse -File -Force | Sort-Object FullName) {
  $rel = $f.FullName.Substring($PackageDir.TrimEnd('\', '/').Length + 1).Replace('\', '/')
  $files[$rel] = (Get-FileHash -LiteralPath $f.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
}
$unknown = @()
$source = if ($env:GITHUB_SHA) { $env:GITHUB_SHA } else { $unknown += 'sourceCommit'; 'unknown' }
$extension = if ($env:EXTENSION_REF) { $env:EXTENSION_REF } else { $unknown += 'extensionCommit'; 'unknown' }
$archiveHash = $null
if ($Archive) {
  if (-not (Test-Path -LiteralPath $Archive -PathType Leaf)) { throw 'The archive does not exist.' }
  $archiveHash = (Get-FileHash -LiteralPath $Archive -Algorithm SHA256).Hash.ToLowerInvariant()
}
$record = [ordered]@{
  version          = 1
  sourceCommit     = $source
  extensionCommit  = $extension
  platform         = if ($IsWindows) { 'windows' } elseif ($IsMacOS) { 'macos' } else { 'linux' }
  runner           = $env:RUNNER_OS
  archiveSha256    = $archiveHash
  fileSha256       = $files
  unknownInputs    = $unknown
}
New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Out) | Out-Null
$record | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $Out -Encoding utf8
Write-Host "Build record written with $($files.Count) files."
