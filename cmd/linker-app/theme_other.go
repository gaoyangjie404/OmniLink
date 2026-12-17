//go:build !windows

package main

// applyWindowTheme: only Windows has a native title bar to paint; macOS
// and Linux follow the system appearance already.
func applyWindowTheme(hwnd uintptr, theme string) {}
