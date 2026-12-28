package appshell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Rect is a rectangle in logical (DIP) screen coordinates, the same
// space Wails reports window bounds and screen work areas in.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// WindowGeom is the main window's remembered geometry: its normal
// (unmaximised) bounds and whether it was maximised when last seen, so
// unmaximising after a restart returns to the same place.
type WindowGeom struct {
	Rect
	Maximised bool `json:"maximised,omitempty"`
}

// ClampWindowGeom fits g into one of the screens' work areas (the first
// is the primary): at least minW×minH unless the work area itself is
// smaller, never larger than the work area, and fully inside it. The
// work area the window overlaps most wins; a window that overlaps none
// (its monitor is gone) lands inside the primary. With no work areas
// known yet, g only gets its minimum size enforced.
func ClampWindowGeom(g WindowGeom, workAreas []Rect, minW, minH int) WindowGeom {
	if g.Width < minW {
		g.Width = minW
	}
	if g.Height < minH {
		g.Height = minH
	}
	if len(workAreas) == 0 {
		return g
	}
	area := workAreas[0]
	best := -1
	for _, a := range workAreas {
		if a.Width <= 0 || a.Height <= 0 {
			continue
		}
		if n := overlap(g.Rect, a); n > best {
			best, area = n, a
		}
	}
	if g.Width > area.Width {
		g.Width = area.Width
	}
	if g.Height > area.Height {
		g.Height = area.Height
	}
	g.X = clamp(g.X, area.X, area.X+area.Width-g.Width)
	g.Y = clamp(g.Y, area.Y, area.Y+area.Height-g.Height)
	return g
}

func overlap(a, b Rect) int {
	w := min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
	h := min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	return min(max(v, lo), hi)
}

// LoadWindowGeom reads a saved geometry; ok is false when there is none
// or it does not parse (a first run, or a hand-edited file).
func LoadWindowGeom(path string) (g WindowGeom, ok bool) {
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &g) != nil || g.Width <= 0 || g.Height <= 0 {
		return WindowGeom{}, false
	}
	return g, true
}

// Overlapping replacements of the same window.json can fail on Windows.
var windowSaveMu sync.Mutex

// SaveWindowGeom writes g to path (0600, via a temp file and rename so
// a crash mid-write cannot leave a torn file).
func SaveWindowGeom(path string, g WindowGeom) error {
	raw, err := json.Marshal(g)
	if err != nil {
		return err
	}
	windowSaveMu.Lock()
	defer windowSaveMu.Unlock()

	tmp, err := os.CreateTemp(filepath.Dir(path), ".window-geom-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
