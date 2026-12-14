package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type AdapterLimits struct {
	DownloadMbps string `json:"downloadMbps"`
	UploadMbps   string `json:"uploadMbps"`
}

type WidgetSettings struct {
	SelectedAdapterID string                   `json:"selectedAdapterId"`
	Limits            map[string]AdapterLimits `json:"limits"`
}

type WidgetDisplay struct {
	AdapterName  string
	Percent      float64
	FillPercent  float64
	HasLimit     bool
	Ready        bool
	Status       string
	DownloadRate string
	UploadRate   string
}

func NewWidgetSettings() WidgetSettings {
	return WidgetSettings{Limits: make(map[string]AdapterLimits)}
}

func LoadWidgetSettings(path string) (WidgetSettings, error) {
	settings := NewWidgetSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return settings, nil
		}
		return settings, err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return NewWidgetSettings(), err
	}
	if settings.Limits == nil {
		settings.Limits = make(map[string]AdapterLimits)
	}
	return settings, nil
}

func SaveWidgetSettings(path string, settings WidgetSettings) error {
	if settings.Limits == nil {
		settings.Limits = make(map[string]AdapterLimits)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func SelectAdapterMetric(adapters []AdapterMetric, selectedID string) (AdapterMetric, bool) {
	for _, metric := range adapters {
		if metric.Adapter.ID == selectedID && selectedID != "" {
			return metric, true
		}
	}
	for _, metric := range adapters {
		if metric.Adapter.IsUp && metric.Adapter.IsPhysical {
			return metric, true
		}
	}
	for _, metric := range adapters {
		if metric.Adapter.IsUp {
			return metric, true
		}
	}
	if len(adapters) > 0 {
		return adapters[0], true
	}
	return AdapterMetric{}, false
}

func AdapterDisplayName(adapter Adapter) string {
	if adapter.Name != "" {
		return adapter.Name
	}
	if adapter.Description != "" {
		return adapter.Description
	}
	if adapter.ID != "" {
		return adapter.ID
	}
	return "Unknown adapter"
}

func AdapterNavigation(adapters []AdapterMetric, selectedID string) (index int, canPrevious, canNext bool) {
	selected, ok := SelectAdapterMetric(adapters, selectedID)
	if !ok {
		return -1, false, false
	}
	selectedKey := adapterKey(selected.Adapter)
	for index, metric := range adapters {
		if adapterKey(metric.Adapter) == selectedKey {
			return index, index > 0, index < len(adapters)-1
		}
	}
	return -1, false, false
}

func NavigateAdapter(adapters []AdapterMetric, selectedID string, direction int) (AdapterMetric, bool) {
	index, canPrevious, canNext := AdapterNavigation(adapters, selectedID)
	if index < 0 {
		return AdapterMetric{}, false
	}
	if direction < 0 && canPrevious {
		index--
	} else if direction > 0 && canNext {
		index++
	}
	return adapters[index], true
}

func ParseLimitBps(value string) uint64 {
	megabits, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(megabits) || math.IsInf(megabits, 0) || megabits <= 0 {
		return 0
	}
	bitsPerSecond := megabits * 1_000_000
	if math.IsInf(bitsPerSecond, 0) || bitsPerSecond >= float64(^uint64(0)) {
		return ^uint64(0)
	}
	return uint64(bitsPerSecond)
}

func DefaultLimitText(bitsPerSecond uint64) string {
	if bitsPerSecond == 0 {
		return ""
	}
	return strconv.FormatFloat(float64(bitsPerSecond)/1_000_000, 'f', 2, 64)
}

func BuildWidgetDisplay(state MeterState, selectedID, downloadLimit, uploadLimit string) WidgetDisplay {
	if state.Error != "" {
		return WidgetDisplay{Status: state.Error}
	}
	metric, ok := SelectAdapterMetric(state.Adapters, selectedID)
	if !ok {
		return WidgetDisplay{Status: "No network adapters found"}
	}
	display := WidgetDisplay{AdapterName: AdapterDisplayName(metric.Adapter)}
	if !metric.Adapter.IsUp {
		display.Status = "Adapter is disconnected"
		return display
	}
	if !metric.Ready {
		display.Status = "Collecting the first counter sample"
		return display
	}
	display.Ready = true
	display.DownloadRate = FormatRate(metric.ReceiveBytesPerSec)
	display.UploadRate = FormatRate(metric.TransmitBytesPerSec)
	display.Percent, display.HasLimit = UtilizationPercent(metric.ReceiveBytesPerSec, metric.TransmitBytesPerSec,
		ParseLimitBps(downloadLimit), ParseLimitBps(uploadLimit))
	if !display.HasLimit {
		display.Status = "Set a bandwidth limit"
		return display
	}
	display.FillPercent = math.Min(100, math.Max(0, display.Percent))
	display.Status = metric.Adapter.Description
	if display.Status == "" {
		display.Status = "Adapter active"
	}
	if display.Percent > 100 {
		display.Status = "Above configured limit"
	}
	return display
}

func FormatRate(bytesPerSecond float64) string {
	bitsPerSecond := bytesPerSecond * 8
	switch {
	case bitsPerSecond >= 1_000_000_000:
		return strconv.FormatFloat(bitsPerSecond/1_000_000_000, 'f', 2, 64) + " Gbps"
	case bitsPerSecond >= 1_000_000:
		return strconv.FormatFloat(bitsPerSecond/1_000_000, 'f', 2, 64) + " Mbps"
	case bitsPerSecond >= 1_000:
		return strconv.FormatFloat(bitsPerSecond/1_000, 'f', 1, 64) + " Kbps"
	default:
		return strconv.FormatFloat(bitsPerSecond, 'f', 0, 64) + " bps"
	}
}
