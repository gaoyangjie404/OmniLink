// Command omnilink-core-mihomo hosts the OmniLink mihomo adapter.
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/chenhg5/linker/internal/core/mihomo"
	"github.com/chenhg5/linker/internal/core/remote"
	"github.com/sirupsen/logrus"
)

func main() {
	home := flag.String("home", "", "absolute daemon home")
	flag.Parse()
	if !filepath.IsAbs(*home) {
		log.Fatal("worker needs an absolute --home")
	}
	wire := os.Stdout
	os.Stdout = os.Stderr
	logrus.SetOutput(os.Stderr)
	if err := remote.ServeProcess(mihomo.New(*home), os.Stdin, wire); err != nil {
		log.Fatal(err)
	}
}
