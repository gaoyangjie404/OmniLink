//go:build windows && coreworkers

package main

import (
	"path/filepath"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/remote"
)

const desktopWorkerBuild = true

// Optional publisher-owned release metadata, embedded by the Preview build.
var coreReleaseKey, mihomoReleaseFeed, singboxReleaseFeed string

// This build has no elevated in-process Core constructor.
func setupCLICore() {}

func desktopCores(home, exe string) (core.Core, map[string]func() core.Core) {
	root := filepath.Dir(exe)
	sing := remote.NewProcess("sing-box", filepath.Join(root, "omnilink-core-singbox.exe"))
	mih := remote.NewProcess("mihomo", filepath.Join(root, "omnilink-core-mihomo.exe"), "--home", home)
	sing.EnableUpdates(filepath.Join(home, "core-versions", "sing-box"), singboxReleaseFeed, coreReleaseKey)
	mih.EnableUpdates(filepath.Join(home, "core-versions", "mihomo"), mihomoReleaseFeed, coreReleaseKey)
	return sing, map[string]func() core.Core{"mihomo": func() core.Core { return mih }}
}
