param([string]$AmdRuntime = '', [string]$Generator = 'Visual Studio 17 2022')
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path $PSScriptRoot)
try {
    if (!(Get-Command cmake -ErrorAction SilentlyContinue)) {
        $vs = & "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe" -products * -find 'Common7\IDE\CommonExtensions\Microsoft\CMake\CMake\bin\cmake.exe' | Select-Object -First 1
        if (!$vs) { throw 'CMake 3.24+ requis' }
        $env:Path = "$(Split-Path $vs);$env:Path"
    }
    if (!(Test-Path third_party/fsr2/src/ffx-fsr2-api/dx11)) {
        git submodule update --init --depth 1 third_party/fsr2
        if ($LASTEXITCODE) { throw 'Sous-module FSR2 absent' }
    }
    if ($AmdRuntime) {
        $AmdRuntime = (Resolve-Path -LiteralPath $AmdRuntime).Path
        foreach ($name in 'amd_fidelityfx_loader_dx12.dll','amd_fidelityfx_upscaler_dx12.dll') {
            $sign = Get-AuthenticodeSignature -LiteralPath (Join-Path $AmdRuntime $name)
            if ($sign.Status -ne 'Valid' -or $sign.SignerCertificate.Subject -notmatch 'CN=Advanced Micro Devices\b') { throw "Signature AMD invalide pour $name" }
        }
    }
    cmake -S . -B build -G $Generator -A x64 "-DAMD_RUNTIME:PATH=$AmdRuntime"
    if ($LASTEXITCODE) { throw 'Configuration impossible' }
    cmake --build build --config Release
    if ($LASTEXITCODE) { throw 'Compilation impossible' }
    ctest --test-dir build -C Release --output-on-failure
    if ($LASTEXITCODE) { throw 'Tests en erreur' }
} finally { Pop-Location }
