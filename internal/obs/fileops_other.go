//go:build !windows

package obs

import "errors"

func isFileWriteLocked(path string) bool {
	return false
}

func moveToRecycleBin(path string) error {
	return errors.New("moving local files to Recycle Bin is only supported on Windows")
}
