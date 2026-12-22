//go:build !linux && !windows

package concord

import (
	"os"
	"os/exec"
	"syscall"
)

func prepareProcess(*exec.Cmd)               {}
func guardProcess(*exec.Cmd) (func(), error) { return func() {}, nil }
func executableFile(info os.FileInfo) bool   { return info.Mode().Perm()&0111 != 0 }

func terminateProcess(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
}
