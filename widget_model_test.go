package main

import (
	"math"
	"path/filepath"
	"testing"
)

func TestSelectAdapterMetric(t *testing.T) {
	adapters := []AdapterMetric{
		{Adapter: Adapter{ID: "virtual", IsUp: true}},
		{Adapter: Adapter{ID: "wifi", IsUp: true, IsPhysical: true}},
		{Adapter: Adapter{ID: "offline", IsPhysical: true}},
	}
	if got, ok := SelectAdapterMetric(adapters, "virtual"); !ok || got.Adapter.ID != "virtual" {
		t.Fatalf("explicit adapter selection = (%q, %v), want virtual", got.Adapter.ID, ok)
	}
	if got, ok := SelectAdapterMetric(adapters, "missing"); !ok || got.Adapter.ID != "wifi" {
		t.Fatalf("preferred adapter selection = (%q, %v), want wifi", got.Adapter.ID, ok)
	}
	if _, ok := SelectAdapterMetric(nil, ""); ok {
		t.Fatal("empty adapter list should not select an adapter")
	}
}

func TestAdapterNavigation(t *testing.T) {
	adapters := []AdapterMetric{
		{Adapter: Adapter{ID: "ethernet", Name: "Ethernet"}},
		{Adapter: Adapter{ID: "wifi", Name: "Wi-Fi"}},
	}
	tests := []struct {
		name          string
		adapters      []AdapterMetric
		selectedID    string
		direction     int
		wantID        string
		wantIndex     int
		canPrevious   bool
		canNext       bool
		wantSelection bool
	}{
		{name: "empty", selectedID: "", direction: 1, wantIndex: -1},
		{name: "single", adapters: adapters[:1], selectedID: "ethernet", direction: 1, wantID: "ethernet", wantIndex: 0, wantSelection: true},
		{name: "next", adapters: adapters, selectedID: "ethernet", direction: 1, wantID: "wifi", wantIndex: 0, canNext: true, wantSelection: true},
		{name: "previous", adapters: adapters, selectedID: "wifi", direction: -1, wantID: "ethernet", wantIndex: 1, canPrevious: true, wantSelection: true},
		{name: "first boundary", adapters: adapters, selectedID: "ethernet", direction: -1, wantID: "ethernet", wantIndex: 0, canNext: true, wantSelection: true},
		{name: "last boundary", adapters: adapters, selectedID: "wifi", direction: 1, wantID: "wifi", wantIndex: 1, canPrevious: true, wantSelection: true},
		{name: "unknown selection uses preferred adapter", adapters: adapters, selectedID: "missing", direction: 1, wantID: "wifi", wantIndex: 0, canNext: true, wantSelection: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			index, canPrevious, canNext := AdapterNavigation(test.adapters, test.selectedID)
			if index != test.wantIndex || canPrevious != test.canPrevious || canNext != test.canNext {
				t.Fatalf("AdapterNavigation() = (%d, %v, %v), want (%d, %v, %v)",
					index, canPrevious, canNext, test.wantIndex, test.canPrevious, test.canNext)
			}
			got, ok := NavigateAdapter(test.adapters, test.selectedID, test.direction)
			if ok != test.wantSelection || ok && got.Adapter.ID != test.wantID {
				t.Fatalf("NavigateAdapter() = (%q, %v), want (%q, %v)", got.Adapter.ID, ok, test.wantID, test.wantSelection)
			}
		})
	}
}

func TestAdapterDisplayNameFallbacks(t *testing.T) {
	tests := []struct {
		name    string
		adapter Adapter
		want    string
	}{
		{name: "name", adapter: Adapter{Name: "Ethernet", Description: "Ethernet controller", ID: "id"}, want: "Ethernet"},
		{name: "description fallback", adapter: Adapter{Description: "Ethernet controller", ID: "id"}, want: "Ethernet controller"},
		{name: "id fallback", adapter: Adapter{ID: "adapter-id"}, want: "adapter-id"},
		{name: "unknown", want: "Unknown adapter"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := AdapterDisplayName(test.adapter); got != test.want {
				t.Fatalf("AdapterDisplayName() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestParseLimitBps(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  uint64
	}{
		{name: "decimal Mbps", input: "12.5", want: 12_500_000},
		{name: "spaces", input: " 1 ", want: 1_000_000},
		{name: "zero", input: "0"},
		{name: "invalid", input: "fast"},
		{name: "negative", input: "-10"},
		{name: "not finite", input: "NaN"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ParseLimitBps(test.input); got != test.want {
				t.Fatalf("ParseLimitBps(%q) = %d, want %d", test.input, got, test.want)
			}
		})
	}
	if got := ParseLimitBps("1e300"); got != ^uint64(0) {
		t.Fatalf("overflow limit = %d, want saturation", got)
	}
	if got := DefaultLimitText(1_000_000_000); got != "1000.00" {
		t.Fatalf("DefaultLimitText() = %q, want 1000.00", got)
	}
}

func TestBuildWidgetDisplayStates(t *testing.T) {
	active := AdapterMetric{Adapter: Adapter{ID: "ethernet", IsUp: true, Description: "Ethernet"}, ReceiveBytesPerSec: 2_000_000, TransmitBytesPerSec: 100_000, Ready: true}
	tests := []struct {
		name      string
		state     MeterState
		downLimit string
		upLimit   string
		status    string
		ready     bool
		percent   float64
		fill      float64
	}{
		{name: "provider error", state: MeterState{Error: "query failed"}, status: "query failed"},
		{name: "no adapters", status: "No network adapters found"},
		{name: "disconnected", state: MeterState{Adapters: []AdapterMetric{{Adapter: Adapter{ID: "ethernet", Name: "Ethernet"}}}}, status: "Adapter is disconnected"},
		{name: "waiting", state: MeterState{Adapters: []AdapterMetric{{Adapter: active.Adapter, Ready: false}}}, status: "Collecting the first counter sample"},
		{name: "unknown limits", state: MeterState{Adapters: []AdapterMetric{active}}, status: "Set a bandwidth limit", ready: true},
		{name: "over limit", state: MeterState{Adapters: []AdapterMetric{active}}, downLimit: "10", upLimit: "100", status: "Above configured limit", ready: true, percent: 160, fill: 100},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			display := BuildWidgetDisplay(test.state, "ethernet", test.downLimit, test.upLimit)
			if display.Status != test.status || display.Ready != test.ready || math.Abs(display.Percent-test.percent) > 0.0001 || display.FillPercent != test.fill {
				t.Fatalf("BuildWidgetDisplay() = %+v, want status %q, ready %v, percent %v, fill %v", display, test.status, test.ready, test.percent, test.fill)
			}
			if test.state.Error == "" && len(test.state.Adapters) > 0 && display.AdapterName != "Ethernet" {
				t.Fatalf("BuildWidgetDisplay() adapter name = %q, want Ethernet", display.AdapterName)
			}
		})
	}
}

func TestWidgetSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "settings.json")
	settings := WidgetSettings{
		SelectedAdapterID: "ethernet",
		Limits: map[string]AdapterLimits{
			"ethernet": {DownloadMbps: "900", UploadMbps: "100"},
		},
	}
	if err := SaveWidgetSettings(path, settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadWidgetSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SelectedAdapterID != settings.SelectedAdapterID || loaded.Limits["ethernet"] != settings.Limits["ethernet"] {
		t.Fatalf("settings round trip = %+v, want %+v", loaded, settings)
	}
}
