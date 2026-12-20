# GTA5Up · GTA V Legacy, Direct3D 11

**Prototype de recherche hors ligne.** Par défaut, la DLL relaie les appels. Aucune signature du jeu n’est validée. Même avec F9, cette version ne remplace donc aucune image dans GTA V. Le [bilan](STATUS.md) distingue compilation, tests synthétiques et vérifications à faire dans le jeu.

## Ce qui a été mesuré

Le SDK AMD a indiqué **4.1.2** sur le Ryzen AI 9 HX 370 avec Radeon 890M pour des images artificielles de 1280 × 800 vers 1920 × 1200 et de 1920 × 1200 vers 2880 × 1800. Le banc relit des pixels. Il ne mesure ni les FPS ni la qualité en mouvement. Le backend natif FSR 2.2 a également été exercé sous WARP.

[AMD annonce](https://gpuopen.com/amd-fsr-sdk/) un modèle INT8 allégé pour les Ryzen AI 9 séries 300 et 400, avec Adrenalin 26.10.1 ou ultérieur et Shader Model 6.6 en DX12. La sélection dépend du pilote et du matériel. Un remplacement de DLL seul ne crée pas les entrées temporelles de GTA V Legacy.

Le NPU XDNA 2 reste hors du chemin critique. À 60 Hz, tout le rendu dispose de 16,67 ms. Les quelque 40 ms par image de super-résolution vidéo cités dans le cahier des charges dépasseraient déjà ce budget. Ce chiffre n’a pas été reproduit ici et ne constitue pas une mesure de FSR.

## Construire et tester

Windows x64, Visual Studio 2022 ou Build Tools avec C++, MASM, SDK Windows 10/11 avec FXC, Git, Python 3.9+ et CMake 3.24+. Configuration vérifiée avec MSVC 19.44, SDK 10.0.26100.0 et CMake 3.31.6. Première configuration en ligne pour le sous-module et cinq en-têtes AMD dont CMake contrôle les SHA-256. Le sous-module inclut le compilateur de permutations utilisé par le fork. Aucun binaire ajouté à l’historique du dépôt parent.

```powershell
.\tools\build.ps1
```

Le script cherche aussi le CMake fourni avec Visual Studio. Équivalent avec les outils dans le PATH, depuis la racine du dépôt, après initialisation du sous-module avec `git submodule update --init --depth 1 third_party/fsr2`.

```powershell
cmake -S . -B build -G "Visual Studio 17 2022" -A x64
cmake --build build --config Release
ctest --test-dir build -C Release --output-on-failure
```

### SDK officiel optionnel

Récupérer ensemble [le loader et l’upscaler signés du SDK 2.4.0](https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/tree/v2.4.0/Kits/FidelityFX/signedbin). Garder les fichiers hors du dépôt. Le script vérifie les signatures avant les tests matériels.

```powershell
.\tools\build.ps1 -AmdRuntime "$HOME\Downloads\AMD-FSR-2.4.0-DX12"
```

Pour une future intégration hors ligne validée, placer `amd_fidelityfx_loader_dx12.dll` et `amd_fidelityfx_upscaler_dx12.dll` dans `amd\` à côté du proxy. Le loader peut privilégier un effet déjà chargé ou situé près de l’exécutable. Éviter les doublons. Les scripts ne copient ni ne suppriment ces DLL. Le SDK choisit le fournisseur compatible, notamment FSR 3.1.6 si 4.1.2 est indisponible. En cas d’échec d’initialisation du SDK, le prototype essaie FSR 2.2.

## Installer pour un essai du proxy

**Uniquement GTA V Legacy en mode histoire hors ligne.** Fermer le jeu. Ne jamais utiliser dans GTA Online, sur Enhanced ou avec une protection qui refuse le chargement. Si le proxy est bloqué, arrêter. Aucun contournement. Commencer les captures [RenderDoc](docs/RENDERDOC-GUIDE.md) sans le proxy.

```powershell
.\tools\install.ps1 -GameDir 'D:\Jeux\Grand Theft Auto V'
.\tools\uninstall.ps1 -GameDir 'D:\Jeux\Grand Theft Auto V'
```

La première commande installe `build\Release\d3d11.dll`, l’INI et la notice AMD près de `GTA5.exe`. Elle sauvegarde les originaux dans `.gta5up-backup` et refuse une seconde installation. Une DLL déjà présente cesse d’être active pendant le test. La seconde commande restaure les originaux, conserve l’INI modifié à part et refuse d’écraser une DLL remplacée entre-temps. Le journal `gta5up.log` reste disponible. Restaurer l’installation avant tout retour en ligne.

**FiveM** · Aucun essai ni installateur FiveM. Usage éventuel exclusivement dans `plugins` si la politique actuelle de Cfx.re et le serveur autorisent explicitement ce format. [Le manuel client](https://docs.fivem.net/docs/client-manual/) décrit certains plugins ASI et ne garantit ni le chargement ni l’autorisation de ce proxy DLL. Jamais sur un serveur en [pure mode](https://docs.fivem.net/docs/server-manual/server-commands/). Le risque de bannissement reste à la charge de l’utilisateur.

## Réglages

| Clé dans [gta5up.ini](gta5up.ini) | Effet |
|---|---|
| Observe=0 | Transmission directe. La valeur 1 demande les wrappers expérimentaux, nécessaires aux touches. |
| Enabled=0 | F9 bascule la demande d’activation. Les signatures bloquent le rendu tant qu’elles sont invalides. |
| Backend=0 | 0 pour FSR 2.2 DX11, 1 pour SDK DX12. Choisir au démarrage. |
| Preset=0 | F10 fait défiler Qualité 1,5×, Équilibré 1,7×, Performance 2×, Ultra Performance 3×. Le ratio sert de filtre. Régler la résolution interne dans le jeu séparément. |
| SharpnessPercent=20 | De 0 à 100. Commencer à 20. |
| Jitter=0 | Garder à zéro pendant le diagnostic. La valeur 1 exige une première passe réussie. |
| DebugKey=119 | F8 parcourt sortie, couleur, profondeur brute, mouvement et témoin de jitter. |
| ToggleKey=120, PresetKey=121 | Codes de touches virtuelles Windows décimaux. |
| ProxyLibrary= | Nom local d’une DLL de confiance dans le même dossier. Aucun chemin. ReShade et ENB non testés. |

Sur 890M, commencer par **1920 × 1200 en Qualité**, soit 1280 × 800 en interne, sans MSAA. Pour viser 2880 × 1800, essayer 1920 × 1200 en interne et surveiller les temps GPU et la mémoire partagée. Les 8 Go réservés ne garantissent pas la bande passante. Le pont synchronise le CPU à chaque image. La passe de reconstruction peut coûter plus cher que les pixels économisés.

## Limites et suite

Couleur et cible RGBA16F, profondeur de famille R32, contexte immédiat, vecteurs caméra uniquement. Les objets mobiles peuvent laisser des traînées. La chaîne DXGI créée séparément, les interfaces COM étendues, le MSAA et les autres formats demandent des adaptations. L’activation du jitter reste expérimentale car une projection déjà consommée ne peut être annulée si une passe disparaît ensuite.

[Architecture](docs/ARCHITECTURE.md) · [Décisions](docs/DECISIONS.md) · [Étude préalable](docs/PRIOR-ART.md) · [Feuille de route](docs/ROADMAP.md) · [Licence MIT](LICENSE) · [Notices AMD](THIRD_PARTY.txt)
