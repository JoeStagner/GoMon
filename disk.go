package main

import (
	"fmt"
	"math"
	"sync"
	"time"
)

type DiskCounters struct {
	BusyPercent      float64
	ReadBytesPerSec  float64
	WriteBytesPerSec float64
}

type DiskProvider interface {
	DiskCounters() (DiskCounters, error)
}

type DiskState struct {
	SampledAt        time.Time
	BusyPercent      float64
	ReadBytesPerSec  float64
	WriteBytesPerSec float64
	Ready            bool
	Error            string
}

type DiskSampler struct {
	provider    DiskProvider
	mu          sync.RWMutex
	hasPrevious bool
	state       DiskState
}

func NewDiskSampler(provider DiskProvider) *DiskSampler {
	return &DiskSampler{provider: provider}
}

func (s *DiskSampler) Sample(now time.Time) error {
	counters, err := s.provider.DiskCounters()
	if err != nil {
		s.mu.Lock()
		s.hasPrevious = false
		s.state = DiskState{SampledAt: now.UTC(), Error: err.Error()}
		s.mu.Unlock()
		return err
	}
	if !validDiskCounters(counters) {
		err := fmt.Errorf("invalid disk counters")
		if resetter, ok := s.provider.(interface{ Reset() }); ok {
			resetter.Reset()
		}
		s.mu.Lock()
		s.hasPrevious = false
		s.state = DiskState{SampledAt: now.UTC(), Error: err.Error()}
		s.mu.Unlock()
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	state := DiskState{SampledAt: now.UTC()}
	if s.hasPrevious {
		state.BusyPercent = counters.BusyPercent
		state.ReadBytesPerSec = counters.ReadBytesPerSec
		state.WriteBytesPerSec = counters.WriteBytesPerSec
		state.Ready = true
	}
	s.hasPrevious = true
	s.state = state
	return nil
}

func validDiskCounters(counters DiskCounters) bool {
	values := []float64{counters.BusyPercent, counters.ReadBytesPerSec, counters.WriteBytesPerSec}
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return false
		}
	}
	return true
}

func (s *DiskSampler) Snapshot() DiskState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

func (s *DiskSampler) Close() error {
	if closer, ok := s.provider.(interface{ Close() error }); ok {
		return closer.Close()
	}
	return nil
}

func (s DiskState) DisplayText() string {
	if s.Error != "" {
		return "Disk I/O unavailable: " + s.Error
	}
	if !s.Ready {
		return "Waiting for disk counters"
	}
	return fmt.Sprintf("%.1f%%  Read %s  Write %s", s.BusyPercent,
		FormatDiskRate(s.ReadBytesPerSec), FormatDiskRate(s.WriteBytesPerSec))
}

func FormatDiskRate(bytesPerSecond float64) string {
	if math.IsNaN(bytesPerSecond) || math.IsInf(bytesPerSecond, 0) || bytesPerSecond < 0 {
		return "—"
	}
	const unit = 1024
	if bytesPerSecond < unit {
		return fmt.Sprintf("%.0f B/s", bytesPerSecond)
	}
	value := bytesPerSecond
	units := []string{"KiB/s", "MiB/s", "GiB/s", "TiB/s", "PiB/s", "EiB/s"}
	index := -1
	for value >= unit && index+1 < len(units) {
		value /= unit
		index++
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}
