# Contributing to Prism

The engine is a Go program in `prism/`, the [settings app](#desktop-app) a separate module in `desktop/`. For the engine, use Windows x64, Go 1.25 or newer and Git. It needs no C compiler and no modules.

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

## Desktop app

Use Windows x64, Go 1.27.5, Node.js 24 with npm, and the WebView2 runtime. From the repository root run `.\tools\desktop.ps1` and launch `build\Prism\Prism.Desktop.exe`. Close an earlier desktop session before rebuilding. Keep Prism.Panel.exe and Prism.Engine.exe beside the launcher. Optional AMD libraries belong in the adjacent amd folder.

The launcher connects the Wails and React panel to the [engine protocol](../docs/PROTOCOL.md) over private pipes. Only the engine and the controller stay running during sustained projection. Switching away pauses the projection and restores the controls in the taskbar. Returning to the selected game resumes it. Ctrl+Alt+F11 stops projection in the game and Ctrl+Alt+F12 quits when these shortcuts are available.

Window mode keeps pointer coordinates aligned. Fill display keeps the original click coordinates. The panel saves profiles by program name in local WebView storage and imports earlier WinUI settings on first use. Automatic mode adjusts the generation cap after repeated late captures or high pass times. The gauges show the latest sample. Tools shows the measured display rate and delay when available.

## Packaging

Set the version in `prism/main.go` and run `.\tools\package.ps1`. It builds Prism, runs the self-test and writes a ZIP with its SHA-256 to `build/`. Extract the ZIP and run the self-test again. It contains Prism.exe, START.txt, LICENSE and THIRD_PARTY.txt only. Keep AMD's files outside.
