$ErrorActionPreference = 'Stop'
Push-Location (Split-Path $PSScriptRoot)
try {
    $out = New-Item -ItemType Directory -Force build/release-v01
    $files = 'build/external-bin/Release/Prism.exe','external/START.txt','LICENSE','THIRD_PARTY.txt'
    $zip = Join-Path $out 'Prism-v0.1-win64.zip'
    Compress-Archive -LiteralPath $files -DestinationPath $zip -Force
    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
    "$hash  Prism-v0.1-win64.zip" | Set-Content -Encoding ascii -LiteralPath "$zip.sha256"
    Get-Content -LiteralPath "$zip.sha256"
} finally { Pop-Location }
