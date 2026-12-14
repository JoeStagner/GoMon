//go:build windows

package main

import (
	"testing"
	"time"
	"unsafe"
)

func TestWindowsDiskProvider(t *testing.T) {
	if got := unsafe.Sizeof(pdhFormattedCounterValue{}); got != 16 {
		t.Fatalf("PDH_FMT_COUNTERVALUE size = %d, want 16", got)
	}
	provider := &windowsDiskProvider{}
	t.Cleanup(func() {
		if err := provider.Close(); err != nil {
			t.Errorf("Close() failed: %v", err)
		}
	})
	if _, err := provider.DiskCounters(); err != nil {
		t.Fatalf("DiskCounters() first collection failed: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	counters, err := provider.DiskCounters()
	if err != nil {
		t.Fatalf("DiskCounters() second collection failed: %v", err)
	}
	if !validDiskCounters(counters) {
		t.Fatalf("PDH returned invalid disk counters: %+v", counters)
	}
	if provider.collections < 2 {
		t.Fatalf("PDH collection count = %d, want at least 2", provider.collections)
	}
}
