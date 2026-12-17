package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestThemePref(t *testing.T) {
	defer themePref.Store("")
	home := t.TempDir()
	themePref.Store("")
	if appTheme() != "system" || windowTheme() != application.SystemDefault {
		t.Fatalf("default: %q", appTheme())
	}
	if changed, err := setThemePref(home, "dark"); err != nil || !changed {
		t.Fatalf("set dark: changed=%v err=%v", changed, err)
	}
	if appTheme() != "dark" || windowTheme() != application.Dark {
		t.Fatalf("appTheme = %q", appTheme())
	}
	if changed, _ := setThemePref(home, "dark"); changed {
		t.Fatal("same choice reported as a change")
	}
	themePref.Store("")
	loadThemePref(home)
	if appTheme() != "dark" {
		t.Fatalf("after load: %q", appTheme())
	}
	if _, err := setThemePref(home, "blue"); err == nil {
		t.Fatal("unknown theme accepted")
	}
	if changed, err := setThemePref(home, "system"); err != nil || !changed {
		t.Fatalf("system: changed=%v err=%v", changed, err)
	}
	if _, err := os.Stat(filepath.Join(home, themeFile)); !os.IsNotExist(err) {
		t.Fatalf("file kept after choosing system: %v", err)
	}
}
