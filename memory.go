package main

import (
	"fmt"
	"sync"
	"time"
)

type MemoryStats struct {
	Total     uint64
	Available uint64
}

type MemoryProvider interface {
	MemoryStatus() (MemoryStats, error)
}

type MemoryState struct {
	SampledAt   time.Time
	UsedBytes   uint64
	TotalBytes  uint64
	Utilization float64
	Ready       bool
	Error       string
}

type MemorySampler struct {
	provider MemoryProvider
	mu       sync.RWMutex
	state    MemoryState
}

func NewMemorySampler(provider MemoryProvider) *MemorySampler {
	return &MemorySampler{provider: provider}
}

func CalculateMemoryUsage(total, available uint64) (used uint64, utilization float64, valid bool) {
	if total == 0 || available > total {
		return 0, 0, false
	}
	used = total - available
	return used, float64(used) / float64(total) * 100, true
}

func (s *MemorySampler) Sample(now time.Time) error {
	stats, err := s.provider.MemoryStatus()
	if err != nil {
		s.mu.Lock()
		s.state = MemoryState{SampledAt: now.UTC(), Error: err.Error()}
		s.mu.Unlock()
		return err
	}

	used, utilization, valid := CalculateMemoryUsage(stats.Total, stats.Available)
	if !valid {
		message := "invalid physical memory counters"
		if stats.Total == 0 {
			message = "total physical memory is zero"
		} else {
			message = "available physical memory exceeds total memory"
		}
		err := fmt.Errorf("%s", message)
		s.mu.Lock()
		s.state = MemoryState{SampledAt: now.UTC(), Error: err.Error()}
		s.mu.Unlock()
		return err
	}

	s.mu.Lock()
	s.state = MemoryState{
		SampledAt: now.UTC(), UsedBytes: used, TotalBytes: stats.Total,
		Utilization: utilization, Ready: true,
	}
	s.mu.Unlock()
	return nil
}

func (s *MemorySampler) Snapshot() MemoryState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

func (s MemoryState) DisplayText() string {
	if s.Error != "" {
		return "Memory unavailable: " + s.Error
	}
	if !s.Ready {
		return "Waiting for memory sample"
	}
	return fmt.Sprintf("%.1f%%  %s / %s", s.Utilization,
		formatMemorySize(s.UsedBytes), formatMemorySize(s.TotalBytes))
}

func formatMemorySize(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}

	value := float64(bytes)
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	index := -1
	for value >= unit && index+1 < len(units) {
		value /= unit
		index++
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}
