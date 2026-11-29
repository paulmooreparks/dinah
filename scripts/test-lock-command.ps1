# The supervisor starts this script hidden in its job, with the admitted ticket.
param([string]$InvocationPath)
$ErrorActionPreference = 'Stop'
$invocation = Get-Content -LiteralPath $InvocationPath -Raw | ConvertFrom-Json
$commandArgs = @($invocation.args)
$global:LASTEXITCODE = 0
& $invocation.command @commandArgs
exit $LASTEXITCODE
