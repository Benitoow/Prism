# Build from any directory. The engine keeps its dependency-free module.
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$destination = Join-Path $root 'build/Prism'
Push-Location $root
try {
    Set-Location desktop/frontend
    npm.cmd ci --no-fund --no-audit
    if ($LASTEXITCODE) { throw 'Frontend dependency installation failed.' }
    npm.cmd run build
    if ($LASTEXITCODE) { throw 'Frontend build failed.' }

    Set-Location ..
    go build -trimpath -tags desktop,production -ldflags '-s -w -H windowsgui' -o "$destination/Prism.Panel.exe" .
    if ($LASTEXITCODE) { throw 'Panel build failed.' }
    go build -trimpath -ldflags '-s -w -H windowsgui' -o "$destination/Prism.Desktop.exe" ./launcher
    if ($LASTEXITCODE) { throw 'Controller build failed.' }

    Set-Location $root
    go build -trimpath -ldflags '-s -w' -o "$destination/Prism.Engine.exe" ./prism
    if ($LASTEXITCODE) { throw 'Engine build failed.' }
    Copy-Item -LiteralPath THIRD_PARTY.txt, LICENSE -Destination $destination
    Copy-Item -LiteralPath desktop/THIRD_PARTY.txt -Destination "$destination/THIRD_PARTY_APP.txt"
} finally {
    Pop-Location
}
