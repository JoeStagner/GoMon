//go:build windows

package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	widgetClassName                = "GoMonBandwidthWidget"
	widgetTimerID                  = 1
	widgetTimerMS                  = 1000
	widgetProcessorCellWidth       = 26
	widgetWindowWidth              = 740
	widgetWindowHeight             = 520
	widgetMinimumWidth             = 740
	widgetMinimumHeight            = widgetWindowHeight
	widgetSettingsNoteTop    int32 = 452

	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsVScroll          = 0x00200000
	wsBorder           = 0x00800000
	wsPopup            = 0x80000000

	cbsDropDownList = 0x0003
	cbsHasStrings   = 0x0200
	esAutoHScroll   = 0x0080

	wmCreate        = 0x0001
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmSetFont       = 0x0030
	wmNcDestroy     = 0x0082
	wmGetText       = 0x000D
	wmSetText       = 0x000C
	wmGetMinMaxInfo = 0x0024
	wmCtlColorEdit  = 0x0133
	wmCtlColorList  = 0x0134
	wmCtlColorBtn   = 0x0135
	wmCtlColorDlg   = 0x0136
	wmCtlColorBar   = 0x0137
	wmCtlColorStat  = 0x0138
	cbAddString     = 0x0143
	cbReset         = 0x014B
	cbSetCurSel     = 0x014E
	cbGetCurSel     = 0x0147
	cbnSelChange    = 1
	enChange        = 0x0300

	swShow           = 5
	swShowDefault    = 10
	gwlpUserData     = -21
	transparentBk    = 1
	imageIcon        = 1
	lrDefaultSize    = 0x0040
	dwmwaDarkMode    = 20
	dtLeft           = 0x0000
	dtCenter         = 0x0001
	dtRight          = 0x0002
	dtVCenter        = 0x0004
	dtSingleLine     = 0x0020
	dtEndEllipsis    = 0x8000
	gradientFillRect = 1
	stockHollow      = 5

	widgetBackgroundColor uint32 = 0x001B211F
	widgetTextColor       uint32 = 0x00F1F7F2

	idcArrow          = 32512
	maxLimitText      = 128
	ttsAlwaysTip      = 0x0001
	ttfSubclass       = 0x0010
	ttmAddToolW       = 0x0432
	ttmDelToolW       = 0x0433
	ttmNewToolRectW   = 0x0436
	ttmUpdateTipTextW = 0x0439
	maxTooltipText    = 512
	lmemFixed         = 0
)

const (
	idAdapter         = 100
	idDownload        = 101
	idUpload          = 102
	idCPUPrevious     = 103
	idCPUNext         = 104
	idAdapterPrevious = 105
	idAdapterNext     = 106
)

const (
	tooltipNetworkTitle = uintptr(1 + iota*2)
	tooltipNetworkState
	tooltipCPUTitle
	tooltipCPUState
	tooltipMemoryTitle
	tooltipMemoryState
	tooltipDiskTitle
	tooltipDiskState
)

const tooltipCPUProcessorBase uintptr = 1000

