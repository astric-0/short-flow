//go:build !windows

package clips

import "runtime"

// DetectHardwareCapacity probes logical CPU count on non-Windows platforms.
func DetectHardwareCapacity() HardwareCapacity {
	return HardwareCapacity{
		LogicalCPUs: runtime.NumCPU(),
	}
}
