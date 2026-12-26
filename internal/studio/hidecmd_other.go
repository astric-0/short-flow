//go:build !windows

package studio

import "os/exec"

func applyHideWindow(cmd *exec.Cmd) {}
