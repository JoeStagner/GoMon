//go:build windows

package main

import (
	"fmt"
	"testing"
)

func TestMeterFillRectClampsAndUsesSharedHorizontalGeometry(t *testing.T) {
	meter := winRect{Left: 10, Top: 20, Right: 80, Bottom: 220}
	tests := []struct {
		name    string
		percent float64
		active  bool
		want    winRect
		filled  bool
	}{
		{name: "half", percent: 50, active: true, want: winRect{Left: 12, Top: 22, Right: 45, Bottom: 218}, filled: true},
		{name: "over limit clamps fill", percent: 150, active: true, want: winRect{Left: 12, Top: 22, Right: 78, Bottom: 218}, filled: true},
		{name: "inactive", percent: 80},
		{name: "zero", percent: 0, active: true},
		{name: "invalid geometry", percent: 50, active: true, want: winRect{}, filled: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			bounds := meter
			if test.name == "invalid geometry" {
				bounds = winRect{Left: 1, Top: 1, Right: 4, Bottom: 4}
			}
			got, filled := meterFillRect(bounds, test.percent, test.active)
			if filled != test.filled || got != test.want {
				t.Fatalf("meterFillRect() = (%+v, %v), want (%+v, %v)", got, filled, test.want, test.filled)
			}
		})
	}
}

func TestMeterGradientTracksUtilizationAcrossFullScale(t *testing.T) {
	meter := winRect{Left: 10, Top: 20, Right: 110, Bottom: 40}
	tests := []struct {
		name      string
		percent   float64
		wantRight triVertex
	}{
		{name: "low utilization stays green", percent: 1, wantRight: triVertex{Red: 0x3200, Green: 0xD600, Blue: 0x6900, Alpha: 0xFFFF}},
		{name: "half utilization is between endpoints", percent: 50, wantRight: triVertex{Red: 0x9000, Green: 0x8C00, Blue: 0x5600, Alpha: 0xFFFF}},
		{name: "full utilization is red", percent: 100, wantRight: triVertex{Red: 0xEF00, Green: 0x3F00, Blue: 0x4300, Alpha: 0xFFFF}},
		{name: "over limit saturates at red", percent: 150, wantRight: triVertex{Red: 0xEF00, Green: 0x3F00, Blue: 0x4300, Alpha: 0xFFFF}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fill, ok := meterFillRect(meter, test.percent, true)
			if !ok {
				t.Fatal("meterFillRect() reported no fill")
			}
			vertices := meterGradientVertices(meter, fill)
			if vertices[0].Red != 0x3000 || vertices[0].Green != 0xD800 || vertices[0].Blue != 0x6900 {
				t.Errorf("gradient left color = (%04X, %04X, %04X), want green endpoint (3000, D800, 6900)",
					vertices[0].Red, vertices[0].Green, vertices[0].Blue)
			}
			if vertices[1].Red != test.wantRight.Red || vertices[1].Green != test.wantRight.Green ||
				vertices[1].Blue != test.wantRight.Blue || vertices[1].Alpha != test.wantRight.Alpha {
				t.Errorf("gradient right color = (%04X, %04X, %04X, %04X), want (%04X, %04X, %04X, %04X)",
					vertices[1].Red, vertices[1].Green, vertices[1].Blue, vertices[1].Alpha,
					test.wantRight.Red, test.wantRight.Green, test.wantRight.Blue, test.wantRight.Alpha)
			}
		})
	}
}

func TestMonitorSeparatorRectsFitBetweenPanels(t *testing.T) {
	got := monitorSeparatorRects(winRect{Left: 0, Top: 0, Right: 764, Bottom: 480})
	want := []winRect{
		{Left: 24, Top: 84, Right: 740, Bottom: 85},
		{Left: 24, Top: 172, Right: 740, Bottom: 173},
		{Left: 24, Top: 254, Right: 740, Bottom: 255},
	}
	if len(got) != len(want) {
		t.Fatalf("monitorSeparatorRects() returned %d rectangles, want %d", len(got), len(want))
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("monitorSeparatorRects()[%d] = %+v, want %+v", index, got[index], want[index])
		}
	}
	if got := monitorSeparatorRects(winRect{Left: 0, Top: 0, Right: 48, Bottom: 480}); len(got) != 0 {
		t.Fatalf("narrow client should have no invalid separator rectangles: %+v", got)
	}
	if got := monitorSeparatorRects(winRect{Left: 0, Top: 0, Right: 764, Bottom: 200}); len(got) != 2 {
		t.Fatalf("short client should omit out-of-bounds separators: %+v", got)
	}
}

