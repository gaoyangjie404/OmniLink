// Command linker is the Linker CLI and daemon (`linker daemon run`).
package main

import (
	"os"

	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/mihomo"
	"github.com/chenhg5/linker/internal/core/singbox"
)

func main() {
	cli.NewCore = func() core.Core { return singbox.New() }
	cli.NewCores = func(home string) map[string]func() core.Core {
		return map[string]func() core.Core{
			"mihomo": func() core.Core { return mihomo.New(home) },
		}
	}
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
