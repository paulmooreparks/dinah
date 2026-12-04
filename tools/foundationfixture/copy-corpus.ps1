param(
  [Parameter(Mandatory = $true)][string]$SourceRoot,
  [Parameter(Mandatory = $true)][string]$Manifest,
  [Parameter(Mandatory = $true)][string]$Destination
)
$ErrorActionPreference = 'Stop'

function Assert-RegularPath([string]$Root, [string]$Path, [bool]$Directory) {
  $rootPath = [IO.Path]::GetFullPath($Root).TrimEnd([IO.Path]::DirectorySeparatorChar)
  $fullPath = [IO.Path]::GetFullPath($Path)
  $prefix = $rootPath + [IO.Path]::DirectorySeparatorChar
  if (-not $fullPath.Equals($rootPath, [StringComparison]::OrdinalIgnoreCase) -and -not $fullPath.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) { throw 'A source path escapes the approved export root.' }
  $item = Get-Item -LiteralPath $fullPath -Force
  if ($item.PSIsContainer -ne $Directory) { throw 'A source has the wrong filesystem kind.' }
  $ancestor = $item
  while ($null -ne $ancestor) {
    if (($ancestor.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) { throw 'Reparse points are not allowed in corpus paths.' }
    $ancestor = if ($ancestor.PSIsContainer) { $ancestor.Parent } else { $ancestor.Directory }
  }
  return $fullPath
}

function Copy-Verified([string]$From, [string]$To) {
  $inputFile = [IO.File]::Open($From, [IO.FileMode]::Open, [IO.FileAccess]::Read, [IO.FileShare]::Read)
  try {
    $sourceHash = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($inputFile)).ToLowerInvariant()
    $inputFile.Position = 0
    $outputFile = [IO.File]::Open($To, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write, [IO.FileShare]::None)
    try { $inputFile.CopyTo($outputFile, 65536); $outputFile.Flush($true) } finally { $outputFile.Dispose() }
    $targetHash = (Get-FileHash -LiteralPath $To -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($sourceHash -ne $targetHash) { throw 'A copied export failed SHA-256 verification.' }
    return [pscustomobject]@{ bytes = $inputFile.Length; sha256 = $sourceHash }
  } finally { $inputFile.Dispose() }
}

$sourcePath = Assert-RegularPath $SourceRoot $SourceRoot $true
$manifestPath = Assert-RegularPath $sourcePath $Manifest $false
$destinationPath = [IO.Path]::GetFullPath($Destination)
if ($destinationPath.Equals($sourcePath, [StringComparison]::OrdinalIgnoreCase) -or $destinationPath.StartsWith($sourcePath + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) { throw 'The copy destination must be separate from source exports.' }
[IO.Directory]::CreateDirectory($destinationPath) | Out-Null
$destinationPath = Assert-RegularPath $destinationPath $destinationPath $true
if (@(Get-ChildItem -LiteralPath $destinationPath -Force).Count -ne 0) { throw 'The owned copy destination must be empty; existing evidence is never replaced.' }

$manifestReceipt = Copy-Verified $manifestPath (Join-Path $destinationPath 'manifest.json')
$sourceManifest = Get-Content -LiteralPath (Join-Path $destinationPath 'manifest.json') -Raw | ConvertFrom-Json
if ($null -eq $sourceManifest.chats -or @($sourceManifest.chats).Count -eq 0) { throw 'The manifest has no primary exports.' }
$seen = [Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase)
$records = [Collections.Generic.List[object]]::new()
$ordinal = 0
foreach ($entry in $sourceManifest.chats) {
  $ordinal++
  if ($entry.file -isnot [string] -or [string]::IsNullOrWhiteSpace($entry.file)) { throw 'A primary manifest entry has no file.' }
  $candidate = if ([IO.Path]::IsPathRooted($entry.file)) { $entry.file } else { Join-Path $sourcePath $entry.file }
  $primary = Assert-RegularPath $sourcePath $candidate $false
  if (-not [IO.Path]::GetExtension($primary).Equals('.md', [StringComparison]::OrdinalIgnoreCase)) { throw 'A primary export must be Markdown.' }
  if (-not $seen.Add($primary)) { throw 'The primary manifest repeats an export.' }
  $name = 'primary-{0:D4}.md' -f $ordinal
  $receipt = Copy-Verified $primary (Join-Path $destinationPath $name)
  if ($null -ne $entry.bytes -and [long]$entry.bytes -ne $receipt.bytes) { throw 'The current export size differs from its manifest entry.' }
  $records.Add([pscustomobject]@{ ordinal = $ordinal; source = $primary; file = $name; bytes = $receipt.bytes; sha256 = $receipt.sha256 })
}
$total = ($records | Measure-Object -Property bytes -Sum).Sum
$largest = ($records | Measure-Object -Property bytes -Maximum).Maximum
$inventory = [pscustomobject]@{
  version = 1; sourceManifestSHA256 = $manifestReceipt.sha256
  primaryCount = $records.Count; primaryBytes = [long]$total; largestBytes = [long]$largest
  skippedCount = @($sourceManifest.skipped).Count; files = $records
}
$inventory | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath (Join-Path $destinationPath 'copy-inventory.json') -Encoding utf8NoBOM
[pscustomobject]@{ primaryCount = $records.Count; primaryBytes = [long]$total; largestBytes = [long]$largest; skippedCount = @($sourceManifest.skipped).Count } | ConvertTo-Json -Compress
