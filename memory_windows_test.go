//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestMemoryStatusExLayout(t *testing.T) {
	if got := unsafe.Sizeof(memoryStatusEx{}); got != 64 {
		t.Fatalf("MEMORYSTATUSEX size = %d, want 64", got)
	}
}

func TestWindowsMemoryProvider(t *testing.T) {
	stats, err := newPlatformMemoryProvider().MemoryStatus()
	if err != nil {
		t.Fatalf("MemoryStatus() failed: %v", err)
	}
	if stats.Total == 0 || stats.Available > stats.Total {
		t.Fatalf("Windows returned invalid physical memory counters: %+v", stats)
	}
	if _, _, valid := CalculateMemoryUsage(stats.Total, stats.Available); !valid {
		t.Fatalf("Windows memory counters are not valid for utilization: %+v", stats)
	}
}
