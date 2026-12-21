# GTA V Legacy · offline DX11 research

**For offline Story Mode research only.** This proxy is separate from the [Prism application](README.md). Never install it for FiveM, GTA Online or Enhanced. Stop if a protection system blocks loading or capture. Do not circumvent anti-cheat.

No game signatures are validated. The default DLL forwards calls. Even F9 cannot override the compile-time safety gate. Start with [RenderDoc](docs/RENDERDOC-GUIDE.md) without a proxy and review the [verification record](STATUS.md).

## Building and restoring

Use the [full build](CONTRIBUTING.md) to create `build\Release\d3d11.dll`. With the game closed, use the actual Legacy directory in place of the example.

```powershell
.\tools\install.ps1 -GameDir 'D:\Games\Grand Theft Auto V'
.\tools\uninstall.ps1 -GameDir 'D:\Games\Grand Theft Auto V'
```

The installer copies the proxy, INI and AMD notice beside GTA5.exe. It backs up existing files in `.gta5up-backup` and refuses a second installation. An existing proxy becomes inactive. Uninstall restores originals, saves edited settings separately and refuses to overwrite a replaced DLL. The log remains. Restore before returning online.

## Settings

| gta5up.ini | Behavior |
|---|---|
| Observe=0 | Direct forwarding. Set to 1 for experimental wrappers and hotkeys. |
| Enabled=0 | F9 toggles the request, still subject to validation. |
| Backend=0 | Native DX11 FSR 2.2. Value 1 requests the DX12 SDK with FSR 2 fallback. |
| Preset=0 | F10 cycles Quality 1.5×, Balanced 1.7×, Performance 2× and Ultra Performance 3×. Match the game ratio manually. |
| SharpnessPercent=20 | Range 0–100. |
| Jitter=0 | Keep off during diagnosis. Requires a successful first frame. |
| DebugKey=119 | F8 cycles output, color, depth, motion and jitter status. |
| ToggleKey=120, PresetKey=121 | Decimal virtual key codes. |
| ProxyLibrary= | Optional trusted neighboring DLL filename, without path. |

Use the [signed SDK components](README.md#experimental-amd-fsr-41) in an amd subfolder beside the proxy. The scripts do not manage AMD libraries. Avoid duplicate effect DLLs near the executable or loaded by other software.

For controlled 890M experiments, start at 1280 × 800 to 1920 × 1200 with MSAA off. Also profile 1920 × 1200 to 2880 × 1800. Shared memory bandwidth and synchronous copies can outweigh rendering savings. The NPU is outside the frame path. The original brief's 40 ms video estimate exceeds a 16.67 ms frame budget and was never measured here.

The [Cfx.re client manual](https://docs.fivem.net/docs/client-manual/) covers selected plugins. It does not authorize this proxy. Only use explicitly permitted plugins in the designated plugins directory. Never use this proxy on a [pure mode server](https://docs.fivem.net/docs/server-manual/server-commands/). Users bear the risk of sanctions.
