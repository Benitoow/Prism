<p align="center">
  <a href="media/prism.mp4"><img src="media/prism.gif" width="800" alt="Prism 0.2 — Agrandissement de 1920 × 1080 à 2880 × 1620 et mode FSR 4.1 expérimental"></a>
</p>

<div align="center">

**[Télécharger Prism 0.2 · Windows x64](https://github.com/Benitoow/FiveM-Legacy-FSR/releases/download/v0.2/Prism-v0.2-win64.zip)**　·　[Vidéo avec son · 7 s](https://github.com/Benitoow/FiveM-Legacy-FSR/releases/download/v0.2/prism.mp4)　·　[Notes de version](https://github.com/Benitoow/FiveM-Legacy-FSR/releases/tag/v0.2)

</div>

# Prism · Agrandir une fenêtre de jeu

Prism capture une fenêtre avec Windows Graphics Capture, agrandit son contenu sur le GPU et affiche le résultat sur le même moniteur. Le jeu reste au premier plan. Aucun plugin à installer et aucun fichier à copier dans le jeu.

**La V0.2 permet de masquer la projection, de changer de filtre et de régler la netteté sans relancer Prism.** Un indicateur affiche brièvement le traitement actif et les dimensions. Le mot « Taille native » signifie que la source occupe déjà toute la définition de l’écran.

## Premier essai

1. Extraire le ZIP dans un dossier indépendant et lancer `Prism.exe`. Si le runtime manque, installer le [redistribuable Microsoft Visual C++ x64](https://aka.ms/vs/17/release/vc_redist.x64.exe).
2. Passer le jeu en **mode fenêtré**. Choisir une définition inférieure à celle du moniteur, idéalement au même format. Essayer 1280 × 720 sur un écran 1920 × 1080 ou 1920 × 1200 sur un écran 2880 × 1800.
3. Revenir au jeu et appuyer sur **Ctrl + Alt + F11**. Le mode spatial est prêt dès le premier lancement.

| Raccourci | Action |
|---|---|
| <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>F11</kbd> | Afficher la fenêtre active en grand ou arrêter la projection |
| <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>F10</kbd> | Basculer entre Spatial et AMD |
| <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>F9</kbd> | Faire défiler les niveaux de netteté, 25 %, 50 %, 75 % et 0 % |
| <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>F12</kbd> | Quitter Prism |

**Alt + Tab** ou une minimisation arrête la capture. Prism reste disponible. Réactiver la projection avec Ctrl + Alt + F11. Un changement de taille de la capture ou de moniteur déclenche une nouvelle session si la fenêtre conserve le focus.

Le pointeur Windows reste aux coordonnées d’origine. Pour les menus, masquer la projection si les clics sont décalés. Une manette simplifie l’utilisation. Le plein écran exclusif et le HDR ne sont pas pris en charge.

## Quel filtre choisir ?

**Spatial** utilise une interpolation bilinéaire et une accentuation limitée par le contraste local pour réduire les halos. Il fonctionne sans DLL AMD. Commencer ici.

**AMD expérimental** estime le déplacement entre deux images par blocs de 8 × 8 pixels. Le shader compare plusieurs directions en parallèle, rejette les correspondances peu fiables et remet les vecteurs à zéro après une interruption. La capture contient déjà le HUD. Sans géométrie du moteur, la profondeur est uniforme et le jitter nul. Des traînées restent possibles. Le pont DX11 vers DX12 synchronise le CPU à chaque image et peut réduire le débit.

<details>
<summary><strong>Installer les composants optionnels de FSR 4.1</strong></summary>

Récupérer les deux fichiers depuis le [dossier officiel signé du SDK AMD 2.4](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/signedbin). Vérifier les signatures Authenticode AMD. Placer les deux DLL dans un dossier de confiance à côté de Prism. Le ZIP public les exclut.

```text
Prism.exe
amd/
  amd_fidelityfx_loader_dx12.dll
  amd_fidelityfx_upscaler_dx12.dll
```

Appuyer sur Ctrl + Alt + F10. L’indicateur affiche le fournisseur choisi par le [SDK AMD](https://gpuopen.com/amd-fsr-sdk/). Seule la mention **AMD 4.1.2** confirme cette version. Si le SDK est indisponible ou si le dispatch échoue, Prism revient au mode spatial.

On peut aussi démarrer directement sur AMD en précisant un dossier existant.

```powershell
.\Prism.exe --amd --runtime "$HOME\Downloads\AMD-FSR-2.4.0-DX12"
```

</details>

## Ce qui a été testé

Sur une Radeon 890M, Prism a traité des images d’une fenêtre FiveM de **1920 × 1080 vers 2880 × 1620** dans une sortie de diagnostic masquée. Pour chaque mode, six images échantillonnées étaient non noires et les pixels contrôlés ont changé entre les cinq paires successives. Le SDK a annoncé 4.1.2. Aucune image du jeu n’a été sauvegardée. L’animation du README illustre ce format.

**Ce test court ne mesure ni les FPS, ni la latence, ni la qualité visuelle pendant une partie.** La projection plein écran sur FiveM reste à vérifier. Respecter les règles du serveur. En cas de refus de capture, arrêter. Aucune garantie contre une sanction.

<details>
<summary><strong>Reproduire les tests sans lancer de jeu</strong></summary>

```powershell
.\Prism.exe --test
.\Prism.exe --test --amd
```

Le second test demande les DLL AMD. Les essais utilisent deux petites fenêtres de test et vérifient la couleur après présentation par Windows. Les contrôles GPU couvrent aussi le recadrage des bordures, le centrage des bandes noires de largeur impaire, la netteté et, en mode AMD, une mire en mouvement. Sur la mire translatée de quatre pixels, 8 192 vecteurs intérieurs sur 8 192 correspondaient au déplacement attendu. Ce cas synthétique n’évalue pas les occultations d’une scène réelle.

Pour diagnostiquer une fenêtre autorisée, `--probe` suivi de son identifiant de fenêtre Windows en décimal traite six images aux dimensions du moniteur. `--probe-150` demande une sortie à 150 % de la source, limitée à 3840 × 2400. Ajouter `--amd` pour tester le SDK. Ces modes ne projettent rien sur le bureau. Ils relisent une texture GPU et comparent 144 échantillons par image en mémoire. Les compteurs de variation ne permettent pas de mesurer la fluidité.

</details>

## Compiler sous Windows

Visual Studio 2022 C++ x64 avec MASM, SDK Windows 10.0.26100 avec C++/WinRT et FXC, Python 3.9+, CMake 3.24+ et Git. La configuration télécharge cinq en-têtes AMD vérifiés par SHA-256. Le sous-module fournit le compilateur de permutations FSR 2.

```powershell
git clone https://github.com/Benitoow/FiveM-Legacy-FSR.git
cd FiveM-Legacy-FSR
git submodule update --init --depth 1 third_party/fsr2
cmake -S . -B build -G "Visual Studio 17 2022" -A x64
cmake --build build --config Release --target Prism
.\build\external-bin\Release\Prism.exe --test
```

Le GIF et le MP4 sont générés par `python tools/motion.py` avec Pillow, NumPy, imageio-ffmpeg et la police Bahnschrift de Windows.

[Capture Windows et présentation](external/main.cpp) · [Filtres GPU](external/filter.hlsl) · [Pont SDK](upscale/sdk.cpp) · [Animation](tools/motion.py)

Le dépôt conserve un [prototype DX11 distinct pour le mode histoire hors ligne](LEGACY.md). Ses scripts d’installation et sa DLL proxy ne font pas partie de Prism. **Ne pas utiliser ces scripts pour FiveM.**

[Licence MIT](LICENSE) · [Notices tierces](THIRD_PARTY.txt) · Projet indépendant, sans affiliation avec AMD, Rockstar ou Cfx.re.
