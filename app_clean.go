package main

import (
	"errors"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/maxb1906/cadastre/internal/analysis"
	"github.com/maxb1906/cadastre/internal/clean"
	"github.com/maxb1906/cadastre/internal/cli"
	"github.com/maxb1906/cadastre/internal/i18n"
	"github.com/maxb1906/cadastre/internal/report"
	"github.com/maxb1906/cadastre/internal/sysinfo"
	"github.com/maxb1906/cadastre/internal/volume"
)

// cleanState holds the cleanup plans of the session. Cadastre never deletes
// anything: a plan is checked on the disk then exported for Purge.
type cleanState struct {
	mu    sync.Mutex
	plans map[string]*clean.Plan
	multi map[string]*multiPlan
}

// CleanRequest is the selection sent by the interface.
type CleanRequest struct {
	Rules    []string `json:"rules"`
	Entries  []uint32 `json:"entries"`
	Mode     string   `json:"mode"`
	Official bool     `json:"official"`
}

// SkipGroup gathers left-out items by reason.
type SkipGroup struct {
	Reason   string   `json:"reason"`
	Label    string   `json:"label"`
	Count    int      `json:"count"`
	Alloc    uint64   `json:"alloc"`
	Examples []string `json:"examples"`
}

// OfficialView is an official action of a plan.
type OfficialView struct {
	Rule         string   `json:"rule"`
	Title        string   `json:"title"`
	Risk         string   `json:"risk"`
	Commands     []string `json:"commands"`
	Items        int      `json:"items"`
	Alloc        uint64   `json:"alloc"`
	RestorePoint bool     `json:"restorePoint"`
	Targets      []string `json:"targets"`
}

// ActionView is one concrete action of the confirmation screen: the files
// of a rule deleted by Cadastre, or a rule's official action.
type ActionView struct {
	clean.Action
	Title        string   `json:"title"`
	Official     string   `json:"official,omitempty"` // official action title
	Commands     []string `json:"commands,omitempty"`
	Targets      []string `json:"targets,omitempty"`
	RestorePoint bool     `json:"restorePoint,omitempty"`
}

// PlanView is the confirmation screen (the mandatory dry-run).
type PlanView struct {
	ID           string         `json:"id"`
	Mode         string         `json:"mode"`
	Files        int            `json:"files"`
	Bytes        uint64         `json:"bytes"`
	Orange       bool           `json:"orange"`
	FromSnapshot bool           `json:"fromSnapshot"`
	Items        []clean.Item   `json:"items"` // first files, for display
	MoreItems    int            `json:"moreItems"`
	Skipped      []SkipGroup    `json:"skipped"`
	Official     []OfficialView `json:"official"`
	Actions      []ActionView   `json:"actions"`
	RestorePoint bool           `json:"restorePoint"`
}

// PlanClean builds the plan of a selection and runs the mandatory dry-run
// (every item is checked on disk).
func (a *App) PlanClean(req CleanRequest) (*PlanView, error) {
	cur, err := a.current()
	if err != nil {
		return nil, err
	}
	return a.planView(cur, clean.Selection{Rules: req.Rules, Entries: req.Entries, Mode: req.Mode, Official: req.Official}), nil
}

