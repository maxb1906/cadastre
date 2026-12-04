# Cadastre

**Français** · [English](README.en.md)

> *Le cadastre recense qui occupe quel terrain, et combien.*

> **Suite [Géomètre](https://github.com/maxb1906/geometre)** — suite d'audit — réseau, sécurité Windows, Active Directory, applicatif, stockage. Piloté par la console `geometre.exe` (profil « Bilan poste » ; sa sélection de nettoyage est appliquée par Purge (Établi)) ; reste utilisable seul. Contrat commun des suites : [socle v2](https://github.com/maxb1906/socle/blob/main/CONTRACT.md).

Analyseur d'empreinte disque et de fichiers fantômes pour Windows, de la même famille qu'Arpent, Aplomb et Jalon.
Un seul exécutable portable, sans installation : interface graphique par double-clic, ligne de commande dès qu'on lui passe des arguments.

- **Rapide** : en administrateur, Cadastre lit directement la `$MFT` du volume NTFS. Quelques secondes suffisent pour des millions de fichiers.
- **Il trouve les fichiers fantômes** : dumps, cache Windows Update, journaux IIS/Apache, `Windows.old`, disques virtuels WSL/Docker, caches de développement et de navigateurs, corbeilles par utilisateur, profils fantômes, Windows Installer orphelins, flux ADS volumineux… (24 règles, extensibles en YAML).
- **Il explique l'espace manquant** : l'espace utilisé du volume est rapproché de la somme des fichiers visibles, et l'écart est décomposé en métafichiers NTFS, clichés VSS, ADS, index de dossiers et reste non attribué.
- **Il prépare, Purge exécute** : Cadastre est **strictement en lecture seule** (réorganisation des suites, décembre 2026). Il produit une **sélection de nettoyage** (`cleanup-selection/1`, revérifiée sur le disque, liste noire en dur) que **Purge** (suite Établi) simule, puis applique sur confirmation, avec corbeille annulable et journal.
- **Il rapporte** : rapport HTML autonome avec treemap interactive, exports CSV, JSON et Markdown, snapshots `.cad` réouvrables sans rescan.

Interface en français et en anglais. Licence GPL-3.0.

## Démarrage

| Action | Commande |
|---|---|
| Interface graphique | double-clic sur `cadastre.exe` (clic droit → *Exécuter en tant qu'administrateur* pour lire la MFT) |
| Relevé en console | `cadastre scan C:` |
| Rapport HTML ouvert dans le navigateur | `cadastre scan C: --report C:\temp\c.html --open` |
| Plusieurs volumes en parallèle | `cadastre scan C: D: --report rapport.html` (produit `rapport-C.html`, `rapport-D.html`) |
| Snapshot puis réouverture | `cadastre scan C: --snapshot c.cad` puis `cadastre open c.cad --report c.html` |
| Liste des règles | `cadastre select --list-rules` |
| Sélection de nettoyage pour Purge | `cadastre select C: --rule temp --rule iis-logs --older-than 30d --out sel.json` (`--permanent`, `--yes-orange`, `--official` selon les cas) |
| Sélection suggérée sur plusieurs disques | `cadastre select --suggested C: D: --out sel.json` (un fichier par volume) |
| Exécuter le nettoyage | avec **Purge** (suite Établi) : `purge plan --cadastre sel.json` (simulation), puis `purge apply --apply` |
| Comparer les deux moteurs | `cadastre check C:` (en administrateur) |

Aide d'une commande : `cadastre <commande> -h`. Langue : `--lang fr|nl|en` (sinon la langue de Windows, ou la variable `CADASTRE_LANG`).

> L'exécutable est compilé pour le sous-système graphique. En ligne de commande, il se rattache à la console qui l'a lancé.
> Dans PowerShell, l'invite peut réapparaître avant la fin de la sortie. Pour l'attendre, utilisez `cadastre.exe scan C: | Out-Host`
> ou `Start-Process -Wait -NoNewWindow cadastre.exe 'scan C:'`.

## Moteurs

| Moteur | Quand | Remarques |
|---|---|---|
| **A. MFT brute** | volume NTFS entier + droits administrateur | lit `$MFT` par blocs de 4 Mo sur un pipeline multithreadé ; voit métafichiers, ADS, liens durs (comptés une fois), fichiers sparse, compressés et WOF |
| **C. Parcours classique** | sans droits admin, dossier, partage réseau, ReFS/Dev Drive, FAT/exFAT | `FindFirstFileExW` multithreadé ; les dossiers inaccessibles sont signalés |

Le choix est automatique (`--engine auto`). Si la lecture MFT échoue, Cadastre bascule sur le moteur C et le signale. Le rapport indique toujours le moteur utilisé et pourquoi (sans droits admin, ReFS/exFAT/FAT, partage réseau : pas de fichiers fantômes MFT).

## Doublons

```
cadastre doublons D:\Partages [--min-size 1M] [--max-read 50G] [--json doublons.json] [--selection doublons-purge.json]
```
Groupes par taille, puis empreinte partielle (64 Ko au début et à la fin), puis SHA-256 complet des seuls candidats ; les plus gros fichiers d'abord, plafond de lecture facultatif. `--selection` exporte les copies en trop (la plus ancienne est gardée) au format `cleanup-selection/1`, en risque 🟠 : **rien n'est supprimé**, Purge simule et demande confirmation.

## Sélection de nettoyage : garde-fous

Cadastre ne supprime rien. La sélection qu'il exporte (« Exporter pour Purge » dans l'interface, `cadastre select … --out sel.json`, ou profil suite `selection` utilisé par le bilan « Nettoyage » de la console Établi) respecte ces règles, que Purge revérifie avant toute action :

1. **Revérification sur le disque** au moment de l'export : taille, date de modification, type ; Purge les revérifie juste avant d'agir.
2. **Liste noire en dur** : racines de volume, métafichiers NTFS, `Windows` (hors sous-dossiers autorisés par une règle), `System32`, `SysWOW64`, `WinSxS`, `Program Files`, `ProgramData`, profils entiers, `pagefile.sys`/`hiberfil.sys`/`swapfile.sys`, System Volume Information, Boot, Recovery…
3. **Règles 🔴 jamais exportées** élément par élément, même redéfinies dans un YAML perso : seule l'action officielle (ex. `DISM /StartComponentCleanup` pour WinSxS) peut l'être, sur confirmation explicite (`--yes-orange`).
4. **Règles 🟠** exportées seulement sur confirmation explicite ; le profil suite `selection` n'exporte que les règles vertes.
5. **Points de reparse** : la jonction ou le lien, jamais sa cible. **Placeholders OneDrive/Cloud Files exclus.**
6. **Rien n'est écrit en dehors du dossier de l'exe** : cache WebView2 dans `cadastre-data\webview2` (`--data` ou `CADASTRE_DATA` pour un autre dossier ; dossier temporaire si la clé est en lecture seule).

## Règles maison

Ajoutez `--rules perso.yaml` (répétable) ; voir [`rules/exemple-perso.yaml`](rules/exemple-perso.yaml). Une règle portant l'identifiant d'une règle existante la remplace.

## Développement

```
go test ./...                                         # tests (parseur NTFS testé sur une vraie image NTFS)
GOOS=windows GOARCH=amd64 go vet ./...
wails build -platform windows/amd64 -o cadastre.exe   # → build/bin/cadastre.exe
go test ./internal/mftscan -run '^$' -bench Scan -benchtime 1x   # benchmarks 1M/5M/10M
./scripts/oracle-linux.sh                             # oracle croisé A/C sur l'image NTFS (sudo, ntfs-3g)
```

- Référence fonctionnelle : [`docs/cadrage.md`](docs/cadrage.md). Mesures : [`docs/benchmarks.md`](docs/benchmarks.md). Tests sur Windows : [`docs/tests-windows.md`](docs/tests-windows.md).
- Le parseur NTFS (`internal/ntfs`) travaille sur des `[]byte`, sans appel système. Il est fuzzé (`go test -fuzz FuzzParse ./internal/ntfs`) et validé sur une image NTFS réelle produite par `scripts/make-ntfs-fixture.sh` (mkntfs + ntfs-3g) : liens durs, ADS, sparse, compression, jonction, Unicode, chemins de plus de 260 caractères.
- L'index est en Structure of Arrays : 44 octets fixes par entrée plus le nom, sans pointeur dans les tableaux.

### Antivirus

Un exécutable qui ouvre `\\.\C:` en lecture brute peut alerter certains antivirus. Cadastre n'écrit jamais sur le volume en accès brut : la lecture de la MFT est strictement en lecture seule. Les suppressions passent par les API Windows standard (`IFileOperation`, `SetFileInformationByHandle`).

## Mode suite (console Géomètre)

`cadastre suite info --json` et `cadastre suite run --profile <id> --out <dossier> --data <dossier>` implémentent le [contrat suite v1](https://github.com/maxb1906/socle/blob/main/CONTRACT.md) : aucune fenêtre, événements NDJSON sur la sortie standard, rapports natifs et `result.json` dans `--out`, codes de sortie 0 à 4. Profils : `resume`, `selection` et `partage` (paramètre `path` : dossier ou `\\nas\partage`, parcouru depuis la machine qui exécute Cadastre ; doublons bornés par `dupes_min_size` et `dupes_max_read`). C'est ainsi que la console [Géomètre](https://github.com/maxb1906/geometre) pilote l'outil, en local ou à distance. La conformité est vérifiée en CI par le kit du socle.
