# Architecture et invariants

## Entrée

`core/exports.txt` fixe les 51 couples nom/ordinal du poste de référence. CMake génère le DEF et les relais MASM x64. Les registres d’arguments sont préservés pendant la résolution et le saut final réutilise la pile de l’appelant. Deux fonctions de création typées passent par C++. La résolution paresseuse hors DllMain ouvre System32 par chemin absolu. Une bibliothèque voisine facultative fournit seulement ses exports disponibles.

L’option Observe construit des wrappers propriétaires des références reçues. Le générateur Python extrait les signatures du SDK Windows local. Les méthodes ordinaires délèguent à l’objet initial. Les requêtes pour les interfaces étendues passent à l’objet réel et peuvent échapper à l’observation. Ne pas supposer une identité COM unique entre toutes les interfaces. Seule la création combinée donne accès à Present. Hypothèse de travail, un contexte immédiat et une chaîne principale pilotés par le même thread.

## Chronologie d’une image

1. `VSSetConstantBuffers` identifie un candidat déjà lié par slot et taille. `Map(WRITE_DISCARD)` fournit un tampon temporaire uniquement pour la cible validée. `Unmap` transfère les données. `UpdateSubresource` copie les mises à jour complètes, sans modifier la source.
2. Capturer vue et projection initiales, matrices ligne, vecteurs à gauche. Halton bases 2 et 3, indice 1 à N, N = max(16, plancher(8 × ratio²)). La projection reçoit les décalages de clip proportionnels à w, X positif à droite, Y positif vers le bas en pixels. La première image reste sans jitter.
3. `OMSetRenderTargets` observe un couple couleur/profondeur de taille interne puis une cible native sans DSV. `PSSetShaderResources` doit référencer la même couleur. `Draw` recontrôle source, destination, taille, nombre de sommets, ratio et disponibilité de la caméra. Le jeu reste maître du HUD.
4. `compose/pipeline.cpp` réserve profondeur R32_FLOAT, mouvement R16G16_FLOAT et sortie RGBA16F. L’inverse de la matrice vue-projection courante non décalée et la précédente reprojettent le pixel. Le shader retire le jitter des coordonnées courantes. Mouvement = (UV précédente − UV courante) × taille interne. Les backends utilisent une échelle (1,1). Un historique invalide reprend la matrice actuelle.
5. `compose/pass.cpp` échange l’état D3D11.1, exécute le compute puis le backend ou la vue demandée et restitue l’état. Le résultat intermédiaire est copié vers la destination seulement après réussite. Sinon le Draw initial est transmis. Une perte de passe invalide l’historique. Une erreur de préparation ou de dispatch bloque les essais jusqu’au redimensionnement.
6. Present traite les fronts de touches et libère les références capturées. ResizeBuffers détruit les textures et le backend avant la redéfinition des dimensions.

## Deux moteurs

Le fork FSR 2 gère un contexte, sa mémoire temporaire et ses permutations FXC. Le backend SDK crée le périphérique DX12 sur l’adaptateur DXGI de DX11. Quatre textures DX11 avec handles NT sont ouvertes dans DX12. Le fence DX12 partagé est ouvert dans DX11.

Ordre GPU pour la trame n, avec deux valeurs croissantes par trame.

- DX11 copie les trois entrées, signale 2n−1 et vide sa file.
- DX12 attend, passe de COMMON à lecture compute ou UAV, exécute le dispatch, revient à COMMON et signale 2n.
- Le CPU attend la fin avant réutilisation de l’allocateur. DX11 attend 2n et copie le résultat. Cette sérialisation simplifie la durée de vie mais limite le débit.

Le SDK choisit automatiquement une implémentation. `ffxQueryGetProviderVersion` identifie la version effective. Un échec du dispatch conserve le dessin initial. Le module ne lit aucune structure interne du jeu.
