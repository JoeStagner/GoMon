//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestMIBIfRow2Layout(t *testing.T) {
	if got := unsafe.Sizeof(mibIfRow2{}); got != 1352 {
		t.Fatalf("MIB_IF_ROW2 size = %d, want 1352", got)
	}
	if got := unsafe.Offsetof(mibIfRow2{}.TransmitLinkSpeed); got != 1192 {
		t.Fatalf("TransmitLinkSpeed offset = %d, want 1192", got)
	}
	if got := unsafe.Offsetof(mibIfRow2{}.OutOctets); got != 1280 {
		t.Fatalf("OutOctets offset = %d, want 1280", got)
	}
}
