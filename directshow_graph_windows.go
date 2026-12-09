//go:build windows

package main

// DirectShow v2.7 graph connection and diagnostics.
// Pin selection is explicit: source video OUT -> Grabber IN ->
// Grabber OUT -> Null Renderer IN. IGraphBuilder.Connect (vtable index 11)
// attempts intelligent connection, inserting a converter if required.

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

func dshowChoosePin(filter uintptr, wantDirection int32) (uintptr, error) {
	var ePins uintptr
	hr := comCall(filter, 10, uintptr(unsafe.Pointer(&ePins)))
	if err := hresult(hr); err != nil {
		return 0, fmt.Errorf("IBaseFilter.EnumPins: %w", err)
	}
	if ePins == 0 {
		return 0, fmt.Errorf("IBaseFilter.EnumPins returned a nil enumerator (HRESULT 0x%08X)", uint32(hr))
	}
	defer comRelease(ePins)
	for i := 0; i < 32; i++ {
		var p uintptr
		var n uint32
		hr := comCall(ePins, 3, 1, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&n)))
		if hr != 0 || n != 1 || p == 0 {
			break
		}
		var direction int32 = -1
		derr := hresult(comCall(p, 9, uintptr(unsafe.Pointer(&direction))))
		var peer uintptr
		connected := hresult(comCall(p, 6, uintptr(unsafe.Pointer(&peer)))) == nil && peer != 0
		comRelease(peer)
		if derr == nil && direction == wantDirection && !connected {
			return p, nil
		}
		comRelease(p)
	}
	label := "input"
	if wantDirection == 1 {
		label = "output"
	}
	return 0, fmt.Errorf("no unconnected %s pin", label)
}

// dshowWireDecodedMJPEGGraph preserves MJPG on the source pin but requests
// uncompressed frames at Sample Grabber. IGraphBuilder.Connect (index 11)
// inserts the required MJPEG decompressor / color converter automatically.
// ConnectDirect would instead feed compressed bytes to BufferCB incorrectly.
func dshowWireDecodedMJPEGGraph(graph, source, grabber, sink, sampleGrabber uintptr) (dsPixelFormat, error) {
	src, err := dshowChoosePin(source, 1)
	if err != nil {
		return 0, err
	}
	defer comRelease(src)
	input, err := dshowChoosePin(grabber, 0)
	if err != nil {
		return 0, err
	}
	defer comRelease(input)
	// Prefer standard BGR24 because the Microsoft MJPEG decompressor exposes it.
	// The upstream capture pin is already configured to MJPG via IAMStreamConfig.
	mt := dsMediaType{Major: guidMediaVideo, Subtype: guidDSRGB24}
	if err := hresult(comCall(sampleGrabber, 4, uintptr(unsafe.Pointer(&mt)))); err != nil {
		return 0, fmt.Errorf("SetMediaType RGB24: %w", err)
	}
	if err := hresult(comCall(graph, 11, src, input)); err != nil {
		return 0, fmt.Errorf("Connect MJPG -> RGB24 grabber (decoder required): %w", err)
	}
	output, err := dshowChoosePin(grabber, 1)
	if err != nil {
		return 0, err
	}
	defer comRelease(output)
	sinkIn, err := dshowChoosePin(sink, 0)
	if err != nil {
		return 0, err
	}
	defer comRelease(sinkIn)
	if err := hresult(comCall(graph, 7, output, sinkIn, 0)); err != nil {
		return 0, fmt.Errorf("RGB24 grabber -> renderer: %w", err)
	}
	for _, pin := range []uintptr{src, input, output, sinkIn} {
		if err := dshowVerifyPinConnected(pin, "MJPEG graph pin"); err != nil {
			return 0, err
		}
	}
	// Validate that Connect did not silently change the camera's source type.
	// IPin.ConnectionMediaType (vtable index 7) fills an AM_MEDIA_TYPE.
	var connected dsMediaType
	if err := hresult(comCall(src, 7, uintptr(unsafe.Pointer(&connected)))); err != nil {
		return 0, fmt.Errorf("verify MJPG source: %w", err)
	}
	defer freeDShowMediaType(&connected)
	if connected.Subtype != guidDSMJPG {
		return 0, fmt.Errorf("source negotiated %08X rather than requested MJPG", connected.Subtype.A)
	}
	return dsRGB24, nil
}

// Read the actual transport subtype from the connected USB source pin.
func dshowConnectedSourceMode(source uintptr) (dsStreamMode, error) {
	pin, mode, err := dshowConnectedVideoPin(source)
	comRelease(pin)
	return mode, err
}