func TestCompactWidgetLayoutFitsMonitorsAndSettings(t *testing.T) {
	if got, want := compactPanelTops(), [4]int32{8, 94, 180, 266}; got != want {
		t.Fatalf("compactPanelTops() = %v, want %v", got, want)
	}
	if widgetWindowWidth > 760 || widgetWindowHeight > 540 || widgetMinimumWidth != widgetWindowWidth || widgetMinimumHeight != widgetWindowHeight {
		t.Fatalf("compact default/minimum window dimensions are unusable: default=%dx%d minimum=%dx%d",
			widgetWindowWidth, widgetWindowHeight, widgetMinimumWidth, widgetMinimumHeight)
	}
	if noteBottom := widgetSettingsNoteTop + 22; noteBottom >= widgetMinimumHeight-39 {
		t.Fatalf("settings note ends at %d, too close to the compact client bottom", noteBottom)
	}
}

func TestWidgetControlLayoutFitsDashboardAndKeepsLimitFieldsSeparate(t *testing.T) {
	for _, width := range []int32{widgetMinimumWidth - 16, widgetWindowWidth - 16, 1440} {
		layout := widgetControlLayoutFor(width)
		if layout.Adapter.Left != 20 || layout.Adapter.Right >= layout.AdapterPrevious.Left ||
			layout.AdapterPrevious.Right >= layout.AdapterNext.Left || layout.AdapterNext.Right != width-20 {
			t.Errorf("adapter controls overlap or exceed the %dpx client: %+v", width, layout)
		}
		if layout.DownloadLimit.Left != 20 || layout.DownloadLimit.Right >= layout.UploadLimit.Left ||
			layout.UploadLimit.Right != width-20 || layout.DownloadLimit.Top != layout.UploadLimit.Top {
			t.Errorf("bandwidth limit fields overlap or are misaligned at %dpx: %+v", width, layout)
		}
		if layout.CPUPrevious.Left < 142 || layout.CPUNext.Right >= width/2 ||
			layout.CPUPrevious.Top != compactPanelTops()[1] || layout.CPUPrevious.Bottom-layout.CPUPrevious.Top > 28 {
			t.Errorf("CPU paging controls do not fit the CPU header at %dpx: %+v", width, layout)
		}
		if layout.Adapter.Bottom > 394 || layout.DownloadLimit.Bottom > 447 || layout.UploadLimit.Bottom > 447 {
			t.Errorf("adapter or limit controls extend below the compact dashboard at %dpx: %+v", width, layout)
		}
	}
}

func TestCPUProcessorRowUsesOneLineAndPagesOnlyPastCapacity(t *testing.T) {
	const width, top = int32(widgetMinimumWidth - 16), int32(94)
	capacity := cpuProcessorCapacity(width)
	if capacity < 16 {
		t.Fatalf("CPU row capacity at minimum width = %d, want at least 16", capacity)
	}
	all, page, pageCount := cpuProcessorRowRects(width, top, 16, 0)
	if len(all) != 16 || page != 0 || pageCount != 1 {
		t.Fatalf("16 cores should share one row: rects=%d page=%d pages=%d", len(all), page, pageCount)
	}
	for index, rect := range all {
		if rect.Top != top+45 || rect.Bottom != top+73 || (index > 0 && rect.Left != all[index-1].Right) {
			t.Errorf("core row rect %d is not aligned with adjacent cores: %+v", index, rect)
		}
	}
	if all[0].Left != 24 || all[len(all)-1].Right != width-24 {
		t.Fatalf("core row does not fill the available strip: first=%+v last=%+v", all[0], all[len(all)-1])
	}

	tooMany := capacity + 1
	firstPage, firstIndex, totalPages := cpuProcessorRowRects(width, top, tooMany, 0)
	lastPage, lastIndex, lastPages := cpuProcessorRowRects(width, top, tooMany, 1)
	if len(firstPage) != capacity || firstIndex != 0 || totalPages != 2 ||
		len(lastPage) != 1 || lastIndex != 1 || lastPages != 2 {
		t.Fatalf("oversized core row should page at capacity %d: first=%d/%d/%d last=%d/%d/%d",
			capacity, len(firstPage), firstIndex, totalPages, len(lastPage), lastIndex, lastPages)
	}
	if lastPage[0].Left != 24 || lastPage[0].Right-lastPage[0].Left > widgetProcessorCellWidth+1 {
		t.Fatalf("partial final page should keep the same compact cell width: %+v", lastPage[0])
	}
}

