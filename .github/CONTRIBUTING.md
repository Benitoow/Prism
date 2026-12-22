# Contributing to Prism

Prism is a Go program in `prism/`. Use Windows x64, Go 1.25 or newer and Git. It needs no C compiler and no modules.

```powershell
git clone https://github.com/Benitoow/Prism.git
cd Prism
go build -o build\Prism.exe .\prism
go test .\prism
.\build\Prism.exe --test
.\build\Prism.exe --test --amd --runtime "D:\AMD\FSR"
.\build\Prism.exe --bench
```

The tests use generated images and windows, and need an interactive Windows desktop. `--amd` needs AMD's signed files, which stay outside the repository. Report skipped hardware checks separately. Set `PRISM_DEBUG=1` to add the validation of Direct3D.

`--bench` measures every feature on the current graphics card. To check pacing and delay, set `PRISM_LIVE=1` and run `go test -run TestLive -v .\prism`. It projects an animated window behind the others for about a minute and needs a lit display.

After a change in `prism.hlsl`, compile the shaders again. Windows contains the compiler. A test fails until this is done.

```powershell
go test .\prism -run TestShaders -update
```

Keep changes focused and run `gofmt`. For rendering changes, include a synthetic reproduction, the graphics card and driver, test dimensions, the active features and the observed results. Avoid posting private paths, server names, game captures or proprietary binaries.

Contributions are published under the [license of the project](../LICENSE), which excludes commercial use.

## Packaging

Set the version in `prism/main.go` and run `.\tools\package.ps1`. It builds Prism, runs the self-test and writes a ZIP with its SHA-256 to `build/`. Extract the ZIP and run the self-test again. It contains Prism.exe, START.txt, LICENSE and THIRD_PARTY.txt only. Keep AMD's files outside.
