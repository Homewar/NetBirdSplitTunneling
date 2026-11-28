#Requires -RunAsAdministrator
param(
    [Parameter(Mandatory)][ValidateSet('tcp4','tcp6','udp4','udp6')][string]$Network,
    [Parameter(Mandatory)][string]$Endpoint,
    [Parameter(Mandatory)][ipaddress]$DirectIP,
    [Parameter(Mandatory)][ipaddress]$ExitIP
)
$ErrorActionPreference = 'Stop'
if ($DirectIP.Equals($ExitIP)) { throw 'Use distinguishable egress addresses' }
$bin = Join-Path (Split-Path $PSScriptRoot -Parent) 'bin'
$cli = Join-Path $bin 'nbst.exe'
$control = Join-Path $bin 'probe.exe'
$manager = Get-Service -Name NetBirdSplitTunnel -ErrorAction SilentlyContinue
if (-not $manager) { throw 'Install the management service with scripts/service.ps1 Install.' }
if ($manager.Status -ne 'Running') { throw 'Start the management service with Start-Service NetBirdSplitTunnel.' }
$driverStatus = & $cli driver status
if ($LASTEXITCODE -ne 0) { throw 'Could not read the split tunnel driver status.' }
$driver = $driverStatus | ConvertFrom-Json
if ($driver.Conflict) { throw "$($driver.Conflict). Run scripts/driver-conflicts.ps1 on this PC." }
if ($driver.Error) { throw "Driver validation failed: $($driver.Error)" }
if ($driver.Service -notin @('running', 'stopped') -or -not $driver.VerifiedVersion) {
    throw 'Install and verify the project driver before running the flow test.'
}
$family = if ($Network.EndsWith('4')) { 'ipv4' } else { 'ipv6' }
$detection = & $cli detect
if ($LASTEXITCODE -ne 0) { throw 'NetBird or adapter detection failed' }
$familyPlan = ($detection | ConvertFrom-Json).plan.$family
if (-not $familyPlan.exclusionAvailable) { throw "Exclusion unavailable for ${family}: $($familyPlan.reason)" }
$dir = New-Item -ItemType Directory -Path (Join-Path ([Environment]::GetFolderPath('ProgramFiles')) ('NBST-flow-' + [guid]::NewGuid()))
$excluded = Join-Path $dir.FullName 'excluded-probe.exe'
function Measure-Flow($exe, $expected, $phase, $child) {
    $probeArgs = @('-network', $Network, '-endpoint', $Endpoint, '-expect', $expected.IPAddressToString)
    if ($child) { $probeArgs += @('-child-probe', $child) }
    $data = & $exe @probeArgs
    if ($LASTEXITCODE -ne 0) { throw "Flow mismatch at $phase for $exe" }
    [pscustomobject]@{ utc = [datetime]::UtcNow; phase = $phase; executable = $exe; child = $child; sample = ($data | ConvertFrom-Json) }
}
try {
    Copy-Item -LiteralPath $control -Destination $excluded
    Measure-Flow $control $ExitIP 'baseline'
    Measure-Flow $excluded $ExitIP 'baseline'
    & $cli enable --only $excluded | Out-Host
    if ($LASTEXITCODE -ne 0) { throw 'Enable failed. Inspect status and the recovery journal before repeating.' }
    try {
        Measure-Flow $control $ExitIP 'active'
        Measure-Flow $excluded $DirectIP 'active'
        Measure-Flow $excluded $DirectIP 'inherited' $control
        Measure-Flow $control $ExitIP 'independent'
    } finally {
        & $cli disable | Out-Host
        if ($LASTEXITCODE -ne 0) { throw 'Disable failed. Follow docs/RECOVERY.md.' }
    }
    Measure-Flow $control $ExitIP 'restored'
    Measure-Flow $excluded $ExitIP 'restored'
} finally {
    if (Test-Path -LiteralPath $excluded) { Remove-Item -LiteralPath $excluded }
    [IO.Directory]::Delete($dir.FullName)
}

