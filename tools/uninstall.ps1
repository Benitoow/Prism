param([Parameter(Mandatory)][string]$GameDir)
$ErrorActionPreference = 'Stop'
$dir = (Resolve-Path -LiteralPath $GameDir).Path
$backup = Join-Path $dir '.gta5up-backup'
$path = Join-Path $backup 'manifest.json'
if (!(Test-Path -LiteralPath $path -PathType Leaf)) { throw 'Sauvegarde introuvable' }
if ((Get-Item -Force -LiteralPath $backup).Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Lien refuse' }
$manifest = Get-Content -LiteralPath $path -Raw | ConvertFrom-Json
$names = 'd3d11.dll','gta5up.ini','gta5up-FSR2.txt'
foreach ($name in $names) {
    $entry = $manifest.$name
    $dest = Join-Path $dir $name
    if (!$entry.installed) { throw 'Manifeste incomplet' }
    if ($entry.old -and (Get-FileHash -LiteralPath (Join-Path $backup $name)).Hash -ne $entry.old) { throw "Sauvegarde modifiee pour $name" }
    if (Test-Path -LiteralPath $dest) {
        if ((Get-Item -Force -LiteralPath $dest).Attributes -band 1040) { throw "Lien ou dossier refuse pour $name" }
        $hash = (Get-FileHash -LiteralPath $dest).Hash
        if ($hash -ne $entry.installed -and $hash -ne $entry.old) {
            if ($name -ne 'gta5up.ini') { throw "$name a change, restauration suspendue" }
            $saved = Join-Path $dir ("gta5up-" + [guid]::NewGuid() + ".ini")
            Copy-Item -LiteralPath $dest -Destination $saved
            Write-Output "Reglages conserves dans $saved"
        }
    }
}
foreach ($name in $names) {
    $dest = Join-Path $dir $name
    if ($manifest.$name.old) { Copy-Item -LiteralPath (Join-Path $backup $name) -Destination $dest -Force }
    elseif (Test-Path -LiteralPath $dest) { Remove-Item -LiteralPath $dest }
}
foreach ($name in $names) {
    if ($manifest.$name.old) { Remove-Item -LiteralPath (Join-Path $backup $name) }
}
Remove-Item -LiteralPath $path
if (!(Get-ChildItem -LiteralPath $backup -Force)) { Remove-Item -LiteralPath $backup }
Write-Output 'Installation precedente restauree'
