# Contributing to Prism

Prism is a Go program in `prism/`. Use Windows x64, Go 1.25 or newer and Git. It needs no C compiler and no modules.

```powershell
git clone https://github.com/Benitoow/Prism.git
cd Prism
go build -o build\prism-go.exe .\prism
go test .\prism
.\build\prism-go.exe --test
.\build\prism-go.exe --test --amd --runtime "D:\AMD\FSR"
.\build\prism-go.exe --bench
```

The tests use generated images and windows, and need an interactive Windows desktop. `--amd` needs AMD's signed files, which stay outside the repository. Report skipped hardware checks separately. Set `PRISM_DEBUG=1` to add the validation of Direct3D.

`--bench` measures every feature on the current graphics card. To check pacing and delay, set `PRISM_LIVE=1` and run `go test -run TestLive -v .\prism`. It projects an animated window behind the others for about a minute and needs a lit display.

After a change in `prism.hlsl`, compile the shaders again. Windows contains the compiler. A test fails until this is done.

```powershell
go test .\prism -run TestShaders -update
```

Keep changes focused and run `gofmt`. For rendering changes, include a synthetic reproduction, the graphics card and driver, test dimensions, the active features and the observed results. Avoid posting private paths, server names, game captures or proprietary binaries.

Contributions are published under the [license of the project](LICENSE), which excludes commercial use.

## Packaging

Set the version in `prism/main.go` and run `.\tools\package.ps1`. It builds Prism, runs the self-test and writes a ZIP with its SHA-256 to `build/`. Extract the ZIP and run the self-test again. It contains Prism.exe, START.txt, LICENSE and THIRD_PARTY.txt only. Keep AMD's files outside.

## Version 0.2 and the offline proxy

The C++ code needs Visual Studio 2022 with C++ and MASM, Windows SDK 10.0.26100 with C++/WinRT and FXC, CMake 3.24+ and Python 3.9+. The first build fetches five SHA-256 pinned AMD headers. The FSR 2 submodule supplies the permutation compiler.

```powershell
git submodule update --init --depth 1 third_party/fsr2
cmake -S . -B build -G "Visual Studio 17 2022" -A x64
cmake --build build --config Release --target Prism
.\build\external-bin\Release\Prism.exe --test
```

For the full build and CTest suite, run `.\tools\build.ps1`. Add `-AmdRuntime "D:\AMD\FSR"` for signed SDK hardware tests. Format C++ with the repository clang-format settings.

## Decorative media

Run `python tools/motion.py --preview` for a contact sheet or `python tools/motion.py` to regenerate the GIF, cover and MP4. Requires Pillow, NumPy, imageio-ffmpeg and Windows Bahnschrift. Keep release numbers out of the artwork.
