//go:build !windows || !coreworkers

package main

import (
	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/mihomo"
	"github.com/chenhg5/linker/internal/core/singbox"
)

const desktopWorkerBuild = false

func setupCLICore() {
	cli.NewCore = func() core.Core { return singbox.New() }
}

func desktopCores(home, _ string) (core.Core, map[string]func() core.Core) {
	return singbox.New(), map[string]func() core.Core{"mihomo": func() core.Core { return mihomo.New(home) }}
}
