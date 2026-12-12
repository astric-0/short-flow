//go:build !windows

package window

import (
	"fmt"
	"os"
)

// ShowErrorDialog writes startup errors to stderr on non-Windows hosts.
func ShowErrorDialog(title, message string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
}

// FocusCurrentProcessWindow is a no-op outside Windows.
func FocusCurrentProcessWindow() {}

// OpenPath is unsupported outside Windows.
func OpenPath(target string) error {
	return fmt.Errorf("open path unsupported on this platform: %s", target)
}
