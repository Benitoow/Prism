# Verification record

Prism and the offline research proxy are distinct targets. See the [README](README.md) for user-facing instructions.

## Prism

Release x64 built on MSVC 19.44, Windows SDK 10.0.26100.0 and CMake 3.31.6. All 12 CTest cases passed with the optional AMD runtime on a Radeon 890M. The FSR 2 fork emits C4190, X3078 and X3203 warnings and a CMP0116 deprecation notice.

| Test | Scope |
|---|---|
| prism_spatial | Capture and presentation, edge crop, odd letterbox padding and sharpness |
| prism_amd | Compositor readback, SDK dispatch, four-pixel motion and history reset |
| sdk_hardware, sdk_1200, sdk_1800 | DX11/DX12 sharing and FP16 readback at 256 × 144, 1920 × 1200 and 2880 × 1800 |
| temporal | Halton sequence, phase count, bounded projection writes and reprojection |
| proxy_system, proxy_observe | 51 names and ordinals, WARP creation, DXGI conversion and dynamic buffers |
| proxy_chain | Single-export test library with system fallback |
| fsr2_warp | Native FSR 2 dispatch and resize |
| synthetic_draw | Synthetic camera updates, draw substitution, disable, present and resize |
| install_restore | Temporary fixture, backup, double-install refusal and restoration |

The hardware tests reported SDK provider 4.1.2 on Ryzen AI 9 HX 370, Windows driver 32.0.32031.5009. The 1200p and 1800p gray samples returned FP16 red 0x37f4 and 0x37f2. The exact model is inferred from AMD documentation.

A separate short external FiveM probe produced six changing frames per mode at 150% scaling. Performance, latency and prolonged visible gameplay remain unverified. No server approval is implied.

## Go version in progress

Built with Go 1.27.5 and checked on the same Radeon 890M at 120 Hz with driver 32.0.32031.5009. All checks use generated images. FiveM, the hotkeys, the status window and long sessions remain untested.

| Check | Result |
|---|---|
| Self-test with and without AMD files, Direct3D validation on | Passed |
| Created image against the real one, 1920 × 1200, five scenes | Prism 45.7, 37.9, 37.7, 37.7 and 30.7 dB. AMD FG 3.1.6 30.9, 29.2, 35.2, 30.7 and 32.2 dB |
| GPU time per captured image, 1920 × 1200 to 2880 × 1800 | Spatial with Prism FG 2.5 ms, spatial with AMD FG 7.4 ms |
| Images on screen from a window at 30, 40, 50 and 60 fps | 60, 80, 100 and 119 per second |
| Delay after the original window | One refresh. With frame generation 17 ms at 30 to 50 fps and 25 ms at 60 fps |

The live test ended without output twice. Fourteen further runs did not reproduce it.

## Legacy research

No live GTA V Legacy proxy test. Extended COM identity, separately created swapchains, real object velocities, reversed depth, MSAA, ReShade and ENB remain unverified. The initial undocumented export test failed with an assumed signature. Export table parity does not guarantee every call works.

The authoritative RenderDoc checklist is in [gta5_signatures.h](capture/gta5_signatures.h). Follow the [capture guide](docs/RENDERDOC-GUIDE.md) before considering any change to the validation gate.
