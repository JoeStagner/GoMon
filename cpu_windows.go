//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	kernel32DLL                      = syscall.NewLazyDLL("kernel32.dll")
	getSystemTimesProc               = kernel32DLL.NewProc("GetSystemTimes")
	getActiveProcessorGroupCountProc = kernel32DLL.NewProc("GetActiveProcessorGroupCount")
	getActiveProcessorCountProc      = kernel32DLL.NewProc("GetActiveProcessorCount")
	getCurrentThreadProc             = kernel32DLL.NewProc("GetCurrentThread")
	setThreadGroupAffinityProc       = kernel32DLL.NewProc("SetThreadGroupAffinity")
	ntdllDLL                         = syscall.NewLazyDLL("ntdll.dll")
	ntQuerySystemInformationProc     = ntdllDLL.NewProc("NtQuerySystemInformation")
)

const systemProcessorPerformanceInformationClass = 8

type windowsCPUProvider struct{}

type cpuFiletime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

type cpuGroupAffinity struct {
	Mask     uintptr
	Group    uint16
	Reserved [3]uint16
}

type systemProcessorPerformanceInformation struct {
	IdleTime   int64
	KernelTime int64
	UserTime   int64
	Reserved1  [2]int64
	Reserved2  uint32
	Padding    uint32
}

func newPlatformCPUProvider() CPUProvider {
	return windowsCPUProvider{}
}

func (windowsCPUProvider) SystemTimes() (CPUTimes, error) {
	var idle, kernel, user cpuFiletime
	result, _, callErr := getSystemTimesProc.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if result == 0 {
		if callErr == syscall.Errno(0) {
			return CPUTimes{}, fmt.Errorf("GetSystemTimes failed")
		}
		return CPUTimes{}, fmt.Errorf("GetSystemTimes: %w", callErr)
	}
	return CPUTimes{
		Idle:   filetimeValue(idle),
		Kernel: filetimeValue(kernel),
		User:   filetimeValue(user),
	}, nil
}

func (windowsCPUProvider) ProcessorTimes() ([]CPUProcessorTimes, error) {
	groupCount, _, callErr := getActiveProcessorGroupCountProc.Call()
	if groupCount == 0 {
		return nil, cpuWindowsCallError("GetActiveProcessorGroupCount", callErr)
	}
	thread, _, callErr := getCurrentThreadProc.Call()
	if thread == 0 {
		return nil, cpuWindowsCallError("GetCurrentThread", callErr)
	}

	processors := make([]CPUProcessorTimes, 0)
	for group := uint16(0); uintptr(group) < groupCount; group++ {
		activeCount, _, callErr := getActiveProcessorCountProc.Call(uintptr(group))
		if activeCount == 0 {
			return nil, cpuWindowsCallError(fmt.Sprintf("GetActiveProcessorCount(group %d)", group), callErr)
		}
		times, err := processorTimesForGroup(thread, group, uint32(activeCount))
		if err != nil {
			return nil, err
		}
		processors = append(processors, times...)
	}
	return processors, nil
}

func processorTimesForGroup(thread uintptr, group uint16, processorCount uint32) ([]CPUProcessorTimes, error) {
	requested := cpuGroupAffinity{Mask: 1, Group: group}
	var previous cpuGroupAffinity
	result, _, callErr := setThreadGroupAffinityProc.Call(thread,
		uintptr(unsafe.Pointer(&requested)), uintptr(unsafe.Pointer(&previous)))
	if result == 0 {
		return nil, cpuWindowsCallError(fmt.Sprintf("SetThreadGroupAffinity(group %d)", group), callErr)
	}
	defer func() {
		setThreadGroupAffinityProc.Call(thread, uintptr(unsafe.Pointer(&previous)), 0)
	}()

	infos := make([]systemProcessorPerformanceInformation, processorCount)
	bufferSize := uint32(len(infos)) * uint32(unsafe.Sizeof(systemProcessorPerformanceInformation{}))
	var returnedLength uint32
	status, _, _ := ntQuerySystemInformationProc.Call(
		systemProcessorPerformanceInformationClass,
		uintptr(unsafe.Pointer(&infos[0])),
		uintptr(bufferSize),
		uintptr(unsafe.Pointer(&returnedLength)),
	)
	if int32(status) < 0 {
		return nil, fmt.Errorf("NtQuerySystemInformation(SystemProcessorPerformanceInformation, group %d) failed with NTSTATUS 0x%08X", group, uint32(status))
	}
	if returnedLength != bufferSize {
		return nil, fmt.Errorf("processor count changed while reading group %d: got %d bytes, want %d", group, returnedLength, bufferSize)
	}

	processors := make([]CPUProcessorTimes, len(infos))
	for index, info := range infos {
		if info.IdleTime < 0 || info.KernelTime < 0 || info.UserTime < 0 {
			return nil, fmt.Errorf("processor group %d index %d returned a negative time counter", group, index)
		}
		processors[index] = CPUProcessorTimes{
			ID: fmt.Sprintf("G%d:C%d", group, index),
			Times: CPUTimes{
				Idle: uint64(info.IdleTime), Kernel: uint64(info.KernelTime), User: uint64(info.UserTime),
			},
		}
	}
	return processors, nil
}

func cpuWindowsCallError(name string, err error) error {
	if err == syscall.Errno(0) {
		return fmt.Errorf("%s failed", name)
	}
	return fmt.Errorf("%s: %w", name, err)
}

func filetimeValue(value cpuFiletime) uint64 {
	return uint64(value.HighDateTime)<<32 | uint64(value.LowDateTime)
}
