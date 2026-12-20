param([string]$BuildDir = (Join-Path (Split-Path $PSScriptRoot) 'build'))
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$dir = Join-Path $env:TEMP ("gta5up-test-" + [guid]::NewGuid())
[void](New-Item -ItemType Directory -Path $dir)
$exe = Join-Path $dir 'GTA5.exe'
$dll = Join-Path $dir 'd3d11.dll'
$ini = Join-Path $dir 'gta5up.ini'
Set-Content -LiteralPath $exe -Value 'fixture'
Set-Content -LiteralPath $dll -Value 'original'
& "$root\tools\install.ps1" $dir -BuildDir $BuildDir
if ((Get-FileHash -LiteralPath $dll).Hash -ne (Get-FileHash -LiteralPath "$BuildDir\Release\d3d11.dll").Hash) { throw 'Installation' }
Set-Content -LiteralPath $ini -Value 'modified'
$refused = $false
try { & "$root\tools\install.ps1" $dir -BuildDir $BuildDir } catch { $refused = $true }
if (!$refused) { throw 'Double installation' }
& "$root\tools\uninstall.ps1" $dir
if ((Get-Content -LiteralPath $dll) -ne 'original' -or (Test-Path -LiteralPath $ini)) { throw 'Restauration' }
$saved = Get-ChildItem -LiteralPath $dir -Filter 'gta5up-*.ini'
if ((Get-Content -LiteralPath $saved.FullName) -ne 'modified') { throw 'Reglages perdus' }
Remove-Item -LiteralPath $saved.FullName,$dll,$exe
Remove-Item -LiteralPath $dir
