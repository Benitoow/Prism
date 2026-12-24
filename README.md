<p align="center">
  <a href="#prism">
    <picture>
      <source media="(prefers-reduced-motion: reduce)" srcset="media/cover.jpg">
      <source type="image/avif" srcset="media/prism.avif">
      <img src="media/cover.jpg" width="100%" alt="A racing game in a small window grows to the whole display. Prism finds its motion and adds three images between two real ones.">
    </picture>
  </a>
</p>

<p align="center"><sub>The racing game was made for this video. The real engine enlarged it and created the images in between.</sub></p>

# Prism

**Universal upscaling and frame generation for games on Windows.** Prism takes any game that runs in a window, fills your display with it and adds up to three images between two real ones. It works on the finished picture, like a camera. The game needs no support, no plugin and no changed files.

[Quick start](#quick-start) · [AMD FSR](#add-amd-fsr) · [Performance report](#see-what-limits-your-game) · [Where it stands](#where-it-stands) · [Download the video with sound](media/prism.mp4?raw=true)

| What it does | What to expect |
|---|---|
| **Fills the display** | Scaling and sharpening take 0.1 to 0.5 ms per image on an integrated Radeon 890M |
| **Adds images** | A game at 30 to 100 fps shows about 118 images per second on a 120 Hz display, without any AMD file |
| **Brings AMD FSR** | FSR 4, 3 and 2 enlarge games that never supported them |
| **Explains performance** | One key records the game, and the report names the bottleneck in plain words |

The figures come from generated scenes. [Technologies](docs/TECHNOLOGIES.md) explains every part and how it was measured.

## Quick start

1. **Get Prism.** This page describes version 0.3, which has no download yet. With [Git](https://git-scm.com/download/win) and [Go 1.25 or newer](https://go.dev/dl/), it builds in one step:

   ```powershell
   git clone https://github.com/Benitoow/Prism.git
   cd Prism
   go build -o build\Prism.exe .\prism
   ```

   The [released version 0.2](https://github.com/Benitoow/Prism/releases/latest) enlarges games but creates no images.
2. **Start it** and leave its window open.
3. **Set your game to windowed mode**, smaller than your display and with the same aspect ratio.
4. **Focus the game** and press **Ctrl + Alt + F11**.

| Display | Suggested game window | Scale |
|---|---|---|
| 1920 × 1080 | 1280 × 720 | 1.5× |
| 2560 × 1440 | 1706 × 960 | 1.5× |
| 2880 × 1800 | 1920 × 1200 | 1.5× |
| 3840 × 2160 | 2560 × 1440 | 1.5× |

### Controls

Hold <kbd>Ctrl</kbd> + <kbd>Alt</kbd> and press one key.

| Key | Action |
|---|---|
| <kbd>F11</kbd> | Start or stop with the focused window |
| <kbd>F7</kbd> | Change frame generation: off, Prism, AMD |
| <kbd>F10</kbd> | Change upscaling: spatial or AMD FSR |
| <kbd>F9</kbd> | Change sharpness |
| <kbd>F8</kbd> | Start or stop a performance recording |
| <kbd>F12</kbd> | Quit Prism |

Prism hides while the game is in the background and returns with it.

### Good to know

- **Created images smooth motion, but the picture arrives later.** The game still reacts at its own rate. At 60 fps, the delay grows from 8.4 to 33.5 ms. Turn frame generation off where reaction matters most.
- **The pointer keeps the coordinates of the real window.** Stop Prism for menus if it feels offset.
- **HDR and exclusive fullscreen are unsupported.**
- **Follow the rules of online games** and stop if capture is blocked. Prism opens no game file, process or memory, but promises no protection from bans.

## Add AMD FSR

Scaling and frame generation work without it. For FSR, take the signed libraries from [AMD's SDK 2.4](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/signedbin) and put them beside the program:

```text
Prism.exe
amd/
  amd_fidelityfx_loader_dx12.dll
  amd_fidelityfx_upscaler_dx12.dll
  amd_fidelityfx_framegeneration_dx12.dll
```

`--runtime "D:\AMD\FSR"` uses another folder. Prism offers the versions that AMD's library supports on your card. See [what to expect from each AMD card](docs/AMD.md), or measure it with `Prism.exe --bench`.

## See what limits your game

Press **Ctrl + Alt + F8** in the game, play a minute with Prism and a minute without, then press the keys again.

```powershell
.\build\Prism.exe --report
```

The report compares frame times, graphics load and the cost of each Prism step. Recordings stay in `%LOCALAPPDATA%\Prism\logs` and hold no image, window title or server name. Frame times of the game need administrator rights or membership in the Windows group **Performance Log Users**.

## Where it stands

The engine is complete and passes its tests with generated scenes on a Radeon 890M at 120 Hz. **Real games, other graphics cards and long sessions still have to confirm it.** Check your computer with `Prism.exe --test`.

Next steps:

1. Play different games, record them and correct what the recordings show.
2. Release version 0.3 together with the [settings app](.github/CONTRIBUTING.md#desktop-app), which already builds from source. Other programs can [control the engine](docs/PROTOCOL.md) as well.
3. Test more graphics cards, [AMD](docs/AMD.md) first, then NVIDIA and Intel.
4. Improve created images around thin objects, small text above fast scenery, scrolling text and camera cuts.
5. Align the pointer with the enlarged picture. Evaluate HDR and laptops with two graphics chips.

## Development

[Build and test](.github/CONTRIBUTING.md) · [Architecture](docs/ARCHITECTURE.md) · [Technologies](docs/TECHNOLOGIES.md) · [Control protocol](docs/PROTOCOL.md) · [Security](.github/SECURITY.md)

## License

**Free for noncommercial use.** The source code is public under the [PolyForm Noncommercial License 1.0.0](LICENSE). You may use, change and share Prism, but not to make money. Copies up to version 0.2 were published under the MIT license and keep it.

[Third-party notices](THIRD_PARTY.txt) · Independent project, unaffiliated with AMD or any game.
