package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCalculateRates(t *testing.T) {
	previous := Adapter{ID: "adapter-1", IsUp: true, InOctets: 1000, OutOctets: 2000}
	current := Adapter{ID: "adapter-1", IsUp: true, InOctets: 5000, OutOctets: 6000}

	receive, transmit, ready := CalculateRates(previous, current, 2*time.Second)
	if !ready || receive != 2000 || transmit != 2000 {
		t.Fatalf("CalculateRates() = (%v, %v, %v), want (2000, 2000, true)", receive, transmit, ready)
	}
}

func TestCalculateRatesRejectsInvalidSamples(t *testing.T) {
	base := Adapter{ID: "adapter-1", IsUp: true, InOctets: 100, OutOctets: 200}
	tests := []struct {
		name    string
		current Adapter
		elapsed time.Duration
	}{
		{name: "zero elapsed", current: Adapter{ID: base.ID, IsUp: true, InOctets: 200, OutOctets: 300}},
		{name: "receive counter reset", current: Adapter{ID: base.ID, IsUp: true, InOctets: 50, OutOctets: 300}, elapsed: time.Second},
		{name: "transmit counter reset", current: Adapter{ID: base.ID, IsUp: true, InOctets: 200, OutOctets: 50}, elapsed: time.Second},
		{name: "adapter changed", current: Adapter{ID: "adapter-2", IsUp: true, InOctets: 200, OutOctets: 300}, elapsed: time.Second},
		{name: "adapter down", current: Adapter{ID: base.ID, InOctets: 200, OutOctets: 300}, elapsed: time.Second},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			receive, transmit, ready := CalculateRates(base, test.current, test.elapsed)
			if ready || receive != 0 || transmit != 0 {
				t.Fatalf("CalculateRates() = (%v, %v, %v), want (0, 0, false)", receive, transmit, ready)
			}
		})
	}
}

func TestUtilizationPercent(t *testing.T) {
	tests := []struct {
		name                        string
		receive, transmit           float64
		receiveLimit, transmitLimit uint64
		want                        float64
		known                       bool
	}{
		{name: "highest direction", receive: 1_000_000, transmit: 3_000_000, receiveLimit: 80_000_000, transmitLimit: 40_000_000, want: 60, known: true},
		{name: "no limits", receive: 500, transmit: 700},
		{name: "zero limit ignored", receive: 1_000_000, transmit: 0, receiveLimit: 0, transmitLimit: 0},
		{name: "above limit remains above 100", receive: 2_000_000, receiveLimit: 8_000_000, want: 200, known: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, known := UtilizationPercent(test.receive, test.transmit, test.receiveLimit, test.transmitLimit)
			if known != test.known || math.Abs(got-test.want) > 0.0001 {
				t.Fatalf("UtilizationPercent() = (%v, %v), want (%v, %v)", got, known, test.want, test.known)
			}
		})
	}
}

type testAdapterProvider struct {
	adapters []Adapter
	err      error
}

func (p testAdapterProvider) ListAdapters() ([]Adapter, error) {
	return p.adapters, p.err
}

func TestSamplerFirstAndSubsequentSamples(t *testing.T) {
	provider := testAdapterProvider{adapters: []Adapter{{ID: "adapter-1", Description: "Ethernet", IsUp: true, InOctets: 100, OutOctets: 200}}}
	sampler := NewSampler(provider)
	start := time.Now()
	if err := sampler.Sample(start); err != nil {
		t.Fatal(err)
	}
	if got := sampler.Snapshot().Adapters[0].Ready; got {
		t.Fatal("first sample should not have a rate")
	}

	provider.adapters[0].InOctets += 4000
	provider.adapters[0].OutOctets += 2000
	if err := sampler.Sample(start.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	metric := sampler.Snapshot().Adapters[0]
	if !metric.Ready || metric.ReceiveBytesPerSec != 2000 || metric.TransmitBytesPerSec != 1000 {
		t.Fatalf("unexpected second sample: %+v", metric)
	}
}

func TestSamplerClearsRatesAfterProviderError(t *testing.T) {
	sampler := NewSampler(testAdapterProvider{err: errors.New("adapter query failed")})
	if err := sampler.Sample(time.Now()); err == nil {
		t.Fatal("Sample() should return provider error")
	}
	state := sampler.Snapshot()
	if state.Error != "adapter query failed" || len(state.Adapters) != 0 {
		t.Fatalf("unexpected state after provider failure: %+v", state)
	}
}

func TestHTTPHandlerServesEmbeddedHTML(t *testing.T) {
	response := httptest.NewRecorder()
	newHTTPHandler(NewSampler(testAdapterProvider{})).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("GET / Content-Type = %q, want text/html; charset=utf-8", got)
	}
	if response.Body.String() != indexHTMLFile {
		t.Fatal("GET / body differs from embedded index.html")
	}
	if !strings.Contains(response.Body.String(), "<title>GoMon bandwidth meter</title>") {
		t.Fatal("GET / response does not contain the expected HTML page")
	}
}

func TestHTTPHandlerRejectsUnsupportedHTMLMethodAndPath(t *testing.T) {
	handler := newHTTPHandler(NewSampler(testAdapterProvider{}))

	methodResponse := httptest.NewRecorder()
	handler.ServeHTTP(methodResponse, httptest.NewRequest(http.MethodPost, "/", nil))
	if methodResponse.Code != http.StatusMethodNotAllowed || methodResponse.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("POST / response = (%d, Allow %q), want (405, Allow GET)", methodResponse.Code, methodResponse.Header().Get("Allow"))
	}

	pathResponse := httptest.NewRecorder()
	handler.ServeHTTP(pathResponse, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if pathResponse.Code != http.StatusNotFound {
		t.Fatalf("GET /missing status = %d, want %d", pathResponse.Code, http.StatusNotFound)
	}
}

func TestHTTPHandlerServesJSONState(t *testing.T) {
	sampler := NewSampler(testAdapterProvider{adapters: []Adapter{{ID: "adapter-1", Description: "Ethernet", IsUp: true}}})
	if err := sampler.Sample(time.Now()); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	newHTTPHandler(sampler).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/state", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("GET /api/state status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("GET /api/state Content-Type = %q, want application/json; charset=utf-8", got)
	}
	var state MeterState
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode GET /api/state response: %v", err)
	}
	if len(state.Adapters) != 1 || state.Adapters[0].Adapter.ID != "adapter-1" {
		t.Fatalf("GET /api/state adapters = %+v, want adapter-1", state.Adapters)
	}
}
