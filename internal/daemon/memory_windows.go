package daemon

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// processRSS reads a process's working set size (its resident memory)
// with GetProcessMemoryInfo from psapi.dll; x/sys/windows has no
// wrapper for it. ok is false when the process is gone or cannot be
// opened (another user's process, say).
func processRSS(pid int) (int64, bool) {
	// PROCESS_QUERY_LIMITED_INFORMATION is enough for the counters
	// and does not need the rights a full query would.
	const processQueryLimitedInformation = 0x1000
	h, err := windows.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(h)
	// PROCESS_MEMORY_COUNTERS: the first fields are the page-fault
	// count and the peak/current working set sizes.
	var counters struct {
		cb                         uint32
		pageFaultCount             uint32
		peakWorkingSetSize         uintptr
		workingSetSize             uintptr
		quotaPeakPagedPoolUsage    uintptr
		quotaPagedPoolUsage        uintptr
		quotaPeakNonPagedPoolUsage uintptr
		quotaNonPagedPoolUsage     uintptr
		pagefileUsage              uintptr
		peakPagefileUsage          uintptr
	}
	counters.cb = uint32(unsafe.Sizeof(counters))
	r, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&counters)),
		uintptr(counters.cb),
	)
	if r == 0 || counters.workingSetSize == 0 {
		return 0, false
	}
	return int64(counters.workingSetSize), true
}

var procGetProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
