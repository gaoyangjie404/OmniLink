package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// themeFile keeps the appearance chosen in the app's Settings, so the
// native window frame (the Windows title bar) matches the page from the
// start, before the window opens.
const themeFile = "app-theme"

// themePref is that choice ("light" or "dark"), or "" to follow the
// system. The window keeps its own copy in browser storage and tells the
// app through PUT /v1/app/theme.
var themePref atomic.Value // string

// onThemeChange is called (in its own goroutine) after the choice changed.
var onThemeChange func()

func validTheme(p string) bool { return p == "light" || p == "dark" }

// appTheme is the appearance in force: "light", "dark", or "system".
func appTheme() string {
	if p, _ := themePref.Load().(string); validTheme(p) {
		return p
	}
	return "system"
}

// loadThemePref reads the saved choice from home.
func loadThemePref(home string) {
	b, err := os.ReadFile(filepath.Join(home, themeFile))
	if err != nil {
		return
	}
	if p := strings.TrimSpace(string(b)); validTheme(p) {
		themePref.Store(p)
	}
}

// setThemePref saves p ("system" or "" follows the system again) and
// reports whether the appearance in force changed.
func setThemePref(home, p string) (bool, error) {
	if p == "system" {
		p = ""
	}
	if p != "" && !validTheme(p) {
		return false, fmt.Errorf("unknown theme %q", p)
	}
	old, _ := themePref.Load().(string)
	if old == p {
		return false, nil
	}
	path := filepath.Join(home, themeFile)
	if p == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return false, err
		}
	} else if err := os.WriteFile(path, []byte(p+"\n"), 0o600); err != nil {
		return false, err
	}
	themePref.Store(p)
	return true, nil
}

// windowTheme is the Wails window theme for the appearance in force, so a
// window built while dark is chosen starts with a dark title bar.
func windowTheme() application.Theme {
	switch appTheme() {
	case "dark":
		return application.Dark
	case "light":
		return application.Light
	}
	return application.SystemDefault
}

// windowBackground is the page background (--bg) in the appearance in
// force, shown before the page paints.
func windowBackground() application.RGBA {
	if appTheme() == "dark" {
		return application.NewRGB(10, 10, 11)
	}
	return application.NewRGB(246, 246, 247)
}
