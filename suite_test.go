package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/cleanup"
	"github.com/maxb1906/socle/v2/suite/conformance"
)

// TestSuiteConformance checks "cadastre suite" with the suite kit, on a
// small folder (the real system drive is scanned by the Windows CI).
func TestSuiteConformance(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the exe")
	}
	dir := t.TempDir()
	for i, n := range []string{"a.txt", "b/c.log", "b/d.tmp"} {
		p := filepath.Join(dir, n)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(strings.Repeat("x", 1000*(i+1))), 0o644)
	}
	exe := conformance.Build(t, ".", "")
	r := conformance.Test(t, conformance.Options{Command: []string{exe}, Tool: "cadastre", Params: map[string]any{"volumes": dir, "snapshot": true}})
	if len(r.Results) != 1 || len(r.Results[0].Artifacts) != 4 {
		t.Fatalf("result: %+v", r.Results)
	}
}

// TestSuiteSelection : le profil « selection » écrit en plus une sélection
// cleanup-selection/1 valide (rien n'est supprimé).
func TestSuiteSelection(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the exe")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "a.tmp")
	_ = os.WriteFile(p, []byte("x"), 0o644)
	exe := conformance.Build(t, ".", "")
	out := t.TempDir()
	params := filepath.Join(t.TempDir(), "p.json")
	_ = os.WriteFile(params, []byte(`{"volumes": "`+filepath.ToSlash(dir)+`"}`), 0o644)
	cmd := exec.Command(exe, "suite", "run", "--profile", "selection", "--out", out, "--data", t.TempDir(), "--params", params)
	if b, err := cmd.CombinedOutput(); err != nil {
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() > 2 {
			t.Fatalf("%v\n%s", err, b)
		}
	}
	sel, err := cleanup.Load(filepath.Join(out, "cadastre-selection.json"))
	if err != nil {
		t.Fatal(err)
	}
	if sel.Format != cleanup.Format || sel.Tool != "cadastre" {
		t.Fatalf("%+v", sel)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("fichier supprimé")
	}
}

// TestSuitePartage : profil « partage » sur un dossier avec doublons.
func TestSuitePartage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the exe")
	}
	dir := t.TempDir()
	data := []byte(strings.Repeat("doublon ", 300000))
	for _, n := range []string{"a/devis.pdf", "b/devis (2).pdf"} {
		p := filepath.Join(dir, n)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, data, 0o644)
	}
	exe := conformance.Build(t, ".", "")
	r := conformance.Test(t, conformance.Options{Command: []string{exe}, Tool: "cadastre", Profiles: []string{"partage"},
		Params: map[string]any{"path": dir}})
	found := false
	for _, f := range r.Results[0].Findings {
		if strings.HasPrefix(f.ID, "CAD-DUPES-") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no duplicate finding: %+v", r.Results[0].Findings)
	}
}
