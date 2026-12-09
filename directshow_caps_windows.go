//go:build windows

package main

// DirectShow USB wire-format selection. IAMStreamConfig belongs to the
// capture OUTPUT PIN, not to the filter or the output Sample Grabber.
// GetStreamCaps returns allocator-owned AM_MEDIA_TYPE*; all COM calls and
// releases remain on cameraWorker's locked OS thread.

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"sort"
	"sync"
	"time"
	"unsafe"
)

var dsNativeCapsLogged sync.Map // physical device ID -> one complete native capability dump per process

var iidIAMVideoControl = guid{0x6a2e0670, 0x28e4, 0x11d0, [8]byte{0xa1, 0x8c, 0x00, 0xa0, 0xc9, 0x11, 0x89, 0x56}}

// Windows x64 ABI passes the 8-byte SIZE structure by value as an integer.
// IAMVideoControl: IUnknown(3), GetCaps, SetMode, GetMode,
// GetCurrentActualFrameRate, GetMaxAvailableFrameRate, GetFrameRateList(8).
func dsFrameRateList(control, pin uintptr, base dsStreamMode) []int64 {
	if control == 0 {
		return nil
	}
	var count int32 = -1
	var ptr uintptr
	size := uint64(uint32(base.Width)) | uint64(uint32(base.Height))<<32
	hr := comCall(control, 8, pin, uintptr(base.Index), uintptr(size), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&ptr)))
	if ptr != 0 {
		defer procCoTaskMemFree.Call(ptr)
	}
	if debugEnabled {
		log.Printf("DS FPS LIST: cap=%d %s %dx%d HRESULT=0x%08X count=%d", base.Index, base.Subtype, base.Width, base.Height, uint32(hr), count)
	}
	if hr != 0 || ptr == 0 || count <= 0 || count > dsMaxListedRates {
		return nil
	}
	return append([]int64(nil), unsafe.Slice((*int64)(unsafe.Pointer(ptr)), int(count))...)
}

var iidIAMStreamConfig = guid{0xc6e13340, 0x30ac, 0x11d0, [8]byte{0xa1, 0x8c, 0x00, 0xa0, 0xc9, 0x11, 0x89, 0x56}}

func freeDShowMediaType(mt *dsMediaType) {
	if mt == nil {
		return
	}
	if mt.Format != 0 {
		procCoTaskMemFree.Call(mt.Format)
		mt.Format = 0
	}
	if mt.Unknown != 0 {
		comRelease(mt.Unknown)
		mt.Unknown = 0
	}
}
func releaseStreamCaps(mtPtr uintptr) {
	if mtPtr == 0 {
		return
	}
	freeDShowMediaType((*dsMediaType)(unsafe.Pointer(mtPtr)))
	procCoTaskMemFree.Call(mtPtr)
}
func dsSubtypeLabel(t guid) string {
	switch t {
	case guidDSMJPG:
		return "MJPG"
	case guidDSYUY2:
		return "YUY2"
	case guidDSNV12:
		return "NV12"
	case guidDSI420:
		return "I420"
	case guidDSRGB24:
		return "RGB24"
	case guidDSRGB32:
		return "RGB32"
	default:
		return ""
	}
}
func dsParseMode(index int, mt *dsMediaType) (dsStreamMode, bool) {
	if mt == nil || mt.Format == 0 {
		return dsStreamMode{}, false
	}
	label := dsSubtypeLabel(mt.Subtype)
	if label == "" {
		return dsStreamMode{}, false
	}
	off := 48
	if mt.FormatType == guidVideoInfo2 {
		off = 72
	} else if mt.FormatType != guidVideoInfo {
		return dsStreamMode{}, false
	}
	if mt.FormatLength < uint32(off+40) || mt.FormatLength > 8192 {
		return dsStreamMode{}, false
	}
	data := unsafe.Slice((*byte)(unsafe.Pointer(mt.Format)), int(mt.FormatLength))
	w := int(int32(binaryLE32(data[off+4 : off+8])))
	h := int(int32(binaryLE32(data[off+8 : off+12])))
	if h < 0 {
		h = -h
	}
	if w < 16 || h < 16 || w > 8192 || h > 8192 {
		return dsStreamMode{}, false
	}
	delta := uint64(binaryLE32(data[40:44])) | uint64(binaryLE32(data[44:48]))<<32
	fps := 0.0
	if delta > 0 && delta <= math.MaxInt64 {
		fps = 10000000 / float64(delta)
	}
	return dsStreamMode{Index: index, Width: w, Height: h, FPS: fps, Subtype: label, Interval: int64(delta)}, true
}

