package remote

import (
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func prepareWorkerCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func ordinaryUser() bool {
	token := windows.GetCurrentProcessToken()
	var elevated, n uint32
	if err := windows.GetTokenInformation(token, windows.TokenElevation, (*byte)(unsafe.Pointer(&elevated)), 4, &n); err != nil || n != 4 || elevated != 0 {
		return false
	}
	u, err := token.GetTokenUser()
	if err != nil || u == nil || u.User.Sid == nil {
		return false
	}
	sid := u.User.Sid
	return !sid.IsWellKnown(windows.WinLocalSystemSid) &&
		!sid.IsWellKnown(windows.WinLocalServiceSid) &&
		!sid.IsWellKnown(windows.WinNetworkServiceSid)
}