var (
	user32DLL = syscall.NewLazyDLL("user32.dll")
	gdi32DLL  = syscall.NewLazyDLL("gdi32.dll")
	kernelDLL = syscall.NewLazyDLL("kernel32.dll")
	msimgDLL  = syscall.NewLazyDLL("msimg32.dll")
	comctlDLL = syscall.NewLazyDLL("comctl32.dll")

	registerClassExProc = user32DLL.NewProc("RegisterClassExW")
	createWindowExProc  = user32DLL.NewProc("CreateWindowExW")
	destroyWindowProc   = user32DLL.NewProc("DestroyWindow")
	defWindowProc       = user32DLL.NewProc("DefWindowProcW")
	showWindowProc      = user32DLL.NewProc("ShowWindow")
	enableWindowProc    = user32DLL.NewProc("EnableWindow")
	updateWindowProc    = user32DLL.NewProc("UpdateWindow")
	getMessageProc      = user32DLL.NewProc("GetMessageW")
	translateMessage    = user32DLL.NewProc("TranslateMessage")
	dispatchMessage     = user32DLL.NewProc("DispatchMessageW")
	postQuitMessage     = user32DLL.NewProc("PostQuitMessage")
	setTimerProc        = user32DLL.NewProc("SetTimer")
	killTimerProc       = user32DLL.NewProc("KillTimer")
	beginPaintProc      = user32DLL.NewProc("BeginPaint")
	endPaintProc        = user32DLL.NewProc("EndPaint")
	getClientRectProc   = user32DLL.NewProc("GetClientRect")
	moveWindowProc      = user32DLL.NewProc("MoveWindow")
	invalidateRectProc  = user32DLL.NewProc("InvalidateRect")
	loadCursorProc      = user32DLL.NewProc("LoadCursorW")
	loadImageProc       = user32DLL.NewProc("LoadImageW")
	getModuleHandle     = kernelDLL.NewProc("GetModuleHandleW")
	getWindowTextProc   = user32DLL.NewProc("GetWindowTextW")
	setWindowTextProc   = user32DLL.NewProc("SetWindowTextW")
	sendMessageProc     = user32DLL.NewProc("SendMessageW")
	fillRectProc        = user32DLL.NewProc("FillRect")
	frameRectProc       = user32DLL.NewProc("FrameRect")
	createBrushProc     = gdi32DLL.NewProc("CreateSolidBrush")
	deleteObjectProc    = gdi32DLL.NewProc("DeleteObject")
	getStockObjectProc  = gdi32DLL.NewProc("GetStockObject")
	localAllocProc      = kernelDLL.NewProc("LocalAlloc")
	localFreeProc       = kernelDLL.NewProc("LocalFree")
	copyMemoryProc      = kernelDLL.NewProc("RtlMoveMemory")
	initCommonControls  = comctlDLL.NewProc("InitCommonControls")
	setTextColorProc    = gdi32DLL.NewProc("SetTextColor")
	setBkModeProc       = gdi32DLL.NewProc("SetBkMode")
	selectObjectProc    = gdi32DLL.NewProc("SelectObject")
	drawTextProc        = user32DLL.NewProc("DrawTextW")
	createFontProc      = gdi32DLL.NewProc("CreateFontW")
	gradientFillProc    = msimgDLL.NewProc("GradientFill")
	moveToExProc        = gdi32DLL.NewProc("MoveToEx")
	lineToProc          = gdi32DLL.NewProc("LineTo")
	rectangleProc       = gdi32DLL.NewProc("Rectangle")
	ellipseProc         = gdi32DLL.NewProc("Ellipse")
	createPenProc       = gdi32DLL.NewProc("CreatePen")
	setBkColorProc      = gdi32DLL.NewProc("SetBkColor")
	setWindowThemeProc  = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")
	dwmSetWindowAttr    = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

	widgetWindowCallback = syscall.NewCallback(widgetWindowProc)
	activeWidget         *windowsWidget
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type paintStruct struct {
	DC        uintptr
	Erase     int32
	Paint     winRect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type winPoint struct {
	X, Y int32
}

type minMaxInfo struct {
	Reserved     winPoint
	MaxSize      winPoint
	MaxPosition  winPoint
	MinTrackSize winPoint
	MaxTrackSize winPoint
}

type toolInfo struct {
	Size     uint32
	Flags    uint32
	Window   uintptr
	ID       uintptr
	Rect     winRect
	Instance uintptr
	Text     uintptr
	Param    uintptr
	Reserved uintptr
}

type winMessage struct {
	Window   uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Position winPoint
	Private  uint32
}

type windowClassEx struct {
	Size       uint32
	Style      uint32
	WindowProc uintptr
	ClassExtra int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSmall  uintptr
}

type triVertex struct {
	X, Y                    int32
	Red, Green, Blue, Alpha uint16
}

type gradientRect struct {
	UpperLeft, LowerRight uint32
}

type windowsWidget struct {
	sampler             *Sampler
	cpuSampler          *CPUSampler
	memorySampler       *MemorySampler
	diskSampler         *DiskSampler
	settings            WidgetSettings
	settingsPath        string
	settingsError       string
	hwnd                uintptr
	combo               uintptr
	tooltip             uintptr
	tooltipBuffers      map[uintptr]uintptr
	tooltipText         map[uintptr]string
	tooltipRects        map[uintptr]winRect
	tooltipTools        map[uintptr]bool
	downloadEdit        uintptr
	uploadEdit          uintptr
	adapterPrevious     uintptr
	adapterNext         uintptr
	cpuPrevious         uintptr
	cpuNext             uintptr
	cpuPage             int
	cpuTooltipCount     int
	adapters            []AdapterMetric
	selectedAdapterName string
	display             WidgetDisplay
	cpuState            CPUState
	memoryState         MemoryState
	diskState           DiskState
	loading             bool
	initialized         bool
	regularFont         uintptr
	largeFont           uintptr
	labelFont           uintptr
	controlBrush        uintptr
}

func runWidget(sampler *Sampler) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	settingsPath, pathErr := widgetSettingsPath()
	settings := NewWidgetSettings()
	settingsError := ""
	if pathErr != nil {
		settingsError = "Settings are not available: " + pathErr.Error()
	} else {
		loaded, err := LoadWidgetSettings(settingsPath)
		if err != nil {
			settingsError = "Could not load settings: " + err.Error()
		} else {
			settings = loaded
		}
	}

	instance, _, callErr := getModuleHandle.Call(0)
	if instance == 0 {
		return winCallError("GetModuleHandleW", callErr)
	}
	initCommonControls.Call()
	className, _ := syscall.UTF16PtrFromString(widgetClassName)
	cursor, _, _ := loadCursorProc.Call(0, uintptr(idcArrow))
	icon, _, _ := loadImageProc.Call(instance, 1, imageIcon, 0, 0, lrDefaultSize)
	class := windowClassEx{
		Size:       uint32(unsafe.Sizeof(windowClassEx{})),
		WindowProc: widgetWindowCallback,
		Instance:   instance,
		Icon:       icon,
		Cursor:     cursor,
		ClassName:  className,
		IconSmall:  icon,
	}
	if result, _, err := registerClassExProc.Call(uintptr(unsafe.Pointer(&class))); result == 0 {
		return winCallError("RegisterClassExW", err)
	}

	activeWidget = &windowsWidget{
		sampler: sampler, cpuSampler: NewCPUSampler(newPlatformCPUProvider()),
		memorySampler: NewMemorySampler(newPlatformMemoryProvider()), diskSampler: NewDiskSampler(newPlatformDiskProvider()),
		settings: settings, settingsPath: settingsPath, settingsError: settingsError,
	}
	defer func() { activeWidget = nil }()
	title, _ := syscall.UTF16PtrFromString("GoMon")
	hwnd, _, err := createWindowExProc.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow, 100, 100, widgetWindowWidth, widgetWindowHeight, 0, 0, instance, 0)
	if hwnd == 0 {
		return winCallError("CreateWindowExW", err)
	}
	activeWidget.hwnd = hwnd
	showWindowProc.Call(hwnd, swShowDefault)
	updateWindowProc.Call(hwnd)

	var message winMessage
	for {
		result, _, err := getMessageProc.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) == -1 {
			return winCallError("GetMessageW", err)
		}
		if result == 0 {
			return nil
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&message)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
	}
}

func widgetSettingsPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "GoMon", "settings.json"), nil
}

func widgetWindowProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	widget := activeWidget
	if widget == nil {
		result, _, _ := defWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
		return result
	}
	switch message {
	case wmCreate:
		widget.hwnd = hwnd
		darkMode := int32(1)
		dwmSetWindowAttr.Call(hwnd, dwmwaDarkMode, uintptr(unsafe.Pointer(&darkMode)), unsafe.Sizeof(darkMode))
		widget.controlBrush = createBrush(widgetBackgroundColor)
		widget.createFonts()
		if err := widget.createControls(); err != nil {
			widget.deleteFonts()
			deleteObjectProc.Call(widget.controlBrush)
			widget.controlBrush = 0
			return ^uintptr(0)
		}
		widget.createTooltips()
		if timer, _, _ := setTimerProc.Call(hwnd, widgetTimerID, widgetTimerMS, 0); timer == 0 {
			return ^uintptr(0)
		}
		_ = widget.sampler.Sample(time.Now())
		_ = widget.cpuSampler.Sample(time.Now())
		widget.cpuState = widget.cpuSampler.Snapshot()
		_ = widget.memorySampler.Sample(time.Now())
		widget.memoryState = widget.memorySampler.Snapshot()
		_ = widget.diskSampler.Sample(time.Now())
		widget.diskState = widget.diskSampler.Snapshot()
		widget.refresh(widget.sampler.Snapshot())
		return 0
	case wmSize:
		widget.positionControls()
		widget.updateCPUPageControls()
		return 0
	case wmGetMinMaxInfo:
		minimumSize := winPoint{X: widgetMinimumWidth, Y: widgetMinimumHeight}
		copyMemoryProc.Call(lParam+unsafe.Offsetof(minMaxInfo{}.MinTrackSize),
			uintptr(unsafe.Pointer(&minimumSize)), unsafe.Sizeof(minimumSize))
		return 0
	case wmTimer:
		if wParam == widgetTimerID {
			_ = widget.sampler.Sample(time.Now())
			_ = widget.cpuSampler.Sample(time.Now())
			widget.cpuState = widget.cpuSampler.Snapshot()
			_ = widget.memorySampler.Sample(time.Now())
			widget.memoryState = widget.memorySampler.Snapshot()
			_ = widget.diskSampler.Sample(time.Now())
			widget.diskState = widget.diskSampler.Snapshot()
			widget.refresh(widget.sampler.Snapshot())
			invalidateRectProc.Call(hwnd, 0, 1)
		}
		return 0
	case wmCommand:
		widget.onCommand(wParam)
		return 0
	case wmPaint:
		widget.paint()
		return 0
	case wmCtlColorEdit, wmCtlColorList, wmCtlColorBtn, wmCtlColorDlg, wmCtlColorBar, wmCtlColorStat:
		setTextColorProc.Call(wParam, uintptr(widgetTextColor))
		setBkColorProc.Call(wParam, uintptr(widgetBackgroundColor))
		setBkModeProc.Call(wParam, 2)
		return widget.controlBrush
	case wmClose:
		result, _, _ := defWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
		return result
	case wmDestroy:
		killTimerProc.Call(hwnd, widgetTimerID)
		_ = widget.diskSampler.Close()
		widget.destroyTooltips()
		widget.deleteFonts()
		if widget.controlBrush != 0 {
			deleteObjectProc.Call(widget.controlBrush)
			widget.controlBrush = 0
		}
		postQuitMessage.Call(0)
		return 0
	case wmNcDestroy:
		widget.hwnd = 0
	}
	result, _, _ := defWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return result
}