// Caller owns the returned pin reference. Only a connected video OUT pin
// is eligible; preview/unconnected/audio pins cannot populate this menu.
func dshowConnectedVideoPin(source uintptr) (uintptr, dsStreamMode, error) {
	var pins uintptr
	hr := comCall(source, 10, uintptr(unsafe.Pointer(&pins)))
	if hr != 0 || pins == 0 {
		comRelease(pins)
		return 0, dsStreamMode{}, fmt.Errorf("EnumPins HRESULT=0x%08X", uint32(hr))
	}
	defer comRelease(pins)
	for n := 0; n < 32; n++ {
		var pin uintptr
		var got uint32
		if comCall(pins, 3, 1, uintptr(unsafe.Pointer(&pin)), uintptr(unsafe.Pointer(&got))) != 0 || got != 1 || pin == 0 {
			comRelease(pin)
			break
		}
		var dir int32 = -1
		if comCall(pin, 9, uintptr(unsafe.Pointer(&dir))) != 0 || dir != 1 {
			comRelease(pin)
			continue
		}
		var mt dsMediaType
		hr := comCall(pin, 7, uintptr(unsafe.Pointer(&mt)))
		if hr == 0 {
			mode, ok := dsParseMode(-1, &mt)
			freeDShowMediaType(&mt)
			if ok {
				return pin, mode, nil
			}
		} else {
			freeDShowMediaType(&mt)
		}
		comRelease(pin)
	}
	return 0, dsStreamMode{}, fmt.Errorf("no connected source output media type")
}

// dshowWireCaptureGraph uses a direct native pixel-format connection for
// uncompressed cameras and OBS virtual video.
func dshowWireCaptureGraph(graph, source, grabber, sink, sampleGrabber uintptr, preferred string, strict bool) (dsPixelFormat, error) {
	sourceOut, err := dshowChoosePin(source, 1)
	if err != nil {
		return 0, fmt.Errorf("source output pin: %w", err)
	}
	defer comRelease(sourceOut)
	grabIn, err := dshowChoosePin(grabber, 0)
	if err != nil {
		return 0, fmt.Errorf("grabber input pin: %w", err)
	}
	defer comRelease(grabIn)

	attempts := make([]string, 0, len(dsNativeFormats))
	var negotiated dsPixelFormat
	connected := false
	// Try the selected raw subtype first, and never silently substitute a
	// different subtype for a manually chosen native mode.
	ordered := make([]dsFormatSpec, 0, len(dsNativeFormats))
	for _, spec := range dsNativeFormats {
		if spec.fmt.String() == preferred {
			ordered = append(ordered, spec)
		}
	}
	if !strict || len(ordered) == 0 {
		for _, spec := range dsNativeFormats {
			if spec.fmt.String() != preferred {
				ordered = append(ordered, spec)
			}
		}
	}
	for _, spec := range ordered {
		mt := dsMediaType{Major: guidMediaVideo, Subtype: spec.subtype}
		hr := comCall(sampleGrabber, 4, uintptr(unsafe.Pointer(&mt))) // ISampleGrabber.SetMediaType
		if hresult(hr) == nil {
			// IFilterGraph::ConnectDirect, index 7; the source pin chooses the frame size.
			hr = comCall(graph, 7, sourceOut, grabIn, 0)
		}
		if hresult(hr) == nil {
			negotiated = spec.fmt
			connected = true
			break
		}
		attempts = append(attempts, fmt.Sprintf("%s=0x%08X", spec.fmt, uint32(hr)))
	}
	if !connected {
		return 0, fmt.Errorf("native connection failed (%s); source offers: %s", strings.Join(attempts, ","), dshowPinMediaTypes(sourceOut))
	}
	grabOut, err := dshowChoosePin(grabber, 1)
	if err != nil {
		return 0, fmt.Errorf("grabber output pin: %w", err)
	}
	defer comRelease(grabOut)
	sinkIn, err := dshowChoosePin(sink, 0)
	if err != nil {
		return 0, fmt.Errorf("renderer input pin: %w", err)
	}
	defer comRelease(sinkIn)
	if err = hresult(comCall(graph, 7, grabOut, sinkIn, 0)); err != nil {
		return 0, fmt.Errorf("grabber -> renderer: %w", err)
	}
	for _, check := range []struct {
		pin  uintptr
		name string
	}{{sourceOut, "source OUT"}, {grabIn, "grabber IN"}, {grabOut, "grabber OUT"}, {sinkIn, "renderer IN"}} {
		if err = dshowVerifyPinConnected(check.pin, check.name); err != nil {
			return 0, err
		}
	}
	return negotiated, nil
}