// planView builds, checks on disk and keeps the plan of a selection, and
// returns its confirmation screen.
func (a *App) planView(cur *analysis.Analysis, sel clean.Selection) *PlanView {
	running, _ := sysinfo.RunningProcesses()
	p := clean.Build(cur, sel, clean.Env{Admin: volume.IsAdmin(), Running: running})
	clean.Prepare(p, clean.OSFS{})
	a.clean.mu.Lock()
	if a.clean.plans == nil {
		a.clean.plans = map[string]*clean.Plan{}
	}
	a.clean.plans[p.ID] = p
	a.clean.mu.Unlock()

	v := &PlanView{ID: p.ID, Mode: p.Mode, Files: p.Files, Bytes: p.Bytes, Orange: p.Orange, FromSnapshot: p.FromSnapshot}
	for _, it := range p.Items {
		if it.Dir && !it.Reparse {
			continue
		}
		if len(v.Items) >= 2000 {
			v.MoreItems++
			continue
		}
		v.Items = append(v.Items, it)
	}
	groups := map[string]*SkipGroup{}
	for _, s := range p.Skipped {
		g := groups[s.Reason]
		if g == nil {
			g = &SkipGroup{Reason: s.Reason, Label: i18n.T(a.lang, "clean.reason."+s.Reason)}
			groups[s.Reason] = g
		}
		g.Count++
		g.Alloc += s.Alloc
		if len(g.Examples) < 15 && s.Path != "" {
			g.Examples = append(g.Examples, s.Path)
		}
	}
	for _, g := range groups {
		v.Skipped = append(v.Skipped, *g)
	}
	sort.Slice(v.Skipped, func(i, j int) bool { return v.Skipped[i].Count > v.Skipped[j].Count })
	for _, o := range p.Official {
		ov := OfficialView{Rule: o.Rule, Title: o.Title.In(a.lang), Risk: o.Risk, Items: len(o.Items), Alloc: o.Alloc, RestorePoint: o.RestorePoint, Targets: o.Targets}
		for _, c := range o.Commands {
			if c == nil {
				ov.Commands = append(ov.Commands, "→ "+i18n.T(a.lang, "clean.files_tab")+" ("+itoa(len(o.Items))+")")
				continue
			}
			ov.Commands = append(ov.Commands, joinArgs(c))
		}
		v.RestorePoint = v.RestorePoint || o.RestorePoint
		v.Official = append(v.Official, ov)
	}
	for _, ac := range p.Actions() {
		av := ActionView{Action: ac, Title: i18n.T(a.lang, "clean.group.manual")}
		if r, ok := cur.Catalog.Get(ac.Rule); ok {
			av.Title = r.Title.In(a.lang)
		}
		if ac.Kind == clean.ActionOfficial {
			for _, ov := range v.Official {
				if ov.Rule == ac.Rule {
					av.Official, av.Commands, av.Targets, av.RestorePoint = ov.Title, ov.Commands, ov.Targets, ov.RestorePoint
				}
			}
		}
		v.Actions = append(v.Actions, av)
	}
	return v
}

func joinArgs(c []string) string {
	out := ""
	for k, s := range c {
		if k > 0 {
			out += " "
		}
		out += s
	}
	return out
}

func itoa(n int) string {
	return report.Itoa(n)
}

// ExportSelection writes the checked plan as a cleanup selection for Purge
// (socle/cleanup), through a save dialog, and returns the path. Orange
// items and official actions are only exported with the explicit
// confirmation.
func (a *App) ExportSelection(planID string, confirmOrange bool) (string, error) {
	a.clean.mu.Lock()
	p := a.clean.plans[planID]
	a.clean.mu.Unlock()
	if p == nil {
		return "", errors.New(i18n.T(a.lang, "clean.reason.not_prepared"))
	}
	return a.saveSelections([]*clean.Plan{p}, confirmOrange)
}

// saveSelections asks for the file and writes one selection per volume
// (suffix _C, _D… when several volumes are exported together).
func (a *App) saveSelections(plans []*clean.Plan, confirmOrange bool) (string, error) {
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           i18n.T(a.lang, "clean.export"),
		DefaultFilename: "cadastre-selection-" + time.Now().Format("20060102-1504") + ".json",
		Filters:         []wruntime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	host, _ := os.Hostname()
	var written []string
	for _, p := range plans {
		out := path
		if len(plans) > 1 {
			out = strings.TrimSuffix(path, ".json") + "_" + strings.TrimRight(strings.ReplaceAll(p.Root, ":", ""), `\/`) + ".json"
		}
		if err := clean.ToSelection(p, host, cli.Version, confirmOrange).Save(out); err != nil {
			return "", err
		}
		written = append(written, out)
	}
	return strings.Join(written, ", "), nil
}