func (w *windowsWidget) createControls() error {
	comboClass, _ := syscall.UTF16PtrFromString("COMBOBOX")
	editClass, _ := syscall.UTF16PtrFromString("EDIT")
	buttonClass, _ := syscall.UTF16PtrFromString("BUTTON")
	comboStyle := uintptr(wsChild | wsVisible | wsTabStop | wsVScroll | cbsDropDownList | cbsHasStrings)
	editStyle := uintptr(wsChild | wsVisible | wsTabStop | wsBorder | esAutoHScroll)
	buttonStyle := uintptr(wsChild | wsVisible | wsTabStop)
	w.combo = w.createControl(comboClass, comboStyle, idAdapter)
	w.downloadEdit = w.createControl(editClass, editStyle, idDownload)
	w.uploadEdit = w.createControl(editClass, editStyle, idUpload)
	w.cpuPrevious = w.createControl(buttonClass, buttonStyle, idCPUPrevious)
	w.cpuNext = w.createControl(buttonClass, buttonStyle, idCPUNext)
	w.adapterPrevious = w.createControl(buttonClass, buttonStyle, idAdapterPrevious)
	w.adapterNext = w.createControl(buttonClass, buttonStyle, idAdapterNext)
	if w.combo == 0 || w.downloadEdit == 0 || w.uploadEdit == 0 || w.cpuPrevious == 0 || w.cpuNext == 0 ||
		w.adapterPrevious == 0 || w.adapterNext == 0 {
		return fmt.Errorf("could not create the native widget controls")
	}
	w.setControlText(w.cpuPrevious, "‹")
	w.setControlText(w.cpuNext, "›")
	w.setControlText(w.adapterPrevious, "‹")
	w.setControlText(w.adapterNext, "›")
	for _, control := range []uintptr{w.combo, w.downloadEdit, w.uploadEdit, w.cpuPrevious, w.cpuNext, w.adapterPrevious, w.adapterNext} {
		sendMessageProc.Call(control, wmSetFont, w.regularFont, 1)
		empty, _ := syscall.UTF16PtrFromString("")
		setWindowThemeProc.Call(control, uintptr(unsafe.Pointer(empty)), uintptr(unsafe.Pointer(empty)))
	}
	w.positionControls()
	return nil
}

func (w *windowsWidget) createControl(class *uint16, style uintptr, id int) uintptr {
	returnValue, _, _ := createWindowExProc.Call(0, uintptr(unsafe.Pointer(class)), 0, style,
		0, 0, 100, 28, w.hwnd, uintptr(id), 0, 0)
	return returnValue
}

func (w *windowsWidget) createFonts() {
	family, _ := syscall.UTF16PtrFromString("Segoe UI")
	w.regularFont, _, _ = createFontProc.Call(0, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(family)))
	w.largeFont, _, _ = createFontProc.Call(26, 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(family)))
	w.labelFont, _, _ = createFontProc.Call(16, 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(family)))
}

func (w *windowsWidget) deleteFonts() {
	for _, font := range []uintptr{w.regularFont, w.largeFont, w.labelFont} {
		if font != 0 {
			deleteObjectProc.Call(font)
		}
	}
}

func (w *windowsWidget) positionControls() {
	var client winRect
	getClientRectProc.Call(w.hwnd, uintptr(unsafe.Pointer(&client)))
	width := int32(client.Right - client.Left)
	layout := widgetControlLayoutFor(width)
	moveControl := func(hwnd uintptr, rect winRect) {
		moveWindowProc.Call(hwnd, uintptr(rect.Left), uintptr(rect.Top), uintptr(rect.Right-rect.Left), uintptr(rect.Bottom-rect.Top), 1)
	}
	moveControl(w.adapterPrevious, layout.AdapterPrevious)
	moveControl(w.adapterNext, layout.AdapterNext)
	moveControl(w.cpuPrevious, layout.CPUPrevious)
	moveControl(w.cpuNext, layout.CPUNext)
	moveControl(w.combo, layout.Adapter)
	moveControl(w.downloadEdit, layout.DownloadLimit)
	moveControl(w.uploadEdit, layout.UploadLimit)
}

type widgetControlLayout struct {
	Adapter, AdapterPrevious, AdapterNext winRect
	CPUPrevious, CPUNext                  winRect
	DownloadLimit, UploadLimit            winRect
}

func widgetControlLayoutFor(width int32) widgetControlLayout {
	const (
		controlMargin int32 = 20
		controlGap    int32 = 12
		controlHeight int32 = 30
	)
	buttonWidth := int32(32)
	buttonGap := int32(4)
	buttonY := int32(362)
	previous := winRect{Left: width - 20 - (2*buttonWidth + buttonGap), Top: buttonY, Right: width - 20 - buttonWidth - buttonGap, Bottom: buttonY + controlHeight}
	next := winRect{Left: width - 20 - buttonWidth, Top: buttonY, Right: width - 20, Bottom: buttonY + controlHeight}
	adapter := winRect{Left: controlMargin, Top: buttonY, Right: previous.Left - 10, Bottom: buttonY + controlHeight}

	columnWidth := (width - 2*controlMargin - controlGap) / 2
	firstEditLeft := controlMargin
	secondEditLeft := controlMargin + columnWidth + controlGap
	limitY := int32(417)

	return widgetControlLayout{
		Adapter: adapter, AdapterPrevious: previous, AdapterNext: next,
		CPUPrevious:   winRect{Left: 270, Top: compactPanelTops()[1], Right: 302, Bottom: compactPanelTops()[1] + 26},
		CPUNext:       winRect{Left: 306, Top: compactPanelTops()[1], Right: 338, Bottom: compactPanelTops()[1] + 26},
		DownloadLimit: winRect{Left: firstEditLeft, Top: limitY, Right: firstEditLeft + columnWidth, Bottom: limitY + controlHeight},
		UploadLimit:   winRect{Left: secondEditLeft, Top: limitY, Right: secondEditLeft + columnWidth, Bottom: limitY + controlHeight},
	}
}

