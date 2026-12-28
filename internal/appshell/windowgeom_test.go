package appshell

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClampWindowGeom(t *testing.T) {
	primary := Rect{X: 0, Y: 0, Width: 1536, Height: 816} // 1920×1080 at 125%, taskbar off
	second := Rect{X: 1536, Y: 0, Width: 1920, Height: 1040}
	for _, tc := range []struct {
		name  string
		g     WindowGeom
		areas []Rect
		want  WindowGeom
	}{
		{"inside stays", WindowGeom{Rect{100, 80, 1280, 860 - 60}, false}, []Rect{primary}, WindowGeom{Rect{100, 16, 1280, 800}, false}},
		{"off the right edge comes back", WindowGeom{Rect{1400, 40, 1000, 700}, false}, []Rect{primary}, WindowGeom{Rect{536, 40, 1000, 700}, false}},
		{"below the screen comes back", WindowGeom{Rect{40, 700, 1000, 700}, false}, []Rect{primary}, WindowGeom{Rect{40, 116, 1000, 700}, false}},
		{"negative position comes back", WindowGeom{Rect{-400, -200, 1000, 700}, false}, []Rect{primary}, WindowGeom{Rect{0, 0, 1000, 700}, false}},
		{"bigger than the work area shrinks", WindowGeom{Rect{0, 0, 2000, 1200}, false}, []Rect{primary}, WindowGeom{Rect{0, 0, 1536, 816}, false}},
		{"smaller than the minimum grows", WindowGeom{Rect{10, 10, 400, 300}, false}, []Rect{primary}, WindowGeom{Rect{10, 10, 860, 560}, false}},
		{"monitor gone lands on primary", WindowGeom{Rect{3000, 200, 1100, 720}, true}, []Rect{primary}, WindowGeom{Rect{436, 96, 1100, 720}, true}},
		{"mostly on the second screen stays there", WindowGeom{Rect{2200, 100, 1100, 720}, false}, []Rect{primary, second}, WindowGeom{Rect{2200, 100, 1100, 720}, false}},
		{"straddling keeps the bigger overlap", WindowGeom{Rect{1300, 40, 1000, 700}, false}, []Rect{primary, second}, WindowGeom{Rect{1536, 40, 1000, 700}, false}},
		{"no screens known only enforces the minimum", WindowGeom{Rect{-50, -50, 400, 300}, false}, nil, WindowGeom{Rect{-50, -50, 860, 560}, false}},
		{"work area smaller than the minimum wins", WindowGeom{Rect{0, 0, 1280, 860}, false}, []Rect{{0, 0, 800, 500}}, WindowGeom{Rect{0, 0, 800, 500}, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClampWindowGeom(tc.g, tc.areas, 860, 560); got != tc.want {
				t.Errorf("ClampWindowGeom(%+v) = %+v, want %+v", tc.g, got, tc.want)
			}
		})
	}
}

func TestWindowGeomRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	if _, ok := LoadWindowGeom(path); ok {
		t.Error("missing file reported ok")
	}
	want := WindowGeom{Rect: Rect{X: -120, Y: 40, Width: 1280, Height: 860}, Maximised: true}
	if err := SaveWindowGeom(path, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if os.PathSeparator == '/' && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v; want 0600", info.Mode().Perm())
	}
	got, ok := LoadWindowGeom(path)
	if !ok || got != want {
		t.Errorf("LoadWindowGeom = %+v, %v; want %+v, true", got, ok, want)
	}
	if err := os.WriteFile(path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadWindowGeom(path); ok {
		t.Error("torn file reported ok")
	}
}

func TestConcurrentSaveWindowGeom(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	for i := range 16 {
		t.Run("save", func(t *testing.T) {
			t.Parallel()
			g := WindowGeom{Rect: Rect{X: i, Width: 900 + i, Height: 600}}
			if err := SaveWindowGeom(path, g); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Cleanup(func() {
		g, ok := LoadWindowGeom(path)
		if !ok || g.Width != 900+g.X || g.Height != 600 {
			t.Errorf("invalid saved geometry: %+v", g)
		}
	})
}
