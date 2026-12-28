//go:build windows

package editor

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

const createNoWindow = 0x08000000

func applyHideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

func configureCancelTreeKill(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	applyHideWindow(cmd)
	cmd.WaitDelay = 2 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			pid := cmd.Process.Pid
			if pid > 0 {
				k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
				applyHideWindow(k)
				_ = k.Run()
			}
			_ = cmd.Process.Kill()
		}
		return os.ErrProcessDone
	}
}