// dsGUIDText renders unknown driver subtypes so that a rejected capability is
// still visible in the diagnostic log.
func dsGUIDText(g guid) string {
	return fmt.Sprintf("%08X-%04X-%04X-%X-%X", g.A, g.B, g.C, g.D[:2], g.D[2:])
}

func keyForDSCaps(name, id string) string {
	if id != "" {
		return id
	}
	return name
}

// IAMStreamConfig::GetNumberOfCapabilities must return S_OK and write both
// out parameters. Sentinels distinguish unchanged memory from a written zero.
func dsProbeCapabilities(config uintptr, deviceName string) (int32, int32, error) {
	var count, size int32
	var hr uintptr
	for attempt := 1; attempt <= 3; attempt++ {
		count, size = -1, -1
		started := time.Now()
		hr = comCall(config, 5, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&size)))
		if debugEnabled {
			log.Printf("DS CAPS PROBE: device=%q attempt=%d HRESULT=0x%08X count=%d capBytes=%d elapsed=%s", deviceName, attempt, uint32(hr), count, size, time.Since(started).Round(time.Millisecond))
		}
		if hr == 0 && count > 0 && count <= 4096 && size > 0 && size <= 4096 {
			return count, size, nil
		}
		if attempt < 3 {
			time.Sleep(time.Duration(attempt) * 150 * time.Millisecond)
		}
	}
	return 0, 0, fmt.Errorf("GetNumberOfCapabilities HRESULT=0x%08X count=%d capBytes=%d after 3 attempts", uint32(hr), count, size)
}

