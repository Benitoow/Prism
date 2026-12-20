# Identifier la passe dans GTA V Legacy

Objectif de la première session, obtenir une fiche reproductible de la chaîne de rendu. Laisser `validated=false` et `Jitter=0`. Les valeurs de `tests/fixture.h` appartiennent exclusivement au banc artificiel.

## 1. Capturer une référence

1. Utiliser uniquement une installation Legacy autorisée en mode histoire hors ligne. Retirer le proxy avec le script de désinstallation s’il a été installé. Aucun essai dans FiveM, GTA Online ou sur serveur. Si la capture est interdite ou bloquée par une protection, arrêter.
2. Relever build, pilote, API DX11, définition de sortie, facteur de rendu et anticrénelage. Choisir 1920 × 1200, sans MSAA, avec un facteur interne inférieur à 1 si disponible. Garder la mini-carte visible. Se placer devant une grille, du feuillage et une rue avec circulation.
3. Dans [RenderDoc](https://github.com/baldurk/renderdoc), utiliser Launch Application et sélectionner l’exécutable Legacy et son répertoire si le lancement officiel le permet. Attendre la scène jouable. Vérifier la détection D3D11 et la touche de capture affichée. Capturer une image, ouvrir la vignette et enregistrer le fichier RDC localement.
4. Capturer une seconde image immobile, une autre en panoramique, puis une avec le HUD désactivé. Refaire le test à une seconde échelle. Noter les différences. Les identifiants de ressource et numéros d’événement ne sont valides que dans leur capture.

## 2. Partir de la sortie et remonter

Dans Event Browser, aller au dernier Present. Examiner dans Texture Viewer le backbuffer avant et après les derniers Draw. Utiliser Pixel History sur un pixel de la mini-carte puis sur un pixel de rue. Identifier le premier dessin de l’interface et la dernière image complète sans interface. La comparaison avec le HUD masqué permet de rejeter les effets de post-traitement.

Remonter les producteurs de la couleur par Resource Inspector et Pipeline State. Chercher une passe dont la source PS a les dimensions internes et la cible OM la définition de sortie. Confirmer le changement de dimensions avec la seconde échelle. Consigner le type de commande, le nombre de sommets ou d’indices, le premier sommet, le viewport, le scissor, les formats de ressource et de vue, le slot tN du PS et l’identifiant du shader. Vérifier si plusieurs dessins correspondent. En cas d’ambiguïté, ajouter un critère spécifique avant toute substitution.

Si la source provient d’un autre rendu que celui qui écrit la profondeur, relever les deux événements et adapter `targets`. Le prototype suppose actuellement une texture couleur commune. Une cible UNORM, sRGB ou HDR codée différemment exige une conversion explicite avant composition.

## 3. Trouver la profondeur et le mouvement

- Ouvrir un Draw de géométrie opaque. Dans OM, inspecter la DSV et sa texture. Afficher le canal profondeur, ajuster la plage et vérifier que les silhouettes coïncident avec la couleur. Relever le clear et la fonction de comparaison. Un clear à zéro et un test GREATER suggèrent un Z inversé. Confirmer sur plusieurs distances.
- Vérifier le nombre d’échantillons, les niveaux, la famille typeless, la disponibilité d’une SRV et le dernier événement avant effacement. Le prototype accepte une copie R32 simple. D24S8, MSAA et Z inversé exigent du travail supplémentaire.
- Examiner les entrées de la passe de flou de mouvement, activer puis désactiver le flou. Chercher deux canaux dont les voitures varient même caméra fixe. Mesurer signe, unités, échelle et présence de jitter. Sans vitesse fiable, prévoir un masque réactif et documenter les traînées.

## 4. Identifier les matrices

Dans Pipeline State → VS → Constant Buffers, ouvrir les bN d’un objet opaque. Comparer plusieurs objets à caméra fixe, puis le même décor après rotation et translation. Écarter les matrices qui changent par objet. Repérer le terme de perspective et les coefficients liés au FOV. Vérifier l’ordre des multiplications dans le shader et tester la projection de plusieurs points.

Pour chaque candidat, noter la taille totale en octets, les offsets en octets des deux blocs 4 × 4, la transposition, les plans proche et lointain, le FOV vertical, la convention de profondeur et l’unité de distance. Rechercher la dernière mise à jour avant le Draw. Noter Map, Unmap ou UpdateSubresource et la position de VSSetConstantBuffers. Si l’écriture précède la liaison, cette version ne la reconnaîtra pas. Prévoir un suivi des buffers identifiés avant de poursuivre.

## 5. Reporter les observations

| Champ de [gta5_signatures.h](../capture/gta5_signatures.h) | Preuve attendue |
|---|---|
| renderW, renderH | Taille réelle de la scène, sans compter les marges éventuelles |
| color, depth | Formats RTV et DSV observés, distincts des formats de stockage |
| vsSlot, bytes, offset, viewOffset | Index bN, taille, offsets projection et vue |
| nearZ, farZ, fov | Plans et angle vertical en radians confirmés par reprojection |
| srvSlot, vertices | Slot tN et taille du Draw unique avant HUD |
| validated | Laisser faux tant que les hypothèses du code divergent des captures |

Ajouter dans ce même fichier les discriminants manquants, notamment l’identité du shader si nécessaire. Pour DrawIndexed ou Dispatch, adapter le wrapper et étendre la scène synthétique avant de changer le verrou. Ne jamais utiliser un numéro d’événement RDC comme signature.

## 6. Contrôler la régression

Recompiler et exécuter CTest. Comparer d’abord sans proxy, puis en transmission, puis avec Observe uniquement. Après validation complète, commencer sans jitter. Avec F8, vérifier couleur sans HUD, profondeur alignée et mouvement gris neutre à caméra fixe. Un panoramique doit donner le sens précédent moins courant. Tester ensuite F9, F10, resize, menus et changement de caméra. Vérifier la netteté du texte du HUD par comparaison de captures. Activer le jitter en dernier, contrôler les lignes fines et les objets mobiles. Au premier artefact, revenir à la transmission directe.

## Vérification préalable sur la scène du dépôt

Après installation de RenderDoc x64 et reconstruction avec `tools/build.ps1`, lancer `./tools/capture-fixture.ps1`. Le script copie uniquement le banc de test dans un sous-dossier neuf de `build/captures`, lance ce programme sous RenderDoc et vérifie que la conversion XML contient des appels Dispatch. Le banc utilise WARP et FSR 2.2. Ouvrir le RDC dans qrenderdoc et examiner les dispatchs plutôt que la vignette du backbuffer, car le résultat est copié dans une texture hors écran. Aucun processus de jeu n’est ciblé.
