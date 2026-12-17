//go:build !windows

package remote

import (
	"os"
	"os/exec"
)

func prepareWorkerCommand(*exec.Cmd) {}

func ordinaryUser() bool { return os.Geteuid() > 0 }
