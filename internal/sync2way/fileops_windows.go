//go:build windows

package sync2way

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	winErrorSharingViolation syscall.Errno = 32
	winErrorLockViolation    syscall.Errno = 33

	shFileOpDelete         = 0x0003
	shFileOpSilent         = 0x0004
	shFileOpNoConfirmation = 0x0010
	shFileOpAllowUndo      = 0x0040
	shFileOpNoErrorUI      = 0x0400
)

var (
	modShell32          = syscall.NewLazyDLL("shell32.dll")
	procSHFileOperation = modShell32.NewProc("SHFileOperationW")
)

// shFileOpStructW matches Win32 SHFILEOPSTRUCTW natural alignment on 64-bit Windows.
type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// IsFileWriteLocked probes whether another process holds write access or an exclusive lock on path.
// Sharing FILE_SHARE_READ | FILE_SHARE_DELETE avoids false positives from Explorer/Defender metadata opens.
func IsFileWriteLocked(path string) bool {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := syscall.CreateFile(
		p,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errno, ok := err.(syscall.Errno); ok {
			if errno == winErrorSharingViolation || errno == winErrorLockViolation {
				return true
			}
		}
		return false
	}
	_ = syscall.CloseHandle(h)
	return false
}

// MoveToRecycleBin sends path to the Windows Recycle Bin recoverably using SHFileOperationW.
func MoveToRecycleBin(path string) error {
	absPath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("resolve path %q: %w", path, err)
	}
	if _, err := os.Stat(absPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat %q before recycle: %w", absPath, err)
	}
	u16, err := syscall.UTF16FromString(absPath)
	if err != nil {
		return fmt.Errorf("encode path %q: %w", absPath, err)
	}
	doubleNul := append(u16, 0)
	op := shFileOpStructW{
		wFunc:  shFileOpDelete,
		pFrom:  &doubleNul[0],
		fFlags: shFileOpAllowUndo | shFileOpNoConfirmation | shFileOpNoErrorUI | shFileOpSilent,
	}
	ret, _, callErr := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if ret != 0 || op.fAnyOperationsAborted != 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("move %q to Recycle Bin failed (code %d): %w", absPath, ret, callErr)
		}
		return fmt.Errorf("move %q to Recycle Bin failed (code %d, aborted=%d)", absPath, ret, op.fAnyOperationsAborted)
	}
	return nil
}
