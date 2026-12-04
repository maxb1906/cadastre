package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/maxb1906/cadastre/internal/dupes"
	"github.com/maxb1906/cadastre/internal/engine"
	"github.com/maxb1906/cadastre/internal/i18n"
	"github.com/maxb1906/cadastre/internal/units"
)

// runDupes : « cadastre doublons <cible> » — recherche de fichiers en double
// (taille, empreinte partielle, SHA-256), lecture seule ; export facultatif
// d'une sélection cleanup-selection/1 pour Purge.
func runDupes(ctx context.Context, env *Env, args []string) error {
	fs := newFlagSet(env, "doublons", "cli.dupes.usage")
	minSize := fs.String("min-size", "1M", i18n.T(env.Lang, "cli.flag.dupes_min"))
	maxRead := fs.String("max-read", "0", i18n.T(env.Lang, "cli.flag.dupes_max"))
	top := fs.Int("top", 20, i18n.T(env.Lang, "cli.flag.top"))
	jsonOut := fs.String("json", "", i18n.T(env.Lang, "cli.flag.json"))
	sel := fs.String("selection", "", i18n.T(env.Lang, "cli.flag.dupes_sel"))
	pos, err := parseFlags(fs, args)
	if err != nil || len(pos) != 1 {
		if err == nil {
			fs.Usage()
		}
		return errUsage
	}
	min, err1 := units.ParseSize(*minSize)
	budget, err2 := units.ParseSize(*maxRead)
	if err1 != nil || err2 != nil {
		fs.Usage()
		return errUsage
	}
	p := i18n.Printer{Lang: env.Lang}
	r, err := engine.Scan(ctx, pos[0], engine.Options{Engine: engine.EngineWalk})
	if err != nil {
		return err
	}
	res, err := dupes.Find(ctx, dupes.FromIndex(r.Index, min), dupes.Options{MinSize: min, MaxRead: budget})
	if err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, p.T("dupes.summary", len(res.Groups), units.Bytes(res.Reclaim, env.Lang), units.Count(uint64(res.Candidates), env.Lang)))
	for i, g := range res.Groups {
		if i >= *top {
			break
		}
		fmt.Fprintf(env.Stdout, "  %s × %d  (%s)\n", units.Bytes(g.Size, env.Lang), len(g.Files), p.T("dupes.reclaim", units.Bytes(g.Reclaim, env.Lang)))
		for _, f := range g.Files {
			fmt.Fprintf(env.Stdout, "      %s\n", f.Path)
		}
	}
	if res.Truncated {
		fmt.Fprintln(env.Stdout, p.T("dupes.truncated"))
	}
	if res.Errors > 0 {
		fmt.Fprintln(env.Stdout, p.T("dupes.errors", res.Errors))
	}
	if *jsonOut != "" {
		b, _ := json.MarshalIndent(res, "", " ")
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			return err
		}
		fmt.Fprintln(env.Stdout, p.T("cli.written", *jsonOut))
	}
	if *sel != "" {
		host, _ := os.Hostname()
		if err := res.Selection(host, Version, r.Volume.Root).Save(*sel); err != nil {
			return err
		}
		fmt.Fprintln(env.Stdout, p.T("cli.written", *sel))
	}
	return nil
}