// Log every advertised entry, including unknown subtypes. This is a source-pin
// capability list, not a measurement of USB traffic.
func dsEnumerateModes(source, pin, config uintptr, deviceName, deviceID string, history []resolutionPreference) ([]dsStreamMode, error) {
	count, capsSize, err := dsProbeCapabilities(config, deviceName)
	if err != nil {
		return nil, err
	}
	control, controlErr := dshowQI(source, &iidIAMVideoControl)
	if controlErr == nil {
		defer comRelease(control)
	} else if debugEnabled {
		log.Printf("DS FPS LIST unavailable: device=%q %v; native/verified only", deviceName, controlErr)
	}
	list := make([]dsStreamMode, 0, count)
	dump := false
	if debugEnabled {
		key := keyForDSCaps(deviceName, deviceID)
		_, alreadyLogged := dsNativeCapsLogged.LoadOrStore(key, struct{}{})
		dump = !alreadyLogged
		if dump {
			log.Printf("DS CAPS BEGIN: device=%q id=%q sourcePin=Capture advertised=%d capBytes=%d", deviceName, deviceID, count, capsSize)
		}
	}
	counts := make(map[string]int)
	nativeUsable := 0
	unsupported := 0
	failed := 0
	for i := int32(0); i < count; i++ {
		capBuf := make([]byte, int(capsSize))
		var mtPtr uintptr
		hr := comCall(config, 6, uintptr(i), uintptr(unsafe.Pointer(&mtPtr)), uintptr(unsafe.Pointer(&capBuf[0])))
		if hr == 0 && mtPtr != 0 {
			mt := (*dsMediaType)(unsafe.Pointer(mtPtr))
			label := dsSubtypeLabel(mt.Subtype)
			if label == "" {
				label = "UNKNOWN"
			}
			counts[label]++
			if mode, ok := dsParseMode(int(i), mt); ok {
				nativeUsable++
				minInterval, maxInterval, rangeOK := dsFrameRange(capBuf)
				rates := dsFrameRateList(control, pin, mode)
				expanded := dsEvidenceModes(mode, rates, minInterval, maxInterval, history)
				list = append(list, expanded...)
				if debugEnabled {
					log.Printf("DS FPS EVIDENCE: cap=%d returnedIntervals=%v nativePlusEvidence=%d", i, rates, len(expanded))
				}
				if dump {
					log.Printf("DS RATE RANGE: cap=%d minInterval=%d maxInterval=%d valid=%t", i, minInterval, maxInterval, rangeOK)
				}
				if dump {
					log.Printf("DS CAP: device=%q index=%d subtype=%s size=%dx%d fps=%.3f GUID=%s formatType=%s usable=true", deviceName, i, label, mode.Width, mode.Height, mode.FPS, dsGUIDText(mt.Subtype), dsGUIDText(mt.FormatType))
				}
			} else {
				unsupported++
				if dump {
					log.Printf("DS CAP: device=%q index=%d subtype=%s GUID=%s formatType=%s formatBytes=%d usable=false", deviceName, i, label, dsGUIDText(mt.Subtype), dsGUIDText(mt.FormatType), mt.FormatLength)
				}
			}
		} else {
			failed++
			if dump {
				log.Printf("DS CAP: device=%q index=%d GetStreamCaps HRESULT=0x%08X mediaTypeNull=%t", deviceName, i, uint32(hr), mtPtr == 0)
			}
		}
		releaseStreamCaps(mtPtr)
	}
	if dump {
		log.Printf("DS CAPS END: device=%q advertised=%d usable=%d menuCandidates=%d unparsed=%d failed=%d MJPG=%d NV12=%d YUY2=%d I420=%d RGB24=%d RGB32=%d UNKNOWN=%d", deviceName, count, nativeUsable, len(list), unsupported, failed, counts["MJPG"], counts["NV12"], counts["YUY2"], counts["I420"], counts["RGB24"], counts["RGB32"], counts["UNKNOWN"])
		if counts["NV12"] == 0 {
			log.Printf("DS NV12: device=%q not advertised by IAMStreamConfig on this capture source pin; no NV12 mode will be fabricated", deviceName)
		}
	}
	if len(list) == 0 {
		if dump {
			dsNativeCapsLogged.Delete(keyForDSCaps(deviceName, deviceID))
		}
		return nil, fmt.Errorf("no usable IAMStreamConfig formats (advertised=%d failed=%d unparsed=%d)", count, failed, unsupported)
	}
	return list, nil
}
func dshowConfigureSource(source uintptr, deviceName, deviceID string, requested int, saved resolutionPreference, uncompressed bool, history []resolutionPreference) ([]videoFormat, dsStreamMode, error) {
	defaultMode := dsStreamMode{Index: -1, Subtype: "auto"}
	pin, err := dshowChoosePin(source, 1)
	if err != nil {
		return nil, defaultMode, err
	}
	defer comRelease(pin)
	config, err := dshowQI(pin, &iidIAMStreamConfig)
	if err != nil {
		return nil, defaultMode, fmt.Errorf("source pin has no IAMStreamConfig: %w", err)
	}
	defer comRelease(config)
	modes, err := dsEnumerateModes(source, pin, config, deviceName, deviceID, history)
	if err != nil {
		return nil, defaultMode, err
	}
	uiModes := make([]videoFormat, 0, len(modes))
	for _, m := range modes {
		uiModes = append(uiModes, dsToVideoFormat(m))
	}
	chosen, ok := dsChooseMode(modes, requested, saved, uncompressed)
	if !ok {
		return uiModes, defaultMode, fmt.Errorf("no compatible native video capture mode")
	}
	count, capsSize, e := dsProbeCapabilities(config, deviceName)
	if e != nil {
		return uiModes, defaultMode, e
	}
	if capsSize <= 0 || capsSize > 4096 || dsNativeCap(chosen.Index) >= int(count) {
		return uiModes, defaultMode, fmt.Errorf("invalid capability struct size %d", capsSize)
	}
	buf := make([]byte, capsSize)
	var mtPtr uintptr
	hr := comCall(config, 6, uintptr(dsNativeCap(chosen.Index)), uintptr(unsafe.Pointer(&mtPtr)), uintptr(unsafe.Pointer(&buf[0])))
	if hr != 0 {
		releaseStreamCaps(mtPtr)
		return uiModes, defaultMode, fmt.Errorf("GetStreamCaps(%d): HRESULT 0x%08X", chosen.Index, uint32(hr))
	}
	if mtPtr == 0 {
		return uiModes, defaultMode, fmt.Errorf("GetStreamCaps returned null AM_MEDIA_TYPE")
	}
	defer releaseStreamCaps(mtPtr)
	mt := (*dsMediaType)(unsafe.Pointer(mtPtr))
	base, valid := dsParseMode(dsNativeCap(chosen.Index), mt)
	if !valid || base.Width != chosen.Width || base.Height != chosen.Height || base.Subtype != chosen.Subtype {
		return uiModes, defaultMode, fmt.Errorf("native capability changed; reopen Video Resolutions")
	}
	if chosen.RequestedRate {
		// The exact interval came from GetFrameRateList or verified fallback evidence
		// in this enumeration. SetFormat and GetFormat still have to confirm it.
		if chosen.Interval <= 0 {
			return uiModes, defaultMode, fmt.Errorf("invalid evidence-backed frame interval")
		}
		data := unsafe.Slice((*byte)(unsafe.Pointer(mt.Format)), int(mt.FormatLength))
		binary.LittleEndian.PutUint64(data[40:48], uint64(chosen.Interval))
	} else if !dsRateMatches(base.FPS, chosen.FPS) && base.Interval != chosen.Interval {
		return uiModes, defaultMode, fmt.Errorf("native frame interval changed; reopen Video Resolutions")
	}
	if hr := comCall(config, 3, mtPtr); hr != 0 {
		return uiModes, defaultMode, fmt.Errorf("SetFormat %s %dx%d %.3ffps: HRESULT 0x%08X", chosen.Subtype, chosen.Width, chosen.Height, chosen.FPS, uint32(hr))
	}
	// An evidence-backed rate still requires negotiation. Check the driver's
	// selected media type before wiring the graph; check the connected pin again later.
	if chosen.RequestedRate || requested >= 0 || saved.Subtype != "" {
		var actualPtr uintptr
		hr := comCall(config, 4, uintptr(unsafe.Pointer(&actualPtr)))
		actual, ok := dsStreamMode{}, false
		if hr == 0 && actualPtr != 0 {
			actual, ok = dsParseMode(chosen.Index, (*dsMediaType)(unsafe.Pointer(actualPtr)))
		}
		releaseStreamCaps(actualPtr)
		if !ok || actual.Width != chosen.Width || actual.Height != chosen.Height || actual.Subtype != chosen.Subtype || !dsRateMatches(actual.FPS, chosen.FPS) {
			return uiModes, defaultMode, fmt.Errorf("driver did not confirm requested mode %s %dx%d %.3ffps (GetFormat HR=0x%08X actual=%s %dx%d %.3ffps)", chosen.Subtype, chosen.Width, chosen.Height, chosen.FPS, uint32(hr), actual.Subtype, actual.Width, actual.Height, actual.FPS)
		}
		if debugEnabled {
			log.Printf("DS GetFormat verified: selection=%d cap=%d fps=%.3f derived=%t", chosen.Index, dsNativeCap(chosen.Index), actual.FPS, chosen.RequestedRate)
		}
	}
	if debugEnabled {
		log.Printf("DS SetFormat: device=%q sourceSubtype=%s %dx%d %.1ffps cap=%d selection=%d derived=%t fallback=%t", deviceName, chosen.Subtype, chosen.Width, chosen.Height, chosen.FPS, dsNativeCap(chosen.Index), chosen.Index, chosen.RequestedRate, uncompressed)
	}
	return uiModes, chosen, nil
}

