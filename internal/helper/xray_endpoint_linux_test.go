//go:build linux && !android

package helper

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestXrayDNSJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resolver.json")
	var calls []string
	index := 42
	d := linuxXrayDNS{
		journal: path,
		link:    func() (int, error) { return index, nil },
		run: func(args ...string) error {
			if args[0] == "dns" {
				if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), `"Index":42`) {
					t.Fatalf("DNS updated before recording the interface: %q, %v", b, err)
				}
			}
			calls = append(calls, strings.Join(args, " "))
			return nil
		},
	}
	if err := d.point(); err != nil {
		t.Fatal(err)
	}
	if err := d.restore(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"dns 42 172.31.255.2", "domain 42 ~.", "revert 42"}) {
		t.Fatalf("unexpected resolver operations: %v", calls)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("journal remains: %v", err)
	}
	if err := d.point(); err != nil {
		t.Fatal(err)
	}
	index = 43
	calls = nil
	if err := d.restore(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Fatalf("must not modify a replacement interface: %v", calls)
	}
}
