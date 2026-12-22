package main

import (
	"log"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/chenhg5/linker/internal/appshell"
)

// The main window remembers its size and position (window.json in the
// data directory): the normal bounds plus whether it was maximised, so
// reopening — and unmaximising after a restart — lands where it was
// left. A saved position that no longer fits any screen (a monitor
// unplugged, a smaller display) is clamped back into view. The pure
// geometry lives in internal/appshell; this file is the Wails glue.

const (
	defaultWindowWidth  = 1280
	defaultWindowHeight = 860
	minWindowWidth      = 860
	minWindowHeight     = 560
)

func windowGeomPath(home string) string { return filepath.Join(home, "window.json") }

// workAreas is every screen's work area, primary first.
func (m *mainWindow) workAreas() []appshell.Rect {
	screens := m.app.Screen.GetAll()
	areas := make([]appshell.Rect, 0, len(screens))
	for _, primary := range []bool{true, false} {
		for _, s := range screens {
			if s.IsPrimary == primary && s.WorkArea.Width > 0 && s.WorkArea.Height > 0 {
				areas = append(areas, appshell.Rect{X: s.WorkArea.X, Y: s.WorkArea.Y, Width: s.WorkArea.Width, Height: s.WorkArea.Height})
			}
		}
	}
	return areas
}

// restoreGeom applies the remembered geometry to the options a window
// is about to be built with. With nothing remembered the defaults in
// the options stand. The screens may not be known yet (the first window
// is built before the app runs); clampToScreen re-checks once they are.
func (m *mainWindow) restoreGeom(o application.WebviewWindowOptions) application.WebviewWindowOptions {
	m.geomMu.Lock()
	g, have := m.lastNormal, m.haveGeom
	m.geomMu.Unlock()
	if !have {
		g, have = appshell.LoadWindowGeom(m.geomPath)
	}
	if !have {
		return o
	}
	g = appshell.ClampWindowGeom(g, m.workAreas(), minWindowWidth, minWindowHeight)
	m.geomMu.Lock()
	m.lastNormal, m.haveGeom = g, true
	m.geomMu.Unlock()
	o.Width, o.Height = g.Width, g.Height
	o.X, o.Y = g.X, g.Y
	o.InitialPosition = application.WindowXY
	if g.Maximised {
		o.StartState = application.WindowStateMaximised
	}
	return o
}

// trackGeom saves the window's geometry as it moves, resizes and
// maximises (debounced, off the UI thread: the bounds calls wait on
// that thread, and a drag fires a stream of events).
func (m *mainWindow) trackGeom(w *application.WebviewWindow) {
	save := func(*application.WindowEvent) { m.scheduleGeomSave(w) }
	w.RegisterHook(events.Common.WindowDidMove, save)
	w.RegisterHook(events.Common.WindowDidResize, save)
	w.RegisterHook(events.Common.WindowMaximise, save)
	w.RegisterHook(events.Common.WindowUnMaximise, save)
}

func (m *mainWindow) scheduleGeomSave(w *application.WebviewWindow) {
	m.geomMu.Lock()
	m.geomGen++
	gen := m.geomGen
	m.geomMu.Unlock()
	go func() {
		time.Sleep(400 * time.Millisecond)
		m.geomMu.Lock()
		latest := gen == m.geomGen
		m.geomMu.Unlock()
		if latest {
			m.captureGeom(w)
		}
	}()
}

// captureGeom records where the window is now. While maximised (or
// minimised) the normal bounds stay the last unmaximised ones, so
// restoring never loses them.
func (m *mainWindow) captureGeom(w *application.WebviewWindow) {
	if w.IsMinimised() {
		return
	}
	m.geomMu.Lock()
	g := m.lastNormal
	m.geomMu.Unlock()
	if w.IsMaximised() {
		g.Maximised = true
		if g.Width <= 0 { // maximised before ever being normal: keep the defaults
			g.Width, g.Height = defaultWindowWidth, defaultWindowHeight
		}
	} else {
		b := w.Bounds()
		if b.Width <= 0 || b.Height <= 0 {
			return
		}
		g = appshell.WindowGeom{Rect: appshell.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}}
	}
	m.geomMu.Lock()
	m.lastNormal, m.haveGeom = g, true
	m.geomMu.Unlock()
	if err := appshell.SaveWindowGeom(m.geomPath, g); err != nil {
		log.Printf("window geometry: %v", err)
	}
}

// clampToScreen pulls the window back into a visible work area once the
// screens are known (the first window is built before the app runs, so
// restoreGeom may have had nothing to clamp against).
func (m *mainWindow) clampToScreen() {
	w := m.current()
	if w == nil || w.IsMaximised() || w.IsMinimised() {
		return
	}
	areas := m.workAreas()
	if len(areas) == 0 {
		return
	}
	b := w.Bounds()
	g := appshell.ClampWindowGeom(appshell.WindowGeom{Rect: appshell.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}}, areas, minWindowWidth, minWindowHeight)
	if g.X != b.X || g.Y != b.Y || g.Width != b.Width || g.Height != b.Height {
		w.SetBounds(application.Rect{X: g.X, Y: g.Y, Width: g.Width, Height: g.Height})
	}
}
