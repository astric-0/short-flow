//go:build windows

package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const (
	createNoWindow        = 0x08000000
	createNewProcessGroup = 0x00000200
)

func resolvePowerShellExe() string {
	if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
		candidate := filepath.Join(sysRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "powershell.exe"
}

func spawnDetachedUpdaterScript(scriptPath string, args ...string) error {
	cmdArgs := append([]string{
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-WindowStyle", "Hidden",
		"-File", scriptPath,
	}, args...)
	cmd := exec.Command(resolvePowerShellExe(), cmdArgs...)
	cmd.Dir = filepath.Dir(scriptPath)
	// DETACHED_PROCESS | CREATE_NO_WINDOW is invalid for console apps like powershell.exe
	// when launched from a Windows GUI subsystem binary and exits silently before running.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | createNewProcessGroup,
	}
	return cmd.Start()
}
