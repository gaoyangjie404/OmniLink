//go:build !windows || !coreworkers

package main

import (
	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/concord"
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
		suffix := ""
		if runtime.GOOS == "windows" {
			suffix = ".exe"
		}
		root := filepath.Dir(exe)
		factories["xray"] = func() core.Core { return xray.New(home, filepath.Join(root, "xray-engine"+suffix)) }
		factories["concord"] = func() core.Core { return concord.New(home, filepath.Join(root, "concord-engine"+suffix)) }
	}
	return singbox.New(), factories
}
