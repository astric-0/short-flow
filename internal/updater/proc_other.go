//go:build !windows

package updater

import "errors"

func spawnDetachedUpdaterScript(scriptPath string, args ...string) error {
	return errors.New("self-update restart is supported only on Windows")
}
