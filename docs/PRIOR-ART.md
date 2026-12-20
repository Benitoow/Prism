# Étude préalable

Consultation du 20 décembre 2026. Implémentation indépendante, seul le fork FSR 2 est lié.

- [NarutoUA/gta5_fsr](https://github.com/NarutoUA/gta5_fsr/tree/master/gta5_fsr) (MIT). Principe du proxy et des wrappers de contexte pour viser le redimensionnement interne. FSR 1 est spatial, sa passe ne garantit ni profondeur ni historique.
- [paws](https://github.com/camqu9/paws/tree/HEAD/asi-mod/src) (aucune licence détectée). La transition d’une passe avec profondeur vers une passe sans profondeur fournit un indice, insuffisant pour prouver le début du HUD. Le pipeline consulté contient aussi un shader temporel maison. Aucun code repris.
- [Fork FSR 2.2](https://github.com/optiscaler/FidelityFX-FSR2-DX11/tree/f2e3f86390746eb3f0bd1b28e91ea3cbc790ee76/src/ffx-fsr2-api/dx11) (MIT, voir third_party/fsr2/LICENSE.txt). Backend réel, interface DX11 et permutations FXC compilées. Seule l’API et ses shaders sont nécessaires.
- [SDK AMD 2.4](https://gpuopen.com/amd-fsr-sdk/) et [en-tête du loader](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/blob/v2.4.0/Kits/FidelityFX/api/include/ffx_api_loader.h). Cinq fonctions exportées par amd_fidelityfx_loader_dx12.dll. L’effet signé amd_fidelityfx_upscaler_dx12.dll contient 4.1.2, 3.1.6 et 2.3.4. Respecter les conditions AMD pour les binaires distincts des sources.
- [OptiScaler](https://github.com/optiscaler/OptiScaler) (GPL-3.0). Référence conceptuelle pour séparer interception DX11 et technologie DX12. Aucune source intégrée.
