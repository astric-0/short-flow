//go:build windows

package window

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	shell32                      = syscall.NewLazyDLL("shell32.dll")
	procMessageBoxW              = user32.NewProc("MessageBoxW")
	procShellExecuteW            = shell32.NewProc("ShellExecuteW")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procShowWindow               = user32.NewProc("ShowWindow")
	procIsIconic                 = user32.NewProc("IsIconic")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
)

const (
	mbIconError uintptr = 0x00000010
	swRestore   uintptr = 9
)

// ShowErrorDialog displays a native Windows modal error dialog on startup failure.
func ShowErrorDialog(title, message string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(message)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
}

// FocusCurrentProcessWindow finds this process's visible HWND and brings it to front.
func FocusCurrentProcessWindow() {
	hwnd := findCurrentProcessWindow()
	if hwnd == 0 {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	curTID, _, _ := procGetCurrentThreadId.Call()
	fgHwnd, _, _ := procGetForegroundWindow.Call()
	var fgTID uintptr
	if fgHwnd != 0 && fgHwnd != hwnd {
		fgTID, _, _ = procGetWindowThreadProcessId.Call(fgHwnd, 0)
	}
	hwndTID, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)

	if fgTID != 0 && fgTID != curTID {
		procAttachThreadInput.Call(curTID, fgTID, 1)
		defer procAttachThreadInput.Call(curTID, fgTID, 0)
	}
	if hwndTID != 0 && hwndTID != curTID && hwndTID != fgTID {
		procAttachThreadInput.Call(curTID, hwndTID, 1)
		defer procAttachThreadInput.Call(curTID, hwndTID, 0)
	}

	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
}

func findCurrentProcessWindow() uintptr {
	targetPID := uint32(os.Getpid())
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == targetPID {
			found = hwnd
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}

// OpenPath opens a directory in Windows Explorer or highlights a file in the foreground.
func OpenPath(target string) error {
	if strings.TrimSpace(target) == "" {
		return fmt.Errorf("path is empty")
	}
	absPath, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return fmt.Errorf("resolve path %q: %w", target, err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return fmt.Errorf("cannot open %q: %w", absPath, err)
	}

	const swShowNormal uintptr = 1
	verb, _ := syscall.UTF16PtrFromString("open")

	var filePtr, paramPtr *uint16
	if info.IsDir() {
		filePtr, _ = syscall.UTF16PtrFromString(absPath)
	} else {
		filePtr, _ = syscall.UTF16PtrFromString("explorer.exe")
		paramPtr, _ = syscall.UTF16PtrFromString(`/select,"` + absPath + `"`)
	}

	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(paramPtr)),
		0,
		swShowNormal,
	)
	if ret > 32 {
		return nil
	}

	// Fallback to direct explorer.exe invocation without SW_HIDE.
	var cmd *exec.Cmd
	if info.IsDir() {
		cmd = exec.Command("explorer.exe", absPath)
	} else {
		cmd = exec.Command("explorer.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `explorer.exe /select,"` + absPath + `"`,
		}
	}
	if startErr := cmd.Start(); startErr != nil {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("open Explorer for %q failed: %w", absPath, callErr)
		}
		return startErr
	}
	return nil
}
