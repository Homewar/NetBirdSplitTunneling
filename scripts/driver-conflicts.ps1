$ErrorActionPreference = 'Stop'
$needle = 'MULLVADSPLITTUNNEL'
$windows = [Environment]::GetFolderPath('Windows')

# Драйвер с другим именем службы может использовать то же имя устройства.
Get-CimInstance Win32_SystemDriver -Filter "State='Running'" | ForEach-Object {
    $driver = $_
    $path = [Environment]::ExpandEnvironmentVariables([string]$driver.PathName).Trim('"')
    $path = $path -replace '^\\\?\?\\','' -replace '^\\SystemRoot\\',($windows + '\')
    $path = $path -replace '^System32\\',($windows + '\System32\')
    $reason = $null
    if ($driver.Name -match 'mullvad|split.?tunnel|nbstsplit' -or $path -match 'mullvad|split.?tunnel|nbstsplit') {
        $reason = 'Name or image path'
    } elseif ($path -match '^[A-Za-z]:\\.*\.sys$' -and $path.Substring(2) -notmatch '[:*?]') {
        try {
            $root = [IO.Path]::GetPathRoot($path)
            if ([IO.DriveInfo]::new($root).DriveType -eq 'Fixed') {
                $file = Get-Item -LiteralPath $path -ErrorAction Stop
                if ($file.Length -le 64MB) {
                    $data = [IO.File]::ReadAllBytes($file.FullName)
                    if ([Text.Encoding]::Unicode.GetString($data).IndexOf($needle,[StringComparison]::OrdinalIgnoreCase) -ge 0 -or
                        ($data.Length -gt 1 -and [Text.Encoding]::Unicode.GetString($data,1,$data.Length-1).IndexOf($needle,[StringComparison]::OrdinalIgnoreCase) -ge 0)) {
                        $reason = 'Device name embedded in image'
                    }
                }
            }
        } catch {
            Write-Verbose "Cannot inspect $path"
        }
    }
    if ($reason) {
        [pscustomobject]@{ Service = $driver.Name; DisplayName = $driver.DisplayName; Image = $path; Evidence = $reason }
    }
}
