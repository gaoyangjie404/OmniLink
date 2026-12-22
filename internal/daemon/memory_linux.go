package daemon

import (
	"os"
	"strconv"
	"strings"
)

// processRSS reads a process's resident set size from
// /proc/<pid>/status (VmRSS, in KiB). ok is false when the process
// is gone or the line is missing.
func processRSS(pid int) (int64, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, false
		}
		kib, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kib <= 0 {
			return 0, false
		}
		return kib * 1024, true
	}
	return 0, false
}
