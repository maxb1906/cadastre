// Package suitemode implements "cadastre suite": the Géomètre console
// contract (github.com/maxb1906/socle/suite). Scan only, never any cleanup:
// summary HTML/Markdown/JSON reports in --out, free space and ghost files
// in result.json. The full .cad snapshot is only written on request
// (parameter "snapshot"), since it can be large.
package suitemode

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/cadastre/internal/analysis"
	"github.com/maxb1906/cadastre/internal/clean"
	"github.com/maxb1906/cadastre/internal/cli"
	"github.com/maxb1906/cadastre/internal/datadir"
	"github.com/maxb1906/cadastre/internal/engine"
	"github.com/maxb1906/cadastre/internal/report"
	"github.com/maxb1906/cadastre/internal/rules"
	"github.com/maxb1906/cadastre/internal/snapshot"
	"github.com/maxb1906/cadastre/internal/sysinfo"
	"github.com/maxb1906/cadastre/internal/units"
	"github.com/maxb1906/cadastre/internal/volume"
)

// Tool is Cadastre as seen by the console.
type Tool struct{}

// Manifest implements suite.Tool.
func (Tool) Manifest() suite.Manifest {
	return suite.Manifest{
		Tool: "cadastre", Version: cli.Version, Domain: "stockage", Scope: suite.ScopeMachine,
		Profiles: []suite.Profile{{
			ID:        "resume",
			Label:     suite.T3("Analyse disque (résumé, sans nettoyage)", "Schijfanalyse (samenvatting, zonder opruimen)", "Disk analysis (summary, no cleanup)"),
			Admin:     suite.AdminRecommended,
			Remote:    true,
			DurationS: 90,
			// volumes : lecteurs à analyser (défaut : lecteur système) ;
			// snapshot : écrire aussi l'instantané complet .cad (volumineux).
			Params:    map[string]any{"volumes": "", "snapshot": false, "top": 20.0},
			Footprint: suite.T3("Lecture seule de la MFT (ou parcours des dossiers sans droits administrateur) ; aucun nettoyage, aucun journal.", "MFT alleen lezen (of mappen doorlopen zonder beheerdersrechten); geen opruimen, geen logboek.", "Read-only MFT reading (or folder walk without administrator rights); no cleanup, no journal."),
		}, {
			// selection : même analyse, plus une sélection de nettoyage
			// « cleanup-selection/1 » (règles vertes suggérées seulement) dans
			// --out, à importer par Purge (profil Nettoyage d'Établi).
			ID:        "selection",
			Label:     suite.T3("Analyse disque et sélection de nettoyage pour Purge", "Schijfanalyse en opruimselectie voor Purge", "Disk analysis and clean-up selection for Purge"),
			Admin:     suite.AdminRecommended,
			DurationS: 120,
			Params:    map[string]any{"volumes": "", "top": 20.0},
			Footprint: suite.T3("Lecture seule ; la sélection (fichier JSON dans le dossier de sortie) n'est appliquée que par Purge, après simulation et confirmation.", "Alleen lezen; de selectie (JSON-bestand in de uitvoermap) wordt alleen door Purge toegepast, na simulatie en bevestiging.", "Read-only; the selection (JSON file in the output folder) is only applied by Purge, after simulation and confirmation."),
		}, {
			// partage : un dossier ou un partage réseau (\\nas\partage), parcouru
			// depuis la machine qui exécute Cadastre (distant interdit : le
			// partage est vu avec les droits du technicien), avec recherche
			// de doublons bornée en lecture.
			ID:        "partage",
			Label:     suite.T3("Analyse d'un partage ou d'un NAS (avec doublons)", "Analyse van een share of NAS (met dubbele bestanden)", "Share or NAS analysis (with duplicates)"),
			Admin:     suite.AdminNo,
			DurationS: 600,
			Params:    map[string]any{"path": "", "top": 20.0, "dupes_min_size": "1M", "dupes_max_read": "20G"},
			Footprint: suite.T3("Lecture seule du partage (parcours des dossiers, lecture des fichiers candidats pour les empreintes) ; liens non suivis ; aucun nettoyage.", "Share alleen lezen (mappen doorlopen, kandidaat-bestanden lezen voor de hashes); koppelingen niet gevolgd; geen opruimen.", "Read-only share access (folder walk, candidate files read for hashing); links not followed; no cleanup."),
		}},
		Outputs: []string{"html", "md", "json", "cad"},
	}
}

func defaultVolumes() []string {
	if runtime.GOOS == "windows" {
		d := os.Getenv("SystemDrive")
		if d == "" {
			d = "C:"
		}
		return []string{d}
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return []string{"/"}
	}
	return []string{h}
}