func TestCPUProcessorPageForWidthSelectsAndClampsPages(t *testing.T) {
	width := int32(widgetMinimumWidth - 16)
	capacity := cpuProcessorCapacity(width)
	processors := make([]CPUProcessorUsage, capacity+2)
	for index := range processors {
		processors[index] = CPUProcessorUsage{ID: fmt.Sprintf("CPU %d", index)}
	}

	first, page, pages := cpuProcessorPageForWidth(processors, width, 0)
	if len(first) != capacity || first[0].ID != "CPU 0" || first[len(first)-1].ID != fmt.Sprintf("CPU %d", capacity-1) || page != 0 || pages != 2 {
		t.Fatalf("first processor page = len %d, first %q, last %q, page %d/%d", len(first), first[0].ID, first[len(first)-1].ID, page, pages)
	}

	last, page, pages := cpuProcessorPageForWidth(processors, width, 1)
	if len(last) != 2 || last[0].ID != fmt.Sprintf("CPU %d", capacity) || last[1].ID != fmt.Sprintf("CPU %d", capacity+1) || page != 1 || pages != 2 {
		t.Fatalf("last processor page = %+v, page %d/%d", last, page, pages)
	}
	clamped, page, pages := cpuProcessorPageForWidth(processors, width, 99)
	if len(clamped) != 2 || page != 1 || pages != 2 {
		t.Fatalf("out-of-range page should clamp to the final page: len=%d page=%d/%d", len(clamped), page, pages)
	}
	if empty, page, pages := cpuProcessorPageForWidth(nil, width, 1); len(empty) != 0 || page != 0 || pages != 0 {
		t.Fatalf("empty processors should return no page: len=%d page=%d/%d", len(empty), page, pages)
	}
}

