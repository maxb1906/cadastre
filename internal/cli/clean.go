package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/maxb1906/cadastre/internal/analysis"
	"github.com/maxb1906/cadastre/internal/clean"
	"github.com/maxb1906/cadastre/internal/engine"
	"github.com/maxb1906/cadastre/internal/i18n"
	"github.com/maxb1906/cadastre/internal/report"
	"github.com/maxb1906/cadastre/internal/rules"
	"github.com/maxb1906/cadastre/internal/sysinfo"
	"github.com/maxb1906/cadastre/internal/units"
	"github.com/maxb1906/cadastre/internal/volume"
)

// cleanOpts are the flags of "cadastre select".
type cleanOpts struct {
	apply, permanent, yesOrange, official, suggested bool
	out, engine                                      string
}

// runClean ("cadastre select", alias "clean"): Cadastre is read-only. It
// plans the selection, checks every item on the disk and exports it as a
// cleanup selection (socle/cleanup) for Purge, which deletes with its own
// safeguards (restore point, recycle bin, journal). With --suggested,
// several volumes may be given: each gets the suggested selection (rules
// whose space is really reclaimable, green only unless --yes-orange).
func runClean(ctx context.Context, env *Env, args []string) error {
	fs := newFlagSet(env, "select", "cli.clean.usage")
	var ruleIDs, paths, ruleFiles multiFlag
	var o cleanOpts
	fs.Var(&ruleIDs, "rule", i18n.T(env.Lang, "cli.flag.rule"))
	fs.Var(&paths, "path", i18n.T(env.Lang, "cli.flag.path"))
	fs.Var(&ruleFiles, "rules", i18n.T(env.Lang, "cli.flag.rules"))
	olderThan := fs.String("older-than", "", i18n.T(env.Lang, "cli.flag.olderthan"))
	fs.BoolVar(&o.suggested, "suggested", false, i18n.T(env.Lang, "cli.flag.suggested"))
	fs.BoolVar(&o.apply, "apply", false, i18n.T(env.Lang, "cli.flag.apply"))
	fs.BoolVar(&o.permanent, "permanent", false, i18n.T(env.Lang, "cli.flag.permanent"))
	fs.BoolVar(&o.yesOrange, "yes-orange", false, i18n.T(env.Lang, "cli.flag.yesorange"))
	fs.BoolVar(&o.official, "official", false, i18n.T(env.Lang, "cli.flag.official"))
	fs.StringVar(&o.out, "out", "", i18n.T(env.Lang, "cli.flag.selout"))
	fs.StringVar(&o.engine, "engine", "auto", i18n.T(env.Lang, "cli.flag.engine"))
	listRules := fs.Bool("list-rules", false, i18n.T(env.Lang, "cli.flag.listrules"))
	pos, err := parseFlags(fs, args)
	if err != nil {
		return errUsage
	}
	if o.apply {
		fmt.Fprintln(env.Stderr, i18n.T(env.Lang, "clean.moved_to_purge"))
		return errUsage
	}
	cat, err := rules.Load(ruleFiles...)
	if err != nil {
		return err
	}
	if *listRules {
		return printRules(env, cat)
	}
	switch {
	case o.suggested && (len(pos) == 0 || len(ruleIDs) > 0 || len(paths) > 0 || *olderThan != ""):
		fs.Usage()
		return errUsage
	case !o.suggested && (len(pos) != 1 || len(ruleIDs) == 0 && len(paths) == 0):
		fs.Usage()
		return errUsage
	}
	sel := clean.Selection{Rules: ruleIDs, Official: o.official, Mode: clean.ModeRecycle}
	if o.permanent {
		sel.Mode = clean.ModePermanent
	}
	for _, id := range ruleIDs {
		if _, ok := cat.Get(id); !ok {
			return fmt.Errorf("%s: %s", i18n.T(env.Lang, "clean.reason.unknown_rule"), id)
		}
	}
	if *olderThan != "" {
		age, err := units.ParseAge(*olderThan)
		if err != nil {
			return err
		}
		sel.OlderThan = map[string]time.Duration{}
		for _, id := range ruleIDs {
			sel.OlderThan[id] = age
		}
	}
	many := len(pos) > 1
	for k, target := range pos {
		if many {
			if k > 0 {
				fmt.Fprintln(env.Stdout)
			}
			fmt.Fprintf(env.Stdout, "━━ %s ━━\n", target)
		}
		if err := cleanVolume(ctx, env, cat, sel, paths, o, target, many); err != nil {
			if !many {
				return err
			}
			// One failing volume does not stop the others.
			fmt.Fprintf(env.Stderr, "%s: %v\n", target, err)
		}
	}
	return nil
}