// Run implements suite.Tool.
func (Tool) Run(ctx context.Context, req *suite.Request, em *suite.Emitter) (*suite.Result, error) {
	datadir.Set(req.Data) // nothing next to the exe in suite mode
	vols := req.ParamList("volumes")
	if req.Profile == "partage" {
		vols = nil
		if p := strings.TrimSpace(req.Param("path", "")); p != "" {
			vols = []string{p}
		} else {
			return nil, errors.New("profil partage : paramètre « path » requis (dossier ou \\\\serveur\\partage)")
		}
	}
	if len(vols) == 0 {
		vols = defaultVolumes()
	}
	cat, err := rules.Load()
	if err != nil {
		return nil, err
	}
	top := 20
	if n := req.Param("top", "20"); n != "" {
		fmt.Sscan(n, &top)
	}
	res := &suite.Result{}
	var sumFR, sumNL, sumEN []string
	for i, v := range vols {
		if ctx.Err() != nil {
			break
		}
		em.Phase("scan", suite.T3("Analyse de "+v, "Analyse van "+v, "Scanning "+v))
		base := 100 * i / len(vols)
		span := 100 / len(vols)
		r, err := engine.Scan(ctx, v, engine.Options{Engine: "auto", Progress: func(p engine.Progress) {
			if p.Total > 0 {
				em.Progress(base + span*int(90*p.Done/p.Total)/100)
			}
		}})
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			if errors.Is(err, os.ErrPermission) || len(vols) > 1 {
				res.Gaps = append(res.Gaps, suite.Gap{Reason: suite.GapUnavailable, Impact: suite.T3(v+" : analyse impossible ("+err.Error()+").", v+": analyse mislukt ("+err.Error()+").", v+": scan failed ("+err.Error()+").")})
				continue
			}
			return nil, fmt.Errorf("%s: %w", v, err)
		}
		a := analysis.Run(r, cat, analysis.Options{})
		tag := volumeTag(r.Volume.Root)
		if err := write(req, a, tag, top); err != nil {
			return nil, err
		}
		if req.Profile == "selection" {
			name := "cadastre-selection.json"
			if i > 0 {
				name = "cadastre-selection-" + tag + ".json"
			}
			if err := writeSelection(filepath.Join(req.Out, name), a); err != nil {
				return nil, err
			}
		}
		fr, nl, en := addFindings(res, a, tag, top, em)
		if req.Profile == "partage" {
			if err := addDupes(ctx, req, res, r, tag, em); err != nil {
				return nil, err
			}
		}
		sumFR, sumNL, sumEN = append(sumFR, fr), append(sumNL, nl), append(sumEN, en)
		if !r.Admin && req.Profile != "partage" {
			res.Gaps = append(res.Gaps, suite.Gap{Reason: suite.GapNotAdmin, Impact: suite.T3(
				v+" : sans droits administrateur, parcours des dossiers au lieu de la MFT (fichiers protégés non comptés).",
				v+": zonder beheerdersrechten worden de mappen doorlopen in plaats van de MFT (beschermde bestanden niet meegeteld).",
				v+": without administrator rights, folder walk instead of the MFT (protected files not counted).")})
		}
	}
	if len(sumFR) == 0 {
		sumFR, sumNL, sumEN = []string{"Aucun volume analysé."}, []string{"Geen volume geanalyseerd."}, []string{"No volume scanned."}
	}
	res.Summary = suite.T3(strings.Join(sumFR, "\n"), strings.Join(sumNL, "\n"), strings.Join(sumEN, "\n"))
	return res, nil
}

