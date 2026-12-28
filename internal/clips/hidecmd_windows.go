//go:build windows

package clips

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

const createNoWindow = 0x08000000

func hideCommandWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

// configureCancelTreeKill ensures context cancellation terminates the spawned subprocess
// and any Windows child processes immediately instead of waiting on grandchild pipes.
func configureCancelTreeKill(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	hideCommandWindow(cmd)
	cmd.WaitDelay = 2 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			pid := cmd.Process.Pid
			if pid > 0 {
				k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
				hideCommandWindow(k)
				_ = k.Run()
			}
			_ = cmd.Process.Kill()
		}
		return os.ErrProcessDone
	}
}
