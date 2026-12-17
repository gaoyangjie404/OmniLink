//go:build !windows

package main

// attachConsole is a no-op off Windows: the app binary keeps its terminal.
func attachConsole() {}
