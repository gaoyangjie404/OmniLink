// Command linker is the Linker CLI and daemon (`linker daemon run`).
package main

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/mihomo"
	"github.com/chenhg5/linker/internal/core/singbox"
	"github.com/chenhg5/linker/internal/core/xray"
)

func main() {
	cli.NewCore = func() core.Core { return singbox.New() }
	cli.NewCores = func(home string) map[string]func() core.Core {
		cores := map[string]func() core.Core{
			"mihomo": func() core.Core { return mihomo.New(home) },
		}
		if exe, err := os.Executable(); err == nil {
			engine := "xray-engine"
			if runtime.GOOS == "windows" {
				engine += ".exe"
			}
			path := filepath.Join(filepath.Dir(exe), engine)
			cores["xray"] = func() core.Core { return xray.New(home, path) }
		}
		return cores
	}
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
