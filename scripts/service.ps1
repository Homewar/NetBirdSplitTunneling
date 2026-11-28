#Requires -RunAsAdministrator
param([Parameter(Mandatory)][ValidateSet('Install','InstallDesktop','Uninstall')][string]$Action)
$ErrorActionPreference = 'Stop'
$name = 'NetBirdSplitTunnel'
$root = [Environment]::GetFolderPath('ProgramFiles')
if (-not [Environment]::Is64BitProcess) { throw 'Use 64-bit PowerShell' }
$dest = Join-Path $root $name
$image = Join-Path $dest 'nbst-service.exe'
$quoted = '"' + $image + '"'
$desktop = Join-Path $dest 'nbst-desktop.exe'
$sc = Join-Path ([Environment]::SystemDirectory) 'sc.exe'
if ($Action -eq 'InstallDesktop') {
    $svc = Get-CimInstance Win32_Service -Filter "Name='$name'"
    if (-not $svc -or $svc.PathName -ne $quoted) { throw 'Install the project service first' }
    foreach ($target in @($dest,$desktop)) {
        if ((Test-Path -LiteralPath $target) -and ((Get-Item -LiteralPath $target).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw "Unexpected reparse point at $target"
        }
    }
    $source = Join-Path (Split-Path $PSScriptRoot -Parent) 'bin\nbst-desktop.exe'
    if (-not (Test-Path -LiteralPath $source -PathType Leaf)) { throw 'Run build-desktop.ps1 first' }
    Copy-Item -LiteralPath $source -Destination $desktop -Force
    Write-Output $desktop
    return
}
if ($Action -eq 'Install') {
    if ((Get-Service $name -ErrorAction SilentlyContinue) -or (Test-Path -LiteralPath $dest)) { throw 'Service or target directory exists' }
    if ([Diagnostics.EventLog]::SourceExists($name)) { throw 'Event log source already exists' }
    $source = Join-Path (Split-Path $PSScriptRoot -Parent) 'bin\nbst-service.exe'
    if (-not (Test-Path -LiteralPath $source -PathType Leaf)) { throw 'Run build.ps1 first' }
    $created = $false
    $registered = $false
    $null = New-Item -Path $dest -ItemType Directory
    try {
        Copy-Item -LiteralPath $source -Destination $image
        New-EventLog -LogName Application -Source $name
        $registered = $true
        New-Service -Name $name -BinaryPathName $quoted -StartupType Manual -DisplayName 'NetBird Split Tunnel' | Out-Null
        $created = $true
        Start-Service $name
    } catch {
        if ($created) {
            Stop-Service $name
            & $sc delete $name
            if ($LASTEXITCODE -ne 0) { throw 'SCM rollback failed' }
        }
        if ($registered) { Remove-EventLog -Source $name }
        if (Test-Path -LiteralPath $image) { Remove-Item -LiteralPath $image }
        [IO.Directory]::Delete($dest)
        throw
    }
} else {
    $svc = Get-CimInstance Win32_Service -Filter "Name='$name'"
    if (-not $svc -or $svc.PathName -ne $quoted) { throw 'Unexpected or missing service image' }
    if ((Get-Item -LiteralPath $dest).Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Unexpected reparse point' }
    if (Get-Service NBSTSplitDriver -ErrorAction SilentlyContinue) { throw 'Run reset and uninstall the project driver first' }
    Stop-Service $name
    & $sc delete $name
    if ($LASTEXITCODE -ne 0) { throw 'Service deletion failed' }
    Remove-EventLog -Source $name
    Remove-Item -LiteralPath $image
    if (Test-Path -LiteralPath $desktop -PathType Leaf) { Remove-Item -LiteralPath $desktop }
    [IO.Directory]::Delete($dest)
}

