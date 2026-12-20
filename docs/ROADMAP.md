# Prochaines étapes

1. **Captures Legacy hors ligne.** Remplir la fiche [RenderDoc](RENDERDOC-GUIDE.md). Confirmer l’API utilisée pour créer la swapchain. Si création séparée, concevoir une interception DXGI compatible avec le proxy autorisé. Vérifier les interfaces COM demandées et la stabilité de leur identité.
2. **Reproduction minimale.** Adapter le banc aux formats et à l’ordre réels. Ajouter un discriminant de shader et des tests négatifs sur les ombres, reflets, menus et Draw répétés. Exiger zéro substitution en cas d’ambiguïté.
3. **Caméra et HUD.** Confirmer plans, FOV, mouvement, reset lors des coupures et maintien du HUD natif. Contrôler les changements de ratio et éviter toute injection lorsqu’une passe risque de disparaître. Traiter le Z inversé et les formats de sortie si nécessaire.
4. **Objets mobiles.** Évaluer les vitesses du flou de mouvement ou dériver un masque réactif. Tester piétons, voitures, particules, pluie et végétation. Comparer les traînées avec les deux moteurs.
5. **Coût réel.** Profiler le temps GPU par passe et les copies, le temps CPU et les pics mémoire. Comparer natif, FSR 2, fournisseur SDK et différents ratios sur la même séquence. Mettre en cache états, vues et shaders. Envisager une rotation des ressources et une attente bornée avec gestion de perte du périphérique.
6. **Distribution éventuelle.** Vérifier les licences, la politique Cfx.re du moment et les interactions avec d’autres proxies. Aucun déploiement multijoueur prévu.
