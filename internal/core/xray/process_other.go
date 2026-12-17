//go:build !linux && !windows

package xray

import (
	"os"
	"os/exec"
)

func prepareProcess(*exec.Cmd)               {}
func guardProcess(*exec.Cmd) (func(), error) { return func() {}, nil }
func executableFile(info os.FileInfo) bool   { return info.Mode().Perm()&0111 != 0 }
