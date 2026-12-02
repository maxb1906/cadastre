# Cadastre

[Français](README.md) · **English** · [GPL-3.0](LICENSE)

> **[Géomètre](https://github.com/maxb1906/geometre) suite** — audit suite — network, Windows security, Active Directory, applications, storage. Driven by the `geometre.exe` console (“Workstation assessment” profile; its clean-up selection is applied by Purge (Établi)); still usable on its own. Common suite contract: [socle v2](https://github.com/maxb1906/socle/blob/main/CONTRACT.md).

> *A land registry records who occupies which plot, and how much.*

Disk footprint and ghost-file analyser for Windows. One portable executable: graphical interface on double-click, command line as soon as it gets arguments. Interface in French, Dutch and English.

- **Fast**: as administrator, Cadastre reads the NTFS `$MFT` directly — seconds for millions of files (folder walk otherwise).
- **Finds ghost files**: dumps, Windows Update cache, IIS/Apache logs, `Windows.old`, WSL/Docker virtual disks, development and browser caches, per-user recycle bins, ghost profiles, orphaned Windows Installer files, large ADS… (24 rules, extensible in YAML).
- **Explains missing space**: used space is reconciled with visible files; the gap is broken down into NTFS metafiles, VSS snapshots, ADS, directory indexes and unattributed remainder.
- **Prepares, Purge executes**: Cadastre is **strictly read-only** (suite reorganisation, December 2026). It exports a **clean-up selection** (`cleanup-selection/1`, re-checked on disk, hard-coded deny list, red rules never exported item by item) that **Purge** (Établi suite) simulates, then applies on confirmation with an undoable recycle bin and a journal.
- **Reports**: standalone HTML report with an interactive treemap, CSV/JSON/Markdown exports, `.cad` snapshots reopenable without rescanning.

## Usage

```bat
cadastre.exe scan C: --report rapport.html
cadastre.exe select C: --rule temp --older-than 30d --out sel.json
purge.exe plan --cadastre sel.json        (Établi suite: simulation, then purge apply)
```

In the suites: `cadastre.exe suite run --profile resume` (summary) or `--profile selection` (summary + selection for Purge). Contract v2 exit codes: 0 OK, 1 warnings, 2 problems, 3 execution error, 4 interrupted, 7 usage error (`select --apply` → 7: cleaning moved to Purge).
