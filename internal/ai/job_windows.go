//go:build windows

package ai

import (
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

const createNoWindow uint32 = 0x08000000

type jobObject struct {
	handle windows.Handle
}

func newKillOnCloseJob() (*jobObject, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	return &jobObject{handle: h}, nil
}

// terminate kills every process still running in the Job Object (used only on cancel/timeout).
func (j *jobObject) terminate() {
	if j != nil && j.handle != 0 {
		_ = windows.TerminateJobObject(j.handle, 1)
	}
}

func (j *jobObject) assignPID(pid int) error {
	if j == nil || j.handle == 0 || pid <= 0 {
		return nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	return windows.AssignProcessToJobObject(j.handle, proc)
}

func (j *jobObject) close() {
	if j != nil && j.handle != 0 {
		_ = windows.CloseHandle(j.handle)
		j.handle = 0
	}
}

func setHiddenWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

func killProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	setHiddenWindow(k)
	_ = k.Run()
}
