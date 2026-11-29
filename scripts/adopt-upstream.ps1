[CmdletBinding()]
param(
  [Parameter(Mandatory)][ValidateSet('pudl','yavc','pudl+yavc')][string]$Library,
  [Parameter(Mandatory)][ValidatePattern('^\d+\.\d+\.\d+$')][string]$Version,
  [ValidatePattern('^\d+\.\d+\.\d+$')][string]$YavcVersion,
  [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
$arguments = @((Join-Path $PSScriptRoot 'lib/adopt_upstream.py'), '--library', $Library, '--version', $Version)
if ($YavcVersion) { $arguments += @('--yavc-version', $YavcVersion) }
if ($DryRun) { $arguments += '--dry-run' }
& python @arguments
exit $LASTEXITCODE
