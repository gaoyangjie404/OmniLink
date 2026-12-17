// Command omnilink-core-singbox hosts the customized sing-box engine.
package main

import (
	"log"
	"os"

	"github.com/chenhg5/linker/internal/core/remote"
	"github.com/chenhg5/linker/internal/core/singbox"
)

func main() {
	wire := os.Stdout
	os.Stdout = os.Stderr
	if err := remote.ServeProcess(singbox.New(), os.Stdin, wire); err != nil {
		log.Fatal(err)
	}
}
