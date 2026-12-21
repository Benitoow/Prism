# Contributing to Prism

Use Windows x64, Visual Studio 2022 with C++ and MASM, Windows SDK 10.0.26100 with C++/WinRT and FXC, CMake 3.24+, Python 3.9+ and Git. The first build fetches five SHA-256 pinned AMD headers. The FSR 2 submodule supplies the permutation compiler.

```powershell
git clone https://github.com/Benitoow/Prism.git
cd Prism
git submodule update --init --depth 1 third_party/fsr2
cmake -S . -B build -G "Visual Studio 17 2022" -A x64
cmake --build build --config Release --target Prism
.\build\external-bin\Release\Prism.exe --test
```

For the full build and CTest suite, run `.\tools\build.ps1`. Add `-AmdRuntime "D:\AMD\FSR"` for signed SDK hardware tests. Use an interactive Windows desktop for capture tests. Report skipped hardware checks separately.

Keep changes focused. Format C++ with the repository clang-format settings. For rendering changes, include a synthetic reproduction, GPU and driver, test dimensions, active provider and observed results. Avoid posting private paths, server names, game captures or proprietary binaries.

## Go version in progress

`prism/` rewrites Prism in Go without cgo or dependencies. It adds frame generation and a built-in report. Releases still come from `external/` until the Go version is verified in games. Use Go 1.25 or newer.

```powershell
go build -o build\prism-go.exe .\prism
go test .\prism
.\build\prism-go.exe --test
.\build\prism-go.exe --test --amd --runtime "D:\AMD\FSR"
.\build\prism-go.exe --bench
```

`--bench` measures every feature on the current graphics card. To check pacing and delay, set `PRISM_LIVE=1` and run `go test -run TestLive -v .\prism`. It projects an animated window behind the others for about a minute and needs a lit display.

## Packaging

Run `.\tools\package.ps1` after a Release build. Check the version in the script and quick guide first. Extract the ZIP, rerun self-tests and compare SHA-256. Include only Prism.exe, START.txt, LICENSE and THIRD_PARTY.txt. Keep SDK DLLs and the proxy outside the archive.

## Decorative media

Run `python tools/motion.py --preview` for a contact sheet or `python tools/motion.py` to regenerate the GIF, cover and MP4. Requires Pillow, NumPy, imageio-ffmpeg and Windows Bahnschrift. Keep release numbers out of the artwork.