// Compact native mode popup. Retain 15/30fps settings per resolution and
// subtype, plus a representative when none exists. No guessed resolutions.
func dshowMenuFormats(modes []videoFormat, limit int) []videoFormat {
	// Compact the enormous driver capability lists: keep 15/30 fps first,
	// then the closest alternative for each resolution and subtype.
	type key struct {
		w, h    int
		subtype string
	}
	byGroup := map[key][]videoFormat{}
	for _, m := range modes {
		if m.Width < 320 || m.Height < 240 || m.FPS < 5 || m.FPS > 60.1 {
			continue
		}
		k := key{m.Width, m.Height, m.Subtype}
		byGroup[k] = append(byGroup[k], m)
	}
	keys := make([]key, 0, len(byGroup))
	for k := range byGroup {
		keys = append(keys, k)
	}
	priority := func(k key) int {
		// Keep the high-use sizes visible even for C922's 300+ capabilities.
		switch {
		case k.w == 640 && k.h == 480:
			return 0
		case k.w == 1280 && k.h == 720:
			return 1
		case k.w == 1920 && k.h == 1080:
			return 2
		case k.w == 320 && k.h == 240:
			return 3
		default:
			return 4
		}
	}
	subtypePriority := func(s string) int {
		switch s {
		case "MJPG":
			return 0
		case "NV12":
			return 1
		case "I420":
			return 2
		case "YUY2":
			return 3
		default:
			return 4
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if priority(a) != priority(b) {
			return priority(a) < priority(b)
		}
		if a.w*a.h != b.w*b.h {
			return a.w*a.h > b.w*b.h
		}
		return subtypePriority(a.subtype) < subtypePriority(b.subtype)
	})
	out := make([]videoFormat, 0, limit)
	for _, k := range keys {
		group := byGroup[k]
		// Format entries are concrete driver capabilities; preserve indices.
		sort.Slice(group, func(i, j int) bool {
			a, b := group[i], group[j]
			aScore := math.Min(math.Abs(a.FPS-15), math.Abs(a.FPS-30))
			bScore := math.Min(math.Abs(b.FPS-15), math.Abs(b.FPS-30))
			if aScore != bScore {
				return aScore < bScore
			}
			return a.FPS > b.FPS
		})
		for n, m := range group {
			if n >= 2 {
				break
			} // 2 representative frame rates per size and format
			duplicate := false
			for _, old := range out {
				if old.Width == m.Width && old.Height == m.Height && old.Subtype == m.Subtype && math.Abs(old.FPS-m.FPS) < 0.5 {
					duplicate = true
					break
				}
			}
			if !duplicate {
				out = append(out, m)
			}
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// Refresh only the connected source's video output. All calls happen on the
// camera worker, never concurrently with graph teardown or SetFormat.
func (ds *dsCapture) refreshVideoFormats(device cameraSource, history []resolutionPreference) ([]videoFormat, int, error) {
	if ds != nil && ds.remote != nil {
		finish := beginCameraOperation("Reading video formats...")
		defer finish()
		r, e := ds.remote.call(ipcRequest{Op: "formats", Evidence: history}, workerDeadline)
		return r.Formats, r.Selected, e
	}
	if ds == nil || ds.source == 0 {
		return nil, -1, fmt.Errorf("no active DirectShow source")
	}
	finish := beginCameraOperation("Reading video formats...")
	defer finish()
	pin, actual, err := dshowConnectedVideoPin(ds.source)
	if err != nil {
		return nil, -1, err
	}
	defer comRelease(pin)
	config, err := dshowQI(pin, &iidIAMStreamConfig)
	if err != nil {
		return nil, -1, err
	}
	defer comRelease(config)
	modes, err := dsEnumerateModes(ds.source, pin, config, device.name, device.id, history)
	if err != nil {
		return nil, -1, err
	}
	formats := make([]videoFormat, 0, len(modes))
	selected := -1
	for _, m := range modes {
		formats = append(formats, dsToVideoFormat(m))
		if m.Width == actual.Width && m.Height == actual.Height && m.Subtype == actual.Subtype && dsRateMatches(m.FPS, actual.FPS) {
			if selected < 0 || m.Index == ds.selectedFormat {
				selected = m.Index
			}
		}
	}
	return formats, selected, nil
}
