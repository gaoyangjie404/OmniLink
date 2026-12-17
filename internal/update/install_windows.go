package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// InstallWindows replaces exe with newExe (checksum verified) once process
// pid exits, putting the old one back if the copy fails, and with relaunch
// starts it again. A hidden PowerShell script does the swap; the caller
// then quits.
func InstallWindows(newExe, exe string, pid int, relaunch bool) error {
	script := filepath.Join(filepath.Dir(newExe), "install.ps1")
	if err := os.WriteFile(script, []byte(WindowsInstallScript(newExe, exe, pid, relaunch)), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200, HideWindow: true} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	return cmd.Start()
}