func (w *windowsWidget) createTooltips() {
	class, _ := syscall.UTF16PtrFromString("tooltips_class32")
	w.tooltip, _, _ = createWindowExProc.Call(0, uintptr(unsafe.Pointer(class)), 0,
		uintptr(wsPopup|ttsAlwaysTip), 0, 0, 0, 0, w.hwnd, 0, 0, 0)
	if w.tooltip != 0 {
		w.tooltipBuffers = make(map[uintptr]uintptr)
		w.tooltipText = make(map[uintptr]string)
		w.tooltipRects = make(map[uintptr]winRect)
		w.tooltipTools = make(map[uintptr]bool)
	}
}

func (w *windowsWidget) setMonitorTooltips(panel monitorPanel, top, width int32) {
	if panel.TitleTooltipID == 0 && panel.StatusTooltipID == 0 {
		return
	}
	rects := monitorTooltipRects(top, width)
	w.setTooltip(panel.TitleTooltipID, rects[0], panel.Title)
	w.setTooltip(panel.StatusTooltipID, rects[1], panel.Status)
}

func monitorTooltipRects(top, width int32) [2]winRect {
	return [2]winRect{
		{Left: 104, Top: top, Right: max(104, width-20), Bottom: top + 27},
		{Left: 104, Top: top + 45, Right: max(104, width-20), Bottom: top + 69},
	}
}

func (w *windowsWidget) setTooltip(id uintptr, rect winRect, text string) {
	if w.tooltip == 0 || id == 0 {
		return
	}
	textChanged := w.tooltipText[id] != text
	if !w.tooltipTools[id] || textChanged {
		value, err := syscall.UTF16FromString(text)
		if err != nil {
			return
		}
		buffer, _, _ := localAllocProc.Call(lmemFixed, uintptr(len(value)*2))
		if buffer == 0 {
			return
		}
		copyMemoryProc.Call(buffer, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)*2))
		info := toolInfo{
			Size:   uint32(unsafe.Sizeof(toolInfo{})),
			Flags:  ttfSubclass,
			Window: w.hwnd,
			ID:     id,
			Rect:   rect,
			Text:   buffer,
		}
		message := uintptr(ttmUpdateTipTextW)
		if !w.tooltipTools[id] {
			message = ttmAddToolW
			w.tooltipTools[id] = true
		}
		sendMessageProc.Call(w.tooltip, message, 0, uintptr(unsafe.Pointer(&info)))
		if previous := w.tooltipBuffers[id]; previous != 0 {
			localFreeProc.Call(previous)
		}
		w.tooltipBuffers[id] = buffer
		w.tooltipText[id] = text
	}
	if w.tooltipRects[id] != rect {
		info := toolInfo{
			Size:   uint32(unsafe.Sizeof(toolInfo{})),
			Flags:  ttfSubclass,
			Window: w.hwnd,
			ID:     id,
			Rect:   rect,
		}
		if w.tooltipTools[id] {
			sendMessageProc.Call(w.tooltip, ttmNewToolRectW, 0, uintptr(unsafe.Pointer(&info)))
		}
		w.tooltipRects[id] = rect
	}
}

func (w *windowsWidget) removeTooltip(id uintptr) {
	if w.tooltip == 0 || !w.tooltipTools[id] {
		return
	}
	info := toolInfo{Size: uint32(unsafe.Sizeof(toolInfo{})), Flags: ttfSubclass, Window: w.hwnd, ID: id}
	sendMessageProc.Call(w.tooltip, ttmDelToolW, 0, uintptr(unsafe.Pointer(&info)))
	if buffer := w.tooltipBuffers[id]; buffer != 0 {
		localFreeProc.Call(buffer)
	}
	delete(w.tooltipBuffers, id)
	delete(w.tooltipText, id)
	delete(w.tooltipRects, id)
	delete(w.tooltipTools, id)
}

func (w *windowsWidget) destroyTooltips() {
	if w.tooltip != 0 {
		destroyWindowProc.Call(w.tooltip)
		w.tooltip = 0
	}
	for _, buffer := range w.tooltipBuffers {
		localFreeProc.Call(buffer)
	}
	w.tooltipBuffers = nil
}

func (w *windowsWidget) refresh(state MeterState) {
	changed := !sameAdapterList(w.adapters, state.Adapters)
	w.adapters = append(w.adapters[:0], state.Adapters...)
	if changed {
		w.populateAdapterCombo()
		if metric, ok := SelectAdapterMetric(w.adapters, w.settings.SelectedAdapterID); ok {
			w.settings.SelectedAdapterID = metric.Adapter.ID
			w.selectedAdapterName = AdapterDisplayName(metric.Adapter)
			w.loadLimits(metric.Adapter)
			w.saveSettings()
		} else if !w.initialized {
			w.setEditText(w.downloadEdit, "")
			w.setEditText(w.uploadEdit, "")
		}
	}
	if state.Error == "" {
		if metric, ok := SelectAdapterMetric(w.adapters, w.settings.SelectedAdapterID); ok {
			w.selectedAdapterName = AdapterDisplayName(metric.Adapter)
		} else {
			w.selectedAdapterName = ""
		}
	}
	if w.settingsError != "" {
		w.display = WidgetDisplay{Status: w.settingsError}
	} else {
		w.display = BuildWidgetDisplay(state, w.settings.SelectedAdapterID,
			w.readEditText(w.downloadEdit), w.readEditText(w.uploadEdit))
	}
	if w.display.AdapterName == "" {
		w.display.AdapterName = w.selectedAdapterName
	}
	w.updateCPUPageControls()
	w.updateAdapterNavigationControls()
	w.initialized = true
	if w.hwnd != 0 {
		invalidateRectProc.Call(w.hwnd, 0, 1)
	}
}

func sameAdapterList(left, right []AdapterMetric) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].Adapter.ID != right[index].Adapter.ID ||
			left[index].Adapter.Name != right[index].Adapter.Name ||
			left[index].Adapter.Description != right[index].Adapter.Description ||
			left[index].Adapter.IsUp != right[index].Adapter.IsUp {
			return false
		}
	}
	return true
}

func (w *windowsWidget) populateAdapterCombo() {
	sendMessageProc.Call(w.combo, cbReset, 0, 0)
	for _, metric := range w.adapters {
		label := AdapterDisplayName(metric.Adapter)
		if !metric.Adapter.IsUp {
			label += " (disconnected)"
		}
		text, _ := syscall.UTF16PtrFromString(label)
		sendMessageProc.Call(w.combo, cbAddString, 0, uintptr(unsafe.Pointer(text)))
	}
	if metric, ok := SelectAdapterMetric(w.adapters, w.settings.SelectedAdapterID); ok {
		w.setAdapterComboSelection(metric.Adapter.ID)
	}
}

func (w *windowsWidget) setAdapterComboSelection(adapterID string) {
	for index, candidate := range w.adapters {
		if candidate.Adapter.ID == adapterID {
			sendMessageProc.Call(w.combo, cbSetCurSel, uintptr(index), 0)
			return
		}
	}
}

