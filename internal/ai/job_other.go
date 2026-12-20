//go:build !windows

package ai

import "os/exec"

type jobObject struct{}

func newKillOnCloseJob() (*jobObject, error) { return &jobObject{}, nil }
func (j *jobObject) assignPID(pid int) error { return nil }
func (j *jobObject) terminate()              {}
func (j *jobObject) close()                  {}
func setHiddenWindow(cmd *exec.Cmd)          {}
func killProcessTree(pid int)                {}
