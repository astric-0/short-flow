//go:build !windows

package editor

import "os/exec"

func applyHideWindow(_ *exec.Cmd) {}
