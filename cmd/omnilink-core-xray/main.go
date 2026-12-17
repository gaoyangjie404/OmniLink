// Command omnilink-core-xray hosts the ordinary-user Xray adapter over stdio.
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/chenhg5/linker/internal/core/remote"
	"github.com/chenhg5/linker/internal/core/xray"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	home := flag.String("home", "", "absolute daemon home")
	flag.Parse()
	if !filepath.IsAbs(*home) {
		return &os.PathError{Op: "worker needs an absolute --home", Path: *home, Err: os.ErrInvalid}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	engine := "xray-engine"
	if runtime.GOOS == "windows" {
		engine += ".exe"
	}
	adapter := xray.New(*home, filepath.Join(filepath.Dir(exe), engine))
	defer adapter.Stop()
	wire := os.Stdout
	os.Stdout = os.Stderr
	return remote.ServeProcess(adapter, os.Stdin, wire)
}
