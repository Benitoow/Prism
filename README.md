[![Prism — Upscaling externe pour les jeux en mode fenêtré](media/cover.png)](https://github.com/Benitoow/FiveM-Legacy-FSR/releases/download/v0.1/prism.mp4)

<div align="center">

**[Télécharger Prism V0.1](https://github.com/Benitoow/FiveM-Legacy-FSR/releases/download/v0.1/Prism-v0.1-win64.zip)**　·　[Voir la vidéo · 12 s](media/prism.mp4)　·　[Notes de version](https://github.com/Benitoow/FiveM-Legacy-FSR/releases/tag/v0.1)

Windows x64　 /　 Direct3D 11 + 12　 /　 MIT

</div>

# Prism · Une fenêtre à la taille de l’écran

Prism agrandit la fenêtre active sur son moniteur. Il utilise Windows Graphics Capture, traite les pixels sur le GPU et affiche le résultat dans une seconde fenêtre qui laisse passer les clics. L’exécutable fonctionne séparément du jeu. Il n’installe aucun plugin et n’enregistre aucune image sur disque.

**Objectif FiveM · compatibilité non vérifiée.** Aucun essai en session multijoueur. La vidéo est une animation explicative. Les tests portent sur une fenêtre artificielle. Les règles du serveur restent applicables. En cas de refus de capture, arrêter. Aucune garantie contre une sanction.

## Démarrer en trois gestes

1. Extraire le ZIP dans un dossier indépendant. Lancer `Prism.exe`. Si le runtime manque, installer le [redistribuable Microsoft Visual C++ x64](https://aka.ms/vs/17/release/vc_redist.x64.exe).
2. Passer la fenêtre cible au premier plan. Choisir le mode **fenêtré**, avec une définition inférieure à celle du moniteur. Sur un écran 2880 × 1800, essayer 1920 × 1200.
3. Appuyer sur <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>F11</kbd> pour afficher la sortie. <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>F12</kbd> quitte Prism.

Changer de fenêtre, minimiser ou redimensionner la source interrompt la session. Relancer Prism pour changer de cible. Le curseur Windows n’est pas capturé. Les coordonnées de souris restent celles du jeu d’origine. Préférer une manette et quitter la projection pour les menus si le pointeur est décalé.

## Deux traitements

| | Spatial · par défaut | AMD · expérimental |
|---|---|---|
| Commande | `Prism.exe` | `Prism.exe --amd` |
| Traitement | Échantillonnage bilinéaire et accentuation locale | Estimation du mouvement par blocs et reconstruction via le SDK AMD |
| Entrées | Image courante | Deux images, profondeur constante, jitter nul |
| Limites | Texte et HUD également agrandis | Traînées, scintillement, retard possible et coût GPU supérieur |

### Essayer FSR 4.1

Prism demande un contexte au [SDK AMD 2.4](https://gpuopen.com/amd-fsr-sdk/). Le fournisseur est choisi par le SDK. Vérifier la ligne `AMD SDK 4.1.2` dans la console. Un autre fournisseur peut être sélectionné. Si l’initialisation ou le dispatch échoue, Prism revient au mode spatial.

Récupérer les deux fichiers du [répertoire signé officiel AMD](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/signedbin). Vérifier leurs signatures Authenticode AMD et utiliser un dossier de confiance. Ils sont exclus du ZIP. Ne pas mettre les fichiers dans GTA ou FiveM.

```text
Prism.exe
amd/
  amd_fidelityfx_loader_dx12.dll
  amd_fidelityfx_upscaler_dx12.dll
```

Pour réutiliser un dossier existant, ouvrir PowerShell à côté de Prism.

```powershell
.\Prism.exe --amd --runtime "$HOME\Downloads\AMD-FSR-2.4.0-DX12"
```

L’application voit les pixels déjà composés, HUD compris. Le shader recherche les déplacements entre blocs de 8 × 8 pixels dans un rayon de sept pixels par axe. Une surface de profondeur uniforme remplace la géométrie indisponible. Ce compromis ne restitue ni les occultations ni les mouvements exacts du moteur. Aucun gain de FPS mesuré. La synchronisation du pont DX12 peut même réduire le débit.

## Résultats reproductibles

```powershell
.\Prism.exe --test
.\Prism.exe --test --amd
```

Sur Radeon 890M, une fenêtre blanche de 160 × 96 est capturée par Windows puis agrandie à 320 × 192. La chaîne DXGI reçoit la sortie et appelle Present avec une fenêtre de destination masquée. Le test relit un pixel de la texture avant affichage.

| Essai | Canal rouge sur 255 | État |
|---|---:|---|
| Spatial | 255 | Réussi |
| SDK AMD 4.1.2 | 253 | Réussi |
| Plein écran visible, mouvement réel et latence FiveM | — | À vérifier |

Ces contrôles détectent une sortie noire et vérifient le chemin GPU. Une mire blanche ne permet pas de juger les mouvements. La prise en charge du HDR et du plein écran exclusif reste hors périmètre.

## Compiler

Visual Studio 2022 C++ x64 avec MASM, SDK Windows 10.0.26100 avec C++/WinRT et FXC, Python 3.9+, CMake 3.24+ et Git. La configuration télécharge cinq en-têtes AMD vérifiés par SHA-256. Le sous-module fournit le compilateur de permutations FSR 2.

```powershell
git clone https://github.com/Benitoow/FiveM-Legacy-FSR.git
cd FiveM-Legacy-FSR
git submodule update --init --depth 1 third_party/fsr2
cmake -S . -B build -G "Visual Studio 17 2022" -A x64
cmake --build build --config Release --target Prism
.\build\external-bin\Release\Prism.exe --test
```

[Capture Windows et présentation](external/main.cpp) · [Filtres GPU](external/filter.hlsl) · [Pont SDK](upscale/sdk.cpp) · [Animation](tools/motion.py)

Le dépôt conserve un [prototype DX11 distinct pour le mode histoire hors ligne](LEGACY.md). Ses scripts d’installation et sa DLL proxy ne font pas partie de Prism. **Ne pas utiliser ces scripts pour FiveM.**

[Licence MIT](LICENSE) · [Notices tierces](THIRD_PARTY.txt) · Projet indépendant, sans affiliation avec AMD, Rockstar ou Cfx.re.
