package datadir

import (
	"path/filepath"
	"testing"
)

func TestOverride(t *testing.T) {
	d := filepath.Join(t.TempDir(), "data")
	Set(d)
	defer Set("")
	got, fallback := Dir()
	if got != d || fallback {
		t.Fatalf("Dir() = %q, %v ; attendu %q", got, fallback, d)
	}
	if Sub("journal") != filepath.Join(d, "journal") {
		t.Fatal(Sub("journal"))
	}
}

func TestEnv(t *testing.T) {
	d := filepath.Join(t.TempDir(), "env")
	t.Setenv("CADASTRE_DATA", d)
	if got, _ := Dir(); got != d {
		t.Fatalf("Dir() = %q", got)
	}
}
