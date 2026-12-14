//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var globalMemoryStatusExProc = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

type windowsMemoryProvider struct{}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func newPlatformMemoryProvider() MemoryProvider {
	return windowsMemoryProvider{}
}

func (windowsMemoryProvider) MemoryStatus() (MemoryStats, error) {
	status := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	result, _, callErr := globalMemoryStatusExProc.Call(uintptr(unsafe.Pointer(&status)))
	if result == 0 {
		if callErr == syscall.Errno(0) {
			return MemoryStats{}, fmt.Errorf("GlobalMemoryStatusEx failed")
		}
		return MemoryStats{}, fmt.Errorf("GlobalMemoryStatusEx: %w", callErr)
	}
	return MemoryStats{Total: status.TotalPhys, Available: status.AvailPhys}, nil
}
