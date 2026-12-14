//go:build windows

package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

var (
	pdhDLL                          = syscall.NewLazyDLL("pdh.dll")
	pdhOpenQueryProc                = pdhDLL.NewProc("PdhOpenQueryW")
	pdhAddEnglishCounterProc        = pdhDLL.NewProc("PdhAddEnglishCounterW")
	pdhCollectQueryDataProc         = pdhDLL.NewProc("PdhCollectQueryData")
	pdhGetFormattedCounterValueProc = pdhDLL.NewProc("PdhGetFormattedCounterValue")
	pdhCloseQueryProc               = pdhDLL.NewProc("PdhCloseQuery")
)

const (
	pdhFormatDoubleNoCap = 0x80000200
	pdhCounterValidData  = 0
	pdhCounterNewData    = 1
)

type windowsDiskProvider struct {
	query            uintptr
	diskTime         uintptr
	readBytesPerSec  uintptr
	writeBytesPerSec uintptr
	collections      uint64
}

type pdhFormattedCounterValue struct {
	Status      uint32
	Padding     uint32
	DoubleValue float64
}

func newPlatformDiskProvider() DiskProvider {
	return &windowsDiskProvider{}
}

func (p *windowsDiskProvider) DiskCounters() (DiskCounters, error) {
	if p.query == 0 {
		if err := p.open(); err != nil {
			p.Reset()
			return DiskCounters{}, err
		}
	}
	status, _, _ := pdhCollectQueryDataProc.Call(p.query)
	if status != 0 {
		p.Reset()
		return DiskCounters{}, pdhStatusError("PdhCollectQueryData", status)
	}
	p.collections++
	if p.collections < 2 {
		return DiskCounters{}, nil
	}

	diskTime, err := p.formattedValue(p.diskTime)
	if err != nil {
		p.Reset()
		return DiskCounters{}, err
	}
	readBytesPerSec, err := p.formattedValue(p.readBytesPerSec)
	if err != nil {
		p.Reset()
		return DiskCounters{}, err
	}
	writeBytesPerSec, err := p.formattedValue(p.writeBytesPerSec)
	if err != nil {
		p.Reset()
		return DiskCounters{}, err
	}
	counters := DiskCounters{
		BusyPercent: diskTime, ReadBytesPerSec: readBytesPerSec, WriteBytesPerSec: writeBytesPerSec,
	}
	if !validDiskCounters(counters) {
		p.Reset()
		return DiskCounters{}, fmt.Errorf("PDH returned invalid physical-disk counters")
	}
	return counters, nil
}

func (p *windowsDiskProvider) open() error {
	var query uintptr
	status, _, _ := pdhOpenQueryProc.Call(0, 0, uintptr(unsafe.Pointer(&query)))
	if status != 0 {
		return pdhStatusError("PdhOpenQueryW", status)
	}
	p.query = query
	counters := []struct {
		path   string
		target *uintptr
	}{
		{path: `\PhysicalDisk(_Total)\% Disk Time`, target: &p.diskTime},
		{path: `\PhysicalDisk(_Total)\Disk Read Bytes/sec`, target: &p.readBytesPerSec},
		{path: `\PhysicalDisk(_Total)\Disk Write Bytes/sec`, target: &p.writeBytesPerSec},
	}
	for _, item := range counters {
		path, _ := syscall.UTF16PtrFromString(item.path)
		var counter uintptr
		status, _, _ := pdhAddEnglishCounterProc.Call(query,
			uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&counter)))
		if status != 0 {
			return pdhStatusError("PdhAddEnglishCounterW "+item.path, status)
		}
		*item.target = counter
	}
	return nil
}

func (p *windowsDiskProvider) formattedValue(counter uintptr) (float64, error) {
	var counterType uint32
	var value pdhFormattedCounterValue
	status, _, _ := pdhGetFormattedCounterValueProc.Call(counter, pdhFormatDoubleNoCap,
		uintptr(unsafe.Pointer(&counterType)), uintptr(unsafe.Pointer(&value)))
	if status != 0 {
		return 0, pdhStatusError("PdhGetFormattedCounterValue", status)
	}
	if value.Status != pdhCounterValidData && value.Status != pdhCounterNewData {
		return 0, pdhStatusError("PDH counter value", uintptr(value.Status))
	}
	if math.IsNaN(value.DoubleValue) || math.IsInf(value.DoubleValue, 0) || value.DoubleValue < 0 {
		return 0, fmt.Errorf("PDH returned an invalid formatted counter value")
	}
	return value.DoubleValue, nil
}

func (p *windowsDiskProvider) Reset() {
	if p.query != 0 {
		pdhCloseQueryProc.Call(p.query)
	}
	p.clear()
}

func (p *windowsDiskProvider) clear() {
	p.query = 0
	p.diskTime = 0
	p.readBytesPerSec = 0
	p.writeBytesPerSec = 0
	p.collections = 0
}

func (p *windowsDiskProvider) Close() error {
	query := p.query
	p.clear()
	if query == 0 {
		return nil
	}
	status, _, _ := pdhCloseQueryProc.Call(query)
	if status != 0 {
		return pdhStatusError("PdhCloseQuery", status)
	}
	return nil
}

func pdhStatusError(name string, status uintptr) error {
	return fmt.Errorf("%s failed with PDH status 0x%08X", name, uint32(status))
}
