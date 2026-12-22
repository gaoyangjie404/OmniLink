//go:build (!linux && !darwin && !windows) || ios

package daemon

// processRSS has no reading on this platform (the phone apps, mostly):
// Memory falls back to the Go runtime's numbers for this process and
// leaves an external core's size out.
func processRSS(pid int) (int64, bool) { return 0, false }
