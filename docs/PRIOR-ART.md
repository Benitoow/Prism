# Prior art

Only the MIT FSR 2 fork is linked from the projects below. The AMD runtime loads separately.

- [NarutoUA/gta5_fsr](https://github.com/NarutoUA/gta5_fsr) · MIT. A DX11 proxy targets the internal spatial upscale pass. Temporal inputs need separate evidence.
- [paws](https://github.com/camqu9/paws/tree/HEAD/asi-mod/src) · No license detected. A transition away from depth rendering can suggest a HUD boundary. No code copied.
- [FSR 2.2 DX11 fork](https://github.com/optiscaler/FidelityFX-FSR2-DX11/tree/f2e3f86390746eb3f0bd1b28e91ea3cbc790ee76/src/ffx-fsr2-api/dx11) · MIT. The native backend and FXC permutations compile. See the submodule license.
- [AMD SDK](https://gpuopen.com/amd-fsr-sdk/) and [loader header](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/blob/v2.4.0/Kits/FidelityFX/api/include/ffx_api_loader.h). The signed loader exposes five functions. The upscaler includes providers 4.1.2, 3.1.6 and 2.3.4. Follow AMD terms for binaries.
- [OptiScaler](https://github.com/optiscaler/OptiScaler) · GPL-3.0. Conceptual reference for separating DX11 and DX12 processing. No code copied.
