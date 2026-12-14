package main

import (
	"fmt"
	"math"
	"math/bits"
	"sync"
	"time"
)

type CPUTimes struct {
	Idle   uint64
	Kernel uint64
	User   uint64
}

type CPUProvider interface {
	SystemTimes() (CPUTimes, error)
}

type CPUProcessorTimes struct {
	ID    string
	Times CPUTimes
}

type CPUProcessorProvider interface {
	ProcessorTimes() ([]CPUProcessorTimes, error)
}

type CPUProcessorUsage struct {
	ID          string
	Utilization float64
	Ready       bool
}

type CPUState struct {
	SampledAt      time.Time
	Utilization    float64
	Ready          bool
	Error          string
	ProcessorError string
	Processors     []CPUProcessorUsage
}

type CPUSampler struct {
	provider          CPUProvider
	mu                sync.RWMutex
	previous          *CPUTimes
	previousProcessor map[string]CPUTimes
	state             CPUState
}

func NewCPUSampler(provider CPUProvider) *CPUSampler {
	return &CPUSampler{provider: provider}
}

func CalculateCPUUtilization(previous, current CPUTimes) (float64, bool) {
	if current.Idle < previous.Idle || current.Kernel < previous.Kernel || current.User < previous.User {
		return 0, false
	}
	idleDelta := current.Idle - previous.Idle
	kernelDelta := current.Kernel - previous.Kernel
	userDelta := current.User - previous.User
	if idleDelta > kernelDelta {
		return 0, false
	}
	totalDelta, carry := bits.Add64(kernelDelta, userDelta, 0)
	if carry != 0 || totalDelta == 0 {
		return 0, false
	}
	return math.Max(0, math.Min(100, float64(totalDelta-idleDelta)/float64(totalDelta)*100)), true
}

func (s *CPUSampler) Sample(now time.Time) error {
	current, err := s.provider.SystemTimes()
	if err != nil {
		s.mu.Lock()
		s.previous = nil
		s.previousProcessor = nil
		s.state = CPUState{SampledAt: now.UTC(), Error: err.Error()}
		s.mu.Unlock()
		return err
	}

	var processors []CPUProcessorTimes
	var processorErr error
	if provider, ok := s.provider.(CPUProcessorProvider); ok {
		processors, processorErr = provider.ProcessorTimes()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	state := CPUState{SampledAt: now.UTC()}
	if s.previous != nil {
		state.Utilization, state.Ready = CalculateCPUUtilization(*s.previous, current)
	}
	s.previous = &current
	if processorErr != nil {
		state.ProcessorError = processorErr.Error()
		s.previousProcessor = nil
	} else if _, ok := s.provider.(CPUProcessorProvider); ok {
		state.Processors = s.sampleProcessors(processors)
	} else {
		s.previousProcessor = nil
	}
	s.state = state
	return processorErr
}

func (s *CPUSampler) sampleProcessors(samples []CPUProcessorTimes) []CPUProcessorUsage {
	current := make(map[string]CPUTimes, len(samples))
	for _, sample := range samples {
		if sample.ID != "" {
			current[sample.ID] = sample.Times
		}
	}

	topologyChanged := s.previousProcessor == nil || len(current) != len(s.previousProcessor)
	if !topologyChanged {
		for id := range current {
			if _, ok := s.previousProcessor[id]; !ok {
				topologyChanged = true
				break
			}
		}
	}

	usage := make([]CPUProcessorUsage, 0, len(current))
	for _, sample := range samples {
		if sample.ID == "" {
			continue
		}
		processor := CPUProcessorUsage{ID: sample.ID}
		if !topologyChanged {
			processor.Utilization, processor.Ready = CalculateCPUUtilization(s.previousProcessor[sample.ID], sample.Times)
		}
		usage = append(usage, processor)
	}
	s.previousProcessor = current
	return usage
}

func (s *CPUSampler) Snapshot() CPUState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state := s.state
	state.Processors = append([]CPUProcessorUsage(nil), s.state.Processors...)
	return state
}

func (s CPUState) DisplayText() string {
	if s.Error != "" {
		return "CPU unavailable: " + s.Error
	}
	if !s.Ready {
		return "Waiting for CPU sample"
	}
	return fmt.Sprintf("%.1f%%", s.Utilization)
}
