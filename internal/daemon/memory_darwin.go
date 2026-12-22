//go:build darwin && !ios

package daemon

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// processRSS reads a process's resident set size from ps (rss, in
// KiB): the mach task_info route needs cgo or a syscall dance this
// build does not otherwise use, and ps answers the same number.
// ok is false when the process is gone or ps cannot read it.
func processRSS(pid int) (int64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, false
	}
	kib, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil || kib <= 0 {
		return 0, false
	}
	return kib * 1024, true
}
