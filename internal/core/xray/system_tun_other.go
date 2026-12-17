//go:build !linux || android

package xray

import (
	"errors"
	"os/exec"
)

// NewSystemTUN always reports unavailable on platforms other than Linux.
func NewSystemTUN() *Core { return &Core{systemTUN: true} }

func (*Core) systemAvailable() error {
	return errors.New("Xray TUN requires the Linux amd64 system Helper")
}

func prepareSystemProcess(*exec.Cmd, string) {}
