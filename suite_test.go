package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
