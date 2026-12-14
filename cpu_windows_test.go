//go:build windows

package main

import (
	"fmt"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsCPUProvider(t *testing.T) {
	provider := newPlatformCPUProvider()
	previous, err := provider.SystemTimes()
	if err != nil {
		t.Fatalf("SystemTimes() first call failed: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	current, err := provider.SystemTimes()
	if err != nil {
		t.Fatalf("SystemTimes() second call failed: %v", err)
	}
	if _, ok := CalculateCPUUtilization(previous, current); !ok {
		t.Fatalf("Windows system-time counters did not produce a valid interval: before=%+v after=%+v", previous, current)
	}
}

func TestWindowsCPUProcessorProvider(t *testing.T) {
	if got := unsafe.Sizeof(systemProcessorPerformanceInformation{}); got != 48 {
		t.Fatalf("SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION size = %d, want 48", got)
	}
	groupCount, _, _ := getActiveProcessorGroupCountProc.Call()
	wantCount := 0
	var expectedIDs []string
	for group := uint16(0); uintptr(group) < groupCount; group++ {
		count, _, _ := getActiveProcessorCountProc.Call(uintptr(group))
		wantCount += int(count)
		for processor := uintptr(0); processor < count; processor++ {
			expectedIDs = append(expectedIDs, fmt.Sprintf("G%d:C%d", group, processor))
		}
	}

	provider := windowsCPUProvider{}
	previous, err := provider.ProcessorTimes()
	if err != nil {
		t.Fatalf("ProcessorTimes() first call failed: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	current, err := provider.ProcessorTimes()
	if err != nil {
		t.Fatalf("ProcessorTimes() second call failed: %v", err)
	}
	if len(previous) != wantCount || len(current) != wantCount {
		t.Fatalf("processor count = (%d, %d), want %d active logical processors", len(previous), len(current), wantCount)
	}
	seen := make(map[string]bool, len(current))
	readyCount := 0
	for index, processor := range current {
		if processor.ID == "" || seen[processor.ID] {
			t.Fatalf("processor ID %q is empty or duplicated", processor.ID)
		}
		seen[processor.ID] = true
		if processor.ID != expectedIDs[index] || processor.ID != previous[index].ID {
			t.Fatalf("processor ID at index %d = %q, want stable ID %q", index, processor.ID, expectedIDs[index])
		}
		if _, ok := CalculateCPUUtilization(previous[index].Times, processor.Times); ok {
			readyCount++
		}
	}
	if readyCount == 0 {
		t.Fatal("processor counters did not produce a valid interval")
	}
}
