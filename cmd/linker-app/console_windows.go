package main

import (
	"os"
	"syscall"
)

// attachConsole gives a windowsgui binary the terminal it was launched
// from: without it, CLI output has nowhere to go. When the process was
// started by double-clicking (no parent console) AttachConsole fails and
// the standard streams stay as they are. Streams already redirected to a
// file or pipe are left alone.
func attachConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	attach := kernel32.NewProc("AttachConsole")
	// ATTACH_PARENT_PROCESS = -1
	if r, _, _ := attach.Call(^uintptr(0)); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
		os.Stdin = f
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		if !isRedirected(os.Stdout) {
			os.Stdout = f
		}
		if !isRedirected(os.Stderr) {
			os.Stderr = f
		}
	}
}

func isRedirected(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice == 0
}
