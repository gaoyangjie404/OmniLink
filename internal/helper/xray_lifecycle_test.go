package helper

import (
	"errors"
	"slices"
	"testing"
)

type testXrayDNS struct {
	calls    *[]string
	pointErr error
}

func (d testXrayDNS) prepare() error { *d.calls = append(*d.calls, "prepare"); return nil }
func (d testXrayDNS) restore() error { *d.calls = append(*d.calls, "restore"); return nil }
func (d testXrayDNS) point() error   { *d.calls = append(*d.calls, "point"); return d.pointErr }

type testXrayCore struct {
	fakeCore
	calls    *[]string
	startErr error
}

func (c *testXrayCore) Start(b []byte) error {
	*c.calls = append(*c.calls, "start")
	if c.startErr != nil {
		return c.startErr
	}
	return c.fakeCore.Start(b)
}

func (c *testXrayCore) Stop() error {
	*c.calls = append(*c.calls, "stop")
	return c.fakeCore.Stop()
}

func TestXrayTUNHelperLifecycle(t *testing.T) {
	b := []byte(`{"inbounds":[{"protocol":"tun"}]}`)
	failure := errors.New("fixture failure")
	t.Run("cold start and orderly stop", func(t *testing.T) {
		var calls []string
		c := &testXrayCore{calls: &calls}
		f := &filtered{Core: c, xrayDNS: testXrayDNS{calls: &calls}}
		if err := f.startXrayTUN(b); err != nil {
			t.Fatal(err)
		}
		if err := f.Stop(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(calls, []string{"restore", "prepare", "start", "point", "restore", "stop"}) || c.Running() {
			t.Fatalf("unexpected shutdown: %v", calls)
		}
	})
	t.Run("reload failure recovers old link DNS", func(t *testing.T) {
		var calls []string
		c := &testXrayCore{fakeCore: fakeCore{started: b}, calls: &calls, startErr: failure}
		f := &filtered{Core: c, xrayDNS: testXrayDNS{calls: &calls}}
		if err := f.startXrayTUN(b); !errors.Is(err, failure) {
			t.Fatalf("expected reload failure, got %v", err)
		}
		if !slices.Equal(calls, []string{"restore", "start", "point"}) || !c.Running() {
			t.Fatalf("previous tunnel not recovered: %v", calls)
		}
	})
	t.Run("resolver error stops tunnel", func(t *testing.T) {
		var calls []string
		c := &testXrayCore{calls: &calls}
		f := &filtered{Core: c, xrayDNS: testXrayDNS{calls: &calls, pointErr: failure}}
		if err := f.startXrayTUN(b); !errors.Is(err, failure) {
			t.Fatalf("expected resolver failure, got %v", err)
		}
		if !slices.Equal(calls, []string{"restore", "prepare", "start", "point", "restore", "stop"}) || c.Running() {
			t.Fatalf("failed tunnel still running: %v", calls)
		}
	})
}