// Report advertised GUIDs when no direct connection succeeds. AM_MEDIA_TYPE*
// values from IEnumMediaTypes.Next are COM task allocator-owned.
func dshowPinMediaTypes(pin uintptr) string {
	var enumerator uintptr
	if hresult(comCall(pin, 12, uintptr(unsafe.Pointer(&enumerator)))) != nil || enumerator == 0 {
		return "unavailable"
	}
	defer comRelease(enumerator)
	names := make([]string, 0, 12)
	for i := 0; i < 20; i++ {
		var mtp uintptr
		var got uint32
		hr := comCall(enumerator, 3, 1, uintptr(unsafe.Pointer(&mtp)), uintptr(unsafe.Pointer(&got)))
		if hr != 0 || got != 1 || mtp == 0 {
			break
		}
		mt := (*dsMediaType)(unsafe.Pointer(mtp))
		label := fmt.Sprintf("%08X", mt.Subtype.A)
		for _, f := range dsNativeFormats {
			if f.subtype == mt.Subtype {
				label = f.fmt.String()
				break
			}
		}
		names = append(names, label)
		if mt.Format != 0 {
			procCoTaskMemFree.Call(mt.Format)
		}
		if mt.Unknown != 0 {
			comRelease(mt.Unknown)
		}
		procCoTaskMemFree.Call(mtp)
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ",")
}

func dshowVerifyPinConnected(pin uintptr, label string) error {
	var peer uintptr
	hr := comCall(pin, 6, uintptr(unsafe.Pointer(&peer)))
	defer comRelease(peer)
	if hresult(hr) != nil || peer == 0 {
		return fmt.Errorf("%s disconnected (HRESULT 0x%08X)", label, uint32(hr))
	}
	return nil
}

type dsFilterInfo struct {
	Name  [128]uint16
	Graph uintptr
}

func dshowFilterName(filter uintptr) string {
	var info dsFilterInfo
	if hresult(comCall(filter, 12, uintptr(unsafe.Pointer(&info)))) != nil {
		return "<unknown filter>"
	}
	comRelease(info.Graph) // IBaseFilter::QueryFilterInfo AddRefs graph pointer.
	name := syscall.UTF16ToString(info.Name[:])
	if name == "" {
		return "<unnamed filter>"
	}
	return name
}

// Collect one-line graph topology, including automatically inserted filters.
// This is intended for DEBUG logs, not for every frame.
func dshowGraphDetails(graph uintptr) string {
	if graph == 0 {
		return "no graph"
	}
	var eFilters uintptr
	if err := hresult(comCall(graph, 5, uintptr(unsafe.Pointer(&eFilters)))); err != nil || eFilters == 0 {
		return fmt.Sprintf("EnumFilters failed: %v", err)
	}
	defer comRelease(eFilters)
	var filters []string
	for i := 0; i < 24; i++ {
		var filter uintptr
		var got uint32
		if comCall(eFilters, 3, 1, uintptr(unsafe.Pointer(&filter)), uintptr(unsafe.Pointer(&got))) != 0 || got != 1 || filter == 0 {
			break
		}
		filters = append(filters, dshowFilterName(filter)+dshowPinDetail(filter))
		comRelease(filter)
	}
	return strings.Join(filters, " | ")
}

func dshowPinDetail(filter uintptr) string {
	var ePins uintptr
	if hresult(comCall(filter, 10, uintptr(unsafe.Pointer(&ePins)))) != nil || ePins == 0 {
		return "[?]"
	}
	defer comRelease(ePins)
	var pins []string
	for i := 0; i < 12; i++ {
		var pin uintptr
		var got uint32
		if comCall(ePins, 3, 1, uintptr(unsafe.Pointer(&pin)), uintptr(unsafe.Pointer(&got))) != 0 || got != 1 || pin == 0 {
			break
		}
		var dir int32 = -1
		_ = comCall(pin, 9, uintptr(unsafe.Pointer(&dir)))
		d := "?"
		if dir == 0 {
			d = "I"
		} else if dir == 1 {
			d = "O"
		}
		var peer uintptr
		connected := hresult(comCall(pin, 6, uintptr(unsafe.Pointer(&peer)))) == nil && peer != 0
		peerName := "-"
		if connected {
			peerName = dshowPeerFilterName(peer)
		}
		comRelease(peer)
		id := fmt.Sprintf("pin%d", i)
		pins = append(pins, fmt.Sprintf("%s:%s->%s", d, id, peerName))
		comRelease(pin)
	}
	return "[" + strings.Join(pins, ",") + "]"
}

// IPin::QueryPinInfo returns PIN_INFO, including an AddRef'd owner filter.
type dsPinInfo struct {
	Filter    uintptr
	Direction int32
	Name      [128]uint16
}

func dshowPeerFilterName(peer uintptr) string {
	var info dsPinInfo
	if hresult(comCall(peer, 8, uintptr(unsafe.Pointer(&info)))) != nil {
		return "<unknown>"
	}
	defer comRelease(info.Filter)
	if info.Filter == 0 {
		return "<no filter>"
	}
	name := dshowFilterName(info.Filter)
	if len(name) > 32 {
		name = name[:32]
	}
	return name
}
