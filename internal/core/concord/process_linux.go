package concord

import (
	"os"
	"os/exec"
	"syscall"
)

func prepareProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

func guardProcess(*exec.Cmd) (func(), error) { return func() {}, nil }
func executableFile(info os.FileInfo) bool   { return info.Mode().Perm()&0111 != 0 }

func terminateProcess(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
}
