<#
.SYNOPSIS
Plain offline reset and rollback for a Dinah fresh-profile storage foundation.

.DESCRIPTION
Implements the stage-4 offline reset and rollback procedure in
docs/design/fresh-storage-foundation.md without journals, profile-use locks,
migrations or generic settings discovery.

Reset refuses if any Dinah or shared-profile process is running (or if process
inspection fails), renames the existing profile to an unused dated same-volume
backup, creates a fresh profile directory, copies only the explicit allowlist,
validates seeded files and writes foundation-format.json last.

Rollback uses the same process refusal, renames the fresh profile to a
preserved dated same-volume folder and renames the backup back into place.
Nothing is merged or deleted.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('Reset', 'Rollback')]
    [string]$Action,

    [Parameter(Mandatory = $true)]
    [string]$ProfilePath,

    [string]$BackupPath,

    [string]$PreservedFreshPath,

    [int]$MarkerVersion = 5,

    [string[]]$WatchedProcessNames = @(
        'dinah',
        'dinah-desktop',
        'dinah-mcp-relay',
        'yavc-editor',
        'yavc-docs',
        'yavc-slides',
        'yavc-diagrams'
    ),

    [scriptblock]$ProcessQueryScript
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$Utf8NoBom = [System.Text.UTF8Encoding]::new($false)

$AllowedSettingsKeys = @(
    'approvals',
    'assistantTasks',
    'assistantTasksSet',
    'backgroundChatLimit',
    'claudeAdapter',
    'codexAppletApprovals',
    'codexApprovals',
    'codexArchiveClosed',
    'defaultProvider',
    'defaults',
    'documentViews',
    'fileLimits',
    'homeName',
    'hostNotificationsOff',
    'logLevel',
    'newWindowMode',
    'ollamaApprovals',
    'ollamaContextCap',
    'ollamaFileFolders',
    'ollamaFileScope',
    'ollamaRounds',
    'optionSubstitutions',
    'pinned',
    'promptSendKey',
    'providerDefaults',
    'providerDiscovery',
    'providerExecutables',
    'providerPinned',
    'setupShown',
    'showThinking',
    'templates',
    'terminalProfiles',
    'terminalShell',
    'usagePage',
    'windowModes',
    'workspace',
    'workspaceId'
)

$AllowedUIStateKeys = @('pudl-theme')
$ClaudeAdapterPackage = '@agentclientprotocol/claude-agent-acp'
$ClaudeAdapterVersion = '0.101.0'

function Fail([string]$Message) {
    throw [System.InvalidOperationException]::new($Message)
}