func volumeTag(root string) string {
	t := strings.Trim(root, `\/:`)
	if t == "" {
		return "racine"
	}
	return strings.NewReplacer(`\`, "_", "/", "_", ":", "").Replace(t)
}

// write produces the native reports of one volume (summary sized).
func write(req *suite.Request, a *analysis.Analysis, tag string, top int) error {
	data := report.Build(a, report.Options{Lang: req.ReportLang, Top: top, FindingItems: 20, TreemapNodes: 1500})
	files := map[string]func(*os.File) error{
		"cadastre-" + tag + ".html": func(f *os.File) error { return report.WriteHTML(f, data) },
		"cadastre-" + tag + ".md":   func(f *os.File) error { return report.WriteMarkdown(f, data) },
		"cadastre-" + tag + ".json": func(f *os.File) error { return report.WriteJSON(f, data) },
	}
	for name, fn := range files {
		f, err := os.Create(filepath.Join(req.Out, name))
		if err != nil {
			return err
		}
		err = fn(f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	if req.ParamBool("snapshot", false) {
		return snapshot.Save(filepath.Join(req.Out, "cadastre-"+tag+".cad"), a.Result)
	}
	return nil
}

const gib = 1 << 30

// freeSeverity rates the free space of a volume.
func freeSeverity(v volume.Info) suite.Severity {
	if v.Total == 0 {
		return ""
	}
	pct := 100 * v.Free / v.Total
	switch {
	case pct < 5 || v.Free < 2*gib:
		return suite.SevHigh
	case pct < 15:
		return suite.SevMedium
	}
	return ""
}

func addFindings(res *suite.Result, a *analysis.Analysis, tag string, top int, em *suite.Emitter) (string, string, string) {
	v := a.Result.Volume
	ref := "cadastre-" + tag + ".html"
	add := func(f suite.Finding) {
		f.Ref = ref
		res.Counts.Add(f.Severity)
		res.Findings = append(res.Findings, f)
		em.Finding(f)
	}
	if sev := freeSeverity(v); sev != "" {
		add(suite.Finding{ID: "CAD-FREE-" + strings.ToUpper(tag), Severity: sev, TitleKey: "free_space",
			Params: map[string]string{"volume": v.Root, "free": fmt.Sprint(v.Free), "total": fmt.Sprint(v.Total)},
			Title: suite.T3(
				fmt.Sprintf("%s : espace libre faible (%s sur %s)", v.Root, units.Bytes(v.Free, "fr"), units.Bytes(v.Total, "fr")),
				fmt.Sprintf("%s: weinig vrije ruimte (%s van %s)", v.Root, units.Bytes(v.Free, "nl"), units.Bytes(v.Total, "nl")),
				fmt.Sprintf("%s: low free space (%s of %s)", v.Root, units.Bytes(v.Free, "en"), units.Bytes(v.Total, "en"))),
			Hint: suite.T3("Voir les plus gros consommateurs et les fichiers fantômes dans le rapport ; le nettoyage se fait avec Purge (suite Établi), jamais depuis la console d'audit.",
				"Zie de grootste verbruikers en de spookbestanden in het rapport; opruimen gebeurt met Purge (Établi-suite), nooit vanuit de auditconsole.",
				"See the largest consumers and ghost files in the report; cleanup is done with Purge (Établi suite), never from the audit console.")})
	}
	fr := report.Build(a, report.Options{Lang: "fr", Top: 1, FindingItems: 1, TreemapNodes: 1})
	nl := report.Build(a, report.Options{Lang: "nl", Top: 1, FindingItems: 1, TreemapNodes: 1})
	en := report.Build(a, report.Options{Lang: "en", Top: 1, FindingItems: 1, TreemapNodes: 1})
	enByID, nlByID := map[string]report.FindingData{}, map[string]report.FindingData{}
	for _, f := range en.Findings {
		enByID[f.ID] = f
	}
	for _, f := range nl.Findings {
		nlByID[f.ID] = f
	}
	var reclaim uint64
	for _, f := range fr.Findings {
		if f.Size == 0 || f.Unavailable {
			continue
		}
		e, n := enByID[f.ID], nlByID[f.ID]
		sev := suite.SevInfo
		if f.Reclaimable {
			reclaim += f.Reclaim
			if f.Reclaim >= 5*gib {
				sev = suite.SevLow
			}
		}
		add(suite.Finding{ID: "CAD-" + strings.ToUpper(f.ID) + "-" + strings.ToUpper(tag), Severity: sev, TitleKey: "rule." + f.ID,
			Params: map[string]string{"volume": v.Root, "size": fmt.Sprint(f.Size), "files": fmt.Sprint(f.Files), "risk": f.Risk},
			Title: suite.T3(fmt.Sprintf("%s : %s (%s)", v.Root, f.Title, units.Bytes(f.Size, "fr")),
				fmt.Sprintf("%s: %s (%s)", v.Root, n.Title, units.Bytes(f.Size, "nl")),
				fmt.Sprintf("%s: %s (%s)", v.Root, e.Title, units.Bytes(f.Size, "en"))),
			Hint: suite.T3(f.Advice, n.Advice, e.Advice)})
	}
	return fmt.Sprintf("%s : %s libres sur %s ; %s récupérables (fichiers fantômes) ; %s fichiers analysés.",
			v.Root, units.Bytes(v.Free, "fr"), units.Bytes(v.Total, "fr"), units.Bytes(reclaim, "fr"), units.Count(fr.Totals.Files, "fr")),
		fmt.Sprintf("%s: %s vrij van %s; %s terug te winnen (spookbestanden); %s bestanden geanalyseerd.",
			v.Root, units.Bytes(v.Free, "nl"), units.Bytes(v.Total, "nl"), units.Bytes(reclaim, "nl"), units.Count(nl.Totals.Files, "nl")),
		fmt.Sprintf("%s: %s free of %s; %s reclaimable (ghost files); %s files scanned.",
			v.Root, units.Bytes(v.Free, "en"), units.Bytes(v.Total, "en"), units.Bytes(reclaim, "en"), units.Count(en.Totals.Files, "en"))
}

// writeSelection écrit la sélection de nettoyage suggérée (règles vertes
// seulement, actions officielles comprises ; jamais d'orange ni de rouge)
// d'un volume, revérifiée sur le disque, au format cleanup-selection/1.
func writeSelection(path string, a *analysis.Analysis) error {
	admin := volume.IsAdmin()
	running, _ := sysinfo.RunningProcesses()
	env := clean.Env{Admin: admin, Running: running}
	est := clean.EstimateReclaim(a, env)
	sel := clean.Selection{Rules: clean.Suggested(a, est, false), Official: true}
	plan := clean.Build(a, sel, env)
	clean.Prepare(plan, clean.OSFS{})
	host, _ := os.Hostname()
	return clean.ToSelection(plan, host, cli.Version, false).Save(path)
}
