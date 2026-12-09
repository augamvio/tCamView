//go:build windows

package main

// DirectShow-only camera backend. Both physical USB and virtual cameras
// are enumerated and opened through DirectShow (no Media Foundation calls).
// Pure Go COM/Win32 interop, with no CGO or third-party dependencies.
//
// The deprecated DirectShow Sample Grabber is an optional Windows component.
// If it is not installed, selecting a DShow-only device gives an explanatory
// error rather than silently showing a black camera.

import (
	"errors"
	"fmt"
	"log"
	"math"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	clsidSystemDeviceEnum         = guid{0x62be5d10, 0x60eb, 0x11d0, [8]byte{0xbd, 0x3b, 0x00, 0xa0, 0xc9, 0x11, 0xce, 0x86}}
	iidICreateDevEnum             = guid{0x29840822, 0x5b84, 0x11d0, [8]byte{0xbd, 0x3b, 0x00, 0xa0, 0xc9, 0x11, 0xce, 0x86}}
	clsidVideoInputDeviceCategory = guid{0x860bb310, 0x5d01, 0x11d0, [8]byte{0xbd, 0x3b, 0x00, 0xa0, 0xc9, 0x11, 0xce, 0x86}}
	iidIBaseFilter                = guid{0x56a86895, 0x0ad4, 0x11ce, [8]byte{0xb0, 0x3a, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	iidIPropertyBag               = guid{0x55272a00, 0x42cb, 0x11ce, [8]byte{0x81, 0x35, 0x00, 0xaa, 0x00, 0x4b, 0xb8, 0x51}}
	clsidFilterGraph              = guid{0xe436ebb3, 0x524f, 0x11ce, [8]byte{0x9f, 0x53, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	iidIGraphBuilder              = guid{0x56a868a9, 0x0ad4, 0x11ce, [8]byte{0xb0, 0x3a, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	iidIMediaControl              = guid{0x56a868b1, 0x0ad4, 0x11ce, [8]byte{0xb0, 0x3a, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	iidIMediaFilter               = guid{0x56a86899, 0x0ad4, 0x11ce, [8]byte{0xb0, 0x3a, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	clsidCaptureGraphBuilder2     = guid{0xbf87b6e1, 0x8c27, 0x11d0, [8]byte{0xb3, 0xf0, 0x00, 0xaa, 0x00, 0x37, 0x61, 0xc5}}
	iidICaptureGraphBuilder2      = guid{0x93e5a4e0, 0x2d50, 0x11d2, [8]byte{0xab, 0xfa, 0x00, 0xa0, 0xc9, 0xc6, 0xe3, 0x8d}}
	clsidSampleGrabber            = guid{0xc1f400a0, 0x3f08, 0x11d3, [8]byte{0x9f, 0x0b, 0x00, 0x60, 0x08, 0x03, 0x9e, 0x37}}
	iidISampleGrabber             = guid{0x6b652fff, 0x11fe, 0x4fce, [8]byte{0x92, 0xad, 0x02, 0x66, 0xb5, 0xd7, 0xc7, 0x8f}}
	clsidNullRenderer             = guid{0xc1f400a4, 0x3f08, 0x11d3, [8]byte{0x9f, 0x0b, 0x00, 0x60, 0x08, 0x03, 0x9e, 0x37}}
	guidVideoInfo                 = guid{0x05589f80, 0xc356, 0x11ce, [8]byte{0xbf, 0x01, 0x00, 0xaa, 0x00, 0x55, 0x59, 0x5a}}
	// DirectShow MEDIASUBTYPE_RGB32 is NOT Media Foundation's MFVideoFormat_RGB32.
	// See Microsoft's Video Subtype GUIDs / Media Type Identifiers documentation.
	guidDSRGB24 = guid{0xe436eb7d, 0x524f, 0x11ce, [8]byte{0x9f, 0x53, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	guidDSRGB32 = guid{0xe436eb7e, 0x524f, 0x11ce, [8]byte{0x9f, 0x53, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	// Native output formats of OBS Studio's DirectShow VCamFilter.
	// FOURCC subtype GUIDs use 0000-0010-8000-00AA00389B71.
	guidDSNV12     = guid{0x3231564e, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	guidDSI420     = guid{0x30323449, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	guidDSMJPG     = guid{0x47504a4d, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	guidDSYUY2     = guid{0x32595559, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	guidVideoInfo2 = guid{0xf72a76a0, 0xeb0a, 0x11d0, [8]byte{0xac, 0xe4, 0x00, 0x00, 0xc0, 0xcc, 0x16, 0xba}}

	guidCapturePin       = guid{0xfb6c4281, 0x0353, 0x11d1, [8]byte{0x90, 0x5f, 0x00, 0x00, 0xc0, 0xcc, 0x16, 0xba}}
	guidPreviewPin       = guid{0xfb6c4282, 0x0353, 0x11d1, [8]byte{0x90, 0x5f, 0x00, 0x00, 0xc0, 0xcc, 0x16, 0xba}}
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procVariantClear     = newSystemDLL("oleaut32.dll").NewProc("VariantClear")
)

const (
	dsInProcServer = 1
	variantBSTR    = 8
)

type dshowMoniker struct {
	name string
	id   string
	ptr  uintptr
}

// COM objects are created and released on the cameraWorker's locked OS thread.
func dshowCreate(clsid, iid *guid) (uintptr, error) {
	var out uintptr
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, dsInProcServer, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if uint32(hr) != 0 {
		return 0, fmt.Errorf("CoCreateInstance HRESULT 0x%08X", uint32(hr))
	}
	if out == 0 {
		return 0, fmt.Errorf("COM returned S_OK with null interface")
	}
	return out, nil
}
func dshowQI(p uintptr, iid *guid) (uintptr, error) {
	var out uintptr
	if hr := comCall(p, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); hr != 0 {
		return 0, fmt.Errorf("QueryInterface HRESULT 0x%08X", uint32(hr))
	}
	if out == 0 {
		return 0, fmt.Errorf("COM returned S_OK with null interface")
	}
	return out, nil
}
func enumerateDShow() ([]dshowMoniker, error) {
	devEnum, err := dshowCreate(&clsidSystemDeviceEnum, &iidICreateDevEnum)
	if err != nil {
		return nil, fmt.Errorf("DirectShow system device enumerator: %w", err)
	}
	defer comRelease(devEnum)
	var enum uintptr
	// S_FALSE (0x1) means the category has no devices, not an error.
	hr := comCall(devEnum, 3, uintptr(unsafe.Pointer(&clsidVideoInputDeviceCategory)), uintptr(unsafe.Pointer(&enum)), 0)
	if hr == 1 {
		return nil, nil
	}
	if e := hresult(hr); e != nil {
		return nil, e
	}
	if enum == 0 {
		return nil, fmt.Errorf("CreateClassEnumerator returned null interface")
	}
	defer comRelease(enum)
	var results []dshowMoniker
	for i := 0; i < 128; i++ {
		var moniker uintptr
		var fetched uint32
		hr = comCall(enum, 3, 1, uintptr(unsafe.Pointer(&moniker)), uintptr(unsafe.Pointer(&fetched)))
		if hr != 0 || fetched != 1 || moniker == 0 {
			break
		}
		name := dshowProperty(moniker, "FriendlyName")
		if name == "" {
			name = "DirectShow video device"
		}
		id := dshowProperty(moniker, "DevicePath")
		if id == "" {
			id = dshowMonikerDisplayName(moniker)
		}
		results = append(results, dshowMoniker{name: name, id: id, ptr: moniker})
	}
	return results, nil // caller releases each moniker after use
}
func releaseDShow(devices []dshowMoniker) {
	for _, d := range devices {
		comRelease(d.ptr)
	}
}
func dshowProperty(moniker uintptr, property string) string {
	var bag uintptr
	if e := hresult(comCall(moniker, 9, 0, 0, uintptr(unsafe.Pointer(&iidIPropertyBag)), uintptr(unsafe.Pointer(&bag)))); e != nil {
		return ""
	}
	defer comRelease(bag)
	var value [24]byte // VARIANT (x64), VT_BSTR at +0, BSTR pointer at +8
	key := strPtr(property)
	hr := comCall(bag, 3, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&value[0])), 0)
	runtime.KeepAlive(key)
	if e := hresult(hr); e != nil {
		return ""
	}
	defer procVariantClear.Call(uintptr(unsafe.Pointer(&value[0])))
	if *(*uint16)(unsafe.Pointer(&value[0])) != variantBSTR {
		return ""
	}
	p := *(*uintptr)(unsafe.Pointer(&value[8]))
	if p == 0 {
		return ""
	}
	// BSTR length (bytes) is stored four bytes before the character buffer.
	n := int(*(*uint32)(unsafe.Pointer(p - 4)) / 2)
	if n > 1024 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), n))
}

// DevicePath is the DirectShow per-device identifier. When a virtual filter
// has no DevicePath, its moniker display name is a deterministic fallback.
func dshowMonikerDisplayName(moniker uintptr) string {
	var ptr uintptr
	if e := hresult(comCall(moniker, 20, 0, 0, uintptr(unsafe.Pointer(&ptr)))); e != nil || ptr == 0 {
		return ""
	}
	defer procCoTaskMemFree.Call(ptr)
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), 4096)
	n := 0
	for n < len(u16) && u16[n] != 0 {
		n++
	}
	if n == len(u16) {
		return ""
	}
	return syscall.UTF16ToString(u16[:n])
}

// Enumerate physical and virtual cameras exclusively through DirectShow.
func listAllCameras() ([]cameraSource, error) {
	devices, err := enumerateDShow()
	if err != nil {
		return nil, fmt.Errorf("DirectShow enumeration: %w", err)
	}
	defer releaseDShow(devices)
	all := make([]cameraSource, 0, len(devices))
	for i, d := range devices {
		if d.id == "" {
			return nil, fmt.Errorf("DirectShow device %q lacks stable identity", d.name)
		}
		all = append(all, cameraSource{name: d.name, id: d.id, directShow: true, dshowIndex: i})
	}
	if debugEnabled {
		log.Printf("DS-ONLY: enumerated %d cameras without MF enumeration", len(all))
	}
	return all, nil
}

type dsPixelFormat uint8

const (
	dsNV12 dsPixelFormat = iota
	dsYUY2
	dsI420
	dsRGB24
	dsRGB32
)

func (f dsPixelFormat) String() string {
	switch f {
	case dsNV12:
		return "NV12"
	case dsYUY2:
		return "YUY2"
	case dsI420:
		return "I420"
	case dsRGB24:
		return "RGB24"
	case dsRGB32:
		return "RGB32"
	default:
		return "Unknown"
	}
}

type dsFormatSpec struct {
	fmt     dsPixelFormat
	subtype guid
}

var dsNativeFormats = [...]dsFormatSpec{
	{dsNV12, guidDSNV12}, {dsYUY2, guidDSYUY2}, {dsI420, guidDSI420},
	{dsRGB24, guidDSRGB24}, {dsRGB32, guidDSRGB32},
}

// AM_MEDIA_TYPE is 88 bytes on Windows/amd64. The Go struct uses natural
// alignment and offsets compatible with the native DirectShow definition.
type dsMediaType struct {
	Major, Subtype                 guid
	FixedSize, TemporalCompression int32
	SampleSize                     uint32
	FormatType                     guid
	Unknown                        uintptr
	FormatLength                   uint32
	Format                         uintptr
}

type dsCapture struct {
	remote                                                        *captureProcess
	remoteFailure                                                 error
	graph, builder, source, grabberFilter, grabber, sink, control uintptr
	width, height                                                 int
	fps                                                           float64
	format                                                        dsPixelFormat
	rawFrameBytes                                                 int
	started, lastDiagnostic, lastFrameAt                          time.Time
	firstFrame, noReferenceClock                                  bool
	lastProbeHR                                                   uintptr
	lastProbeSize                                                 int32
	callback                                                      *dsSampleCallback
	lastSeen                                                      uint64
	emptyCount                                                    int
	rgbPixels                                                     []byte
	topDown                                                       bool
	formats                                                       []videoFormat
	selectedFormat                                                int
	sourceMode                                                    resolutionPreference // verified connected source media type
	profileSaved                                                  bool
	formatsRefreshAttempts                                        int
	nextFormatsRefresh                                            time.Time
	health                                                        modeHealth
	journalDir                                                    string
	journalDevice                                                 cameraSource
	restoredProfile                                               bool
	wireSubtype                                                   string // actual selected USB source format, not decoded grabber format
	nextRead                                                      time.Time
	pixelBuf                                                      []byte
}

func (ds *dsCapture) close() {
	if ds == nil {
		return
	}
	finish := beginCameraOperation("Releasing camera...")
	defer finish()
	if ds.remote != nil {
		ds.remote.close()
		*ds = dsCapture{}
		return
	}
	if ds.control != 0 {
		// DirectShow can finish Stop asynchronously. Before releasing the graph
		// and opening the OBS virtual camera again, allow its filter thread to
		// settle. This runs on the dedicated camera worker, not the GUI thread.
		stopHR := comCall(ds.control, 9) // IMediaControl.Stop
		var state int32 = -1
		stateHR := comCall(ds.control, 10, 1000, uintptr(unsafe.Pointer(&state))) // GetState(1s)
		if debugEnabled {
			log.Printf("DS close: Stop=0x%08X GetState=0x%08X state=%d", uint32(stopHR), uint32(stateHR), state)
		}
	}
	if ds.grabber != 0 && ds.callback != nil {
		// Unhook the callback before releasing filters and Go-owned state.
		comCall(ds.grabber, 9, 0, 1)
	}
	comRelease(ds.control)
	comRelease(ds.grabber)
	comRelease(ds.grabberFilter)
	comRelease(ds.sink)
	comRelease(ds.source)
	comRelease(ds.builder)
	comRelease(ds.graph)
	if ds.callback != nil {
		ds.callback.refCount.Add(-1)
	}
	runtime.KeepAlive(ds.callback)
	*ds = dsCapture{}
}

// resolveDShowMoniker uses the persisted identifier when possible, retaining
// the original index only when it still refers to the same friendly name.
// A stale ordinal must never silently open a different device.
func resolveDShowMoniker(devices []dshowMoniker, oldIndex int, expected cameraPreference) int {
	if expected.ID != "" {
		for i := range devices {
			if sameDeviceID(devices[i].id, expected.ID) {
				return i
			}
		}
		return -1 // exact identity disappeared; never bind a same-name camera
	}
	if oldIndex >= 0 && oldIndex < len(devices) &&
		strings.EqualFold(devices[oldIndex].name, expected.Name) {
		return oldIndex
	}
	if expected.Name != "" {
		for i := range devices {
			if strings.EqualFold(devices[i].name, expected.Name) {
				return i
			}
		}
	}
	return -1
}

func openDShowCamera(index int, expected cameraPreference, requested int, saved resolutionPreference, uncompressedFallback bool, history []resolutionPreference) (ds *dsCapture, err error) {
	devices, e := enumerateDShow()
	if e != nil {
		return nil, e
	}
	defer releaseDShow(devices)
	// Enumeration can change between initial search and opening a source,
	// especially when several camera applications start together. Resolve
	// the moniker by stable DevicePath / display name instead of trusting
	// the earlier enumerator ordinal.
	index = resolveDShowMoniker(devices, index, expected)
	if index < 0 {
		return nil, fmt.Errorf("DirectShow device %q no longer exists; rescan", expected.Name)
	}
	ds = &dsCapture{}
	cleanup := ds
	defer func() {
		if err != nil {
			cleanup.close()
		}
	}()
	if ds.graph, err = dshowCreate(&clsidFilterGraph, &iidIGraphBuilder); err != nil {
		return nil, fmt.Errorf("FilterGraph: %w", err)
	}
	if ds.builder, err = dshowCreate(&clsidCaptureGraphBuilder2, &iidICaptureGraphBuilder2); err != nil {
		return nil, fmt.Errorf("CaptureGraphBuilder: %w", err)
	}
	if err = hresult(comCall(ds.builder, 3, ds.graph)); err != nil {
		return nil, fmt.Errorf("SetFiltergraph: %w", err)
	}
	bindStart := time.Now()
	if debugEnabled {
		log.Printf("DS BindToObject BEGIN: device=%q", devices[index].name)
	}
	bindHR := comCall(devices[index].ptr, 8, 0, 0, uintptr(unsafe.Pointer(&iidIBaseFilter)), uintptr(unsafe.Pointer(&ds.source)))
	if debugEnabled {
		log.Printf("DS BindToObject END: device=%q elapsed=%s HRESULT=0x%08X", devices[index].name, time.Since(bindStart).Round(time.Millisecond), uint32(bindHR))
	}
	if err = hresult(bindHR); err != nil {
		return nil, fmt.Errorf("BindToObject: %w", err)
	}
	if ds.source == 0 {
		return nil, fmt.Errorf("BindToObject returned null source (HRESULT 0x%08X)", uint32(bindHR))
	}
	srcName := strPtr("DirectShow camera")
	err = hresult(comCall(ds.graph, 3, ds.source, uintptr(unsafe.Pointer(srcName))))
	runtime.KeepAlive(srcName)
	if err != nil {
		return nil, fmt.Errorf("AddFilter camera: %w", err)
	}
	// Select a native USB wire format BEFORE connecting the capture graph.
	// For compressed MJPEG the graph must insert the Microsoft MJPEG decoder.
	sourceModes, selectedMode, fmtErr := dshowConfigureSource(ds.source, devices[index].name, devices[index].id, requested, saved, uncompressedFallback, history)
	ds.formats = sourceModes
	ds.selectedFormat = selectedMode.Index
	ds.wireSubtype = selectedMode.Subtype
	strictMode := requested >= 0 || saved.Subtype != ""
	if fmtErr != nil && strictMode {
		return nil, fmt.Errorf("requested native mode %d: %w", requested, fmtErr)
	}
	if fmtErr != nil && debugEnabled {
		log.Printf("DS capability probe: %v; using driver default", fmtErr)
	}
	if ds.grabberFilter, err = dshowCreate(&clsidSampleGrabber, &iidIBaseFilter); err != nil {
		return nil, fmt.Errorf("DirectShow Sample Grabber is unavailable (qedit.dll): %w", err)
	}
	if ds.grabber, err = dshowQI(ds.grabberFilter, &iidISampleGrabber); err != nil {
		return nil, fmt.Errorf("ISampleGrabber: %w", err)
	}
	// Media type is negotiated when connecting pins. OBS VCamFilter normally
	// exposes NV12/I420/YUY2, not RGB24/RGB32. Forcing RGB makes Connect fail.

	// Explicitly disable one-shot mode. Buffered capture must remain running.
	if err = hresult(comCall(ds.grabber, 3, 0)); err != nil {
		return nil, fmt.Errorf("SetOneShot(FALSE): %w", err)
	}
	// Live capture uses callback mode. Polling GetCurrentBuffer is not a
	// reliable frame delivery method for all virtual camera filters.
	if err = hresult(comCall(ds.grabber, 6, 0)); err != nil {
		return nil, fmt.Errorf("SetBufferSamples(FALSE): %w", err)
	}
	grabName := strPtr("Frame grabber")
	err = hresult(comCall(ds.graph, 3, ds.grabberFilter, uintptr(unsafe.Pointer(grabName))))
	runtime.KeepAlive(grabName)
	if err != nil {
		return nil, fmt.Errorf("AddFilter grabber: %w", err)
	}
	// v2.8: explicitly connect a native OBS YUV format through Sample Grabber
	// into Null Renderer. Do not impose RGB24/RGB32 on VCamFilter.
	if ds.sink, err = dshowCreate(&clsidNullRenderer, &iidIBaseFilter); err != nil {
		return nil, fmt.Errorf("create Null Renderer: %w", err)
	}
	sinkName := strPtr("Frame sink (Null Renderer)")
	err = hresult(comCall(ds.graph, 3, ds.sink, uintptr(unsafe.Pointer(sinkName))))
	runtime.KeepAlive(sinkName)
	if err != nil {
		return nil, fmt.Errorf("AddFilter Null Renderer: %w", err)
	}
	var negotiated dsPixelFormat
	var wireErr error
	if ds.wireSubtype == "MJPG" {
		negotiated, wireErr = dshowWireDecodedMJPEGGraph(ds.graph, ds.source, ds.grabberFilter, ds.sink, ds.grabber)
	} else {
		negotiated, wireErr = dshowWireCaptureGraph(ds.graph, ds.source, ds.grabberFilter, ds.sink, ds.grabber, ds.wireSubtype, strictMode)
	}
	if wireErr != nil {
		return nil, fmt.Errorf("DirectShow graph wiring failed (USB=%s): %w; graph=%s", ds.wireSubtype, wireErr, dshowGraphDetails(ds.graph))
	}
	ds.format = negotiated
	if actual, probeErr := dshowConnectedSourceMode(ds.source); probeErr == nil {
		if strictMode && (actual.Subtype != selectedMode.Subtype || actual.Width != selectedMode.Width || actual.Height != selectedMode.Height || !dsRateMatches(actual.FPS, selectedMode.FPS)) {
			return nil, fmt.Errorf("requested mode %s %dx%d %.3ffps but connected source is %s %dx%d %.3ffps", selectedMode.Subtype, selectedMode.Width, selectedMode.Height, selectedMode.FPS, actual.Subtype, actual.Width, actual.Height, actual.FPS)
		}
		ds.wireSubtype = actual.Subtype
		ds.sourceMode = resolutionPreference{Width: actual.Width, Height: actual.Height, FPS: actual.FPS, Subtype: actual.Subtype}
		// Keep the requested ID only when the connected source agrees.
		if actual.Subtype != selectedMode.Subtype || actual.Width != selectedMode.Width || actual.Height != selectedMode.Height || !dsRateMatches(actual.FPS, selectedMode.FPS) {
			ds.selectedFormat = -1
			for _, mode := range sourceModes {
				if mode.Width == actual.Width && mode.Height == actual.Height && mode.Subtype == actual.Subtype && dsRateMatches(mode.FPS, actual.FPS) {
					ds.selectedFormat = mode.NativeIndex
					break
				}
			}
		}
		if debugEnabled {
			log.Printf("DS SOURCE VERIFIED: %s %dx%d %.3ffps selection=%d", actual.Subtype, actual.Width, actual.Height, actual.FPS, ds.selectedFormat)
		}
	} else if strictMode {
		return nil, fmt.Errorf("cannot verify requested source mode: %w", probeErr)
	}

	mt := dsMediaType{}

	if err = hresult(comCall(ds.grabber, 5, uintptr(unsafe.Pointer(&mt)))); err != nil {
		return nil, fmt.Errorf("GetConnectedMediaType: %w", err)
	}
	defer func() {
		if mt.Format != 0 {
			procCoTaskMemFree.Call(mt.Format)
		}
		if mt.Unknown != 0 {
			comRelease(mt.Unknown)
		}
	}()
	if mt.Subtype != guidDSNV12 && mt.Subtype != guidDSYUY2 && mt.Subtype != guidDSI420 && mt.Subtype != guidDSRGB24 && mt.Subtype != guidDSRGB32 {
		return nil, fmt.Errorf("unsupported negotiated DirectShow subtype: %+v", mt.Subtype)
	}
	if mt.Subtype == guidDSNV12 {
		ds.format = dsNV12
	} else if mt.Subtype == guidDSYUY2 {
		ds.format = dsYUY2
	} else if mt.Subtype == guidDSI420 {
		ds.format = dsI420
	} else if mt.Subtype == guidDSRGB24 {
		ds.format = dsRGB24
	} else {
		ds.format = dsRGB32
	}
	// Both VIDEOINFOHEADER (48-byte prefix) and VIDEOINFOHEADER2 (72-byte
	// prefix) are allowed. In either case BITMAPINFOHEADER follows the prefix.
	bmiOffset := 48
	if mt.FormatType == guidVideoInfo2 {
		bmiOffset = 72
	} else if mt.FormatType != guidVideoInfo {
		return nil, fmt.Errorf("unsupported DirectShow format GUID: %+v", mt.FormatType)
	}
	if mt.Format == 0 || mt.FormatLength < uint32(bmiOffset+40) || mt.FormatLength > 8192 {
		return nil, fmt.Errorf("invalid DirectShow media format length or missing BITMAPINFOHEADER (cbFormat=%d)", mt.FormatLength)
	}
	header := unsafe.Slice((*byte)(unsafe.Pointer(mt.Format)), int(mt.FormatLength))
	w := int(int32(binaryLE32(header[bmiOffset+4 : bmiOffset+8])))
	hSigned := int32(binaryLE32(header[bmiOffset+8 : bmiOffset+12]))
	h := int(hSigned)
	if h < 0 {
		h = -h
	}
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return nil, fmt.Errorf("invalid DirectShow dimensions %dx%d", w, h)
	}
	if (ds.format == dsNV12 || ds.format == dsI420 || ds.format == dsYUY2) && (w%2 != 0 || h%2 != 0) {
		return nil, fmt.Errorf("%s requires even width and height; got %dx%d", ds.format, w, h)
	}
	ds.width, ds.height = w, h
	if len(header) >= 48 {
		avgTimePerFrame := uint64(binaryLE32(header[40:44])) | uint64(binaryLE32(header[44:48]))<<32
		if avgTimePerFrame > 0 {
			ds.fps = 10000000.0 / float64(avgTimePerFrame)
		}
	}
	if strictMode && (w != selectedMode.Width || h != selectedMode.Height || (ds.fps > 0 && selectedMode.FPS > 0 && math.Abs(ds.fps-selectedMode.FPS) > 0.5)) {
		return nil, fmt.Errorf("requested %s %dx%d %.2ffps but negotiated %dx%d %.2ffps", selectedMode.Subtype, selectedMode.Width, selectedMode.Height, selectedMode.FPS, w, h, ds.fps)
	}
	// YUV DirectShow images use top-to-bottom scanlines even for positive biHeight.
	ds.topDown = ds.format != dsRGB24 && ds.format != dsRGB32 || hSigned < 0
	switch ds.format {
	case dsNV12, dsI420:
		ds.rawFrameBytes = w * h * 3 / 2
	case dsYUY2:
		ds.rawFrameBytes = ((w*2 + 3) / 4) * 4 * h
	case dsRGB24:
		ds.rawFrameBytes = ((w*3 + 3) / 4) * 4 * h
	default:
		ds.rawFrameBytes = w * h * 4
	}

	if ds.control, err = dshowQI(ds.graph, &iidIMediaControl); err != nil {
		return nil, fmt.Errorf("IMediaControl: %w", err)
	}
	// OBS DirectShow VCamFilter can deliver its first sample and then freeze
	// when the graph uses its default reference clock. The observed v2.8
	// topology was VCamFilter -> SampleGrabber -> NullRenderer, with exactly
	// one BufferCB event. IMediaFilter::SetSyncSource(NULL) on the FILTER
	// GRAPH (before Run) is a narrowly scoped workaround reported for this
	// exact combination. MF camera devices do not use this code path.
	if strings.Contains(strings.ToLower(devices[index].name), "obs virtual camera") {
		if err = dshowDisableGraphReferenceClock(ds.graph); err != nil {
			return nil, fmt.Errorf("disable OBS DirectShow graph reference clock: %w", err)
		}
		ds.noReferenceClock = true
	}
	ds.pixelBuf = make([]byte, 0, ds.rawFrameBytes)
	ds.callback = newDShowCallback(ds.rawFrameBytes * 2)
	if err = hresult(comCall(ds.grabber, 9, uintptr(unsafe.Pointer(ds.callback)), 1)); err != nil {
		return nil, fmt.Errorf("SampleGrabber SetCallback(BufferCB): %w", err)
	}
	if ds.format != dsRGB32 {
		ds.rgbPixels = make([]byte, w*h*4)
	}
	if err = hresult(comCall(ds.control, 7)); err != nil {
		return nil, fmt.Errorf("DirectShow Run: %w; device=%q requestedCap=%d selection=%d source=%s negotiated=%dx%d %.2ffps output=%s; graph=%s", err, devices[index].name, dsNativeCap(selectedMode.Index), selectedMode.Index, ds.wireSubtype, ds.width, ds.height, ds.fps, ds.format.String(), dshowGraphDetails(ds.graph))
	}
	if debugEnabled {
		log.Printf("DS ACTIVE: device=%q USB=%s decoded=%s %dx%d %.2ffps selectedCap=%d selection=%d", devices[index].name, ds.wireSubtype, ds.format.String(), ds.width, ds.height, ds.fps, dsNativeCap(ds.selectedFormat), ds.selectedFormat)
	}
	ds.started = time.Now()
	ds.lastDiagnostic = ds.started
	return ds, nil
}

// Reopen an OBS DirectShow graph only when the device/filter is momentarily
// unavailable. In particular, after Ctrl+V -> Space the old VCamFilter can
// still be releasing while a new IBaseFilter is created. Each attempt builds
// a completely new graph; a failed attempt is cleaned up by openDShowCamera.
// No retry or extra delay is added to the normal frame-processing path.
func openDShowCameraWithRetry(index int, expected cameraPreference, requested int, saved resolutionPreference, history []resolutionPreference) (*dsCapture, error) {
	// Rebuild from scratch if MJPEG decoding/negotiation is unavailable.
	// The fallback keeps one physical camera reservation throughout.
	first, err := openDShowCamera(index, expected, requested, saved, false, history)
	if err == nil {
		return first, nil
	}
	if debugEnabled {
		log.Printf("DS MJPEG-first attempt failed: %v", err)
	}
	// A bandwidth failure MUST NOT trigger a higher-bandwidth raw fallback.
	if requested >= 0 || saved.Subtype != "" || isDShowBandwidthError(err) || isDShowServiceTimeout(err) {
		return nil, err
	}
	second, fallbackErr := openDShowCamera(index, expected, requested, saved, true, history)
	if fallbackErr == nil {
		return second, nil
	}
	return nil, fmt.Errorf("MJPEG-first: %v; raw fallback: %w", err, fallbackErr)
}

func binaryLE32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// expandDShowRGB24 converts DWORD-aligned BGR24 rows into top-down BGRA32.
// Row order is normalized so downstream GDI always uses a negative DIB height.
func expandDShowRGB24(dst, src []byte, width, height int, sourceTopDown bool) bool {
	stride := ((width*3 + 3) / 4) * 4
	if width < 1 || height < 1 || len(dst) < width*height*4 || len(src) < stride*height {
		return false
	}
	for y := 0; y < height; y++ {
		sy := y
		if !sourceTopDown {
			sy = height - 1 - y
		}
		in := src[sy*stride : sy*stride+width*3]
		out := dst[y*width*4 : (y+1)*width*4]
		for x := 0; x < width; x++ {
			i, j := x*3, x*4
			out[j], out[j+1], out[j+2], out[j+3] = in[i], in[i+1], in[i+2], 255
		}
	}
	return true
}

func (ds *dsCapture) reportEmptyFrame(hr uintptr, size int32) error {
	ds.emptyCount++
	ds.lastProbeHR, ds.lastProbeSize = hr, size
	now := time.Now()
	// An occasional empty read is normal at 30fps: callbacks are produced
	// asynchronously and UI polling is not synchronized with their arrival.
	// Diagnose only an actual, sustained lack of new captured frames.
	if !directShowFrameStalled(ds.started, ds.lastFrameAt, now, 3*time.Second) ||
		now.Sub(ds.lastDiagnostic) < 5*time.Second {
		return nil
	}
	ds.lastDiagnostic = now
	// A previously healthy stream can hang inside the diagnostic COM calls.
	// Re-arm the crash journal before entering them, then reverify if frames resume.
	if ds.profileSaved {
		ds.profileSaved = false
		ds.health = modeHealth{}
		if ds.journalDir != "" {
			if e := markCameraModePending(ds.journalDir, ds.journalDevice); e != nil && debugEnabled {
				log.Printf("PROFILE JOURNAL FAILED: %v", e)
			}
		}
	}
	finish := beginCameraOperation("Checking stalled camera...")
	defer finish()
	var graphState int32 = -1
	graphHR := comCall(ds.control, 10, 0, uintptr(unsafe.Pointer(&graphState))) // IMediaControl.GetState
	format := ds.format.String()
	callbacks, bad := uint64(0), uint64(0)
	if ds.callback != nil {
		ds.callback.mu.Lock()
		callbacks, bad = ds.callback.received, ds.callback.invalid
		ds.callback.mu.Unlock()
	}
	pinPath := fmt.Sprintf("source:%s, grabber:%s", dshowPinSummary(ds.source), dshowPinSummary(ds.grabberFilter))
	events := dshowGraphEventSummary(ds.graph)
	if strings.Contains(strings.ToUpper(events), "800718CF") {
		message := fmt.Sprintf("USB bandwidth allocation failed (0x800718CF): source=%s %dx%d %.2ffps cap=%d; events=%s; graph=%s", ds.wireSubtype, ds.width, ds.height, ds.fps, ds.selectedFormat, events, dshowGraphDetails(ds.graph))
		setStatus(message)
		return errors.New(message)
	}
	path := dshowGraphDetails(ds.graph)
	status := fmt.Sprintf("DirectShow %s: no BufferCB frames (callbacks=%d, bad=%d, expected=%d, noClock=%t, graphState=%d, stateHR=0x%08X; %s; events=%s; graph=%s)",
		format, callbacks, bad, ds.rawFrameBytes, ds.noReferenceClock, graphState, uint32(graphHR), pinPath, events, path)
	setStatus(status)
	if strings.Contains(strings.ToUpper(events), "C00D3704") {
		return fmt.Errorf("camera could not start streaming (0xC00D3704): %s", status)
	}
	if directShowFrameStalled(ds.started, ds.lastFrameAt, now, 6*time.Second) {
		return fmt.Errorf("Camera stream stalled: no new frames for at least 6 seconds; %s", status)
	}
	return nil
}

func (ds *dsCapture) readFrame() error {
	if ds != nil && ds.remote != nil {
		if ds.remoteFailure != nil {
			return ds.remoteFailure
		}
		return ds.readRemoteFrame()
	}
	if ds == nil || ds.callback == nil {
		return errors.New("DirectShow callback is not initialized")
	}
	if time.Now().Before(ds.nextRead) {
		time.Sleep(5 * time.Millisecond)
		return nil
	}
	ds.nextRead = time.Now().Add(33 * time.Millisecond)
	frame, count, bad, n := ds.callback.pop(&ds.lastSeen, &ds.pixelBuf)
	if len(frame) == 0 {
		return ds.reportEmptyFrame(0x80040227, 0)
	}
	ds.lastFrameAt = time.Now()
	if len(frame) < ds.rawFrameBytes {
		return fmt.Errorf("DirectShow BufferCB short frame %d/%d (callbacks=%d,invalid=%d,last=%d)", len(frame), ds.rawFrameBytes, count, bad, n)
	}
	switch ds.format {
	case dsNV12:
		if !convertNV12ToBGRA(ds.rgbPixels, frame, ds.width, ds.height) {
			return fmt.Errorf("DirectShow NV12 pixel conversion failed")
		}
		publishOwnedFrame(&ds.rgbPixels, ds.width, ds.height, true)
	case dsYUY2:
		if !convertYUY2ToBGRA(ds.rgbPixels, frame, ds.width, ds.height) {
			return fmt.Errorf("DirectShow YUY2 pixel conversion failed")
		}
		publishOwnedFrame(&ds.rgbPixels, ds.width, ds.height, true)
	case dsI420:
		if !convertI420ToBGRA(ds.rgbPixels, frame, ds.width, ds.height) {
			return fmt.Errorf("DirectShow I420 pixel conversion failed")
		}
		publishOwnedFrame(&ds.rgbPixels, ds.width, ds.height, true)
	case dsRGB24:
		if !expandDShowRGB24(ds.rgbPixels, frame, ds.width, ds.height, ds.topDown) {
			return fmt.Errorf("DirectShow RGB24 conversion failed")
		}
		publishOwnedFrame(&ds.rgbPixels, ds.width, ds.height, true)
	case dsRGB32:
		setFrame(frame[:ds.rawFrameBytes], ds.width, ds.height, ds.topDown)
	default:
		return fmt.Errorf("unsupported DirectShow format")
	}
	if !ds.firstFrame {
		setAwaitingCameraFrame(false)
		ds.firstFrame = true
		format := ds.format.String()
		setStatus(fmt.Sprintf("DirectShow %s: first BufferCB video frame (%dx%d, no reference clock=%t)", format, ds.width, ds.height, ds.noReferenceClock))
	}
	return nil
}
