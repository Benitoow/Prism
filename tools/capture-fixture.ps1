$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$rd = Join-Path $env:ProgramFiles 'RenderDoc\renderdoccmd.exe'
$dir = Join-Path $root ('build\captures\' + [guid]::NewGuid())
[void](New-Item -ItemType Directory -Path $dir)
$exe = Join-Path $dir 'integration_test.exe'
Copy-Item -LiteralPath (Join-Path $root 'build\Release\integration_test.exe') -Destination $exe
& $rd capture -w -c "$dir\fixture" $exe
if ($LASTEXITCODE) { throw 'Echec de la capture' }
$file = Get-ChildItem -LiteralPath $dir -Filter '*.rdc' | Select-Object -First 1
if (!$file) { throw 'Reconfigurer CMake et recompiler integration_test avec RenderDoc installe' }
& $rd convert -f $file.FullName -o "$dir\fixture.xml" -c xml
if ($LASTEXITCODE) { throw 'Capture illisible' }
$dispatch = @(Select-String -LiteralPath "$dir\fixture.xml" -Pattern 'name="[^"]*Dispatch"')
if (!$dispatch.Count) { throw 'Aucun dispatch DX11 dans la capture' }
Write-Output "$($dispatch.Count) dispatchs dans $($file.FullName)"