func (w *windowsWidget) loadLimits(adapter Adapter) {
	limits, exists := w.settings.Limits[adapter.ID]
	if !exists {
		limits = AdapterLimits{
			DownloadMbps: DefaultLimitText(adapter.ReceiveLinkSpeed),
			UploadMbps:   DefaultLimitText(adapter.TransmitLinkSpeed),
		}
	}
	w.loading = true
	w.setEditText(w.downloadEdit, limits.DownloadMbps)
	w.setEditText(w.uploadEdit, limits.UploadMbps)
	w.loading = false
}

func (w *windowsWidget) onCommand(command uintptr) {
	id := int(command & 0xFFFF)
	notification := int((command >> 16) & 0xFFFF)
	if notification == 0 && (id == idAdapterPrevious || id == idAdapterNext) {
		direction := -1
		if id == idAdapterNext {
			direction = 1
		}
		if metric, ok := NavigateAdapter(w.adapters, w.settings.SelectedAdapterID, direction); ok {
			w.selectAdapter(metric.Adapter)
		}
		return
	}
	if notification == 0 && (id == idCPUPrevious || id == idCPUNext) {
		if id == idCPUPrevious {
			w.cpuPage--
		} else {
			w.cpuPage++
		}
		w.updateCPUPageControls()
		invalidateRectProc.Call(w.hwnd, 0, 1)
		return
	}
	if id == idAdapter && notification == cbnSelChange {
		index, _, _ := sendMessageProc.Call(w.combo, cbGetCurSel, 0, 0)
		if int(index) >= 0 && int(index) < len(w.adapters) {
			w.selectAdapter(w.adapters[index].Adapter)
		}
		return
	}
	if (id == idDownload || id == idUpload) && notification == enChange && !w.loading {
		w.saveCurrentLimits()
		w.updateDisplay()
		invalidateRectProc.Call(w.hwnd, 0, 1)
	}
}

func (w *windowsWidget) selectAdapter(adapter Adapter) {
	w.settings.SelectedAdapterID = adapter.ID
	w.selectedAdapterName = AdapterDisplayName(adapter)
	w.setAdapterComboSelection(adapter.ID)
	w.loadLimits(adapter)
	w.saveSettings()
	w.updateDisplay()
	w.updateAdapterNavigationControls()
	invalidateRectProc.Call(w.hwnd, 0, 1)
}

func (w *windowsWidget) updateDisplay() {
	state := w.sampler.Snapshot()
	if w.settingsError != "" {
		w.display = WidgetDisplay{Status: w.settingsError}
	} else {
		w.display = BuildWidgetDisplay(state, w.settings.SelectedAdapterID,
			w.readEditText(w.downloadEdit), w.readEditText(w.uploadEdit))
	}
	if w.display.AdapterName == "" {
		w.display.AdapterName = w.selectedAdapterName
	}
}

func (w *windowsWidget) saveCurrentLimits() {
	if w.settings.SelectedAdapterID == "" {
		return
	}
	w.settings.Limits[w.settings.SelectedAdapterID] = AdapterLimits{
		DownloadMbps: w.readEditText(w.downloadEdit),
		UploadMbps:   w.readEditText(w.uploadEdit),
	}
	w.saveSettings()
}

func (w *windowsWidget) saveSettings() {
	if w.settingsPath == "" {
		return
	}
	if err := SaveWidgetSettings(w.settingsPath, w.settings); err != nil {
		w.settingsError = "Could not save settings: " + err.Error()
		return
	}
	w.settingsError = ""
}

func (w *windowsWidget) setEditText(hwnd uintptr, value string) {
	text, _ := syscall.UTF16PtrFromString(value)
	setWindowTextProc.Call(hwnd, uintptr(unsafe.Pointer(text)))
}

func (w *windowsWidget) setControlText(hwnd uintptr, value string) {
	text, _ := syscall.UTF16PtrFromString(value)
	setWindowTextProc.Call(hwnd, uintptr(unsafe.Pointer(text)))
}

func (w *windowsWidget) readEditText(hwnd uintptr) string {
	buffer := make([]uint16, maxLimitText)
	getWindowTextProc.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return syscall.UTF16ToString(buffer)
}

