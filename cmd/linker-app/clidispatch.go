package main

import (
	"os"
	"strings"

	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/mihomo"
	"github.com/chenhg5/linker/internal/core/singbox"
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
	cli.NewCore = func() core.Core { return singbox.New() }
	cli.NewCores = func(home string) map[string]func() core.Core {
		return map[string]func() core.Core{
			"mihomo": func() core.Core { return mihomo.New(home) },
		}
	}
	return cli.Main(args, os.Stdin, os.Stdout, os.Stderr)
}
