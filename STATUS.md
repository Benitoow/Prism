# Bilan du 20 décembre 2026

**Compile en Release x64. 10 tests CTest réussis avec les DLL optionnelles. Non vérifié en jeu.** La DLL produite est `build/Release/d3d11.dll`. Les signatures de GTA V sont désactivées. Aucune installation dans GTA V ou FiveM.

## Compilation vérifiée

MSVC 19.44.35207, Windows SDK 10.0.26100.0, CMake 3.31.6, générateur Visual Studio 17 2022. Compilation du proxy, des wrappers, des shaders FXC, de FSR 2.2 DX11 et du backend SDK 2.4 DX12. Le fork émet des avertissements X3078, X3203 et C4190 et une dépréciation CMake CMP0116. Aucune erreur de build.

## Tests hors jeu

Reproduction et prérequis dans le [README](README.md). Trois tests matériels sont ajoutés avec `-AmdRuntime`. Journal local généré par CTest dans `build/Testing/Temporary/LastTest.log`.

| Test | Observation |
|---|---|
| temporal | Tests unitaires Halton, périodes, injection bornée, identité, translation et perspective |
| proxy_system | 51 noms et ordinaux, création WARP, conversion DXGI, buffer dynamique |
| proxy_observe | Même scénario avec wrappers activés |
| proxy_chain | Une DLL factice fournit un export et laisse les autres à System32 |
| fsr2_warp | Deux dispatchs FSR 2.2 sous WARP, relecture FP16 et redimensionnement |
| sdk_hardware | Aller-retour DX11/DX12, textures NT et fence, fournisseur 4.1.2, 128 × 72 → 256 × 144 |
| sdk_1200 | Fournisseur 4.1.2, 1280 × 800 → 1920 × 1200, rouge FP16 0x37f4 sur gris 0,5 |
| sdk_1800 | Fournisseur 4.1.2, 1920 × 1200 → 2880 × 1800, rouge FP16 0x37f2 sur gris 0,5 |
| synthetic_draw | Scène WARP avec signatures fictives, Map et UpdateSubresource, jitter, Draw, désactivation, Present et ResizeBuffers |
| install_restore | Dossier temporaire, sauvegarde, refus de double installation, restauration et conservation de l’INI modifié |

Les tests des deux moteurs exercent aussi les vues couleur, profondeur, mouvement et témoin de jitter. Ils contrôlent un échantillon de sortie et la restauration de la topologie. Machine matérielle, Ryzen AI 9 HX 370, AMD Radeon 890M, pilote Windows 32.0.32031.5009. Le fournisseur 4.1.2 est confirmé par l’API. Le type exact de modèle INT8 est déduit de la documentation AMD.

## Partiel ou non vérifié

- **Intégration Legacy bloquée par les signatures inconnues.** Seul le banc synthétique utilise des signatures actives. Aucun test de rendu GTA, de HUD, de FPS, de qualité temporelle ou de stabilité longue durée.
- Seule la création combinée expose directement la swapchain aux wrappers. Les requêtes d’interfaces étendues peuvent les contourner. Un appel de test initial à un export interne a planté avec un prototype supposé. Les 51 exports ne sont pas tous vérifiés fonctionnellement.
- Pas de vitesse propre aux objets, de masque réactif, de MSAA, de gestion complète des changements de caméra ou de Z inversé. Le jitter reste désactivé. Un échec après injection ne peut annuler les dessins déjà émis.
- Aucune validation de FSR 3.1 sur un autre GPU, du chaînage réel ReShade/ENB, ni d’une autorisation FiveM. Le pont synchronise le CPU et ne constitue pas un benchmark.

## TODO exacts de capture/gta5_signatures.h

- À VALIDER RENDERDOC — dimensions internes, ratio et changements de résolution
- À VALIDER RENDERDOC — vue couleur avant HUD et espace colorimétrique
- À VALIDER RENDERDOC — DSV, SRV compatible, MSAA et Z inversé
- À VALIDER RENDERDOC — slot VS, taille, orientation et offsets de projection et de vue
- À VALIDER RENDERDOC — plans de coupe, FOV vertical en radians et unité du monde
- À VALIDER RENDERDOC — source PS, shader, Draw ou DrawIndexed et destination native
- À VALIDER RENDERDOC — vitesse des objets, voitures et piétons ou masque réactif
- À VALIDER RENDERDOC — ordre, unicité et historique sur plusieurs trames avant activation

**Prochain contrôle** · Suivre le [guide RenderDoc](docs/RENDERDOC-GUIDE.md) sur une session histoire hors ligne sans proxy, puis reproduire les observations dans le test avant de toucher à `validated`. Voir la [feuille de route](docs/ROADMAP.md).
