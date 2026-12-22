# Engineering decisions

## Engine 0.3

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

AMD files used for the tests, SDK 2.4 with valid signatures. The hashes of the loader and the upscaler are below. Frame generation has SHA-256 `E6843252F58B0341A0D80F6A20BC0D840643EE95BC48C22CAC08745344577BB6`.

## Version 0.2 and offline research

- Keep Prism independent of game files, hooks and internal memory. The offline proxy is a separate research target.
- [AMD SDK 2.4](https://gpuopen.com/amd-fsr-sdk/) lists Ryzen AI 9 300 support. The local HX 370 returned 4.1.2. Do not generalize to all integrated GPUs.
- Pin five headers with SHA-256 in upscale/headers.txt. Keep runtime DLLs external. Both tested binaries had valid Advanced Micro Devices signatures from the [official release](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/signedbin).
- Tested loader SHA-256 `E2191D3C0828BE45EB8AFFD4E3EC0378F2293ADC345B772A7170EDCF3B021ECB`. Tested effect SHA-256 `AAD4FCCCCB29084A655F9A4F9F613BD22C8C03FB4A0F8840148CC6543B4CCACE`.
- Keep one shared resource set and a CPU wait until profiling justifies more complexity. External motion estimation lacks real depth and object velocity.
- The native DX11 fork is available for offline work. Generate wrappers from local SDK declarations without editing game vtables. Validate the system export table on other Windows versions.
- An early D3DPerformance_GetStatus call with an assumed prototype crashed. Use CreateDirect3D11DeviceFromDXGIDevice with a real device for functional forwarding tests.
- Presets filter existing ratios. Linear RGBA16F, conventional Z, row matrices, metric world units and internal-pixel motion are synthetic assumptions. Keep jitter and the validation gate disabled until verified.
