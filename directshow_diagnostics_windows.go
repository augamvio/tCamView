//go:build windows

package main

// Read-only DirectShow diagnostics; this does not change the working MF path.
// The diagnostic is intentionally limited to pin connections and pending graph
// events, because a Running graph does not imply samples reach SampleGrabber.

import (
	"fmt"
	"strings"
	"unsafe"
)

var iidIMediaEventDShow = guid{0x56a868b6, 0x0ad4, 0x11ce, [8]byte{0xb0, 0x3a, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}

// IBaseFilter::EnumPins(index 10); IEnumPins::Next(index 3);
// IPin::ConnectedTo(index 6), QueryDirection(index 9).
func dshowPinSummary(filter uintptr) string {
	if filter == 0 {
		return "absent"
	}
	var enum uintptr
	if e := hresult(comCall(filter, 10, uintptr(unsafe.Pointer(&enum)))); e != nil || enum == 0 {
		return fmt.Sprintf("EnumPins:%v", e)
	}
	defer comRelease(enum)
	var pins []string
	for i := 0; i < 16; i++ {
		var pin uintptr
		var got uint32
		hr := comCall(enum, 3, 1, uintptr(unsafe.Pointer(&pin)), uintptr(unsafe.Pointer(&got)))
		if hr != 0 || got != 1 || pin == 0 {
			break
		}
		var direction int32 = -1
		_ = comCall(pin, 9, uintptr(unsafe.Pointer(&direction)))
		var peer uintptr
		connectedHR := comCall(pin, 6, uintptr(unsafe.Pointer(&peer)))
		typ := "?"
		if direction == 0 {
			typ = "in"
		} else if direction == 1 {
			typ = "out"
		}
		link := "-"
		if hresult(connectedHR) == nil && peer != 0 {
			link = "+"
		}
		pins = append(pins, typ+link)
		comRelease(peer)
		comRelease(pin)
	}
	if len(pins) == 0 {
		return "no-pins"
	}
	return "[" + strings.Join(pins, ",") + "]"
}

// IMediaEvent::GetEvent(index 8), FreeEventParams(index 12).
// Events can reveal an asynchronous camera/filter error even after Run succeeded.
func dshowGraphEventSummary(graph uintptr) string {
	events, err := dshowQI(graph, &iidIMediaEventDShow)
	if err != nil {
		return "QI:" + err.Error()
	}
	defer comRelease(events)
	var codes []string
	for i := 0; i < 16; i++ {
		var code int32
		var p1, p2 uintptr
		hr := comCall(events, 8, uintptr(unsafe.Pointer(&code)), uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)), 0)
		if hresult(hr) != nil {
			break
		}
		codes = append(codes, fmt.Sprintf("0x%X(p1=0x%X,p2=0x%X)", uint32(code), uint32(p1), uint32(p2)))
		comCall(events, 12, uintptr(uint32(code)), p1, p2)
	}
	if len(codes) == 0 {
		return "none"
	}
	return strings.Join(codes, ",")
}
