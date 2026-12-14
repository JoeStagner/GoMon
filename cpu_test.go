package main

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestCalculateCPUUtilization(t *testing.T) {
	tests := []struct {
		name   string
		before CPUTimes
		after  CPUTimes
		want   float64
		wantOK bool
	}{
		{name: "idle", before: CPUTimes{Idle: 10, Kernel: 20, User: 5}, after: CPUTimes{Idle: 20, Kernel: 30, User: 5}, want: 0, wantOK: true},
		{name: "busy", before: CPUTimes{Idle: 10, Kernel: 20, User: 5}, after: CPUTimes{Idle: 10, Kernel: 20, User: 15}, want: 100, wantOK: true},
		{name: "mixed", before: CPUTimes{Idle: 50, Kernel: 100, User: 20}, after: CPUTimes{Idle: 70, Kernel: 130, User: 50}, want: 100.0 / 3.0 * 2, wantOK: true},
		{name: "unchanged", before: CPUTimes{Idle: 10, Kernel: 20, User: 5}, after: CPUTimes{Idle: 10, Kernel: 20, User: 5}},
		{name: "idle reset", before: CPUTimes{Idle: 20, Kernel: 20, User: 5}, after: CPUTimes{Idle: 10, Kernel: 30, User: 10}},
		{name: "kernel reset", before: CPUTimes{Idle: 10, Kernel: 20, User: 5}, after: CPUTimes{Idle: 11, Kernel: 19, User: 6}},
		{name: "user reset", before: CPUTimes{Idle: 10, Kernel: 20, User: 5}, after: CPUTimes{Idle: 11, Kernel: 21, User: 4}},
		{name: "idle exceeds kernel delta", before: CPUTimes{}, after: CPUTimes{Idle: 2, Kernel: 1, User: 1}},
		{name: "total counter overflow", before: CPUTimes{}, after: CPUTimes{Kernel: ^uint64(0), User: 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := CalculateCPUUtilization(test.before, test.after)
			if ok != test.wantOK || math.Abs(got-test.want) > 0.0001 {
				t.Fatalf("CalculateCPUUtilization() = (%v, %v), want (%v, %v)", got, ok, test.want, test.wantOK)
			}
		})
	}
}

type testCPUProvider struct {
	times []CPUTimes
	errs  []error
	index int
}

func (p *testCPUProvider) SystemTimes() (CPUTimes, error) {
	index := p.index
	p.index++
	if index < len(p.errs) && p.errs[index] != nil {
		return CPUTimes{}, p.errs[index]
	}
	if index >= len(p.times) {
		return CPUTimes{}, errors.New("no CPU sample configured")
	}
	return p.times[index], nil
}

func TestCPUSamplerWaitsForSamplesAndRecovers(t *testing.T) {
	providerErr := errors.New("system time query failed")
	provider := &testCPUProvider{
		times: []CPUTimes{
			{Idle: 10, Kernel: 20, User: 5},
			{Idle: 20, Kernel: 30, User: 15},
			{Idle: 2, Kernel: 3, User: 1},
			{Idle: 2, Kernel: 3, User: 1},
			{Idle: 4, Kernel: 7, User: 2},
		},
		errs: []error{nil, nil, providerErr, nil, nil},
	}
	sampler := NewCPUSampler(provider)
	start := time.Now()
	if err := sampler.Sample(start); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); state.Ready || state.Error != "" {
		t.Fatalf("first sample should wait without error: %+v", state)
	}
	if err := sampler.Sample(start.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); !state.Ready || math.Abs(state.Utilization-50) > 0.0001 {
		t.Fatalf("second sample should report 50%% usage: %+v", state)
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
	if state := sampler.Snapshot(); state.Ready || state.Error != "" {
		t.Fatalf("first sample after error should wait: %+v", state)
	}
	if err := sampler.Sample(start.Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); !state.Ready || state.Error != "" {
		t.Fatalf("sampler should recover after a fresh sample: %+v", state)
	}
}

