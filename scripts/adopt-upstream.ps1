[CmdletBinding()]
param(
  [Parameter(Mandatory)][ValidateSet('pudl','yavc')][string]$Library,
  [Parameter(Mandatory)][ValidatePattern('^\d+\.\d+\.\d+$')][string]$Version,
  [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
$arguments = @((Join-Path $PSScriptRoot 'lib/adopt_upstream.py'), '--library', $Library, '--version', $Version)
if ($DryRun) { $arguments += '--dry-run' }
& python @arguments
exit $LASTEXITCODE
