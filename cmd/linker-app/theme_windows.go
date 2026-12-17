//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// The page background in each appearance (web/src/index.css --bg), so the
// title bar blends into the window instead of staying white in dark mode.
const (
	lightCaption = 246 | 246<<8 | 247<<16 // COLORREF is 0x00BBGGRR
	darkCaption  = 10 | 10<<8 | 11<<16
	lightText    = 18 | 18<<8 | 20<<16
	darkText     = 236 | 236<<8 | 238<<16
	colorDefault = 0xFFFFFFFF // DWMWA_COLOR_DEFAULT
)

var procDwmSetWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

func dwmSet(hwnd uintptr, attr uint32, value uint32) {
	procDwmSetWindowAttribute.Call(hwnd, uintptr(attr),
		uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
}

// systemDark reports whether Windows apps use dark mode.
func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

// applyWindowTheme paints the native title bar for the appearance in
// force ("light", "dark" or "system"). Wails only follows the system
// theme, so a dark page on a light Windows kept a white title bar.
func applyWindowTheme(hwnd uintptr, theme string) {
	if hwnd == 0 {
		return
	}
	dark := theme == "dark" || (theme == "system" && systemDark())
	var immersive uint32
	if dark {
		immersive = 1
	}
	// DWMWA_USE_IMMERSIVE_DARK_MODE (20; 19 before Windows 10 20H1).
	dwmSet(hwnd, 20, immersive)
	dwmSet(hwnd, 19, immersive)
	if theme == "system" {
		// Hand caption, border and text colours back to Windows.
		dwmSet(hwnd, 35, colorDefault) // DWMWA_CAPTION_COLOR
		dwmSet(hwnd, 34, colorDefault) // DWMWA_BORDER_COLOR
		dwmSet(hwnd, 36, colorDefault) // DWMWA_TEXT_COLOR
		return
	}
	caption, text := uint32(lightCaption), uint32(lightText)
	if dark {
		caption, text = darkCaption, darkText
	}
	dwmSet(hwnd, 35, caption)
	dwmSet(hwnd, 34, caption)
	dwmSet(hwnd, 36, text)
}
