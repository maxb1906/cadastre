// Package datadir resolves cadastre-data, the only folder Cadastre writes to
// on its own (cleanup journal, WebView2 cache), next to the executable as in
// the rest of the suite (Arpent, Aplomb, Jalon…).
//
// Order: --data, then CADASTRE_DATA, then cadastre-data next to the exe; if
// that folder is not writable (read-only USB stick), the system temp folder.
package datadir

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Name is the data folder name next to the executable.
const Name = "cadastre-data"

var (
	mu       sync.Mutex
	override string
)

// Set forces the data folder (--data). An empty string restores the default.
func Set(dir string) {
	mu.Lock()
	defer mu.Unlock()
	override = dir
}

// Dir returns the data folder, created if needed, and whether it is the
// temporary fallback.
func Dir() (string, bool) {
	mu.Lock()
	o := override
	mu.Unlock()
	if o == "" {
		o = os.Getenv("CADASTRE_DATA")
	}
	if o != "" {
		if abs, err := filepath.Abs(o); err == nil {
			o = abs
		}
		if os.MkdirAll(o, 0o755) == nil {
			return o, false
		}
	}
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		d := filepath.Join(filepath.Dir(exe), Name)
		// « go run » / « go test » : binaire temporaire, pas de dossier à côté.
		if !strings.HasPrefix(exe, os.TempDir()) && writable(d) {
			return d, false
		}
	}
	d := filepath.Join(os.TempDir(), Name)
	_ = os.MkdirAll(d, 0o755)
	return d, true
}

// Sub returns a subfolder of the data folder (journal, webview2…).
func Sub(name string) string {
	d, _ := Dir()
	return filepath.Join(d, name)
}

func writable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".w-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	return os.Remove(name) == nil
}