// cleanVolume scans one volume, plans its cleanup, prints the simulation and
// runs it when --apply is given.
func cleanVolume(ctx context.Context, env *Env, cat *rules.Catalog, sel clean.Selection, paths []string, o cleanOpts, target string, many bool) error {
	// A fresh scan: a cleanup never relies on an old view of the disk.
	res, err := engine.Scan(ctx, target, engine.Options{Engine: o.engine})
	if err != nil {
		return err
	}
	a := analysis.Run(res, cat, analysis.Options{OlderThan: sel.OlderThan})
	admin := volume.IsAdmin()
	if o.suggested {
		est := clean.EstimateReclaim(a, clean.Env{Admin: admin})
		sel.Rules = clean.Suggested(a, est, o.yesOrange)
		// Rules with an official action go through it, as in the interface.
		sel.Official = true
		fmt.Fprintln(env.Stdout, i18n.T(env.Lang, "clean.suggested_line", units.Bytes(est.Total, env.Lang), len(sel.Rules)))
		if est.AdminOnly > 0 {
			fmt.Fprintln(env.Stdout, i18n.T(env.Lang, "clean.admin_more", units.Bytes(est.AdminOnly, env.Lang)))
		}
		if len(sel.Rules) == 0 {
			fmt.Fprintln(env.Stdout, i18n.T(env.Lang, "clean.no_items"))
			return nil
		}
	}
	for _, p := range paths {
		i, ok := res.Index.Find(p)
		if !ok {
			// Another name of a hard-linked file: deleting that name alone
			// would free nothing, and Cadastre deletes files by the name it
			// indexed. Say so rather than "no longer exists".
			if j, isLink := res.Index.FindLink(p); isLink {
				return fmt.Errorf("%s", i18n.T(env.Lang, "clean.hardlink_name", p, res.Index.Path(j)))
			}
			return fmt.Errorf("%s: %s", i18n.T(env.Lang, "clean.reason.gone"), p)
		}
		sel.Entries = append(sel.Entries, i)
	}
	running, _ := sysinfo.RunningProcesses()
	plan := clean.Build(a, sel, clean.Env{Admin: admin, Running: running})
	clean.Prepare(plan, clean.OSFS{})
	printPlan(env, plan)
	tag := volumeTag(res.Volume.Root)

	if len(plan.Items) == 0 && len(plan.Official) == 0 {
		fmt.Fprintln(env.Stdout, i18n.T(env.Lang, "clean.no_items"))
		return nil
	}
	if plan.Orange && !o.yesOrange {
		fmt.Fprintln(env.Stdout, i18n.T(env.Lang, "clean.need_orange"))
	}
	host, _ := os.Hostname()
	sel2 := clean.ToSelection(plan, host, Version, o.yesOrange)
	out := o.out
	if out == "" {
		out = "cadastre-selection.json"
	}
	out = suffixed(out, tag, many)
	if err := sel2.Save(out); err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, i18n.T(env.Lang, "clean.exported", out, len(sel2.Items), units.Bytes(sel2.Alloc(), env.Lang)))
	fmt.Fprintln(env.Stdout, i18n.T(env.Lang, "clean.export_hint", out))
	return nil
}

func printPlan(env *Env, p *clean.Plan) {
	l := env.Lang
	tr := i18n.Printer{Lang: l}
	fmt.Fprintln(env.Stdout, tr.T("clean.dryrun", units.Count(uint64(p.Files), l), units.Bytes(p.Bytes, l))+" · "+tr.T("clean.mode."+p.Mode))
	tw := tabwriter.NewWriter(env.Stdout, 0, 0, 2, ' ', 0)
	shown := 0
	for _, it := range p.Items {
		if it.Dir {
			continue
		}
		if shown++; shown > 40 {
			fmt.Fprintf(tw, "  %s\n", tr.T("clean.more", p.Files-40))
			break
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", report.RiskMark(it.Risk), units.Bytes(it.Alloc, l), it.Path)
	}
	tw.Flush()
	for _, o := range p.Official {
		fmt.Fprintf(env.Stdout, "  ⚙ %s\n", tr.T("clean.official_line", o.Rule, o.Title.In(l)))
		for _, c := range o.Commands {
			if c == nil {
				fmt.Fprintf(env.Stdout, "      → %d %s\n", len(o.Items), strings.ToLower(tr.T("clean.files_tab")))
			} else {
				fmt.Fprintf(env.Stdout, "      > %s\n", strings.Join(c, " "))
			}
		}
	}
	if len(p.Skipped) > 0 {
		fmt.Fprintln(env.Stdout, tr.T("clean.skipped_title", len(p.Skipped)))
		by := map[string]int{}
		for _, s := range p.Skipped {
			by[s.Reason]++
		}
		keys := make([]string, 0, len(by))
		for k := range by {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(a, b int) bool { return by[keys[a]] > by[keys[b]] })
		for _, k := range keys {
			fmt.Fprintf(env.Stdout, "  %5d  %s\n", by[k], tr.T("clean.reason."+k))
		}
	}
}

func printRules(env *Env, cat *rules.Catalog) error {
	tw := tabwriter.NewWriter(env.Stdout, 0, 0, 2, ' ', 0)
	for _, r := range cat.Rules {
		action := i18n.T(env.Lang, "rep.clean.none")
		switch {
		case r.Deletable():
			action = i18n.T(env.Lang, "rep.clean.delete")
		case r.Clean == rules.CleanOfficial:
			action = i18n.T(env.Lang, "rep.clean.official", r.Official.Title.In(env.Lang))
		}
		fmt.Fprintf(tw, "%s %s\t%s\t%s\n", report.RiskMark(r.Risk), r.ID, r.Title.In(env.Lang), action)
	}
	return tw.Flush()
}
