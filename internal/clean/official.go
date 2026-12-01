package clean

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/maxb1906/cadastre/internal/sysinfo"
)

// expandPlaceholders replaces {path} {path_ps} {drive} {logname} {backup}
// in an official command argument. Commands are run without a shell: only
// {path_ps}, used inside a PowerShell -Command string, needs quoting.
func expandPlaceholders(arg, item, root string) string {
	if !strings.Contains(arg, "{") {
		return arg
	}
	drive := ""
	if len(root) >= 2 && root[1] == ':' {
		drive = root[:2]
	}
	logname := ""
	backup := ""
	if item != "" {
		base := filepath.Base(strings.ReplaceAll(item, `\`, "/"))
		logname = strings.ReplaceAll(strings.TrimSuffix(base, filepath.Ext(base)), "%4", "/")
		safe := regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(logname, "_")
		backup = filepath.Join(sysinfo.ProgramData(), "Purge", "backup", safe+"-"+time.Now().Format("20060102-150405")+".evtx")
	}
	r := strings.NewReplacer(
		"{path_ps}", PSQuote(item),
		"{path}", item,
		"{drive}", drive,
		"{logname}", logname,
		"{backup}", backup,
	)
	return r.Replace(arg)
}

// PSQuote quotes a string for PowerShell (single quotes, doubled inside).
func PSQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
