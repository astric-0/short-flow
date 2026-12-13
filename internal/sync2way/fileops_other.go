//go:build !windows

package sync2way

import "errors"

// IsFileWriteLocked reports false outside Windows hosts.
func IsFileWriteLocked(path string) bool {
	return false
}

// MoveToRecycleBin requires Windows Shell API support.
func MoveToRecycleBin(path string) error {
	return errors.New("moving local files to Recycle Bin is only supported on Windows")
}
