package remote

import (
	"context"
	"os"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

type workerTestCore struct {
	core.Core
	on bool
}

func (w *workerTestCore) Name() string       { return "test" }
func (w *workerTestCore) Version() string    { return "1" }
func (w *workerTestCore) Running() bool      { return w.on }
func (w *workerTestCore) Start([]byte) error { w.on = true; return nil }
func (w *workerTestCore) Check([]byte) error { return nil }
func (w *workerTestCore) Stop() error        { w.on = false; return nil }

func TestProcessChild(t *testing.T) {
	if os.Getenv("OMNILINK_TEST_WORKER") != "1" {
		return
	}
	if err := ServeProcess(&workerTestCore{}, os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestCoreProcessLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" && !ordinaryUser() {
		t.Skip("test worker must run as an ordinary user")
	}
	t.Setenv("OMNILINK_TEST_WORKER", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := NewProcess("test", exe, "-test.run=^"+regexp.QuoteMeta("TestProcessChild")+"$")
	defer p.Stop()
	if p.Running() {
		t.Fatal("worker unexpectedly running")
	}
	if err := p.Check([]byte("test")); err != nil {
		t.Fatal(err)
	}
	if err := p.Start([]byte("test")); err != nil || !p.Running() || p.Version() != "1" {
		t.Fatalf("start: %v", err)
	}
	if err := p.Stop(); err != nil || p.Running() {
		t.Fatalf("stop: %v", err)
	}
	if err := p.Start(nil); err != nil || !p.Running() {
		t.Fatalf("restart: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := p.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCoreProcessRejectsWrongEngine(t *testing.T) {
	if !ordinaryUser() {
		t.Skip("requires ordinary process")
	}
	t.Setenv("OMNILINK_TEST_WORKER", "1")
	exe, _ := os.Executable()
	p := NewProcess("wrong", exe, "-test.run=^TestProcessChild$")
	defer p.Stop()
	if err := p.Start(nil); err == nil || p.Running() {
		t.Fatalf("wrong worker accepted: %v", err)
	}
}