func (w *windowsWidget) paint() {
	var paint paintStruct
	hdc, _, _ := beginPaintProc.Call(w.hwnd, uintptr(unsafe.Pointer(&paint)))
	if hdc == 0 {
		return
	}
	defer endPaintProc.Call(w.hwnd, uintptr(unsafe.Pointer(&paint)))
	var client winRect
	getClientRectProc.Call(w.hwnd, uintptr(unsafe.Pointer(&client)))
	background := createBrush(widgetBackgroundColor)
	fillRectProc.Call(hdc, uintptr(unsafe.Pointer(&client)), background)
	deleteObjectProc.Call(background)

	tops := compactPanelTops()
	networkPanel := networkMonitorPanel(w.display)
	networkPanel.TitleTooltipID, networkPanel.StatusTooltipID = tooltipNetworkTitle, tooltipNetworkState
	renderMonitorPanel(w, hdc, client.Right, networkPanel, tops[0])
	cpuPanel := renderCPUMonitorPanel(w, hdc, client.Right, w.cpuState, w.cpuPage, tops[1])
	cpuPanel.TitleTooltipID = tooltipCPUTitle
	if len(w.cpuState.Processors) == 0 || w.cpuState.ProcessorError != "" {
		cpuPanel.StatusTooltipID = tooltipCPUState
	}
	w.setMonitorTooltips(cpuPanel, tops[1], client.Right)
	memoryPanel := memoryMonitorPanel(w.memoryState)
	memoryPanel.TitleTooltipID, memoryPanel.StatusTooltipID = tooltipMemoryTitle, tooltipMemoryState
	renderMonitorPanel(w, hdc, client.Right, memoryPanel, tops[2])
	diskPanel := diskMonitorPanel(w.diskState)
	diskPanel.TitleTooltipID, diskPanel.StatusTooltipID = tooltipDiskTitle, tooltipDiskState
	renderMonitorPanel(w, hdc, client.Right, diskPanel, tops[3])
	separators := monitorSeparatorRects(client)
	if len(separators) > 0 {
		brush := createBrush(0x00424B45)
		for _, separator := range separators {
			fillRectProc.Call(hdc, uintptr(unsafe.Pointer(&separator)), brush)
		}
		deleteObjectProc.Call(brush)
	}

	layout := widgetControlLayoutFor(client.Right)
	columnWidth := layout.DownloadLimit.Right - layout.DownloadLimit.Left
	secondColumn := layout.UploadLimit.Left
	w.drawText(hdc, "Network adapter", 20, 344, layout.Adapter.Right-20, 18, 0x00D5DED8, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
	w.drawText(hdc, "Download limit (Mbps)", layout.DownloadLimit.Left, layout.DownloadLimit.Top-19, columnWidth, 16, widgetTextColor, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
	w.drawText(hdc, "Upload limit (Mbps)", secondColumn, layout.UploadLimit.Top-19, columnWidth, 16, widgetTextColor, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
	w.drawText(hdc, "Detected link speeds are device rates, not necessarily your internet plan.", 24, widgetSettingsNoteTop, client.Right-48, 22, 0x008D9B91, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
}

func compactPanelTops() [4]int32 {
	return [4]int32{8, 94, 180, 266}
}

func monitorSeparatorRects(client winRect) []winRect {
	const (
		horizontalMargin int32 = 24
		separatorHeight  int32 = 1
	)
	left, right := client.Left+horizontalMargin, client.Right-horizontalMargin
	if right <= left {
		return nil
	}

	rectangles := make([]winRect, 0, 3)
	for _, offset := range [...]int32{84, 172, 254} {
		top := client.Top + offset
		bottom := top + separatorHeight
		if top < client.Top || bottom > client.Bottom {
			continue
		}
		rectangles = append(rectangles, winRect{Left: left, Top: top, Right: right, Bottom: bottom})
	}
	return rectangles
}

type monitorDetail struct {
	Label string
	Value string
}

type monitorPanel struct {
	Title           string
	ValueText       string
	Status          string
	Percent         float64
	HasFill         bool
	Details         [2]monitorDetail
	TitleTooltipID  uintptr
	StatusTooltipID uintptr
}

func networkMonitorPanel(display WidgetDisplay) monitorPanel {
	panel := monitorPanel{
		Title:   "Network",
		Status:  display.Status,
		Percent: display.Percent,
		Details: [2]monitorDetail{
			{Label: "Download", Value: display.DownloadRateOrDash()},
			{Label: "Upload", Value: display.UploadRateOrDash()},
		},
	}
	if display.AdapterName != "" {
		panel.Title += " — " + display.AdapterName
	}
	switch {
	case !display.Ready:
		panel.ValueText = "Unavailable"
		if display.Status == "Collecting the first counter sample" {
			panel.ValueText = "Waiting..."
		}
	case !display.HasLimit:
		panel.ValueText = "Set a limit"
	default:
		panel.ValueText = fmt.Sprintf("%.1f%%", display.Percent)
		panel.HasFill = true
	}
	return panel
}

func cpuMonitorPanel(state CPUState) monitorPanel {
	panel := monitorPanel{Title: "CPU utilization"}
	switch {
	case state.Error != "":
		panel.ValueText = "Unavailable"
		panel.Status = "CPU unavailable: " + state.Error
	case !state.Ready:
		panel.ValueText = "Waiting..."
		panel.Status = "Waiting for CPU sample"
	default:
		panel.ValueText = fmt.Sprintf("%.1f%%", state.Utilization)
		panel.Percent = state.Utilization
		panel.HasFill = true
		panel.Status = "Windows aggregate; logical processors below"
	}
	return panel
}

func cpuProcessorPage(processors []CPUProcessorUsage, page, pageSize int) ([]CPUProcessorUsage, int, int) {
	if pageSize <= 0 || len(processors) == 0 {
		return nil, 0, 0
	}
	pageCount := (len(processors) + pageSize - 1) / pageSize
	page = max(0, min(page, pageCount-1))
	start := page * pageSize
	end := min(start+pageSize, len(processors))
	return append([]CPUProcessorUsage(nil), processors[start:end]...), page, pageCount
}

func (w *windowsWidget) updateCPUPageControls() {
	var client winRect
	if w.hwnd != 0 {
		getClientRectProc.Call(w.hwnd, uintptr(unsafe.Pointer(&client)))
	}
	_, page, pageCount := cpuProcessorRowRects(client.Right, 0, len(w.cpuState.Processors), w.cpuPage)
	w.cpuPage = page
	visible := uintptr(0)
	if pageCount > 1 {
		visible = swShow
	}
	showWindowProc.Call(w.cpuPrevious, visible)
	showWindowProc.Call(w.cpuNext, visible)
	enableWindowProc.Call(w.cpuPrevious, uintptr(boolToWin32(page > 0)))
	enableWindowProc.Call(w.cpuNext, uintptr(boolToWin32(page+1 < pageCount)))
}

func (w *windowsWidget) updateAdapterNavigationControls() {
	_, canPrevious, canNext := AdapterNavigation(w.adapters, w.settings.SelectedAdapterID)
	enableWindowProc.Call(w.adapterPrevious, uintptr(boolToWin32(canPrevious)))
	enableWindowProc.Call(w.adapterNext, uintptr(boolToWin32(canNext)))
}

func boolToWin32(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

func renderCPUMonitorPanel(w *windowsWidget, hdc uintptr, width int32, state CPUState, page int, top int32) monitorPanel {
	panel := cpuMonitorPanel(state)
	panel.Title = "CPU"
	processors := state.Processors
	if state.ProcessorError != "" {
		panel.Status = "Per-core unavailable: " + state.ProcessorError
		processors = nil
	} else if len(state.Processors) == 0 && state.Error == "" {
		panel.Status = "No logical processor counters"
	} else if len(state.Processors) > 0 {
		panel.Status = fmt.Sprintf("%d logical processors", len(state.Processors))
	}
	coreRects, page, pageCount := cpuProcessorRowRects(width, top, len(processors), page)
	renderMonitorPanel(w, hdc, width, panel, top)
	if len(processors) == 0 {
		w.clearCPUProcessorTooltips()
		if panel.Status != "" {
			w.drawText(hdc, panel.Status, 108, top+48, width-132, 20, 0x00AAB8AE, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
		}
		return panel
	}

	processors, page, _ = cpuProcessorPageForWidth(processors, width, page)
	firstProcessor := page * cpuProcessorCapacity(width)
	for index, processor := range processors {
		cell := coreRects[index]
		label := fmt.Sprintf("%d", firstProcessor+index)
		w.drawText(hdc, label, cell.Left, cell.Top, cell.Right-cell.Left, 14, 0x00AAB8AE, w.regularFont, dtCenter|dtVCenter|dtSingleLine)
		meter := winRect{Left: cell.Left + 3, Top: cell.Top + 16, Right: cell.Right - 3, Bottom: cell.Bottom}
		background := createBrush(0x00302F29)
		fillRectProc.Call(hdc, uintptr(unsafe.Pointer(&meter)), background)
		deleteObjectProc.Call(background)
		if fill, ok := meterFillRect(meter, processor.Utilization, processor.Ready); ok {
			w.paintGradient(hdc, meter, fill)
		}
		border := createBrush(0x00727F75)
		frameRectProc.Call(hdc, uintptr(unsafe.Pointer(&meter)), border)
		deleteObjectProc.Call(border)

		value := "Waiting for a sample"
		if processor.Ready {
			value = fmt.Sprintf("%.1f%%", processor.Utilization)
		}
		tooltip := fmt.Sprintf("%s: %s", processor.ID, value)
		w.setTooltip(tooltipCPUProcessorBase+uintptr(index), cell, tooltip)
	}
	w.clearCPUProcessorTooltipsFrom(len(processors))
	if pageCount > 1 {
		first := firstProcessor + 1
		last := firstProcessor + len(processors)
		panel.Status = fmt.Sprintf("Logical processors %d-%d of %d", first, last, len(state.Processors))
		w.drawText(hdc, fmt.Sprintf("%d-%d of %d", first, last, len(state.Processors)), 400, top+2, max(int32(1), width-584), 20,
			0x00AAB8AE, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
	}
	return panel
}

func cpuProcessorCapacity(width int32) int {
	return max(1, int(max(int32(1), width-48)/widgetProcessorCellWidth))
}

func cpuProcessorRowRects(width, top int32, count, page int) ([]winRect, int, int) {
	if count <= 0 {
		return nil, 0, 0
	}
	start, end, page, pageCount := cpuProcessorPageBounds(count, width, page)
	capacity := cpuProcessorCapacity(width)
	visible := end - start
	left, right := int32(24), max(int32(25), width-24)
	available := right - left
	columns := visible
	if pageCount > 1 {
		columns = capacity
	}
	rects := make([]winRect, visible)
	for index := range rects {
		rects[index] = winRect{
			Left:   left + int32(index)*available/int32(columns),
			Top:    top + 45,
			Right:  left + int32(index+1)*available/int32(columns),
			Bottom: top + 73,
		}
	}
	return rects, page, pageCount
}

func cpuProcessorPageBounds(count int, width int32, page int) (int, int, int, int) {
	if count <= 0 {
		return 0, 0, 0, 0
	}
	capacity := cpuProcessorCapacity(width)
	pageCount := (count + capacity - 1) / capacity
	page = max(0, min(page, pageCount-1))
	start := page * capacity
	return start, min(start+capacity, count), page, pageCount
}

func cpuProcessorPageForWidth(processors []CPUProcessorUsage, width int32, page int) ([]CPUProcessorUsage, int, int) {
	start, end, page, pageCount := cpuProcessorPageBounds(len(processors), width, page)
	return append([]CPUProcessorUsage(nil), processors[start:end]...), page, pageCount
}

func (w *windowsWidget) clearCPUProcessorTooltipsFrom(first int) {
	for index := first; index < w.cpuTooltipCount; index++ {
		w.removeTooltip(tooltipCPUProcessorBase + uintptr(index))
	}
	w.cpuTooltipCount = first
}

func (w *windowsWidget) clearCPUProcessorTooltips() {
	w.clearCPUProcessorTooltipsFrom(0)
}

func memoryMonitorPanel(state MemoryState) monitorPanel {
	panel := monitorPanel{
		Title: "Memory",
		Details: [2]monitorDetail{
			{Label: "Used", Value: "—"},
			{Label: "Total", Value: "—"},
		},
	}
	switch {
	case state.Error != "":
		panel.ValueText = "Unavailable"
		panel.Status = "Memory unavailable: " + state.Error
	case !state.Ready:
		panel.ValueText = "Waiting..."
		panel.Status = "Waiting for memory sample"
	default:
		panel.ValueText = fmt.Sprintf("%.1f%%", state.Utilization)
		panel.Percent = state.Utilization
		panel.HasFill = true
		panel.Status = "Physical memory in use"
		panel.Details[0].Value = formatMemorySize(state.UsedBytes)
		panel.Details[1].Value = formatMemorySize(state.TotalBytes)
	}
	return panel
}

func diskMonitorPanel(state DiskState) monitorPanel {
	panel := monitorPanel{
		Title: "Disk I/O",
		Details: [2]monitorDetail{
			{Label: "Read", Value: "—"},
			{Label: "Write", Value: "—"},
		},
	}
	switch {
	case state.Error != "":
		panel.ValueText = "Unavailable"
		panel.Status = "Disk unavailable: " + state.Error
	case !state.Ready:
		panel.ValueText = "Waiting..."
		panel.Status = "Waiting for disk counters"
	default:
		panel.ValueText = fmt.Sprintf("%.1f%%", state.BusyPercent)
		panel.Percent = state.BusyPercent
		panel.HasFill = true
		panel.Status = "Total physical-disk time"
		panel.Details[0].Value = FormatDiskRate(state.ReadBytesPerSec)
		panel.Details[1].Value = FormatDiskRate(state.WriteBytesPerSec)
	}
	return panel
}

func renderMonitorPanel(w *windowsWidget, hdc uintptr, width int32, panel monitorPanel, top int32) {
	icon := "network"
	switch panel.Title {
	case "CPU", "CPU utilization":
		icon = "cpu"
	case "Memory", "Memory utilization":
		icon = "memory"
	case "Disk I/O":
		icon = "disk"
	}
	drawMonitorIcon(hdc, icon, top)
	valueLeft := max(int32(108), width-184)
	w.drawText(hdc, panel.Title, 108, top, max(int32(1), valueLeft-120), 24, widgetTextColor, w.labelFont, dtLeft|dtVCenter|dtSingleLine)
	valueColor := widgetTextColor
	if panel.Percent >= 100 {
		valueColor = 0x004343EF
	}
	w.drawText(hdc, panel.ValueText, valueLeft, top-3, max(int32(1), width-24-valueLeft), 30, valueColor, w.largeFont, dtRight|dtVCenter|dtSingleLine)

	meter := winRect{Left: 108, Top: top + 31, Right: width - 22, Bottom: top + 44}
	meterBackground := createBrush(0x00302F29)
	fillRectProc.Call(hdc, uintptr(unsafe.Pointer(&meter)), meterBackground)
	deleteObjectProc.Call(meterBackground)
	if fill, ok := meterFillRect(meter, panel.Percent, panel.HasFill); ok {
		w.paintGradient(hdc, meter, fill)
	}
	meterBorder := createBrush(0x00727F75)
	frameRectProc.Call(hdc, uintptr(unsafe.Pointer(&meter)), meterBorder)
	deleteObjectProc.Call(meterBorder)
	contentLeft, contentRight := int32(108), max(int32(108), width-20)
	contentWidth := contentRight - contentLeft
	detailWidth := max(int32(1), (contentWidth-20)/2)
	if panel.ValueText == "Unavailable" || panel.ValueText == "Waiting..." {
		status := panel.Status
		if status == "" {
			status = panel.ValueText
		}
		w.drawText(hdc, status, contentLeft, top+48, contentWidth, 20, 0x00AAB8AE, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
		w.setMonitorTooltips(panel, top, width)
		return
	}
	for index, detail := range panel.Details {
		if detail.Label == "" {
			continue
		}
		detailLeft := contentLeft + int32(index)*(detailWidth+20)
		detailTop := top + 48
		w.drawText(hdc, detail.Label, detailLeft, detailTop, 76, 20, 0x009CAB9F, w.regularFont, dtLeft|dtVCenter|dtSingleLine)
		w.drawText(hdc, detail.Value, detailLeft+76, detailTop, detailWidth-76, 20, widgetTextColor, w.labelFont, dtLeft|dtVCenter|dtSingleLine)
	}
	w.setMonitorTooltips(panel, top, width)
}

func drawMonitorIcon(hdc uintptr, kind string, top int32) {
	const (
		iconColor uint32 = 0x006BE7A4
		penSolid         = 0
		penWidth         = 2
	)
	pen, _, _ := createPenProc.Call(penSolid, penWidth, uintptr(iconColor))
	if pen == 0 {
		return
	}
	oldPen, _, _ := selectObjectProc.Call(hdc, pen)
	hollow, _, _ := getStockObjectProc.Call(stockHollow)
	oldBrush, _, _ := selectObjectProc.Call(hdc, hollow)
	setBkModeProc.Call(hdc, transparentBk)
	mapX := func(x int32) int32 { return 76 + (x-76)*55/100 }
	mapY := func(y int32) int32 { return top + (y-top)*55/100 }
	drawRect := func(left, y, right, bottom int32) {
		rectangleProc.Call(hdc, uintptr(mapX(left)), uintptr(mapY(y)), uintptr(mapX(right)), uintptr(mapY(bottom)))
	}
	drawEllipse := func(left, y, right, bottom int32) {
		ellipseProc.Call(hdc, uintptr(mapX(left)), uintptr(mapY(y)), uintptr(mapX(right)), uintptr(mapY(bottom)))
	}
	drawLine := func(x1, y1, x2, y2 int32) {
		moveToExProc.Call(hdc, uintptr(mapX(x1)), uintptr(mapY(y1)), 0)
		lineToProc.Call(hdc, uintptr(mapX(x2)), uintptr(mapY(y2)))
	}
	switch kind {
	case "cpu":
		drawRect(56, top+22, 100, top+66)
		for _, x := range [...]int32{63, 76, 89} {
			drawLine(x, top+12, x, top+22)
			drawLine(x, top+66, x, top+76)
		}
		for _, y := range [...]int32{29, 42, 55} {
			drawLine(46, top+y, 56, top+y)
			drawLine(100, top+y, 110, top+y)
		}
	case "memory":
		drawRect(44, top+27, 112, top+56)
		for _, x := range [...]int32{56, 75, 94} {
			drawRect(x, top+33, x+10, top+50)
			drawLine(x+2, top+56, x+2, top+63)
			drawLine(x+8, top+56, x+8, top+63)
		}
	case "disk":
		drawEllipse(52, top+19, 104, top+37)
		drawLine(52, top+28, 52, top+63)
		drawLine(104, top+28, 104, top+63)
		drawEllipse(52, top+43, 104, top+61)
		drawEllipse(52, top+56, 104, top+74)
	default:
		drawRect(45, top+23, 111, top+58)
		for _, x := range [...]int32{56, 67, 78, 89, 100} {
			drawLine(x, top+30, x, top+41)
		}
		drawLine(57, top+58, 57, top+66)
		drawLine(99, top+58, 99, top+66)
		drawLine(57, top+66, 66, top+66)
		drawLine(66, top+66, 66, top+73)
		drawLine(66, top+73, 91, top+73)
		drawLine(91, top+73, 91, top+66)
		drawLine(91, top+66, 99, top+66)
	}
	selectObjectProc.Call(hdc, oldBrush)
	selectObjectProc.Call(hdc, oldPen)
	deleteObjectProc.Call(pen)
}

func meterFillRect(meter winRect, percent float64, active bool) (winRect, bool) {
	const inset int32 = 2
	if !active || math.IsNaN(percent) || math.IsInf(percent, 0) || percent <= 0 ||
		meter.Right-meter.Left <= 2*inset || meter.Bottom-meter.Top <= 2*inset {
		return winRect{}, false
	}
	fillPercent := math.Min(100, percent)
	fillWidth := int32(math.Ceil(float64(meter.Right-meter.Left-2*inset) * fillPercent / 100))
	return winRect{
		Left: meter.Left + inset, Top: meter.Top + inset,
		Right: meter.Left + inset + fillWidth, Bottom: meter.Bottom - inset,
	}, true
}

func (display WidgetDisplay) DownloadRateOrDash() string {
	if !display.Ready {
		return "—"
	}
	return display.DownloadRate
}

func (display WidgetDisplay) UploadRateOrDash() string {
	if !display.Ready {
		return "—"
	}
	return display.UploadRate
}

func meterGradientVertices(meter, fill winRect) [2]triVertex {
	const inset int32 = 2
	innerLeft := meter.Left + inset
	innerWidth := meter.Right - meter.Left - 2*inset
	if innerWidth <= 0 {
		return [2]triVertex{}
	}
	leftPosition := math.Max(0, math.Min(1, float64(fill.Left-innerLeft)/float64(innerWidth)))
	rightPosition := math.Max(0, math.Min(1, float64(fill.Right-innerLeft)/float64(innerWidth)))
	colorAt := func(position float64) (red, green, blue uint16) {
		interpolate := func(high, low float64) uint16 {
			return uint16(math.Round(high+(low-high)*position)) << 8
		}
		return interpolate(0x30, 0xEF), interpolate(0xD8, 0x3F), interpolate(0x69, 0x43)
	}
	leftRed, leftGreen, leftBlue := colorAt(leftPosition)
	rightRed, rightGreen, rightBlue := colorAt(rightPosition)
	return [2]triVertex{
		{X: fill.Left, Y: fill.Top, Red: leftRed, Green: leftGreen, Blue: leftBlue, Alpha: 0xFFFF},
		{X: fill.Right, Y: fill.Bottom, Red: rightRed, Green: rightGreen, Blue: rightBlue, Alpha: 0xFFFF},
	}
}

func (w *windowsWidget) paintGradient(hdc uintptr, meter, fill winRect) {
	vertices := meterGradientVertices(meter, fill)
	gradient := gradientRect{UpperLeft: 0, LowerRight: 1}
	gradientFillProc.Call(hdc, uintptr(unsafe.Pointer(&vertices[0])), 2,
		uintptr(unsafe.Pointer(&gradient)), 1, gradientFillRect)
}

func (w *windowsWidget) drawText(hdc uintptr, text string, left, top, width, height int32, color uint32, font uintptr, flags uintptr) {
	flags = singleLineEllipsisFlags(flags)
	value, _ := syscall.UTF16PtrFromString(text)
	rect := winRect{Left: left, Top: top, Right: left + width, Bottom: top + height}
	setTextColorProc.Call(hdc, uintptr(color))
	setBkModeProc.Call(hdc, transparentBk)
	oldFont, _, _ := selectObjectProc.Call(hdc, font)
	drawTextProc.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&rect)), flags)
	selectObjectProc.Call(hdc, oldFont)
}

func singleLineEllipsisFlags(flags uintptr) uintptr {
	if flags&dtSingleLine != 0 {
		return flags | dtEndEllipsis
	}
	return flags
}

func createBrush(color uint32) uintptr {
	brush, _, _ := createBrushProc.Call(uintptr(color))
	return brush
}

func winCallError(name string, err error) error {
	if err == syscall.Errno(0) {
		return fmt.Errorf("%s failed", name)
	}
	return fmt.Errorf("%s: %w", name, err)
}
