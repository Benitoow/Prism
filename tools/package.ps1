$ErrorActionPreference = 'Stop'
Push-Location (Split-Path $PSScriptRoot)
try {
    $version = [regex]::Match((Get-Content -Raw prism/main.go), 'const version = "([\d.]+)"').Groups[1].Value
    if (-not $version) { throw 'prism/main.go names no version.' }
    $name = "Prism-v$version-win64"
    $out = New-Item -ItemType Directory -Force "build/$name"
    $program = Join-Path $out 'Prism.exe'
    go build -trimpath -ldflags '-s -w' -o $program ./prism
    if ($LASTEXITCODE) { throw 'The build failed.' }
    & $program --test
    if ($LASTEXITCODE) { throw 'The self-test failed.' }
    $zip = "$out.zip"
    Compress-Archive -LiteralPath $program, 'prism/START.txt', 'LICENSE', 'THIRD_PARTY.txt' -DestinationPath $zip -Force
    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
    "$hash  $name.zip" | Set-Content -Encoding ascii -LiteralPath "$zip.sha256"
    Get-Content -LiteralPath "$zip.sha256"
} finally { Pop-Location }
