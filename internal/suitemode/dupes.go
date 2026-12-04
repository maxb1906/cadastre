package suitemode

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/cadastre/internal/dupes"
	"github.com/maxb1906/cadastre/internal/engine"
	"github.com/maxb1906/cadastre/internal/units"
)

// addDupes searches duplicates in a scanned folder or share, writes
// cadastre-<tag>-doublons.json and reports the reclaimable space.
func addDupes(ctx context.Context, req *suite.Request, res *suite.Result, r *engine.Result, tag string, em *suite.Emitter) error {
	min, err := units.ParseSize(req.Param("dupes_min_size", "1M"))
	if err != nil || min == 0 {
		min = dupes.DefaultMinSize
	}
	budget, err := units.ParseSize(req.Param("dupes_max_read", "20G"))
	if err != nil {
		budget = 20 << 30
	}
	em.Phase("dupes", suite.T3("Recherche de doublons", "Zoeken naar dubbele bestanden", "Searching for duplicates"))
	d, err := dupes.Find(ctx, dupes.FromIndex(r.Index, min), dupes.Options{MinSize: min, MaxRead: budget})
	if err != nil {
		if ctx.Err() != nil {
			res.Gaps = append(res.Gaps, suite.Gap{Reason: suite.GapUnavailable, Impact: suite.T3("Recherche de doublons interrompue.", "Zoeken naar dubbele bestanden onderbroken.", "Duplicate search interrupted.")})
			return nil
		}
		return err
	}
	name := "cadastre-" + tag + "-doublons.json"
	b, _ := json.MarshalIndent(d, "", " ")
	if err := os.WriteFile(filepath.Join(req.Out, name), b, 0o644); err != nil {
		return err
	}
	if d.Truncated {
		res.Gaps = append(res.Gaps, suite.Gap{Reason: suite.GapUnavailable, Impact: suite.T3(
			"Doublons : plafond de lecture atteint, seuls les plus gros fichiers ont été comparés.",
			"Dubbele bestanden: leesplafond bereikt, alleen de grootste bestanden zijn vergeleken.",
			"Duplicates: read cap reached, only the largest files were compared.")})
	}
	if len(d.Groups) == 0 {
		return nil
	}
	sev := suite.SevInfo
	if d.Reclaim >= 10*gib {
		sev = suite.SevLow
	}
	f := suite.Finding{ID: "CAD-DUPES-" + strings.ToUpper(tag), Severity: sev, TitleKey: "dupes", Ref: name,
		Params: map[string]string{"groups": fmt.Sprint(len(d.Groups)), "reclaim": fmt.Sprint(d.Reclaim)},
		Title: suite.T3(
			fmt.Sprintf("%d groupes de fichiers en double (%s récupérables)", len(d.Groups), units.Bytes(d.Reclaim, "fr")),
			fmt.Sprintf("%d groepen dubbele bestanden (%s terug te winnen)", len(d.Groups), units.Bytes(d.Reclaim, "nl")),
			fmt.Sprintf("%d groups of duplicate files (%s reclaimable)", len(d.Groups), units.Bytes(d.Reclaim, "en"))),
		Hint: suite.T3("Liste dans le fichier JSON joint ; « cadastre doublons <chemin> --selection » exporte les copies en trop pour Purge, qui simule et demande confirmation.",
			"Lijst in het bijgevoegde JSON-bestand; « cadastre doublons <pad> --selection » exporteert de overtollige kopieën voor Purge, dat simuleert en om bevestiging vraagt.",
			"List in the attached JSON file; \"cadastre doublons <path> --selection\" exports the extra copies for Purge, which simulates and asks for confirmation.")}
	res.Counts.Add(f.Severity)
	res.Findings = append(res.Findings, f)
	em.Finding(f)
	return nil
}
