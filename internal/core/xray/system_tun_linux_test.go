//go:build linux && !android

package xray

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSystemTUNArtifactUnsafePaths(t *testing.T) {
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte("payload")))
	d := t.TempDir()
	f := filepath.Join(d, "engine")
	if err := os.WriteFile(f, []byte("payload"), 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(d, "alias")
	if err := os.Symlink(f, link); err != nil {
		t.Fatal(err)
	}
	// Even correct bytes are rejected: temp storage has writable or
	// non-root ancestors. This test must not create system files.
	for _, name := range []string{f, link, "./test-engine", "/tmp"} {
		if err := verifySystemArtifact(name, hash, true); err == nil {
			t.Fatalf("unsafe path %q accepted", name)
		}
	}
}

func TestSystemTUNProcessUsesPrivateEnvironmentAndGracefulShutdown(t *testing.T) {
	t.Setenv("XRAY_TUN_FD", "42")
	t.Setenv("LD_PRELOAD", "dont-inherit.so")
	d := t.TempDir()
	ready, stopped := filepath.Join(d, "ready"), filepath.Join(d, "stopped")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Shell builtins only; this exercises signalling, not a real TUN.
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", `trap 'echo yes > "$2"; exit 0' TERM; echo yes > "$1"; while :; do :; done`, "--", ready, stopped)
	prepareSystemProcess(cmd, d)
	if got := strings.Join(cmd.Env, " "); strings.Contains(got, "XRAY_TUN_FD") || strings.Contains(got, "LD_PRELOAD") {
		t.Fatalf("unsafe inherited environment: %q", got)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waitUntil(t, func() bool { _, err := os.Stat(ready); return err == nil })
	cancel()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process did not terminate within the kill deadline")
	}
	if _, err := os.Stat(stopped); err != nil {
		t.Fatalf("process missed the graceful SIGTERM: %v", err)
	}
}
