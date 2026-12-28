//go:build windows

package clips

import (
	"runtime"
	"syscall"
	"unsafe"
)

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

var procGlobalMemoryStatusEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// DetectHardwareCapacity probes runtime CPU threads and physical memory headroom on Windows.
func DetectHardwareCapacity() HardwareCapacity {
	cap := HardwareCapacity{
		LogicalCPUs: runtime.NumCPU(),
	}
	var ms memoryStatusEx
	ms.dwLength = uint32(unsafe.Sizeof(ms))
	if r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r1 != 0 {
		const mb = uint64(1024 * 1024)
		cap.TotalRAMMB = int64(ms.ullTotalPhys / mb)
		cap.AvailRAMMB = int64(ms.ullAvailPhys / mb)
	}
	return cap
}
