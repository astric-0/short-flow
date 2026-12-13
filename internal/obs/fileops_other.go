//go:build !windows

package obs

import "short-flow/internal/sync2way"

func isFileWriteLocked(path string) bool {
	return sync2way.IsFileWriteLocked(path)
}

func moveToRecycleBin(path string) error {
	return sync2way.MoveToRecycleBin(path)
}
