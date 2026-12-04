package i18n

// Doublons, partages réseau (pistes, lot geometre).
func init() {
	add("fr", map[string]string{
		"cli.cmd.dupes":      "cherche les fichiers en double (lecture seule, export pour Purge)",
		"cli.dupes.usage":    "Utilisation : cadastre doublons <C:|dossier|\\\\serveur\\partage> [--min-size 1M] [--selection doublons.json]",
		"cli.flag.dupes_min": "taille minimale des fichiers comparés (ex. 1M)",
		"cli.flag.dupes_max": "plafond d'octets lus pour les empreintes (0 : sans plafond ; ex. 50G)",
		"cli.flag.dupes_sel": "exporter les copies en trop (sélection cleanup-selection/1 pour Purge, rien n'est supprimé)",
		"dupes.summary":      "%d groupes de doublons, %s récupérables (%s fichiers candidats)",
		"dupes.reclaim":      "%s récupérables",
		"dupes.truncated":    "Recherche interrompue au plafond de lecture : les plus gros fichiers ont été traités en premier.",
		"dupes.errors":       "%d fichiers illisibles ignorés",
		"warn.network":       "Partage réseau : parcours classique (pas de MFT, pas de fichiers fantômes ; durée selon le réseau)",
	})
	add("en", map[string]string{
		"cli.cmd.dupes":      "finds duplicate files (read-only, export for Purge)",
		"cli.dupes.usage":    "Usage: cadastre doublons <C:|folder|\\\\server\\share> [--min-size 1M] [--selection duplicates.json]",
		"cli.flag.dupes_min": "minimum size of compared files (e.g. 1M)",
		"cli.flag.dupes_max": "cap on bytes read for hashing (0: no cap; e.g. 50G)",
		"cli.flag.dupes_sel": "export the extra copies (cleanup-selection/1 for Purge, nothing is deleted)",
		"dupes.summary":      "%d duplicate groups, %s reclaimable (%s candidate files)",
		"dupes.reclaim":      "%s reclaimable",
		"dupes.truncated":    "Search stopped at the read cap: the largest files were processed first.",
		"dupes.errors":       "%d unreadable files skipped",
		"warn.network":       "Network share: classic walk (no MFT, no ghost files; duration depends on the network)",
	})
	add("nl", map[string]string{
		"cli.cmd.dupes":      "zoekt dubbele bestanden (alleen lezen, export voor Purge)",
		"cli.dupes.usage":    "Gebruik: cadastre doublons <C:|map|\\\\server\\share> [--min-size 1M] [--selection dubbels.json]",
		"cli.flag.dupes_min": "minimale grootte van de vergeleken bestanden (bv. 1M)",
		"cli.flag.dupes_max": "plafond van gelezen bytes voor de hashes (0: geen plafond; bv. 50G)",
		"cli.flag.dupes_sel": "de overtollige kopieën exporteren (cleanup-selection/1 voor Purge, er wordt niets verwijderd)",
		"dupes.summary":      "%d groepen dubbele bestanden, %s terug te winnen (%s kandidaat-bestanden)",
		"dupes.reclaim":      "%s terug te winnen",
		"dupes.truncated":    "Zoektocht gestopt aan het leesplafond: de grootste bestanden werden eerst verwerkt.",
		"dupes.errors":       "%d onleesbare bestanden overgeslagen",
		"warn.network":       "Netwerkshare: klassiek doorlopen (geen MFT, geen spookbestanden; duur afhankelijk van het netwerk)",
	})
}
