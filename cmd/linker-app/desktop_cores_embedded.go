//go:build !windows || !coreworkers

package main

import (
	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/mihomo"
	"github.com/chenhg5/linker/internal/core/singbox"
	"github.com/chenhg5/linker/internal/core/xray"
	"os"
	"path/filepath"
	"runtime"
)

const desktopWorkerBuild = false

func setupCLICore() {
	cli.NewCore = func() core.Core { return singbox.New() }
	cli.NewCores = func(home string) map[string]func() core.Core {
		exe, _ := os.Executable()
		_, factories := desktopCores(home, exe)
		return factories
	}
}

func desktopCores(home, exe string) (core.Core, map[string]func() core.Core) {
	factories := map[string]func() core.Core{"mihomo": func() core.Core { return mihomo.New(home) }}
	if filepath.IsAbs(exe) {
		engine := "xray-engine"
		if runtime.GOOS == "windows" {
			engine += ".exe"
		}
		factories["xray"] = func() core.Core { return xray.New(home, filepath.Join(filepath.Dir(exe), engine)) }
	}
	return singbox.New(), factories
}
