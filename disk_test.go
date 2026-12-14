package main

import (
	"errors"
	"math"
	"testing"
	"time"
)

type testDiskProvider struct {
	counters []DiskCounters
	errors   []error
	index    int
}

func (p *testDiskProvider) DiskCounters() (DiskCounters, error) {
	index := p.index
	p.index++
	if index < len(p.errors) && p.errors[index] != nil {
		return DiskCounters{}, p.errors[index]
	}
	if index >= len(p.counters) {
		return DiskCounters{}, errors.New("no disk sample configured")
	}
	return p.counters[index], nil
}

func TestDiskSamplerWaitsThenReportsCountersOverOneHundredPercent(t *testing.T) {
	provider := &testDiskProvider{counters: []DiskCounters{
		{BusyPercent: 12.5, ReadBytesPerSec: 1024, WriteBytesPerSec: 2048},
		{BusyPercent: 137.5, ReadBytesPerSec: 4096, WriteBytesPerSec: 8192},
	}}
	sampler := NewDiskSampler(provider)
	start := time.Now()
	if err := sampler.Sample(start); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); state.Ready || state.Error != "" {
		t.Fatalf("first collection should wait without error: %+v", state)
	}
	if err := sampler.Sample(start.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	state := sampler.Snapshot()
	if !state.Ready || state.BusyPercent != 137.5 || state.ReadBytesPerSec != 4096 || state.WriteBytesPerSec != 8192 {
		t.Fatalf("second collection should preserve disk counters: %+v", state)
	}
}

func TestDiskSamplerRejectsInvalidCounters(t *testing.T) {
	tests := []struct {
		name     string
		counters DiskCounters
	}{
		{name: "negative busy time", counters: DiskCounters{BusyPercent: -1}},
		{name: "nan read rate", counters: DiskCounters{ReadBytesPerSec: math.NaN()}},
		{name: "infinite write rate", counters: DiskCounters{WriteBytesPerSec: math.Inf(1)}},
		{name: "negative read rate", counters: DiskCounters{ReadBytesPerSec: -1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sampler := NewDiskSampler(&testDiskProvider{counters: []DiskCounters{test.counters}})
			if err := sampler.Sample(time.Now()); err == nil {
				t.Fatal("Sample() should reject invalid counters")
			}
			state := sampler.Snapshot()
			if state.Ready || state.Error != "invalid disk counters" || state.BusyPercent != 0 {
				t.Fatalf("invalid counters should clear disk readings: %+v", state)
			}
		})
	}
}

func TestDiskSamplerClearsErrorsAndRecovers(t *testing.T) {
	providerErr := errors.New("PDH collection failed")
	provider := &testDiskProvider{
		counters: []DiskCounters{
			{BusyPercent: 10, ReadBytesPerSec: 100, WriteBytesPerSec: 200},
			{BusyPercent: 20, ReadBytesPerSec: 300, WriteBytesPerSec: 400},
			{BusyPercent: 30, ReadBytesPerSec: 500, WriteBytesPerSec: 600},
			{BusyPercent: 40, ReadBytesPerSec: 700, WriteBytesPerSec: 800},
			{BusyPercent: 50, ReadBytesPerSec: 900, WriteBytesPerSec: 1000},
		},
		errors: []error{nil, nil, providerErr, nil, nil},
	}
	sampler := NewDiskSampler(provider)
	start := time.Now()
	for index := 0; index < 2; index++ {
		if err := sampler.Sample(start.Add(time.Duration(index) * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if state := sampler.Snapshot(); !state.Ready {
		t.Fatalf("expected a valid reading before provider failure: %+v", state)
	}
	if err := sampler.Sample(start.Add(2 * time.Second)); !errors.Is(err, providerErr) {
		t.Fatalf("Sample() error = %v, want %v", err, providerErr)
	}
	if state := sampler.Snapshot(); state.Ready || state.Error != providerErr.Error() || state.ReadBytesPerSec != 0 {
		t.Fatalf("provider failure should clear stale readings: %+v", state)
	}
	if err := sampler.Sample(start.Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); state.Ready || state.Error != "" {
		t.Fatalf("first sample after recovery should wait: %+v", state)
	}
	if err := sampler.Sample(start.Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); !state.Ready || state.BusyPercent != 50 {
		t.Fatalf("sampler should recover after two successful collections: %+v", state)
	}
}

func TestFormatDiskRate(t *testing.T) {
	tests := []struct {
		bytes float64
		want  string
	}{
		{bytes: 0, want: "0 B/s"},
		{bytes: 512, want: "512 B/s"},
		{bytes: 1536, want: "1.5 KiB/s"},
		{bytes: 2 * 1024 * 1024, want: "2.0 MiB/s"},
	}
	for _, test := range tests {
		if got := FormatDiskRate(test.bytes); got != test.want {
			t.Errorf("FormatDiskRate(%v) = %q, want %q", test.bytes, got, test.want)
		}
	}
}
