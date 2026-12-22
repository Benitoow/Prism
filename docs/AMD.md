# AMD graphics cards

What Prism can offer on each AMD card, where to start and what is still to be verified. **Only the Radeon 890M was tested.** Everything else follows AMD's documentation of [FSR SDK 2.4](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/docs), read in December 2026.

Prism contains no list of cards. AMD's library names the versions it supports on the current card and driver, and Prism offers exactly those. Prism Spatial and Prism Frames work without AMD's files.

## Where to start

The suggestions apply to the display size that the next table lists for a card. Choose FSR 3 or Spatial for a larger one.

| Card | FSR versions to expect | Suggested start |
|---|---|---|
| RX 9000 | 4.1.2, 3.1.6, 2.3.4 | FSR 4 with Prism Frames |
| RX 7000 | 4.1.2, 3.1.6, 2.3.4 | FSR 4 with Prism Frames |
| RX 6600 to 6950 XT | 4.1.2, 3.1.6, 2.3.4 | FSR 4 with Prism Frames |
| RX 6500 XT | 4.1.2, 3.1.6, 2.3.4 | FSR 3 with Prism Frames |
| RX 5000, Vega, RX 500 | 3.1.6, 2.3.4 | FSR 3 with Prism Frames |
| Ryzen AI Max 300 and 400 | 4.1.2, 3.1.6, 2.3.4 | FSR 4 with Prism Frames up to 2560 × 1440 |
| Ryzen AI 9 300 and 400 (890M) | 4.1.2, 3.1.6, 2.3.4, **verified** on the HX 370 | Spatial with Prism Frames, FSR 3 up to 1920 × 1080 |
| Ryzen Z2 Extreme | 4.1.2, 3.1.6, 2.3.4 | Spatial with Prism Frames, FSR 3 up to 1920 × 1080 |
| Ryzen Z2 A | 4.1.2, 3.1.6, 2.3.4 | Spatial with Prism Frames |
| Radeon 680M, 740M, 760M, 780M | Not named by AMD for 4.1.2, so 3.1.6 and 2.3.4 | Spatial with Prism Frames |

Run `--bench` to replace the suggestion with a measurement. It names the best upscaler that takes less than a fifth of a 60 fps frame, 3.3 ms.

## What FSR costs according to AMD

GPU time of the upscaler alone. Prism adds the motion search, 0.5 ms on a Radeon 890M at 1280 × 720.

FSR 4.1.2 in performance mode:

| Card | 1920 × 1080 | 2560 × 1440 | 3840 × 2160 |
|---|---|---|---|
| RX 9070 XT | 0.35 ms | | 1.32 ms |
| RX 9060 XT | 0.58 ms | | 3.43 ms |
| RX 7900 XTX | | | 3.07 ms |
| RX 7800 XT | | 2.05 ms | |
| RX 7600 | 2.00 ms | | |
| RX 6900 XT | | | 3.19 ms |
| RX 6700 XT | | 2.46 ms | |
| RX 6600 | 2.18 ms | | |
| RX 6500 XT | 3.13 ms | | |
| Radeon 8060S (Ryzen AI Max+ 395) | 1.67 ms | 3.02 ms | |
| Radeon 890M (Ryzen AI 9 HX 370) | 2.42 ms | 4.22 ms | |
| Radeon 890M, **measured in Prism** at 1.5× | 3.92 ms | 7.14 ms | 16.82 ms |
| Ryzen Z2 Extreme | 2.52 ms | | |
| Ryzen Z2 A | 5.62 ms | | |

AMD measures at full clock speed. The laptop used for Prism shares its power between processor, graphics and a charging battery, and its times varied by a factor of two during one day.

FSR without machine learning in quality mode, from AMD's figures for FSR 2:

| Card | 1920 × 1080 | 2560 × 1440 | 3840 × 2160 |
|---|---|---|---|
| RX 7900 XTX | 0.2 ms | 0.3 ms | 0.7 ms |
| RX 6800 XT | 0.3 ms | 0.5 ms | 1.2 ms |
| RX 6700 XT | 0.5 ms | 0.9 ms | 2.0 ms |
| RX 6650 XT | 0.6 ms | 1.2 ms | 2.8 ms |
| RX 5700 XT | 0.6 ms | 1.1 ms | 2.4 ms |
| RX Vega 56 | 1.0 ms | 1.9 ms | 4.9 ms |
| RX 590 | 1.3 ms | 2.3 ms | 5.4 ms |
| Radeon 890M, **measured in Prism** | 1.83 ms | 3.32 ms | 7.51 ms |

## Frame generation

| Generator | Cards | In Prism |
|---|---|---|
| Prism Frames | Any with Direct3D 11.4 and 12 | Up to three created images, no AMD file, preferred |
| AMD 3.1.6 | Offered by the SDK on the tested card | One created image. About 3.6 times the GPU time and lower quality in four of five scenes |
| AMD 4 | RX 9000 with Windows 11 | Not usable. It needs camera data that only the game has |

AMD Fluid Motion Frames in the driver also creates images. Turn it off for the game and Prism while Prism Frames is on. Both together were not tested.

## Plan

1. **Confirm in real games on the 890M.** Frame rate, delay, image errors and long sessions.
2. **Collect `--bench` and `--test` results** from one card of each row above.
3. **Older cards.** Check RX 5000, Vega and RX 500 for missing texture formats and Direct3D 11.4 support. `--test` shows both.
4. **Laptops with two graphics chips.** Prism normally uses the chip that drives the display. Measure what the copy from the other one costs.
5. **Choose automatically.** Use the bench result to suggest settings in the future settings window.
6. **Other makers.** Prism's own features contain nothing specific to AMD, but NVIDIA and Intel cards are untested.