func TestCPUSamplerClearsUsageOnCounterReset(t *testing.T) {
	provider := &testCPUProvider{times: []CPUTimes{
		{Idle: 10, Kernel: 20, User: 5},
		{Idle: 20, Kernel: 30, User: 15},
		{Idle: 2, Kernel: 3, User: 1},
		{Idle: 4, Kernel: 7, User: 2},
	}}
	sampler := NewCPUSampler(provider)
	start := time.Now()
	for index := 0; index < 2; index++ {
		if err := sampler.Sample(start.Add(time.Duration(index) * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if state := sampler.Snapshot(); !state.Ready {
		t.Fatalf("expected a valid reading before reset: %+v", state)
	}
	if err := sampler.Sample(start.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); state.Ready || state.Utilization != 0 {
		t.Fatalf("counter reset should clear the old utilization: %+v", state)
	}
	if err := sampler.Sample(start.Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if state := sampler.Snapshot(); !state.Ready {
		t.Fatalf("sampler should recover from a fresh counter baseline: %+v", state)
	}
}

type testCPUProcessorProvider struct {
	aggregateSamples []CPUTimes
	aggregateErrors  []error
	processorSamples [][]CPUProcessorTimes
	processorErrors  []error
	aggregateIndex   int
	processorIndex   int
}

func (p *testCPUProcessorProvider) SystemTimes() (CPUTimes, error) {
	index := p.aggregateIndex
	p.aggregateIndex++
	if index < len(p.aggregateErrors) && p.aggregateErrors[index] != nil {
		return CPUTimes{}, p.aggregateErrors[index]
	}
	if index >= len(p.aggregateSamples) {
		return CPUTimes{}, errors.New("no aggregate CPU sample configured")
	}
	return p.aggregateSamples[index], nil
}

func (p *testCPUProcessorProvider) ProcessorTimes() ([]CPUProcessorTimes, error) {
	index := p.processorIndex
	p.processorIndex++
	if index < len(p.processorErrors) && p.processorErrors[index] != nil {
		return nil, p.processorErrors[index]
	}
	if index >= len(p.processorSamples) {
		return nil, errors.New("no processor CPU sample configured")
	}
	return p.processorSamples[index], nil
}

func TestCPUSamplerTracksIndividualProcessors(t *testing.T) {
	provider := &testCPUProcessorProvider{
		aggregateSamples: []CPUTimes{{}, {User: 10}},
		processorSamples: [][]CPUProcessorTimes{
			{
				{ID: "G0:C0", Times: CPUTimes{Idle: 20, Kernel: 40, User: 10}},
				{ID: "G0:C1", Times: CPUTimes{Idle: 10, Kernel: 20, User: 5}},
			},
			{
				{ID: "G0:C0", Times: CPUTimes{Idle: 30, Kernel: 60, User: 20}},
				{ID: "G0:C1", Times: CPUTimes{Idle: 10, Kernel: 20, User: 15}},
			},
		},
	}
	sampler := NewCPUSampler(provider)
	start := time.Now()
	for index := 0; index < 2; index++ {
		if err := sampler.Sample(start.Add(time.Duration(index) * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	state := sampler.Snapshot()
	if !state.Ready || len(state.Processors) != 2 {
		t.Fatalf("expected aggregate and two processor readings: %+v", state)
	}
	if state.Processors[0].ID != "G0:C0" || !state.Processors[0].Ready || math.Abs(state.Processors[0].Utilization-100.0/3.0*2) > 0.0001 {
		t.Fatalf("unexpected first processor reading: %+v", state.Processors[0])
	}
	if state.Processors[1].ID != "G0:C1" || !state.Processors[1].Ready || state.Processors[1].Utilization != 100 {
		t.Fatalf("unexpected second processor reading: %+v", state.Processors[1])
	}
}

func TestCPUSamplerResetsProcessorBaselinesOnTopologyChange(t *testing.T) {
	provider := &testCPUProcessorProvider{
		aggregateSamples: []CPUTimes{{}, {User: 10}, {User: 20}},
		processorSamples: [][]CPUProcessorTimes{
			{{ID: "G0:C0", Times: CPUTimes{User: 10}}},
			{{ID: "G0:C0", Times: CPUTimes{User: 20}}},
			{
				{ID: "G0:C0", Times: CPUTimes{User: 30}},
				{ID: "G0:C1", Times: CPUTimes{User: 10}},
			},
		},
	}
	sampler := NewCPUSampler(provider)
	start := time.Now()
	for index := 0; index < 3; index++ {
		if err := sampler.Sample(start.Add(time.Duration(index) * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	state := sampler.Snapshot()
	if len(state.Processors) != 2 {
		t.Fatalf("topology change should expose both processors: %+v", state.Processors)
	}
	for _, processor := range state.Processors {
		if processor.Ready || processor.Utilization != 0 {
			t.Fatalf("topology change should require new baselines, got %+v", processor)
		}
	}
}

func TestCPUSamplerHandlesProcessorCounterResetAndProviderRecovery(t *testing.T) {
	providerErr := errors.New("processor counters unavailable")
	provider := &testCPUProcessorProvider{
		aggregateSamples: []CPUTimes{{}, {User: 10}, {User: 20}, {User: 30}, {User: 40}},
		processorSamples: [][]CPUProcessorTimes{
			{
				{ID: "G0:C0", Times: CPUTimes{User: 10}},
				{ID: "G0:C1", Times: CPUTimes{User: 10}},
			},
			{
				{ID: "G0:C0", Times: CPUTimes{User: 20}},
				{ID: "G0:C1", Times: CPUTimes{User: 20}},
			},
			{
				{ID: "G0:C0", Times: CPUTimes{User: 30}},
				{ID: "G0:C1", Times: CPUTimes{User: 2}},
			},
			{{ID: "G0:C0", Times: CPUTimes{User: 40}}},
			{{ID: "G0:C0", Times: CPUTimes{User: 50}}},
		},
		processorErrors: []error{nil, nil, nil, providerErr, nil},
	}
	sampler := NewCPUSampler(provider)
	start := time.Now()
	for index := 0; index < 3; index++ {
		if err := sampler.Sample(start.Add(time.Duration(index) * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	state := sampler.Snapshot()
	if len(state.Processors) != 2 || !state.Processors[0].Ready || state.Processors[1].Ready {
		t.Fatalf("a reset should clear only the affected processor reading: %+v", state.Processors)
	}
	if err := sampler.Sample(start.Add(3 * time.Second)); !errors.Is(err, providerErr) {
		t.Fatalf("Sample() error = %v, want %v", err, providerErr)
	}
	state = sampler.Snapshot()
	if state.Error != "" || state.ProcessorError != providerErr.Error() || len(state.Processors) != 0 {
		t.Fatalf("processor provider error should clear processor readings independently: %+v", state)
	}
	if err := sampler.Sample(start.Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	state = sampler.Snapshot()
	if state.ProcessorError != "" || len(state.Processors) != 1 || state.Processors[0].Ready {
		t.Fatalf("first processor sample after recovery should establish a baseline: %+v", state)
	}
}
