package main

import (
	"os"
	"strings"

	"github.com/chenhg5/linker/internal/cli"
)

// One binary, two faces: no arguments (or only the GUI's own arguments)
// opens the desktop app; anything else is a CLI command, exactly as the
// old standalone `linker` binary behaved (`OmniLink.exe core status`).
// GUI arguments are the login entry's --hidden, jump list tasks
// (--jump=...) and opened links (linker://, clash://). Elevated and
// helper arguments are consumed before this runs.
func isCLIArgs(args []string) bool {
	for _, a := range args {
		if a == "--hidden" || strings.HasPrefix(a, "--jump=") || strings.Contains(a, "://") {
			continue
		}
		return true
	}
	return false
}

func runCLI(args []string) int {
	attachConsole()
	// main registered the constructors for this build before dispatching.
	// Core Preview intentionally does not expose embedded CLI constructors.
	return cli.Main(args, os.Stdin, os.Stdout, os.Stderr)
}
