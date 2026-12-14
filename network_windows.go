//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"
)

const (
	ifTypeSoftwareLoopback = 24
	ifOperStatusUp         = 1
)

var (
	iphlpapi         = syscall.NewLazyDLL("iphlpapi.dll")
	getIfTable2Proc  = iphlpapi.NewProc("GetIfTable2")
	freeMibTableProc = iphlpapi.NewProc("FreeMibTable")
)

type mibIfRow2 struct {
	InterfaceLUID               uint64
	InterfaceIndex              uint32
	InterfaceGUID               [16]byte
	Alias                       [257]uint16
	Description                 [257]uint16
	PhysicalAddressLength       uint32
	PhysicalAddress             [32]byte
	PermanentPhysicalAddress    [32]byte
	MTU                         uint32
	Type                        uint32
	TunnelType                  uint32
	MediaType                   uint32
	PhysicalMediumType          uint32
	AccessType                  uint32
	DirectionType               uint32
	InterfaceAndOperStatusFlags uint8
	AdminStatus                 uint32
	OperStatus                  uint32
	MediaConnectState           uint32
	NetworkGUID                 [16]byte
	ConnectionType              uint32
	TransmitLinkSpeed           uint64
	ReceiveLinkSpeed            uint64
	InOctets                    uint64
	InUcastPkts                 uint64
	InNUcastPkts                uint64
	InDiscards                  uint64
	InErrors                    uint64
	InUnknownProtos             uint64
	InUcastOctets               uint64
	InMulticastOctets           uint64
	InBroadcastOctets           uint64
	OutOctets                   uint64
	OutUcastPkts                uint64
	OutNUcastPkts               uint64
	OutDiscards                 uint64
	OutErrors                   uint64
	OutUcastOctets              uint64
	OutMulticastOctets          uint64
	OutBroadcastOctets          uint64
	OutQLen                     uint64
}

type mibIfTable2 struct {
	NumEntries uint32
	Padding    uint32
	Table      [1]mibIfRow2
}

type windowsAdapterProvider struct{}

func newPlatformAdapterProvider() AdapterProvider {
	return windowsAdapterProvider{}
}

func (windowsAdapterProvider) ListAdapters() ([]Adapter, error) {
	var table *mibIfTable2
	result, _, _ := getIfTable2Proc.Call(uintptr(unsafe.Pointer(&table)))
	if result != 0 {
		return nil, fmt.Errorf("GetIfTable2 failed with Windows error %d", result)
	}
	if table == nil {
		return nil, fmt.Errorf("GetIfTable2 returned an empty table")
	}
	defer freeMibTableProc.Call(uintptr(unsafe.Pointer(table)))

	rows := unsafe.Slice((*mibIfRow2)(unsafe.Pointer(&table.Table[0])), int(table.NumEntries))
	adapters := make([]Adapter, 0, len(rows))
	for _, row := range rows {
		if row.Type == ifTypeSoftwareLoopback {
			continue
		}
		name := syscall.UTF16ToString(row.Alias[:])
		description := syscall.UTF16ToString(row.Description[:])
		if description == "" {
			description = name
		}
		if name == "" {
			name = description
		}
		adapters = append(adapters, Adapter{
			ID:                formatGUID(row.InterfaceGUID),
			Index:             row.InterfaceIndex,
			Name:              name,
			Description:       description,
			IsUp:              row.AdminStatus == ifOperStatusUp && row.OperStatus == ifOperStatusUp,
			IsPhysical:        row.InterfaceAndOperStatusFlags&1 != 0,
			ReceiveLinkSpeed:  row.ReceiveLinkSpeed,
			TransmitLinkSpeed: row.TransmitLinkSpeed,
			InOctets:          row.InOctets,
			OutOctets:         row.OutOctets,
		})
	}
	return adapters, nil
}

func formatGUID(guid [16]byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		binary.LittleEndian.Uint32(guid[0:4]),
		binary.LittleEndian.Uint16(guid[4:6]),
		binary.LittleEndian.Uint16(guid[6:8]),
		guid[8], guid[9], guid[10], guid[11], guid[12], guid[13], guid[14], guid[15])
}
