# Verification record

Prism and the offline research proxy are distinct targets. See the [README](README.md) for user-facing instructions.

## Prism engine 0.3

Built with Go 1.27.5 and checked on 2026-12-22 with a Radeon 890M, driver 32.0.32031.5009 and a 120 Hz display. All checks use generated images and windows. [Technologies](docs/TECHNOLOGIES.md) has the figures and how they were measured.

| Check | Result |
|---|---|
| Unit tests, also with Direct3D validation | Passed |
| Self-test without AMD files | 3 of 3 passed |
| Self-test with AMD files | 8 of 8 passed with FSR 4.1.2, 3.1.6, 2.3.4 and AMD FG 3.1.6 |
| Projections of a moving window, eleven rates and loads | Passed |
| Control by another program: orders, errors, lost connection | Passed |
| AMD's part fails during a projection | Prism continues with its own features |
| 81 starts in a row | Memory grew from 162 to 167 MB, handles settled |

**Not verified:** FiveM and other games, other graphics cards, sessions longer than a few minutes, HDR, laptops with two active graphics chips and AMD Fluid Motion Frames at the same time. On 2026-12-21 an older build ended twice without a message during the live test. The cause is unknown and no later run repeated it.

## Prism 0.2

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

## Legacy research

No live GTA V Legacy proxy test. Extended COM identity, separately created swapchains, real object velocities, reversed depth, MSAA, ReShade and ENB remain unverified. The initial undocumented export test failed with an assumed signature. Export table parity does not guarantee every call works.

The authoritative RenderDoc checklist is in [gta5_signatures.h](capture/gta5_signatures.h). Follow the [capture guide](docs/RENDERDOC-GUIDE.md) before considering any change to the validation gate.
