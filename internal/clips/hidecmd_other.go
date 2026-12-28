//go:build !windows

package clips

import (
	"os"
	"os/exec"
	"time"
)

func hideCommandWindow(_ *exec.Cmd) {}

func configureCancelTreeKill(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return cmd.Process.Kill()
		}
		return os.ErrProcessDone
	}
}
