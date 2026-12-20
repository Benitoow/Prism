param([Parameter(Mandatory)][string]$GameDir, [string]$BuildDir = (Join-Path (Split-Path $PSScriptRoot) 'build'))
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$dir = (Resolve-Path -LiteralPath $GameDir).Path
if (!(Test-Path -LiteralPath (Join-Path $dir 'GTA5.exe') -PathType Leaf)) { throw 'GTA V Legacy introuvable' }
$backup = Join-Path $dir '.gta5up-backup'
$files = [ordered]@{
    'gta5up.ini' = Join-Path $root 'gta5up.ini'
    'gta5up-FSR2.txt' = Join-Path $root 'THIRD_PARTY.txt'
    'd3d11.dll' = Join-Path $BuildDir 'Release\d3d11.dll'
}
if (Test-Path -LiteralPath $backup) { throw 'Sauvegarde existante, desinstaller avant de recommencer' }
foreach ($name in $files.Keys) {
    if (!(Test-Path -LiteralPath $files[$name] -PathType Leaf)) { throw "Source absente pour $name" }
    $dest = Join-Path $dir $name
    if ((Test-Path -LiteralPath $dest) -and ((Get-Item -Force -LiteralPath $dest).Attributes -band 1040)) { throw "Dossier ou lien refuse pour $name" }
}
[void](New-Item -ItemType Directory -Path $backup)
$manifest = @{}
foreach ($name in $files.Keys) {
    $dest = Join-Path $dir $name
    $old = ''
    if (Test-Path -LiteralPath $dest) {
        $old = (Get-FileHash -LiteralPath $dest).Hash
        Copy-Item -LiteralPath $dest -Destination (Join-Path $backup $name)
    }
    $manifest[$name] = @{old=$old; installed=(Get-FileHash -LiteralPath $files[$name]).Hash}
}
$manifest | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $backup 'manifest.json')
try {
    foreach ($name in $files.Keys) { Copy-Item -LiteralPath $files[$name] -Destination (Join-Path $dir $name) -Force }
} catch {
    & "$PSScriptRoot\uninstall.ps1" -GameDir $dir
    throw
}
Write-Output "Proxy installe en transmission directe. Sauvegarde $backup"
