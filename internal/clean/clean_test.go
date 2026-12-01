package clean

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/cadastre/internal/analysis"
	"github.com/maxb1906/cadastre/internal/engine"
	"github.com/maxb1906/cadastre/internal/rules"
)

type testVol struct {
	root string
	t    *testing.T
}

func (v testVol) mk(rel string, size int, age time.Duration) string {
	p := filepath.Join(v.root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, bytes.Repeat([]byte{'x'}, size), 0o644); err != nil {
		v.t.Fatal(err)
	}
	if age > 0 {
		old := time.Now().Add(-age)
		os.Chtimes(p, old, old)
	}
	return p
}

func newVolume(t *testing.T) testVol {
	if runtime.GOOS == "windows" {
		// The fixture is a temp folder used as a fake volume root, with
		// POSIX links and permissions: on Windows the rules are relative to
		// the real volume (C:\). Real cleanups on Windows are covered by
		// integration_windows_test.go on the test VHDX.
		t.Skip("fake volume root: POSIX only, see integration_windows_test.go")
	}
	v := testVol{root: t.TempDir(), t: t}
	week := 10 * 24 * time.Hour
	v.mk("Windows/Temp/old1.tmp", 1000, week)
	v.mk("Windows/Temp/sub/old2.tmp", 2000, week)
	v.mk("Windows/Temp/fresh.tmp", 3000, 0)
	v.mk("Windows/WinSxS/amd64_a/a.dll", 4000, 0)
	v.mk("Windows/System32/kernel.dll", 5000, 0)
	v.mk("Windows/MEMORY.DMP", 6000, 0)
	v.mk("Users/bob/Videos/film.mp4", 7000, 0)
	v.mk("Users/bob/proj/node_modules/lib/big.js", 11<<20, 0)
	v.mk("Users/bob/proj/node_modules/lib/small.js", 100, 0)
	v.mk("pagefile.sys", 800, 0)
	v.mk("data/keep.txt", 10, 0)
	os.Symlink(filepath.Join(v.root, "data"), filepath.Join(v.root, "Users/bob/link-to-data"))
	return v
}

func analyze(t *testing.T, root string) *analysis.Analysis {
	res, err := engine.Scan(context.Background(), root, engine.Options{Engine: engine.EngineWalk})
	if err != nil {
		t.Fatal(err)
	}
	return analysis.Run(res, rules.MustBuiltin(), analysis.Options{NoSystem: true})
}

func reasons(p *Plan) map[string]int {
	m := map[string]int{}
	for _, s := range p.Skipped {
		m[s.Reason]++
	}
	return m
}

func sortedPaths(items []Item) string {
	s := strings.Split(paths(items), ",")
	sort.Strings(s)
	return strings.Join(s, ",")
}

func paths(items []Item) string {
	var out []string
	for _, it := range items {
		out = append(out, filepath.Base(it.Path))
	}
	return strings.Join(out, ",")
}

func TestPlanGuardrails(t *testing.T) {
	v := newVolume(t)
	a := analyze(t, v.root)
	ix := a.Result.Index
	find := func(rel string) uint32 {
		i, ok := ix.Find(rel)
		if !ok {
			t.Fatalf("%s not indexed", rel)
		}
		return i
	}
	env := Env{Admin: true}

	// Temp only allows permanent deletion.
	p := Build(a, Selection{Rules: []string{"temp"}}, env)
	if len(p.Items) != 0 || reasons(p)[ReasonNeedPermanent] != 2 {
		t.Errorf("recycle mode on temp: items=%s skipped=%v", paths(p.Items), reasons(p))
	}
	p = Build(a, Selection{Rules: []string{"temp"}, Mode: ModePermanent}, env)
	// Files of different folders: their order follows the directory listing.
	if sortedPaths(p.Items) != "old1.tmp,old2.tmp" || p.Files != 2 || p.Orange {
		t.Errorf("temp permanent: %s files=%d", paths(p.Items), p.Files)
	}
	// Without admin, system rules are greyed out.
	if p := Build(a, Selection{Rules: []string{"temp"}, Mode: ModePermanent}, Env{}); len(p.Items) != 0 || reasons(p)[ReasonAdmin] == 0 {
		t.Errorf("temp without admin: %v", reasons(p))
	}
	// Red rule: never deleted; official only when asked.
	p = Build(a, Selection{Rules: []string{"component-store"}}, env)
	if len(p.Items) != 0 || len(p.Official) != 0 || reasons(p)[ReasonOfficialOnly] != 1 {
		t.Errorf("WinSxS: items=%d official=%d %v", len(p.Items), len(p.Official), reasons(p))
	}
	p = Build(a, Selection{Rules: []string{"component-store"}, Official: true}, env)
	if len(p.Items) != 0 || len(p.Official) != 1 || len(p.Official[0].Items) != 0 || p.Official[0].Commands[0][0] != "Dism.exe" {
		t.Errorf("WinSxS official: %+v", p.Official)
	}
	// Report-only rule.
	if p := Build(a, Selection{Rules: []string{"pagefile"}}, env); len(p.Items) != 0 || reasons(p)[ReasonReportOnly] != 1 {
		t.Errorf("pagefile: %v", reasons(p))
	}
	// Whole node_modules: files first, then folders deepest first.
	p = Build(a, Selection{Rules: []string{"node-modules"}}, env)
	if paths(p.Items) != "big.js,small.js,lib,node_modules" {
		t.Errorf("node_modules order: %s", paths(p.Items))
	}
	// Manual selections: blacklist without rule exception.
	p = Build(a, Selection{Entries: []uint32{
		find("Windows/Temp/fresh.tmp"), find("Windows/System32/kernel.dll"), find("pagefile.sys"),
		find("Users/bob"), find("Users/bob/Videos/film.mp4"), find("Users/bob/link-to-data"), ix.Root,
	}}, env)
	r := reasons(p)
	if paths(p.Items) != "film.mp4,link-to-data" || !p.Orange || r[ReasonWindows] != 1 || r[ReasonSystem] != 1 ||
		r[ReasonSystemFile] != 1 || r[ReasonProfile] != 1 || r[ReasonVolumeRoot] != 1 {
		t.Errorf("manual: items=%s reasons=%v", paths(p.Items), r)
	}
	if !p.Items[1].Reparse {
		t.Error("link must be flagged as reparse point")
	}
	// Ancestor already selected: no duplicate.
	p = Build(a, Selection{Entries: []uint32{find("Users/bob/proj"), find("Users/bob/proj/node_modules/lib/big.js")}}, env)
	if strings.Count(paths(p.Items), "big.js") != 1 {
		t.Errorf("duplicate: %s", paths(p.Items))
	}
}