function Normalize-LiteralPath([string]$RawPath, [string]$Label) {
    if ([string]::IsNullOrWhiteSpace($RawPath)) {
        Fail "$Label must not be empty."
    }
    if ($RawPath -match '[\*\?\[\]]') {
        Fail "$Label must be a literal path without wildcard characters."
    }
    if ($RawPath.StartsWith('\\') -or $RawPath.StartsWith('//')) {
        Fail "$Label must be a local drive path, not a UNC or device path."
    }
    if (-not [System.IO.Path]::IsPathFullyQualified($RawPath) -or $RawPath -notmatch '^[A-Za-z]:[\\/]') {
        Fail "$Label must be a fully qualified local drive path (drive-relative and root-relative paths are refused)."
    }
    $full = [System.IO.Path]::GetFullPath($RawPath)
    $root = [System.IO.Path]::GetPathRoot($full)
    if ([string]::IsNullOrWhiteSpace($root) -or $root.StartsWith('\\')) {
        Fail "$Label must be on a local volume."
    }
    $trimmed = $full.TrimEnd('\', '/')
    if ($trimmed.Length -le $root.TrimEnd('\', '/').Length) {
        Fail "$Label must not be a volume root."
    }
    return $trimmed
}

function Assert-NoReparsePoint([string]$Path, [string]$Label) {
    $current = $Path
    $root = ([System.IO.Path]::GetPathRoot($Path)).TrimEnd('\', '/')
    while (-not [string]::IsNullOrEmpty($current)) {
        if ([System.IO.File]::Exists($current) -or [System.IO.Directory]::Exists($current)) {
            $attrs = [System.IO.File]::GetAttributes($current)
            if (($attrs -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
                Fail "$Label contains an unsupported reparse point at $current."
            }
        }
        if ($current.Equals($root, [System.StringComparison]::OrdinalIgnoreCase)) {
            break
        }
        $parent = [System.IO.Path]::GetDirectoryName($current)
        if ([string]::IsNullOrEmpty($parent) -or $parent.Equals($current, [System.StringComparison]::OrdinalIgnoreCase)) {
            break
        }
        $current = $parent
    }
}

function Assert-SameVolume([string]$PathA, [string]$PathB, [string]$LabelA, [string]$LabelB) {
    $rootA = [System.IO.Path]::GetPathRoot($PathA)
    $rootB = [System.IO.Path]::GetPathRoot($PathB)
    if (-not $rootA.Equals($rootB, [System.StringComparison]::OrdinalIgnoreCase)) {
        Fail "$LabelA ($rootA) and $LabelB ($rootB) must be on the same volume."
    }
}

function Test-IsDescendantOrSame([string]$Parent, [string]$Child) {
    if ($Child.Equals($Parent, [System.StringComparison]::OrdinalIgnoreCase)) {
        return $true
    }
    $prefix = $Parent.TrimEnd('\', '/') + [System.IO.Path]::DirectorySeparatorChar
    return $Child.StartsWith($prefix, [System.StringComparison]::OrdinalIgnoreCase)
}

function Assert-NoRunningProcesses([string[]]$Names, [string]$TargetProfile, [scriptblock]$Query) {
    if ($null -eq $Names -or $Names.Count -eq 0) {
        Fail 'WatchedProcessNames must contain at least one process name.'
    }
    $normalizedNames = @{}
    foreach ($n in $Names) {
        if ([string]::IsNullOrWhiteSpace($n)) { continue }
        $clean = $n.Trim().ToLowerInvariant()
        if ($clean.EndsWith('.exe')) { $clean = $clean.Substring(0, $clean.Length - 4) }
        $normalizedNames[$clean] = $true
    }
    if ($normalizedNames.Count -eq 0) {
        Fail 'WatchedProcessNames must contain at least one non-empty process name.'
    }

    try {
        if ($null -ne $Query) {
            $processes = @(& $Query)
        } else {
            $processes = @(Get-CimInstance -ClassName Win32_Process -ErrorAction Stop)
        }
    } catch {
        Fail ("Process inspection failed; refusing to modify profile: " + $_.Exception.Message)
    }

    if ($null -eq $processes -or $processes.Count -eq 0) {
        Fail 'Process inspection returned no processes; refusing to modify profile.'
    }

    $matches = [System.Collections.Generic.List[string]]::new()
    foreach ($proc in $processes) {
        $procName = [string]$proc.Name
        if ([string]::IsNullOrWhiteSpace($procName)) { continue }
        $baseName = $procName.Trim().ToLowerInvariant()
        if ($baseName.EndsWith('.exe')) { $baseName = $baseName.Substring(0, $baseName.Length - 4) }
        $cmdLine = [string]$proc.CommandLine
        $procId = $proc.ProcessId

        if ($normalizedNames.ContainsKey($baseName)) {
            $matches.Add("$procName (PID $procId)")
            continue
        }
        if ($procId -ne $PID -and -not [string]::IsNullOrWhiteSpace($cmdLine)) {
            if ($cmdLine.IndexOf($TargetProfile, [System.StringComparison]::OrdinalIgnoreCase) -ge 0) {
                $matches.Add("$procName (PID $procId, references profile)")
            }
        }
    }

    if ($matches.Count -gt 0) {
        Fail ("Refusing $Action because shared-profile processes are running (close them first; no process was stopped): " + ($matches -join ', '))
    }
}

function Copy-FileStrict([string]$SourceFile, [string]$DestFile) {
    Assert-NoReparsePoint $SourceFile 'Source file'
    if (-not [System.IO.File]::Exists($SourceFile)) {
        Fail "Expected regular source file does not exist: $SourceFile"
    }
    $attrs = [System.IO.File]::GetAttributes($SourceFile)
    if (($attrs -band [System.IO.FileAttributes]::Directory) -ne 0) {
        Fail "Expected regular file but found directory: $SourceFile"
    }
    $destDir = [System.IO.Path]::GetDirectoryName($DestFile)
    if (-not [System.IO.Directory]::Exists($destDir)) {
        [System.IO.Directory]::CreateDirectory($destDir) | Out-Null
    }
    Assert-NoReparsePoint $destDir 'Destination directory'
    [System.IO.File]::Copy($SourceFile, $DestFile, $false)
    $srcLen = ([System.IO.FileInfo]::new($SourceFile)).Length
    $dstLen = ([System.IO.FileInfo]::new($DestFile)).Length
    if ($srcLen -ne $dstLen) {
        Fail "Copied file length mismatch for $DestFile."
    }
}

function Copy-TreeStrict([string]$SourceDir, [string]$DestDir) {
    Assert-NoReparsePoint $SourceDir 'Source directory'
    if (-not [System.IO.Directory]::Exists($SourceDir)) {
        Fail "Expected source directory does not exist: $SourceDir"
    }
    [System.IO.Directory]::CreateDirectory($DestDir) | Out-Null
    Assert-NoReparsePoint $DestDir 'Destination directory'

    foreach ($entry in [System.IO.Directory]::EnumerateFileSystemEntries($SourceDir)) {
        $attrs = [System.IO.File]::GetAttributes($entry)
        if (($attrs -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
            Fail "Refusing to copy reparse point inside allowlisted tree: $entry"
        }
        $name = [System.IO.Path]::GetFileName($entry)
        $target = [System.IO.Path]::Combine($DestDir, $name)
        if (($attrs -band [System.IO.FileAttributes]::Directory) -ne 0) {
            Copy-TreeStrict $entry $target
        } else {
            Copy-FileStrict $entry $target
        }
    }
}

function Copy-ProgramFile([string]$SourceFile, [string]$DestFile, [string]$ExpectedHash = '') {
    Assert-NoReparsePoint $SourceFile 'Program source'
    $before = (Get-FileHash -LiteralPath $SourceFile -Algorithm SHA256).Hash
    if ($ExpectedHash -ne '' -and $before -ne $ExpectedHash) {
        Fail 'Program source differs from its declared SHA-256.'
    }
    Copy-FileStrict $SourceFile $DestFile
    $copied = (Get-FileHash -LiteralPath $DestFile -Algorithm SHA256).Hash
    $after = (Get-FileHash -LiteralPath $SourceFile -Algorithm SHA256).Hash
    if ($copied -ne $before -or $after -ne $before) {
        Fail 'Program copy SHA-256 verification failed or its source changed.'
    }
}

function Copy-ProgramTree([string]$SourceDir, [string]$DestDir) {
    Assert-NoReparsePoint $SourceDir 'Program directory'
    if (-not [System.IO.Directory]::Exists($SourceDir)) { Fail 'Program directory is missing.' }
    [System.IO.Directory]::CreateDirectory($DestDir) | Out-Null
    Assert-NoReparsePoint $DestDir 'Program destination'
    foreach ($entry in [System.IO.Directory]::EnumerateFileSystemEntries($SourceDir)) {
        $attrs = [System.IO.File]::GetAttributes($entry)
        if (($attrs -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) { Fail 'Program package contains a reparse point.' }
        $target = [System.IO.Path]::Combine($DestDir, [System.IO.Path]::GetFileName($entry))
        if (($attrs -band [System.IO.FileAttributes]::Directory) -ne 0) { Copy-ProgramTree $entry $target }
        else { Copy-ProgramFile $entry $target }
    }
}

function Join-ProgramPath([string]$Root, [string]$Relative) {
    if ([string]::IsNullOrWhiteSpace($Relative) -or $Relative -match '[\\:\x00-\x1f\x7f<>"|?*]' -or $Relative.StartsWith('/')) {
        Fail 'Program inventory contains an unsafe relative path.'
    }
    foreach ($part in $Relative.Split('/')) {
        if ($part -eq '' -or $part -eq '.' -or $part -eq '..' -or $part.TrimEnd(' ', '.') -ne $part -or $part -match '^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(?:\.|$)') {
            Fail 'Program inventory contains an unsafe path segment.'
        }
    }
    $full = [System.IO.Path]::GetFullPath([System.IO.Path]::Combine($Root, $Relative))
    if (-not (Test-IsDescendantOrSame $Root $full) -or $full -eq $Root) { Fail 'Program inventory escapes its package.' }
    return $full
}

function Test-ProgramMetadataEqual($Left, $Right) {
    if ($null -eq $Left -or $null -eq $Right) { return ($null -eq $Left -and $null -eq $Right) }
    if ($Left -is [hashtable] -and $Right -is [hashtable]) {
        if ($Left.Count -ne $Right.Count) { return $false }
        foreach ($key in $Left.Keys) {
            if (-not $Right.ContainsKey($key) -or -not (Test-ProgramMetadataEqual $Left[$key] $Right[$key])) { return $false }
        }
        return $true
    }
    if ($Left -is [array] -and $Right -is [array]) {
        if ($Left.Count -ne $Right.Count) { return $false }
        for ($i = 0; $i -lt $Left.Count; $i++) { if (-not (Test-ProgramMetadataEqual $Left[$i] $Right[$i])) { return $false } }
        return $true
    }
    return ($Left.GetType() -eq $Right.GetType() -and $Left -ceq $Right)
}

function Assert-ProgramKeys([hashtable]$Object, [string[]]$Allowed) {
    foreach ($key in $Object.Keys) { if ($key -cnotin $Allowed) { Fail 'Program metadata contains a field outside its supported allowlist.' } }
}

function Seed-ClaudeProgram([string]$BackupRoot, [string]$FreshRoot) {
    $parent = [System.IO.Path]::Combine($BackupRoot, 'claude-agent-acp')
    Assert-NoReparsePoint $parent 'Claude program parent'
    if (-not [System.IO.Directory]::Exists($parent)) {
        if ([System.IO.File]::Exists($parent)) { Fail 'Claude program parent is not a directory.' }
        return
    }
    $source = [System.IO.Path]::Combine($parent, $ClaudeAdapterVersion)
    $target = [System.IO.Path]::Combine($FreshRoot, 'claude-agent-acp', $ClaudeAdapterVersion)
    Assert-NoReparsePoint $source 'Pinned Claude package'
    if (-not [System.IO.Directory]::Exists($source)) { Fail 'The pinned Claude program package is missing; reset will not download or substitute a release.' }
    $package = Read-JsonObject ([System.IO.Path]::Combine($source, 'package.json')) 'Claude root package metadata'
    $lock = Read-JsonObject ([System.IO.Path]::Combine($source, 'package-lock.json')) 'Claude package lock metadata'
    Assert-ProgramKeys $package @('dependencies')
    Assert-ProgramKeys $lock @('name', 'version', 'lockfileVersion', 'requires', 'packages')
    $adapterPath = Join-ProgramPath $source ('node_modules/' + $ClaudeAdapterPackage)
    $adapter = Read-JsonObject ([System.IO.Path]::Combine($adapterPath, 'package.json')) 'Claude adapter metadata'
    if (-not ($package['dependencies'] -is [hashtable]) -or $package['dependencies'][$ClaudeAdapterPackage] -cne $ClaudeAdapterVersion -or
        $package.Keys.Count -ne 1 -or $package['dependencies'].Count -ne 1 -or
        $adapter['name'] -cne $ClaudeAdapterPackage -or $adapter['version'] -cne $ClaudeAdapterVersion -or
        -not ($adapter['bin'] -is [hashtable]) -or $adapter['bin']['claude-agent-acp'] -cne 'dist/index.js') {
        Fail 'Claude package identity, pinned version or entry metadata does not match this build.'
    }
    if ($lock['lockfileVersion'] -ne 3 -or -not ($lock['packages'] -is [hashtable]) -or
        -not ($lock['packages'][''] -is [hashtable]) -or -not ($lock['packages']['']['dependencies'] -is [hashtable]) -or
        $lock['packages']['']['dependencies'][$ClaudeAdapterPackage] -cne $ClaudeAdapterVersion -or
        -not ($lock['packages']['node_modules/' + $ClaudeAdapterPackage] -is [hashtable]) -or
        $lock['packages']['node_modules/' + $ClaudeAdapterPackage]['version'] -cne $ClaudeAdapterVersion) {
        Fail 'Claude package lock does not identify the pinned program package.'
    }
    Assert-ProgramKeys $lock['packages'][''] @('name', 'version', 'dependencies', 'devDependencies', 'optionalDependencies', 'license', 'engines')
    $entry = Join-ProgramPath $adapterPath 'dist/index.js'
    Assert-NoReparsePoint $entry 'Claude adapter entry'
    if (-not [System.IO.File]::Exists($entry)) { Fail 'Claude adapter entry is missing.' }
    # Copy installed package payloads named by the lock. Preserve their declared
    # command shims too, without selecting arbitrary files from .bin. Nested
    # dependency packages are handled by their own entries.
    $commandFiles = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
    foreach ($relative in $lock['packages'].Keys) {
        if ($relative -eq '') { continue }
        if (-not $relative.StartsWith('node_modules/', [System.StringComparison]::Ordinal)) { Fail 'Claude lock contains a package outside node_modules.' }
        $packageSource = Join-ProgramPath $source $relative
        $packageTarget = Join-ProgramPath $target $relative
        Assert-NoReparsePoint $packageSource 'Claude dependency package'
        $locked = $lock['packages'][$relative]
        if (-not ($locked -is [hashtable]) -or -not ($locked['version'] -is [string]) -or $locked['link']) {
            Fail 'Claude dependency metadata differs from the package lock.'
        }
        if ($locked.ContainsKey('optional') -and -not ($locked['optional'] -is [bool])) { Fail 'Claude optional-package metadata must be a boolean.' }
        Assert-ProgramKeys $locked @('name', 'version', 'resolved', 'integrity', 'license', 'dependencies', 'devDependencies', 'optionalDependencies', 'peerDependencies', 'peerDependenciesMeta', 'engines', 'bin', 'cpu', 'os', 'funding', 'optional', 'peer', 'dev', 'devOptional', 'hasInstallScript', 'hasShrinkwrap', 'inBundle', 'link')
        if ($locked['resolved']) {
            $uri = $null
            if (-not [System.Uri]::TryCreate([string]$locked['resolved'], [System.UriKind]::Absolute, [ref]$uri) -or $uri.Scheme -cne 'https' -or $uri.UserInfo -ne '' -or $uri.Query -ne '') {
                Fail 'Claude package lock contains an unsupported or credential-bearing package URL.'
            }
        }
        if (-not [System.IO.Directory]::Exists($packageSource)) {
            if ($locked['optional'] -eq $true) { continue }
            Fail 'A required Claude dependency package is missing.'
        }
        $installed = Read-JsonObject ([System.IO.Path]::Combine($packageSource, 'package.json')) 'Claude dependency metadata'
        if ($installed['version'] -cne $locked['version']) { Fail 'Claude dependency version differs from the package lock.' }
        if ($locked['bin']) {
            if (-not ($locked['bin'] -is [hashtable])) { Fail 'Claude command metadata must be a map.' }
            $modulePrefix = $relative.Substring(0, $relative.LastIndexOf('node_modules/', [System.StringComparison]::Ordinal) + 'node_modules'.Length)
            foreach ($command in $locked['bin'].Keys) {
                if ($command.Contains('/')) { Fail 'Claude command name must be one path segment.' }
                $programEntry = Join-ProgramPath $packageSource ([string]$locked['bin'][$command])
                Assert-NoReparsePoint $programEntry 'Claude dependency command'
                if (-not [System.IO.File]::Exists($programEntry)) { Fail 'Claude dependency command entry is missing.' }
                foreach ($suffix in @('', '.cmd', '.ps1')) { $null = $commandFiles.Add($modulePrefix + '/.bin/' + $command + $suffix) }
            }
        }
        [System.IO.Directory]::CreateDirectory($packageTarget) | Out-Null
        foreach ($payload in [System.IO.Directory]::EnumerateFileSystemEntries($packageSource)) {
            $name = [System.IO.Path]::GetFileName($payload)
            if ($name -eq 'node_modules') { continue }
            $destination = [System.IO.Path]::Combine($packageTarget, $name)
            if (([System.IO.File]::GetAttributes($payload) -band [System.IO.FileAttributes]::Directory) -ne 0) { Copy-ProgramTree $payload $destination }
            else { Copy-ProgramFile $payload $destination }
        }
    }
    foreach ($relative in $commandFiles) {
        $shim = Join-ProgramPath $source $relative
        Assert-NoReparsePoint $shim 'Claude command shim'
        if ([System.IO.File]::Exists($shim)) { Copy-ProgramFile $shim (Join-ProgramPath $target $relative) }
    }
    Copy-ProgramFile ([System.IO.Path]::Combine($source, 'package.json')) ([System.IO.Path]::Combine($target, 'package.json'))
    Copy-ProgramFile ([System.IO.Path]::Combine($source, 'package-lock.json')) ([System.IO.Path]::Combine($target, 'package-lock.json'))
}

function Write-Utf8File([string]$Path, [string]$Content) {
    $parent = [System.IO.Path]::GetDirectoryName($Path)
    if (-not [System.IO.Directory]::Exists($parent)) {
        [System.IO.Directory]::CreateDirectory($parent) | Out-Null
    }
    [System.IO.File]::WriteAllText($Path, $Content, $Utf8NoBom)
}

function Read-JsonObject([string]$Path, [string]$Label) {
    Assert-NoReparsePoint $Path $Label
    $raw = [System.IO.File]::ReadAllText($Path, $Utf8NoBom)
    try {
        $parsed = ConvertFrom-Json -InputObject $raw -AsHashtable -Depth 64
    } catch {
        Fail ("$Label is not valid JSON: " + $_.Exception.Message)
    }
    if (-not ($parsed -is [hashtable])) {
        Fail "$Label must contain a JSON object."
    }
    return $parsed
}

function Rewrite-ManagedPath([string]$Candidate, [string]$OldRoot, [string]$BackupRoot, [string]$NewRoot) {
    if ([string]::IsNullOrWhiteSpace($Candidate)) { return $Candidate }
    $normalizedCandidate = $Candidate.Replace('/', '\')
    foreach ($prefixBase in @($OldRoot, $BackupRoot)) {
        $managedBase = ([System.IO.Path]::Combine($prefixBase, 'workspaces') + '\').Replace('/', '\')
        if ($normalizedCandidate.StartsWith($managedBase, [System.StringComparison]::OrdinalIgnoreCase)) {
            $rest = $normalizedCandidate.Substring($managedBase.Length)
            return [System.IO.Path]::Combine($NewRoot, 'workspaces', $rest)
        }
    }
    return $Candidate
}

function Seed-Workspaces([string]$BackupRoot, [string]$OldRoot, [string]$FreshRoot) {
    $srcRegistry = [System.IO.Path]::Combine($BackupRoot, 'workspaces.json')
    if (-not [System.IO.File]::Exists($srcRegistry)) {
        return $false
    }
    $doc = Read-JsonObject $srcRegistry 'workspaces.json'
    if (-not $doc.ContainsKey('workspaces')) {
        Fail 'workspaces.json is missing the workspaces array.'
    }
    $rawList = @($doc['workspaces'])
    $cleanList = [System.Collections.Generic.List[hashtable]]::new()
    $managedCopied = 0

    foreach ($item in $rawList) {
        if (-not ($item -is [hashtable])) {
            Fail 'workspaces.json contains a non-object workspace entry.'
        }
        $ws = [ordered]@{}
        foreach ($field in @('id', 'mountAlias', 'name', 'primarySourceId', 'executionPath', 'plannedFolders', 'createdBy', 'template')) {
            if ($item.ContainsKey($field) -and $null -ne $item[$field]) {
                if ($field -eq 'executionPath' -and $item[$field] -is [string]) {
                    $ws[$field] = Rewrite-ManagedPath $item[$field] $OldRoot $BackupRoot $FreshRoot
                } else {
                    $ws[$field] = $item[$field]
                }
            }
        }
        $sources = [System.Collections.Generic.List[object]]::new()
        if ($item.ContainsKey('sources') -and $null -ne $item['sources']) {
            foreach ($src in @($item['sources'])) {
                if ($src -is [hashtable]) {
                    $copiedSrc = [ordered]@{}
                    foreach ($k in $src.Keys) {
                        if ($k -eq 'path' -and $src[$k] -is [string]) {
                            $copiedSrc[$k] = Rewrite-ManagedPath $src[$k] $OldRoot $BackupRoot $FreshRoot
                        } else {
                            $copiedSrc[$k] = $src[$k]
                        }
                    }
                    $sources.Add($copiedSrc)
                }
            }
        }
        $ws['sources'] = @($sources)

        if ($item.ContainsKey('pins') -and $null -ne $item['pins']) {
            $keptPins = [System.Collections.Generic.List[object]]::new()
            foreach ($pin in @($item['pins'])) {
                if (-not ($pin -is [hashtable])) { continue }
                $kind = [string]$pin['kind']
                $hasSession = $pin.ContainsKey('session') -and -not [string]::IsNullOrWhiteSpace([string]$pin['session'])
                $hasTeam = $pin.ContainsKey('team') -and -not [string]::IsNullOrWhiteSpace([string]$pin['team'])
                if ($kind -eq 'chat' -or $kind -eq 'team' -or $hasSession -or $hasTeam) {
                    continue
                }
                $keptPins.Add($pin)
            }
            if ($keptPins.Count -gt 0) {
                $ws['pins'] = @($keptPins)
            }
        }

        $wsId = [string]$ws['id']
        if (-not [string]::IsNullOrWhiteSpace($wsId) -and $wsId -match '^[A-Za-z0-9_-]{1,128}$') {
            $managedFilesSrc = [System.IO.Path]::Combine($BackupRoot, 'workspaces', $wsId, 'files')
            if ([System.IO.Directory]::Exists($managedFilesSrc)) {
                $managedFilesDst = [System.IO.Path]::Combine($FreshRoot, 'workspaces', $wsId, 'files')
                Copy-TreeStrict $managedFilesSrc $managedFilesDst
                $managedCopied++
            }
        }

        $cleanList.Add($ws)
    }

    $outDoc = [ordered]@{ workspaces = @($cleanList) }
    $json = (ConvertTo-Json -InputObject $outDoc -Depth 64) + "`n"
    Write-Utf8File ([System.IO.Path]::Combine($FreshRoot, 'workspaces.json')) $json
    return $true
}

function Seed-Appearance([string]$BackupRoot, [string]$FreshRoot) {
    $srcAppearance = [System.IO.Path]::Combine($BackupRoot, 'appearance.json')
    if ([System.IO.File]::Exists($srcAppearance)) {
        $doc = Read-JsonObject $srcAppearance 'appearance.json'
        if (-not $doc.ContainsKey('version') -or [int]$doc['version'] -ne 1) {
            Fail 'appearance.json has an unsupported version.'
        }
        Copy-FileStrict $srcAppearance ([System.IO.Path]::Combine($FreshRoot, 'appearance.json'))
    }

    $srcUIState = [System.IO.Path]::Combine($BackupRoot, 'ui-state.json')
    if ([System.IO.File]::Exists($srcUIState)) {
        $uiDoc = Read-JsonObject $srcUIState 'ui-state.json'
        if (-not $uiDoc.ContainsKey('version') -or [int]$uiDoc['version'] -ne 1 -or -not ($uiDoc['values'] -is [hashtable])) {
            Fail 'ui-state.json has an unsupported structure.'
        }
        $keptValues = [ordered]@{}
        foreach ($key in $AllowedUIStateKeys) {
            if ($uiDoc['values'].ContainsKey($key)) {
                $val = $uiDoc['values'][$key]
                if ($key -eq 'pudl-theme' -and ($val -in @('light', 'dark', 'system'))) {
                    $keptValues[$key] = $val
                }
            }
        }
        if ($keptValues.Count -gt 0) {
            $outUI = [ordered]@{ version = 1; values = $keptValues }
            $json = (ConvertTo-Json -InputObject $outUI -Depth 16) + "`n"
            Write-Utf8File ([System.IO.Path]::Combine($FreshRoot, 'ui-state.json')) $json
        }
    }
}

function Seed-Settings([string]$BackupRoot, [string]$FreshRoot) {
    $srcSettings = [System.IO.Path]::Combine($BackupRoot, 'settings.json')
    if (-not [System.IO.File]::Exists($srcSettings)) {
        return
    }
    $doc = Read-JsonObject $srcSettings 'settings.json'
    $clean = [ordered]@{}
    foreach ($key in $AllowedSettingsKeys) {
        if ($doc.ContainsKey($key) -and $null -ne $doc[$key]) {
            $clean[$key] = $doc[$key]
        }
    }
    $json = (ConvertTo-Json -InputObject $clean -Depth 64) + "`n"
    Write-Utf8File ([System.IO.Path]::Combine($FreshRoot, 'settings.json')) $json
}

function Seed-Extensions([string]$BackupRoot, [string]$FreshRoot) {
    $srcRegistry = [System.IO.Path]::Combine($BackupRoot, 'extensions', 'registry.json')
    if (-not [System.IO.File]::Exists($srcRegistry)) {
        return
    }
    $doc = Read-JsonObject $srcRegistry 'extensions/registry.json'
    foreach ($id in $doc.Keys) {
        if ([string]::IsNullOrWhiteSpace($id) -or $id -match '[/\\:]' -or $id -eq '.' -or $id -eq '..' -or $id.Contains('..')) {
            Fail "extensions/registry.json contains an unsafe extension id: $id"
        }
        $entry = $doc[$id]
        if (-not ($entry -is [hashtable]) -or -not ($entry['manifest'] -is [hashtable])) {
            Fail "extensions/registry.json entry $id is missing manifest metadata."
        }
        Assert-ProgramKeys $entry @('manifest', 'origin', 'installed', 'enabled', 'enabledAt', 'reviewCommands')
        $manifestId = [string]$entry['manifest']['id']
        $version = [string]$entry['manifest']['version']
        if ($manifestId -cne $id) {
            Fail "extensions/registry.json entry $id does not match manifest.id $manifestId."
        }
        if ([string]::IsNullOrWhiteSpace($version) -or $version -match '[/\\:]' -or $version -eq '.' -or $version -eq '..' -or $version.Contains('..')) {
            Fail "extensions/registry.json entry $id has an unsafe version: $version"
        }
        $pkgSrc = [System.IO.Path]::Combine($BackupRoot, 'extensions', $id, $version)
        $pkgDst = [System.IO.Path]::Combine($FreshRoot, 'extensions', $id, $version)
        if (-not [System.IO.Directory]::Exists($pkgSrc)) {
            Fail "Registered extension package directory is missing: $pkgSrc"
        }
        $packageManifest = Read-JsonObject ([System.IO.Path]::Combine($pkgSrc, 'dinah-extension.json')) 'Extension package manifest'
        Assert-ProgramKeys $packageManifest @('id', 'version', 'contract', 'title', 'description', 'publisher', 'backends', 'permissions', 'environment', 'actions', 'views', 'commands', 'files', 'signature')
        if (-not (Test-ProgramMetadataEqual $entry['manifest'] $packageManifest) -or -not ($packageManifest['files'] -is [hashtable])) {
            Fail 'Extension package metadata differs from its registered manifest.'
        }
        if (-not ($packageManifest['backends'] -is [hashtable]) -or $packageManifest['backends'].Count -eq 0) { Fail 'Extension manifest has no program backend.' }
        foreach ($backend in $packageManifest['backends'].Values) {
            $null = Join-ProgramPath $pkgSrc $backend
            if (-not $packageManifest['files'].ContainsKey($backend)) { Fail 'Extension backend is not in its declared inventory.' }
        }
        foreach ($view in $packageManifest['views']) {
            if (-not ($view -is [hashtable]) -or -not ($view['page'] -is [string])) { Fail 'Extension view metadata is invalid.' }
            $null = Join-ProgramPath $pkgSrc $view['page']
            if (-not $packageManifest['files'].ContainsKey($view['page'])) { Fail 'Extension view is not in its declared inventory.' }
        }
        $seen = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
        foreach ($relative in $packageManifest['files'].Keys) {
            if (-not $seen.Add($relative) -or $relative -ieq 'dinah-extension.json' -or [string]$packageManifest['files'][$relative] -notmatch '^[a-fA-F0-9]{64}$') {
                Fail 'Extension inventory has duplicate paths or invalid SHA-256 metadata.'
            }
            $sourceFile = Join-ProgramPath $pkgSrc $relative
            $destFile = Join-ProgramPath $pkgDst $relative
            Copy-ProgramFile $sourceFile $destFile ([string]$packageManifest['files'][$relative])
        }
        Copy-ProgramFile ([System.IO.Path]::Combine($pkgSrc, 'dinah-extension.json')) ([System.IO.Path]::Combine($pkgDst, 'dinah-extension.json'))
    }
    Copy-FileStrict $srcRegistry ([System.IO.Path]::Combine($FreshRoot, 'extensions', 'registry.json'))
}

function Seed-PrivateTerms([string]$BackupRoot, [string]$FreshRoot) {
    $srcTerms = [System.IO.Path]::Combine($BackupRoot, 'forbidden-terms.txt')
    if (-not [System.IO.File]::Exists($srcTerms)) {
        return
    }
    # Copy bytes directly without reading, printing or logging the policy contents.
    Copy-FileStrict $srcTerms ([System.IO.Path]::Combine($FreshRoot, 'forbidden-terms.txt'))
}

function Validate-SeededProfile([string]$FreshRoot) {
    Assert-NoReparsePoint $FreshRoot 'Fresh profile'
    foreach ($rel in @('workspaces.json', 'appearance.json', 'settings.json', 'ui-state.json', 'extensions\registry.json')) {
        $p = [System.IO.Path]::Combine($FreshRoot, $rel)
        if ([System.IO.File]::Exists($p)) {
            $null = Read-JsonObject $p "Seeded $rel"
        }
    }
}

$resolvedProfile = Normalize-LiteralPath $ProfilePath 'ProfilePath'
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'

if ($Action -eq 'Reset') {
    # A fresh profile is created at the current format. Format 4 now opens only after the
    # separately authorized offline upgrade, which a fresh profile has no need of.
    if ($MarkerVersion -ne 5) {
        Fail "MarkerVersion must be 5 for the fresh storage foundation (got $MarkerVersion)."
    }
    if ([string]::IsNullOrWhiteSpace($BackupPath)) {
        $BackupPath = "$resolvedProfile-backup-$stamp"
    }
    $resolvedBackup = Normalize-LiteralPath $BackupPath 'BackupPath'

    Assert-NoRunningProcesses -Names $WatchedProcessNames -TargetProfile $resolvedProfile -Query $ProcessQueryScript
    Assert-NoReparsePoint $resolvedProfile 'ProfilePath'
    Assert-NoReparsePoint $resolvedBackup 'BackupPath'
    Assert-SameVolume $resolvedProfile $resolvedBackup 'ProfilePath' 'BackupPath'

    if (-not [System.IO.Directory]::Exists($resolvedProfile)) {
        Fail "ProfilePath does not exist as a directory: $resolvedProfile"
    }
    if ([System.IO.Directory]::Exists($resolvedBackup) -or [System.IO.File]::Exists($resolvedBackup)) {
        Fail "BackupPath already exists; refusing to overwrite: $resolvedBackup"
    }
    if ((Test-IsDescendantOrSame $resolvedProfile $resolvedBackup) -or (Test-IsDescendantOrSame $resolvedBackup $resolvedProfile)) {
        Fail 'BackupPath and ProfilePath must not overlap.'
    }

    # Step 1: rename existing profile to unused same-volume backup.
    [System.IO.Directory]::Move($resolvedProfile, $resolvedBackup)

    # Step 2: create fresh profile directory.
    [System.IO.Directory]::CreateDirectory($resolvedProfile) | Out-Null

    # Step 3: seed explicit allowlist only. Failures leave backup intact and fresh unmarked.
    $null = Seed-Workspaces -BackupRoot $resolvedBackup -OldRoot $resolvedProfile -FreshRoot $resolvedProfile
    Seed-Appearance -BackupRoot $resolvedBackup -FreshRoot $resolvedProfile
    Seed-Settings -BackupRoot $resolvedBackup -FreshRoot $resolvedProfile
    Seed-Extensions -BackupRoot $resolvedBackup -FreshRoot $resolvedProfile
    Seed-ClaudeProgram -BackupRoot $resolvedBackup -FreshRoot $resolvedProfile
    Seed-PrivateTerms -BackupRoot $resolvedBackup -FreshRoot $resolvedProfile

    # Step 4: validate seeded files before writing the format marker.
    Validate-SeededProfile -FreshRoot $resolvedProfile

    # Step 5: write foundation-format.json last.
    $markerJson = "{`"format`":`"dinah-foundation`",`"version`":$MarkerVersion}`n"
    Write-Utf8File ([System.IO.Path]::Combine($resolvedProfile, 'foundation-format.json')) $markerJson

    Write-Output "RESET_OK profile=$resolvedProfile backup=$resolvedBackup marker_version=$MarkerVersion"
    exit 0
}

if ($Action -eq 'Rollback') {
    if ([string]::IsNullOrWhiteSpace($BackupPath)) {
        Fail 'BackupPath is required for Rollback.'
    }
    if ([string]::IsNullOrWhiteSpace($PreservedFreshPath)) {
        $PreservedFreshPath = "$resolvedProfile-fresh-$stamp"
    }
    $resolvedBackup = Normalize-LiteralPath $BackupPath 'BackupPath'
    $resolvedPreserved = Normalize-LiteralPath $PreservedFreshPath 'PreservedFreshPath'

    Assert-NoRunningProcesses -Names $WatchedProcessNames -TargetProfile $resolvedProfile -Query $ProcessQueryScript
    Assert-NoReparsePoint $resolvedProfile 'ProfilePath'
    Assert-NoReparsePoint $resolvedBackup 'BackupPath'
    Assert-NoReparsePoint $resolvedPreserved 'PreservedFreshPath'
    Assert-SameVolume $resolvedProfile $resolvedBackup 'ProfilePath' 'BackupPath'
    Assert-SameVolume $resolvedProfile $resolvedPreserved 'ProfilePath' 'PreservedFreshPath'

    if (-not [System.IO.Directory]::Exists($resolvedBackup)) {
        Fail "BackupPath does not exist as a directory: $resolvedBackup"
    }
    if ([System.IO.Directory]::Exists($resolvedPreserved) -or [System.IO.File]::Exists($resolvedPreserved)) {
        Fail "PreservedFreshPath already exists; refusing to overwrite: $resolvedPreserved"
    }
    if ((Test-IsDescendantOrSame $resolvedProfile $resolvedBackup) -or (Test-IsDescendantOrSame $resolvedBackup $resolvedProfile)) {
        Fail 'BackupPath and ProfilePath must not overlap.'
    }
    if ((Test-IsDescendantOrSame $resolvedProfile $resolvedPreserved) -or (Test-IsDescendantOrSame $resolvedPreserved $resolvedProfile) -or (Test-IsDescendantOrSame $resolvedBackup $resolvedPreserved) -or (Test-IsDescendantOrSame $resolvedPreserved $resolvedBackup)) {
        Fail 'PreservedFreshPath must not overlap with ProfilePath or BackupPath.'
    }

    $movedFresh = $false
    if ([System.IO.Directory]::Exists($resolvedProfile)) {
        [System.IO.Directory]::Move($resolvedProfile, $resolvedPreserved)
        $movedFresh = $true
    } elseif ([System.IO.File]::Exists($resolvedProfile)) {
        Fail "ProfilePath is a file, not a directory: $resolvedProfile"
    }

    [System.IO.Directory]::Move($resolvedBackup, $resolvedProfile)

    Write-Output "ROLLBACK_OK profile=$resolvedProfile restored_from=$resolvedBackup preserved_fresh=$resolvedPreserved moved_fresh=$movedFresh"
    Write-Output 'Restore the matching previous Dinah executable through the supported installer while closed before starting Dinah.'
    exit 0
}
