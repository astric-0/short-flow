//go:build !windows

package clips

import "os/exec"

func hideCommandWindow(_ *exec.Cmd) {}
