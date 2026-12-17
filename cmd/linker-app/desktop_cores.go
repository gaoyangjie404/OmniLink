//go:build windows && coreworkers

package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/remote"
	"github.com/chenhg5/linker/internal/mihomodata"
)

const desktopWorkerBuild = true

// Optional publisher-owned release metadata, embedded by the Preview build.
var coreReleaseKey, mihomoReleaseFeed, singboxReleaseFeed string

// This build has no elevated in-process Core constructor.
func setupCLICore() {}

func desktopCores(home, exe string) (core.Core, map[string]func() core.Core) {
	root := filepath.Dir(exe)
	if err := mihomodata.Seed(home, filepath.Join(root, "resources")); err != nil {
		log.Printf("could not seed all bundled Mihomo databases: %v", err)
	}
	sing := remote.NewProcess("sing-box", filepath.Join(root, "omnilink-core-singbox.exe"))
	mih := remote.NewProcess("mihomo", filepath.Join(root, "omnilink-core-mihomo.exe"), "--home", home)
	sing.EnableUpdates(filepath.Join(home, "core-versions", "sing-box"), singboxReleaseFeed, coreReleaseKey)
	mih.EnableUpdates(filepath.Join(home, "core-versions", "mihomo"), mihomoReleaseFeed, coreReleaseKey)
	xray := newXrayWorker(root, home)
	return sing, map[string]func() core.Core{
		"mihomo": func() core.Core { return mih },
		"xray":   func() core.Core { return xray },
	}
}

// xrayWorker checks both separately installed executables without starting
// anything from the Settings page or pulling Xray code into the app.
type xrayWorker struct {
	*remote.Process
	wrapper, engine string
}

func newXrayWorker(root, home string) *xrayWorker {
	wrapper := filepath.Join(root, "omnilink-core-xray.exe")
	return &xrayWorker{Process: remote.NewProcess("xray", wrapper, "--home", home), wrapper: wrapper, engine: filepath.Join(root, "xray-engine.exe")}
}

func (w *xrayWorker) Available() error {
	if !remote.OrdinaryWorkerAllowed() {
		return fmt.Errorf("Xray needs an ordinary user session; exit the elevated app and reopen normally")
	}
	for _, path := range []string{w.wrapper, w.engine} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("missing %s; use the complete OmniLink Xray package", filepath.Base(path))
		}
	}
	return nil
}
