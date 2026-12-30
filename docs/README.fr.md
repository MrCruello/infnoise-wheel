# infnoise-wheel

Une roue de la fortune pour Windows dont les gagnants sont tirés par un générateur aléatoire matériel USB : [Infinite Noise TRNG](https://github.com/leetronics/infnoise) ou [TrueRNG v3](https://ubld.it/truerng_v3).

[English](../README.md) · [Español](README.es.md)

## Démarrer

1. Branchez la clé. Un TrueRNG apparaît comme port COM ; sinon, installez le [pilote du fabricant](https://ubld.it/products/support/truerng-install-guide). Pour une clé Infinite Noise, Windows Update installe le pilote FTDI, qui fournit `ftd2xx.dll`. Sinon, prenez le pilote D2XX chez [FTDI](https://ftdichip.com/drivers/d2xx-drivers/).
2. Téléchargez `wheel.exe` depuis la page des versions et lancez-le. Il n'est pas signé : Windows peut demander une confirmation. Comparez d'abord le fichier avec `wheel.exe.sha256`.
3. Ouvrez l'adresse d'administration affichée dans la fenêtre (`http://127.0.0.1:8081/`) et entrez le code d'installation (« Setup code ») affiché à côté.

La roue publique est à `http://127.0.0.1:8080/`.

### En service Windows

Dans un terminal ouvert avec « Exécuter en tant qu'administrateur » :

```powershell
.\wheel.exe install --public-port 8080 --admin-port 8081
```

Le service démarre avec Windows, sous le compte LocalService aux droits réduits. `wheel uninstall` le supprime et garde vos données dans `C:\ProgramData\InfnoiseWheel`.

Les ports se changent aussi dans la page d'administration, sans redémarrage. Pour publier la roue, voir [proxy inverse](reverse-proxy.md) (en anglais).

Mot de passe oublié : `wheel reset-password`, puis redémarrez la roue.

## Le hasard

- Les bits de la clé passent des tests de santé en continu, puis sont blanchis par SHA3-512. Chaque nom a exactement la même chance.
- Si la clé est absente ou défaillante, le tirage utilise le générateur de Windows, et le gagnant est **marqué** comme non tiré par le TRNG. Deux options, désactivées au départ, changent cela : refuser tout tirage sans clé en bonne santé, ou ne rien indiquer sur la page publique. La page d'administration et l'export gardent toujours la vraie source.
- Le test NIST SP 800-90B analyse 1 000 000 de bits bruts avec dix estimateurs. « Réussie » signifie que l'estimation la plus basse atteint le niveau requis (0,3 bit par bit brut par défaut) et que la clé est en bonne santé.
- Un TrueRNG traite ses bits avant de les envoyer : le test porte alors sur sa sortie et ne peut pas prouver la qualité de la source de bruit.

**C'est une autoévaluation, pas une certification du NIST.** Les tests de redémarrage n'en font pas partie. Les détails sont dans le [README anglais](../README.md#the-nist-assessment).
