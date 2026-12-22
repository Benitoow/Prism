# Architecture

The engine in [prism/](../prism) is one Go program without cgo or dependencies. [Technologies](TECHNOLOGIES.md) lists what each part is for and what it costs. This page explains how the parts work together and why they are built this way.

## From the game to the display

1. **Orders.** [control.go](../prism/control.go) collects orders from the hotkeys and from another program in one inbox. Only the main thread touches the graphics card and Prism's windows. It is idle, waits until the chosen window has the focus, or runs a projection.
2. **Capture.** [capture.go](../prism/capture.go) receives the window from Windows Graphics Capture in a pool of two images. The newest one wins. The client area comes from DWM bounds.
3. **Hand-over.** Direct3D 11 copies the client area into a shared texture and signals a shared fence. The Direct3D 12 queue waits for that fence, so the processor does not.
4. **Motion.** [motion.go](../prism/motion.go) compares the last two images. `pyramid` shrinks both, `explore` tries every movement of up to 128 pixels at the coarsest size, `search` refines it, `fill` repairs places that only one image shows and `refine` gives every half-size texel its own vector. `vectors` prepares the result for AMD.
5. **Images.** [pipeline.go](../prism/pipeline.go) runs AMD's upscaler if chosen, then creates the images due before the captured one with `blend` or AMD's generator. `enlarge` scales, sharpens and centers each of them.
6. **Pace.** [pace.go](../prism/pace.go) decides how many images are due, which moment each one shows and how many refreshes it stays. At most four images share one captured image.
7. **Output.** [overlay.go](../prism/overlay.go) presents them in a window that lets clicks through. Prism takes the next capture only when at most one image still waits.

A change of the size, monitor or refresh rate starts a new [session](../prism/session.go). Losing the focus hides the overlay until the game returns. After five seconds without a new image the real window shows. A restarted driver gets a new device. When AMD's part fails, Prism continues with its own features and keeps the saved settings.

[prism.hlsl](../prism/prism.hlsl) is compiled in advance. The results in `prism/shaders` are embedded into the program, and a test fails when they no longer match the source.

## Recorder

[record.go](../prism/record.go) writes JSON Lines, schema 3. All times are milliseconds since the start. The recorder reads published system data only and never opens the game process.

| Row | Content |
|---|---|
| start, on, off | Schema, trace availability, graphics card and driver. Start of a projection with its features and sizes. Its end |
| p | A Present call of the game from the Microsoft-Windows-DXGI provider: start `t`, time blocked `b` and sync interval `v` |
| f | A captured image: pickup `t`, arrival `arr`, composition `cap`, older images it replaced `skip`, processor time `cpu`, created images `made`, refreshes they cover `span`, queued images `wait`, and DXGI frame statistics `pc`, `sc`, `st`, `behind` |
| g | GPU time of the same image, joined by `id`: `motion`, `upscale`, `make` and `scale` |
| s | Once per second: GPU use by the game, Prism, the desktop and others, video engine, processor, clock, graphics and free memory, power, focus, window and display mode |

`cap` can be later than `arr` because it names a future composition. DXGI has no statistics for hidden or covered output. [report.go](../prism/report.go) turns a recording into figures and names the bottleneck.

`--observe HANDLE` records without projecting. `--probe HANDLE` measures a projection behind all other windows. Both accept `--seconds` and `--log`.

## Decisions

- **Universal by design.** Prism only sees the finished picture of a window. It contains no list of games and nothing made for one of them.
- **Go without cgo.** One toolchain, one file and nothing to install. The price is hand-written declarations of Windows interfaces. Tests compare their layout with the headers of Microsoft and AMD.
- **Prism creates its own images.** It works without AMD files and for any moment between two images. AMD FG 3.1.6 only creates the one halfway, costs about 3.6 times as much and was closer to the original in one of five test scenes.
- **Every refresh gets an image of its own.** Repeated images look uneven when the game and the display have different rates. One image in reserve hides an uneven game. A reserve that nobody needs is dropped after 60 images.
- **Present right after submitting.** At 60 fps this gave 119 images per second with 25.1 ms of delay. Waiting for the GPU first gave 104 and 41.8 ms in the same test.
- **High queue priority.** Prism's short work then goes between the long frames of the game.
- **Control through standard input and output.** It needs no port and works from any language. The engine ends with the program that started it.
- **Noncommercial license from version 0.3.** Everyone may use, change and share Prism, but not to make money. Versions up to 0.2 remain under MIT.

Tried and dropped, all on a Radeon 890M:

| Idea | Result |
|---|---|
| Compute shaders that write to the display image directly | Refused by DXGI |
| Asynchronous compute queue | 2.91 ms instead of 2.26 ms of GPU time |
| Anti-Lag 2 interface | No change |
| DirectComposition window | 93 instead of 116 images per second on a busy GPU |

## AMD files used for the tests

SDK 2.4 with valid signatures. They are not part of Prism.

| File | SHA-256 |
|---|---|
| Loader | `E2191D3C0828BE45EB8AFFD4E3EC0378F2293ADC345B772A7170EDCF3B021ECB` |
| Upscaler | `AAD4FCCCCB29084A655F9A4F9F613BD22C8C03FB4A0F8840148CC6543B4CCACE` |
| Frame generation | `E6843252F58B0341A0D80F6A20BC0D840643EE95BC48C22CAC08745344577BB6` |

## Earlier versions

Versions 0.1 and 0.2 were written in C++. Their code and the first experiments stay available [under the tag v0.2](https://github.com/Benitoow/Prism/tree/v0.2).
