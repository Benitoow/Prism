# Engineering decisions

- Keep Prism independent of game files, hooks and internal memory. The offline proxy is a separate research target.
- [AMD SDK 2.4](https://gpuopen.com/amd-fsr-sdk/) lists Ryzen AI 9 300 support. The local HX 370 returned 4.1.2. Do not generalize to all integrated GPUs.
- Pin five headers with SHA-256 in upscale/headers.txt. Keep runtime DLLs external. Both tested binaries had valid Advanced Micro Devices signatures from the [official release](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/signedbin).
- Tested loader SHA-256 `E2191D3C0828BE45EB8AFFD4E3EC0378F2293ADC345B772A7170EDCF3B021ECB`. Tested effect SHA-256 `AAD4FCCCCB29084A655F9A4F9F613BD22C8C03FB4A0F8840148CC6543B4CCACE`.
- Keep one shared resource set and a CPU wait until profiling justifies more complexity. External motion estimation lacks real depth and object velocity.
- The native DX11 fork is available for offline work. Generate wrappers from local SDK declarations without editing game vtables. Validate the system export table on other Windows versions.
- An early D3DPerformance_GetStatus call with an assumed prototype crashed. Use CreateDirect3D11DeviceFromDXGIDevice with a real device for functional forwarding tests.
- Presets filter existing ratios. Linear RGBA16F, conventional Z, row matrices, metric world units and internal-pixel motion are synthetic assumptions. Keep jitter and the validation gate disabled until verified.
