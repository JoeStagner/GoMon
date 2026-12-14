package main

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestCalculateMemoryUsage(t *testing.T) {
	tests := []struct {
		name      string
		total     uint64
		available uint64
		used      uint64
		percent   float64
		valid     bool
	}{
		{name: "partial usage", total: 16 * 1024, available: 4 * 1024, used: 12 * 1024, percent: 75, valid: true},
		{name: "no usage", total: 100, available: 100, used: 0, percent: 0, valid: true},
		{name: "all used", total: 100, available: 0, used: 100, percent: 100, valid: true},
		{name: "zero total", available: 1},
		{name: "available exceeds total", total: 100, available: 101},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			used, percent, valid := CalculateMemoryUsage(test.total, test.available)
			if used != test.used || valid != test.valid || math.Abs(percent-test.percent) > 0.0001 {
				t.Fatalf("CalculateMemoryUsage() = (%d, %v, %v), want (%d, %v, %v)",
					used, percent, valid, test.used, test.percent, test.valid)
			}
		})
	}
}

type testMemoryProvider struct {
	stats []MemoryStats
	errs  []error
	index int
}

func (p *testMemoryProvider) MemoryStatus() (MemoryStats, error) {
	index := p.index
	p.index++
	if index < len(p.errs) && p.errs[index] != nil {
		return MemoryStats{}, p.errs[index]
	}
	if index >= len(p.stats) {
		return MemoryStats{}, errors.New("no memory sample configured")
	}
	return p.stats[index], nil
}

func TestMemorySamplerHandlesInvalidSamplesAndRecovers(t *testing.T) {
	providerErr := errors.New("memory query failed")
	provider := &testMemoryProvider{
		stats: []MemoryStats{
			{Total: 16 * 1024, Available: 4 * 1024},
			{Total: 0, Available: 0},
			{Total: 16 * 1024, Available: 4 * 1024},
			{Total: 16 * 1024, Available: 8 * 1024},
		},
		errs: []error{nil, nil, providerErr, nil},
	}
	sampler := NewMemorySampler(provider)
	start := time.Now()
	if err := sampler.Sample(start); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); !state.Ready || state.UsedBytes != 12*1024 || state.Utilization != 75 {
		t.Fatalf("unexpected first memory reading: %+v", state)
	}
	if err := sampler.Sample(start.Add(time.Second)); err == nil {
		t.Fatal("zero total memory should be rejected")
	}
	if state := sampler.Snapshot(); state.Ready || state.UsedBytes != 0 || state.Error == "" {
		t.Fatalf("invalid sample should clear the previous reading: %+v", state)
	}
	if err := sampler.Sample(start.Add(2 * time.Second)); !errors.Is(err, providerErr) {
		t.Fatalf("Sample() error = %v, want %v", err, providerErr)
	}
	if state := sampler.Snapshot(); state.Ready || state.Error != providerErr.Error() {
		t.Fatalf("provider error should clear the reading: %+v", state)
	}
	if err := sampler.Sample(start.Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); !state.Ready || state.UsedBytes != 8*1024 || state.Utilization != 50 || state.Error != "" {
		t.Fatalf("sampler should recover immediately: %+v", state)
	}
}

func TestMemoryStateDisplayText(t *testing.T) {
	tests := []struct {
		name  string
		state MemoryState
		want  string
	}{
		{name: "waiting", want: "Waiting for memory sample"},
		{name: "error", state: MemoryState{Error: "query failed"}, want: "Memory unavailable: query failed"},
		{name: "ready", state: MemoryState{UsedBytes: 8 * 1024 * 1024 * 1024, TotalBytes: 16 * 1024 * 1024 * 1024, Utilization: 50, Ready: true}, want: "50.0%  8.0 GiB / 16.0 GiB"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.state.DisplayText()
			if got != test.want {
				t.Fatalf("DisplayText() = %q, want %q", got, test.want)
			}
		})
	}
	if got := formatMemorySize(1024); !strings.Contains(got, "KiB") {
		t.Fatalf("formatMemorySize(1024) = %q, want a KiB value", got)
	}
}