func TestPlaceholders(t *testing.T) {
	if got := expandPlaceholders("{logname}", `C:\Windows\System32\winevt\Logs\Microsoft-Windows-Foo%4Operational.evtx`, `C:\`); got != "Microsoft-Windows-Foo/Operational" {
		t.Errorf("logname %q", got)
	}
	if got := expandPlaceholders("Optimize-VHD -Path {path_ps}", `D:\VMs\it's.vhdx`, `D:\`); got != `Optimize-VHD -Path 'D:\VMs\it''s.vhdx'` {
		t.Errorf("path_ps %q", got)
	}
	if got := expandPlaceholders("/d {drive}", "", `C:\`); got != "/d C:" {
		t.Errorf("drive %q", got)
	}
}

// The actions of a plan account for every byte of its total, official
// actions included (they hold no item in p.Items).
func TestPlanActions(t *testing.T) {
	v := newVolume(t)
	a := analyze(t, v.root)
	ix := a.Result.Index
	film, ok := ix.Find("Users/bob/Videos/film.mp4")
	if !ok {
		t.Fatal("film.mp4 not indexed")
	}
	p := Build(a, Selection{Rules: []string{"memory-dumps", "node-modules", "component-store"}, Entries: []uint32{film}, Official: true, Mode: ModePermanent}, Env{Admin: true})
	check := func(stage string) {
		var sum uint64
		kinds := map[string]Action{}
		for _, ac := range p.Actions() {
			sum += ac.Bytes
			kinds[ac.Rule] = ac
		}
		if sum != p.Bytes {
			t.Errorf("%s: actions sum %d, plan bytes %d", stage, sum, p.Bytes)
		}
		// DISM's gain is unknown: shown, never counted in the total.
		if ac := kinds["component-store"]; ac.Kind != ActionOfficial || ac.Bytes != 0 || !ac.NoGain || ac.Found == 0 || ac.Files != 0 {
			t.Errorf("%s: WinSxS action %+v", stage, ac)
		}
		if ac := kinds["node-modules"]; ac.Kind != ActionDelete || ac.Files != 2 {
			t.Errorf("%s: node_modules action %+v", stage, ac)
		}
		if ac := kinds[""]; ac.Kind != ActionDelete || ac.Files != 1 || ac.Bytes == 0 {
			t.Errorf("%s: manual action %+v", stage, ac)
		}
	}
	check("build")
	Prepare(p, OSFS{})
	check("prepare")
}

// The reclaimable estimate is what a cleanup really frees: the plan of every
// reclaimable rule, never configuration changes nor red rules.
func TestEstimateReclaim(t *testing.T) {
	v := newVolume(t)
	v.mk("hiberfil.sys", 9000, 0)
	a := analyze(t, v.root)
	if a.Finding("hibernation") == nil || a.Finding("component-store") == nil {
		t.Fatal("fixture: expected hibernation and WinSxS findings")
	}
	est := EstimateReclaim(a, Env{Admin: true})
	for _, id := range []string{"hibernation", "component-store", "pagefile"} {
		if est.ByRule[id] != 0 {
			t.Errorf("%s counted as reclaimable: %d", id, est.ByRule[id])
		}
	}
	if est.ByRule["temp"] == 0 || est.ByRule["node-modules"] == 0 || est.ByRule["memory-dumps"] == 0 {
		t.Errorf("missing rules: %v", est.ByRule)
	}
	// Only the aged temp files: the fresh one is not part of the finding.
	if est.PermanentOnly != est.ByRule["temp"] {
		t.Errorf("permanent only %d, temp %d", est.PermanentOnly, est.ByRule["temp"])
	}
	var sum uint64
	for _, b := range est.ByRule {
		sum += b
	}
	if sum != est.Total {
		t.Errorf("by rule %d, total %d", sum, est.Total)
	}
	// The cleanup screen of the same selection shows the same total.
	var ids []string
	for id := range est.ByRule {
		ids = append(ids, id)
	}
	if p := Build(a, Selection{Rules: ids, Mode: ModePermanent, Official: true}, Env{Admin: true}); p.Bytes != est.Total {
		t.Errorf("plan %d, estimate %d", p.Bytes, est.Total)
	}
	// Without administrator rights, system zones cannot be cleaned: their
	// space is not reclaimable.
	if na := EstimateReclaim(a, Env{}); na.ByRule["temp"] != 0 || na.ByRule["memory-dumps"] != 0 || na.ByRule["node-modules"] == 0 || na.Total >= est.Total || na.Total+na.AdminOnly != est.Total || est.AdminOnly != 0 {
		t.Errorf("without admin: %v (+%d admin)", na.ByRule, na.AdminOnly)
	}
}

func TestSuggested(t *testing.T) {
	v := newVolume(t)
	v.mk("hiberfil.sys", 9000, 0)
	v.mk("Windows/SoftwareDistribution/Download/x.esd", 700, 0)
	a := analyze(t, v.root)
	est := EstimateReclaim(a, Env{Admin: true})
	has := func(ids []string, id string) bool {
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}
	green := Suggested(a, est, false)
	for _, id := range []string{"temp", "node-modules", "memory-dumps"} {
		if !has(green, id) {
			t.Errorf("green suggestion misses %s: %v", id, green)
		}
	}
	for _, id := range []string{"windows-update-cache", "hibernation", "component-store", "pagefile"} {
		if has(green, id) {
			t.Errorf("green suggestion has %s", id)
		}
	}
	all := Suggested(a, est, true)
	if !has(all, "windows-update-cache") || has(all, "hibernation") || has(all, "component-store") {
		t.Errorf("with orange: %v", all)
	}
	// Without administrator rights, nothing in system zones is suggested.
	if na := Suggested(a, EstimateReclaim(a, Env{}), true); has(na, "temp") || has(na, "windows-update-cache") || !has(na, "node-modules") {
		t.Errorf("without admin: %v", na)
	}
}

func TestOfficialActionsExported(t *testing.T) {
	v := newVolume(t)
	v.mk("Windows/SoftwareDistribution/Download/a/pkg.cab", 5000, 0)
	v.mk("Windows/SoftwareDistribution/Download/b.esd", 6000, 0)
	a := analyze(t, v.root)
	p := Build(a, Selection{Rules: []string{"windows-update-cache", "component-store"}, Official: true, Mode: ModeRecycle}, Env{Admin: true})
	if len(p.Official) != 2 || len(p.Items) != 0 {
		t.Fatalf("official: %+v items=%s", p.Official, paths(p.Items))
	}
	Prepare(p, OSFS{})
	sel := ToSelection(p, "PC", "test", true)
	var cmds []string
	for _, o := range sel.Official {
		for _, c := range o.Commands {
			if c != nil {
				cmds = append(cmds, strings.Join(c, " "))
			}
		}
	}
	got := strings.Join(cmds, " | ")
	if got != "net stop wuauserv | net stop bits | net start bits | net start wuauserv | Dism.exe /Online /Cleanup-Image /StartComponentCleanup" {
		t.Errorf("commands: %s", got)
	}
	// Cadastre ne supprime rien : le cache est toujours là après l'export.
	if _, err := os.Stat(filepath.Join(v.root, "Windows/SoftwareDistribution/Download/b.esd")); err != nil {
		t.Error("Cadastre a modifié le disque")
	}
}

func TestSelectionExport(t *testing.T) {
	v := newVolume(t)
	a := analyze(t, v.root)
	p := Build(a, Selection{Rules: []string{"temp"}, Mode: ModePermanent}, Env{Admin: true, Now: time.Now()})
	Prepare(p, OSFS{})
	sel := ToSelection(p, "PC", "test", false)
	if sel.Format != "cleanup-selection/1" || len(sel.Items) == 0 {
		t.Fatalf("%+v", sel)
	}
	for _, it := range sel.Items {
		if it.Risk != "green" {
			t.Errorf("%+v", it)
		}
	}
	f := filepath.Join(t.TempDir(), "sel.json")
	if err := sel.Save(f); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if !json.Valid(b) {
		t.Fatal("JSON")
	}
}
