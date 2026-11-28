$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location -LiteralPath $root
try {
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') { throw 'Requires Windows amd64' }
    $out = New-Item -ItemType Directory -Path (Join-Path $root 'bin') -Force
    $targets = @{ 'nbst' = 'cli'; 'nbst-service' = 'service'; 'probe' = 'probe'; 'udp-observer' = 'udp-observer' }
    foreach ($name in $targets.Keys) {
        go build -trimpath -o (Join-Path $out.FullName "$name.exe") "./cmd/$($targets[$name])"
        if ($LASTEXITCODE -ne 0) { throw "Build failed for $name" }
    }
} finally { Pop-Location }

