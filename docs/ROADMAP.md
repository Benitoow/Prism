# Roadmap

## Prism

1. **Play FiveM with the new engine.** Record with and without projection. Check the frame rate, the delay, errors in created images and a session of at least one hour.
2. **Release version 0.3** once that holds, then remove the C++ version in `external/`.
3. **Add a settings window** as a separate program that controls the engine through [`--serve`](PROTOCOL.md).
4. **Test more graphics cards.** The [plan for AMD cards](AMD.md) lists them. NVIDIA and Intel follow.
5. **Improve created images** around thin objects, scrolling text and camera cuts.
6. **Align the pointer** with the enlarged image. Evaluate HDR and laptops with two graphics chips.

## Offline research

Follow the [RenderDoc guide](RENDERDOC-GUIDE.md). Reproduce the observed formats and ordering in the fixture. Add negative cases for shadows, reflections, menus and duplicate draws. Resolve COM identity, separate swapchain creation, reversed Z and camera resets before enabling any game signatures. Investigate object velocity or a reactive mask. No multiplayer deployment of the proxy is planned.
