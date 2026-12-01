package main

import (
	"embed"
	"os"

	"github.com/maxb1906/cadastre/internal/cli"
	"github.com/maxb1906/cadastre/internal/console"
	"github.com/maxb1906/cadastre/internal/suitemode"
	"github.com/maxb1906/socle/v2/suite"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	args := os.Args[1:]
	// Suite mode (Géomètre console): never a window nor a console attach;
	// events go to the inherited handles.
	if suite.IsSuiteCommand(args) {
		os.Exit(suite.Main(args[1:], suitemode.Tool{}, os.Stdout, os.Stderr))
	}
	if len(args) > 0 && args[0] != "gui" {
		// CLI mode: the exe is built for the GUI subsystem, so reattach to
		// the parent console (or keep redirected handles) before printing.
		console.Attach()
		os.Exit(cli.Run(args, os.Stdout, os.Stderr))
	}
	runGUI(assets)
}
