//go:build linux && !android

package xray

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

const systemTUNRoot = "/usr/local/libexec/omnilink-xray"

// NewSystemTUN is reserved for the Helper's strictly validated Xray
// configuration path. It never accepts a caller-supplied executable or home.
func NewSystemTUN() *Core {
	return &Core{home: systemTUNRoot, executable: filepath.Join(systemTUNRoot, "xray-engine"), systemTUN: true}
}

func (c *Core) systemAvailable() error {
	if runtime.GOARCH != "amd64" || os.Getuid() != 0 || os.Geteuid() != 0 {
		return errors.New("Xray TUN requires the Linux amd64 system Helper")
	}
	// Xray-linux-64.zip from Xray-core v26.11.9. The privileged
	// engine's executable and assets cannot be updated independently.
	for _, a := range []struct {
		path string
		hash string
		exec bool
	}{
		{c.executable, "e87bce586acdb9136aa5b1f1d9c8db9f1ea1d145b6d86368c7f6f662f9f6a66d", true},
		{filepath.Join(c.home, "resources", "xray", "geoip.dat"), "283119b5c7679d3cc9a750e1b6da693ecfd42e5d5036b57f0c2d0505f76e36f4", false},
		{filepath.Join(c.home, "resources", "xray", "geosite.dat"), "daaae9760ab5e687845817967257a6e9883d42ac9c09f4b774a32bd5cb39b4d7", false},
	} {
		if err := verifySystemArtifact(a.path, a.hash, a.exec); err != nil {
			return err
		}
	}
	return nil
}

func verifySystemArtifact(path, expected string, executable bool) error {
	untrusted := errors.New("Xray TUN artifacts must match the pinned release and be installed in root-owned, non-writable directories without symlinks")
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return untrusted
	}
	// Check from the filesystem root down: users cannot swap descendants
	// once every ancestor through the parent has been verified.
	var dirs []string
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		dirs = append(dirs, dir)
		if dir == "/" {
			break
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		info, err := os.Lstat(dirs[i])
		if err != nil || !info.IsDir() || !rootControlled(info) {
			return untrusted
		}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !rootControlled(info) ||
		info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 || (executable && info.Mode().Perm()&0100 == 0) {
		return untrusted
	}
	f, err := os.Open(path)
	if err != nil {
		return untrusted
	}
	defer f.Close()
	h := sha256.New()
	// Reject oversized artifacts without spending unbounded time hashing.
	const maxArtifact = 128 << 20
	if n, err := io.Copy(h, io.LimitReader(f, maxArtifact+1)); err != nil ||
		n > maxArtifact || hex.EncodeToString(h.Sum(nil)) != expected {
		return untrusted
	}
	return nil
}

func rootControlled(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == 0 && info.Mode().Perm()&0022 == 0
}

func prepareSystemProcess(cmd *exec.Cmd, home string) {
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "PATH=", "XRAY_LOCATION_ASSET=" + filepath.Join(home, "resources", "xray")}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
}
