# Roadmap

## Prism

1. Measure end-to-end latency and GPU time at equal output sizes. Separate capture, processing, synchronization and presentation costs.
2. Check motion on scrolling text, thin geometry, occlusions and camera cuts. Compare both filters using identical inputs.
3. Test focus transitions, display changes, high DPI and cursor alignment. Evaluate HDR separately.
4. Profile allocator waits and texture copies before introducing multiple frames in flight.

## Offline research

Follow the [RenderDoc guide](RENDERDOC-GUIDE.md). Reproduce the observed formats and ordering in the fixture. Add negative cases for shadows, reflections, menus and duplicate draws. Resolve COM identity, separate swapchain creation, reversed Z and camera resets before enabling any game signatures. Investigate object velocity or a reactive mask. No multiplayer deployment of the proxy is planned.
