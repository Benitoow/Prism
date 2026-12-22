# Architecture

## Prism engine

The engine in [prism/](../prism) is one Go program without cgo or dependencies. [Technologies](TECHNOLOGIES.md) lists what each part is for and what it costs. This page explains how the parts work together.

1. **Orders.** [control.go](../prism/control.go) collects orders from the hotkeys and from another program in one inbox. Only the main thread touches the graphics card and Prism's windows. It is idle, waits until the chosen window has the focus, or runs a projection.
2. **Capture.** [capture.go](../prism/capture.go) receives the window from Windows Graphics Capture in a pool of two images. The newest one wins. The client area comes from DWM bounds.
3. **Hand-over.** Direct3D 11 copies the client area into a shared texture and signals a shared fence. The Direct3D 12 queue waits for that fence, so the processor does not.
4. **Motion.** [motion.go](../prism/motion.go) compares the last two images. `pyramid` shrinks both, `explore` tries every movement of up to 128 pixels at the coarsest size, `search` refines it, `fill` repairs places that only one image shows and `refine` gives every half-size texel its own vector. `vectors` prepares the result for AMD.
5. **Images.** [pipeline.go](../prism/pipeline.go) runs AMD's upscaler if chosen, then creates the images due before the captured one with `blend` or AMD's generator. `enlarge` scales, sharpens and centers each of them.
6. **Pace.** [pace.go](../prism/pace.go) decides how many images are due, which moment each one shows and how many refreshes it stays. At most four images share one captured image.
7. **Output.** [overlay.go](../prism/overlay.go) presents them in a window that lets clicks through. Prism takes the next capture only when at most one image still waits.

A change of the size, monitor or refresh rate starts a new [session](../prism/session.go). Losing the focus hides the overlay until the game returns. After five seconds without a new image the real window shows. A restarted driver gets a new device. When AMD's part fails, Prism continues with its own features and keeps the saved settings.

[prism.hlsl](../prism/prism.hlsl) is compiled in advance. The results in `prism/shaders` are embedded into the program, and a test fails when they no longer match the source.

### Recorder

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

## Version 0.2

The released C++ version in `external/`.

1. [main.cpp](../external/main.cpp) registers global hotkeys and selects the foreground HWND. Windows Graphics Capture supplies a two-frame BGRA pool on a hardware D3D11 device. The client origin comes from DWM bounds. Ignore stale frames when a newer frame is ready.
2. [filter.h](../external/filter.h) fits the client to the monitor without stretching. The spatial shader clamps sampling to the client rectangle and limits local contrast enhancement. It initializes the entire canvas including asymmetric padding.
3. [filter.hlsl](../external/filter.hlsl) estimates motion on 8 × 8 tiles. Nine candidate offsets are evaluated in parallel at steps 4, 2 and 1 using 16 luma samples per tile. Reject high residuals, favor stationary detail and clear history after gaps over 100 ms. The temporal path approximates linear color by squaring RGB and reverses it after dispatch. Depth stays at 0.5 and jitter at zero.
4. The output texture is copied to a click-through, non-activating DXGI window. An independent status window disappears after 1.8 seconds. Loss of focus stops projection. Tests recapture a controlled window through the compositor. Diagnostic probes use a hidden destination and sample the texture directly.

### Recorder

[record.h](../external/record.h) writes JSON Lines from a background thread. Rows share a QPC clock in milliseconds from the start of the recording. The recorder reads published system data only and never opens the game process.

| Row | Content |
|---|---|
| start, on, off | Schema and trace availability, projection start with mode and sizes, projection stop |
| p | Game Present start `t`, time blocked `b` and sync interval `v` from the Microsoft-Windows-DXGI ETW provider. DXGI_PRESENT_TEST calls are excluded because they show no frame |
| f | Frame pickup `t`, arrival `arr`, target composition `cap`, stale frame replaced `skip`, CPU time `draw`, SDK `wait`, DX12 time `fsr`, Present `pres` and DXGI frame statistics `pc`, `sc`, `st`, `behind` |
| g | DX11 GPU time per pass, joined by `id`. [timing.h](../external/timing.h) polls queries without stalling and drops samples if eight are pending |
| s | GPU 3D use by the game, Prism, DWM and others, video engine, CPU, clock, adapter memory, free RAM, power, focus and display mode, once per second |

`cap` can be later than `arr` because it names a future composition. DX11 pass times include preemption by the game. DXGI reports no frame statistics for hidden or fully covered output, so probes cannot measure display latency.

`--observe HWND` records without capture. `--probe HWND --seconds N --log FILE` measures the pipeline with hidden output. `--log` also works with `--test`.

### DX12 bridge

[The SDK backend](../upscale/sdk.cpp) creates DX12 on the DX11 adapter. Four shared textures use NT handles. A shared DX12 fence opens in DX11.

- DX11 copies three inputs, signals 2n−1 and flushes.
- DX12 waits, transitions COMMON to compute read or UAV, dispatches, restores COMMON and signals 2n.
- The CPU waits for allocator reuse. DX11 waits on 2n and copies the result. This serializes frames and needs profiling.

The SDK selects a provider. ffxQueryGetProviderVersion returns its name. Prism falls back to spatial processing on SDK initialization or dispatch failure.

## Separate offline proxy

CMake generates x64 MASM relays and a DEF from 51 names and ordinals. Relays preserve argument registers and the caller stack. Two typed creation functions lazily resolve System32 outside DllMain. An optional adjacent library can override individual exports.

Python generates forwarding methods from Windows SDK headers. Base interfaces use wrappers and extended queries may expose real objects. Assume a single immediate context and combined swapchain creation. Present handles keys and drops frame references. ResizeBuffers releases the pipeline.

VSSetConstantBuffers selects an already bound candidate. Map WRITE_DISCARD uses shadow memory transferred at Unmap. Full UpdateSubresource calls use a copy. Capture row-vector view and projection before applying Halton bases 2 and 3, with max(16, floor(8 × ratio²)) phases. The first frame has no jitter.

OMSetRenderTargets tracks a color/depth pair and then a native target without depth. Recheck the PS input and Draw geometry. Reproject unjittered positions from depth using inverse current and previous view-projection. Motion is previous UV minus current UV times input size, in pixels.

The composition pass isolates D3D11.1 state and writes an intermediate RGBA16F target before copying on success. A missed pass invalidates history. Failure forwards the original draw but cannot undo projection changes already consumed. Game validation remains disabled.