func TestCompactMonitorTooltipRectsAndEllipsis(t *testing.T) {
	got := monitorTooltipRects(94, 764)
	want := [2]winRect{
		{Left: 104, Top: 94, Right: 744, Bottom: 121},
		{Left: 104, Top: 139, Right: 744, Bottom: 163},
	}
	if got != want {
		t.Fatalf("monitorTooltipRects() = %+v, want %+v", got, want)
	}
	if got := singleLineEllipsisFlags(dtLeft | dtVCenter | dtSingleLine); got != dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis {
		t.Fatalf("single-line text flags = %#x, want ellipsis flags %#x", got, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
	if got := singleLineEllipsisFlags(dtLeft | dtVCenter); got != dtLeft|dtVCenter {
		t.Fatalf("multiline text flags unexpectedly changed: %#x", got)
	}
}

func TestNetworkMonitorPanelPresentation(t *testing.T) {
	ready := networkMonitorPanel(WidgetDisplay{
		AdapterName: "Ethernet",
		Ready:       true, HasLimit: true, Percent: 120, Status: "Above configured limit",
		DownloadRate: "12.0 Mbps", UploadRate: "2.0 Mbps",
	})
	if ready.Title != "Network — Ethernet" || ready.ValueText != "120.0%" || !ready.HasFill || ready.Percent != 120 {
		t.Fatalf("unexpected network monitor panel: %+v", ready)
	}
	if ready.Details[0] != (monitorDetail{Label: "Download", Value: "12.0 Mbps"}) ||
		ready.Details[1] != (monitorDetail{Label: "Upload", Value: "2.0 Mbps"}) {
		t.Fatalf("network rates are not represented in panel details: %+v", ready.Details)
	}

	missingLimit := networkMonitorPanel(WidgetDisplay{Ready: true, Status: "Set a bandwidth limit"})
	if missingLimit.ValueText != "Set a limit" || missingLimit.HasFill || missingLimit.Status != "Set a bandwidth limit" {
		t.Fatalf("missing-limit panel should preserve status without a fill: %+v", missingLimit)
	}
	waiting := networkMonitorPanel(WidgetDisplay{Status: "Collecting the first counter sample"})
	if waiting.ValueText != "Waiting..." || waiting.HasFill {
		t.Fatalf("waiting network panel should not display a reading or fill: %+v", waiting)
	}
	errorPanel := networkMonitorPanel(WidgetDisplay{Status: "adapter query failed"})
	if errorPanel.ValueText != "Unavailable" || errorPanel.HasFill || errorPanel.Details[0].Value != "—" ||
		errorPanel.Status != "adapter query failed" {
		t.Fatalf("network error should clear details and preserve its status: %+v", errorPanel)
	}
	if namedUnavailable := networkMonitorPanel(WidgetDisplay{AdapterName: "Wi-Fi", Status: "adapter query failed"}); namedUnavailable.Title != "Network — Wi-Fi" || namedUnavailable.ValueText != "Unavailable" {
		t.Fatalf("unavailable network panel should still identify the selected adapter: %+v", namedUnavailable)
	}
	disconnected := networkMonitorPanel(WidgetDisplay{Status: "Adapter is disconnected"})
	if disconnected.ValueText != "Unavailable" || disconnected.HasFill {
		t.Fatalf("disconnected network panel should be unavailable without a fill: %+v", disconnected)
	}
}

func TestCPUMonitorPanelPresentation(t *testing.T) {
	waiting := cpuMonitorPanel(CPUState{})
	if waiting.Title != "CPU utilization" || waiting.ValueText != "Waiting..." || waiting.HasFill ||
		waiting.Status != "Waiting for CPU sample" || waiting.Details[0].Label != "" || waiting.Details[1].Label != "" {
		t.Fatalf("unexpected waiting CPU panel: %+v", waiting)
	}

	failed := cpuMonitorPanel(CPUState{Ready: true, Utilization: 75, Error: "counter reset"})
	if failed.ValueText != "Unavailable" || failed.HasFill || failed.Percent != 0 || failed.Status != "CPU unavailable: counter reset" {
		t.Fatalf("CPU errors should clear stale readings: %+v", failed)
	}

	ready := cpuMonitorPanel(CPUState{Ready: true, Utilization: 42.5})
	if ready.ValueText != "42.5%" || !ready.HasFill || ready.Percent != 42.5 ||
		ready.Status != "Windows aggregate; logical processors below" || ready.Details[0].Label != "" || ready.Details[1].Label != "" {
		t.Fatalf("unexpected ready CPU panel: %+v", ready)
	}
}

func TestMemoryMonitorPanelPresentation(t *testing.T) {
	waiting := memoryMonitorPanel(MemoryState{})
	if waiting.Title != "Memory" || waiting.ValueText != "Waiting..." || waiting.HasFill ||
		waiting.Status != "Waiting for memory sample" {
		t.Fatalf("unexpected waiting memory panel: %+v", waiting)
	}

	failed := memoryMonitorPanel(MemoryState{Ready: true, Utilization: 80, UsedBytes: 80, TotalBytes: 100, Error: "invalid counters"})
	if failed.ValueText != "Unavailable" || failed.HasFill || failed.Percent != 0 ||
		failed.Details[0] != (monitorDetail{Label: "Used", Value: "—"}) ||
		failed.Details[1] != (monitorDetail{Label: "Total", Value: "—"}) ||
		failed.Status != "Memory unavailable: invalid counters" {
		t.Fatalf("memory errors should clear stale readings: %+v", failed)
	}

	ready := memoryMonitorPanel(MemoryState{
		Ready: true, Utilization: 50, UsedBytes: 8 * 1024 * 1024 * 1024, TotalBytes: 16 * 1024 * 1024 * 1024,
	})
	if ready.ValueText != "50.0%" || !ready.HasFill || ready.Percent != 50 ||
		ready.Details[0] != (monitorDetail{Label: "Used", Value: "8.0 GiB"}) ||
		ready.Details[1] != (monitorDetail{Label: "Total", Value: "16.0 GiB"}) {
		t.Fatalf("unexpected ready memory panel: %+v", ready)
	}
}

func TestDiskMonitorPanelPresentation(t *testing.T) {
	waiting := diskMonitorPanel(DiskState{})
	if waiting.Title != "Disk I/O" || waiting.ValueText != "Waiting..." || waiting.HasFill ||
		waiting.Status != "Waiting for disk counters" || waiting.Details[0].Label != "Read" || waiting.Details[1].Label != "Write" {
		t.Fatalf("unexpected waiting disk panel: %+v", waiting)
	}

	failed := diskMonitorPanel(DiskState{Ready: true, BusyPercent: 80, ReadBytesPerSec: 1024, Error: "PDH unavailable"})
	if failed.ValueText != "Unavailable" || failed.HasFill || failed.Percent != 0 ||
		failed.Details[0].Value != "—" || failed.Details[1].Value != "—" ||
		failed.Status != "Disk unavailable: PDH unavailable" {
		t.Fatalf("disk errors should clear stale readings: %+v", failed)
	}

	ready := diskMonitorPanel(DiskState{Ready: true, BusyPercent: 137.5, ReadBytesPerSec: 1536, WriteBytesPerSec: 2 * 1024 * 1024})
	if ready.ValueText != "137.5%" || !ready.HasFill || ready.Percent != 137.5 || ready.Status != "Total physical-disk time" ||
		ready.Details[0] != (monitorDetail{Label: "Read", Value: "1.5 KiB/s"}) ||
		ready.Details[1] != (monitorDetail{Label: "Write", Value: "2.0 MiB/s"}) {
		t.Fatalf("unexpected ready disk panel: %+v", ready)
	}
}

func TestCPUProcessorPagesClampAndCoverBoundaries(t *testing.T) {
	processors := make([]CPUProcessorUsage, 13)
	for index := range processors {
		processors[index] = CPUProcessorUsage{ID: fmt.Sprintf("G0:C%d", index), Ready: true}
	}
	tests := []struct {
		name      string
		page      int
		wantPage  int
		wantCount int
		wantFirst string
		wantLast  string
	}{
		{name: "first page", page: 0, wantPage: 0, wantCount: 6, wantFirst: "G0:C0", wantLast: "G0:C5"},
		{name: "middle page", page: 1, wantPage: 1, wantCount: 6, wantFirst: "G0:C6", wantLast: "G0:C11"},
		{name: "partial last page", page: 2, wantPage: 2, wantCount: 1, wantFirst: "G0:C12", wantLast: "G0:C12"},
		{name: "negative page clamps", page: -1, wantPage: 0, wantCount: 6, wantFirst: "G0:C0", wantLast: "G0:C5"},
		{name: "past end clamps", page: 20, wantPage: 2, wantCount: 1, wantFirst: "G0:C12", wantLast: "G0:C12"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			visible, page, pageCount := cpuProcessorPage(processors, test.page, 6)
			if page != test.wantPage || len(visible) != test.wantCount || pageCount != 3 ||
				visible[0].ID != test.wantFirst || visible[len(visible)-1].ID != test.wantLast {
				t.Fatalf("cpuProcessorPage() = (%+v, %d, %d), want page %d with %d entries from %s to %s",
					visible, page, pageCount, test.wantPage, test.wantCount, test.wantFirst, test.wantLast)
			}
		})
	}
	if visible, page, pageCount := cpuProcessorPage(nil, 0, 6); len(visible) != 0 || page != 0 || pageCount != 0 {
		t.Fatalf("empty processor page = (%+v, %d, %d), want (empty, 0, 0)", visible, page, pageCount)
	}
}
