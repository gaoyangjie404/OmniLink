package xray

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
