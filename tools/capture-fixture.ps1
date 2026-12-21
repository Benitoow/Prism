$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$rd = Join-Path $env:ProgramFiles 'RenderDoc\renderdoccmd.exe'
$dir = Join-Path $root ('build\captures\' + [guid]::NewGuid())
[void](New-Item -ItemType Directory -Path $dir)
$exe = Join-Path $dir 'integration_test.exe'
Copy-Item -LiteralPath (Join-Path $root 'build\Release\integration_test.exe') -Destination $exe
& $rd capture -w -c "$dir\fixture" $exe
if ($LASTEXITCODE) { throw 'Capture failed' }
$file = Get-ChildItem -LiteralPath $dir -Filter '*.rdc' | Select-Object -First 1
if (!$file) { throw 'Reconfigure CMake and rebuild integration_test with RenderDoc installed' }
& $rd convert -f $file.FullName -o "$dir\fixture.xml" -c xml
if ($LASTEXITCODE) { throw 'Unreadable capture' }
$dispatch = @(Select-String -LiteralPath "$dir\fixture.xml" -Pattern 'name="[^"]*Dispatch"')
if (!$dispatch.Count) { throw 'No DX11 dispatch in capture' }
Write-Output "$($dispatch.Count) dispatches in $($file.FullName)"
