# Prism — External game upscaler for Windows

Prism scales a windowed game to fill your monitor. It captures the selected window with **Windows Graphics Capture**, sharpens the image on the GPU and presents it through DirectX. The game keeps keyboard focus and its files stay untouched.

**[Download Prism for Windows x64](https://github.com/Benitoow/Prism/releases/latest)** · [Quick start](#quick-start) · [AMD FSR setup](#experimental-amd-fsr-41) · [FiveM test results](#fivem-test-results) · [Version 0.3 in progress](#version-03-in-progress)

## Quick start

1. Download the **win64 ZIP** from the latest release. Extract it outside the game folder and launch `Prism.exe`. If Windows reports missing runtime libraries, install the [Microsoft Visual C++ x64 runtime](https://aka.ms/vs/17/release/vc_redist.x64.exe).
2. Set your game to **windowed mode** at a lower resolution than your display. Keep the same aspect ratio where possible.
3. Focus the game and press **Ctrl + Alt + F11**. A brief indicator shows the active filter, sharpness and resolution.

| Display | Suggested game window | Scale |
|---|---|---|
| 1920 × 1080 | 1280 × 720 | 1.5× |
| 2560 × 1440 | 1920 × 1080 | 1.33× |
| 2880 × 1800 | 1920 × 1200 | 1.5× |

If the indicator says **Native size**, the source already matches the display. Reduce the game's window resolution to enable upscaling.

### Controls

Hold <kbd>Ctrl</kbd> + <kbd>Alt</kbd> and press one key.

| Key | Action |
|---|---|
| <kbd>F11</kbd> | Start or stop projecting the foreground window |
| <kbd>F10</kbd> | Switch between spatial scaling and the AMD SDK |
| <kbd>F9</kbd> | Cycle sharpness through 25%, 50%, 75% and 0% |
| <kbd>F8</kbd> | Start or stop a [performance recording](#record-performance) |
| <kbd>F12</kbd> | Quit Prism |

Alt+Tab or minimizing stops capture. Return to the game and press Ctrl + Alt + F11 to resume. Prism tries to restart capture when the window changes size or moves between monitors while focused.

**Mouse tip** · Clicks still use the original window coordinates. Hide the projection for menus if the pointer feels offset. A controller works around this limitation. HDR and exclusive fullscreen are unsupported.

## Choosing a filter

Start with **Spatial**. It works out of the box and limits sharpening based on local contrast to reduce halos. Try the experimental AMD path if you want to compare moving edges and fine detail.

### Experimental AMD FSR 4.1

Get the matching DirectX 12 libraries from [AMD’s signed SDK 2.4 distribution](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/signedbin). Verify both AMD Authenticode signatures and keep the files in a trusted directory. The public ZIP excludes these libraries.

```text
Prism.exe
amd/
  amd_fidelityfx_loader_dx12.dll
  amd_fidelityfx_upscaler_dx12.dll
```

Press **Ctrl + Alt + F10**. The [AMD SDK](https://gpuopen.com/amd-fsr-sdk/) selects the available provider. Check the indicator for the version actually used. If initialization or dispatch fails, Prism falls back to spatial scaling.

Already have the DLLs? Point Prism at their directory from PowerShell.

```powershell
.\Prism.exe --amd --runtime "D:\AMD\FSR"
```

Prism sees the finished image, including the HUD. It estimates motion in 8 × 8 blocks, uses constant depth and supplies zero jitter. Ghosting and flicker are possible. Synchronization between DirectX 11 and 12 can also cost more time than rendering fewer pixels saves.

## Record performance

Press **Ctrl + Alt + F8** in the game, with or without projection. Play a minute with projection off and a minute with it on, then press the keys again. From a source checkout, summarize the latest recording with Python 3.9 or newer.

```powershell
python tools\analyze.py
```

The report compares game frame times, GPU load and each Prism pass. Recordings stay in `%LOCALAPPDATA%\Prism\logs`. They contain timings and window sizes, never images, window titles or server names. Game frame times need administrator rights or membership in the Windows **Performance Log Users** group. Everything else works without it.

## FiveM test results

On a Radeon 890M, Prism processed a **1920 × 1080 FiveM window at 2880 × 1620** in a hidden diagnostic output. Both modes produced six non-black frames, with sample changes across all five consecutive pairs. The SDK reported **FSR 4.1.2**. No gameplay images were saved.

This short test establishes capture and processing only. Fullscreen play, frame rate, latency and visual quality remain unverified. Follow server rules and stop if capture is blocked. No multiplayer approval or ban protection is implied.

<details>
<summary>Run diagnostics without a game</summary>

```powershell
.\Prism.exe --test
.\Prism.exe --test --amd
```

The second command requires the AMD libraries. Tests check presentation through the Windows compositor, crop boundaries, uneven letterboxing, sharpness and motion history. A four-pixel synthetic translation matched 8,192 of 8,192 interior motion vectors. This does not predict quality on a complex scene.

For an authorized window, pass its decimal window handle to `--probe` for monitor-sized output or `--probe-150` for 150% scaling up to 3840 × 2400. Add `--amd` to request the SDK. Both probes compare 144 samples per frame in memory across six frames. They do not measure FPS.

</details>

## Version 0.3 in progress

The next version runs on a new engine with **frame generation**. The engine is complete and passes its tests with generated images, but it is **unverified in FiveM and other games**. The download above and the instructions on this page still belong to version 0.2. A settings window follows.

- Prism's own frame generation creates up to three images between two real ones and needs no AMD files. In tests, a window at 30 to 100 fps filled a 120 Hz display.
- Scaling to 2880 × 1800 takes about 0.3 ms of GPU time on a Radeon 890M, or 2 to 4 ms with frame generation.
- The performance report is built in and works without Python.

Created images make motion smoother, but the game reacts at its own rate and the image arrives later. See [every technology with its purpose and figures](docs/TECHNOLOGIES.md) and the [plan for each AMD card](docs/AMD.md).

To try it, install [Go 1.25 or newer](https://go.dev/dl/), close version 0.2 and run this in a source checkout.

```powershell
go build -o build\prism-go.exe .\prism
.\build\prism-go.exe
```

The keys stay the same. **Ctrl + Alt + F7** switches frame generation, and `--report` explains the newest recording.

## Development

[Build and test](CONTRIBUTING.md) · [Architecture](docs/ARCHITECTURE.md) · [Technologies](docs/TECHNOLOGIES.md) · [Control protocol](docs/PROTOCOL.md) · [Roadmap](docs/ROADMAP.md) · [Agent guide](AGENTS.md)

The [offline GTA V Legacy proxy](LEGACY.md) is a separate research prototype. **Do not run its installer for Prism or FiveM.**

<p align="center"><img src="media/prism.gif" width="440" alt=""></p>

## License

**Free for noncommercial use.** The source code is public under the [PolyForm Noncommercial License 1.0.0](LICENSE). You may use, change and share Prism, but not to make money. Copies up to version 0.2 were published under the MIT license and keep it.

[Third-party notices](THIRD_PARTY.txt) · Independent project, unaffiliated with AMD, Rockstar or Cfx.re.
