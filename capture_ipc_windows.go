//go:build windows

package main

import (
	"crypto/rand"
	"encoding/gob"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const workerDeadline = 10 * time.Second

var errWorkerTimeout = errors.New("capture worker operation timed out")
var errWorkerStopped = errors.New("capture worker stopped")
var workerFrameSink func([]byte, int, int, bool) // only set in the child process

// The control pipe carries only small messages. Pixel data is written to a
// private, randomly named shared mapping; exactly one RPC is outstanding.
// The child does not write again until the parent has copied the prior frame.
type ipcRequest struct {
	Op               string
	Device           cameraPreference
	Index, Requested int
	Saved            resolutionPreference
	Evidence         []resolutionPreference
	Mapping          string
}
type ipcDevice struct {
	Preference cameraPreference
	Index      int
}
type ipcReply struct {
	Error         string
	Devices       []ipcDevice
	Width, Height int
	FPS           float64
	Format        dsPixelFormat
	TopDown       bool
	Wire          string
	Mode          resolutionPreference
	Formats       []videoFormat
	Selected      int
	Frame         bool
	FirstFrame    bool
}

var (
	createMapping = kernel32.NewProc("CreateFileMappingW")
	openMapping   = kernel32.NewProc("OpenFileMappingW")
	mapView       = kernel32.NewProc("MapViewOfFile")
	unmapView     = kernel32.NewProc("UnmapViewOfFile")
	createJob     = kernel32.NewProc("CreateJobObjectW")
	setJob        = kernel32.NewProc("SetInformationJobObject")
	assignJob     = kernel32.NewProc("AssignProcessToJobObject")
)

type ipcMapping struct {
	handle, address uintptr
	data            []byte
}

func newIPCMapping(name string, size int, create bool) (*ipcMapping, error) {
	if size <= 0 || size > 8192*8192*4 {
		return nil, fmt.Errorf("invalid shared frame size %d", size)
	}
	s := strPtr(name)
	var h uintptr
	var err error
	if create {
		h, _, err = createMapping.Call(^uintptr(0), 0, 4, 0, uintptr(size), uintptr(unsafe.Pointer(s)))
	} else {
		h, _, err = openMapping.Call(4, 0, uintptr(unsafe.Pointer(s)))
	}
	runtime.KeepAlive(s)
	if h == 0 {
		return nil, fmt.Errorf("shared mapping: %v", err)
	}
	if create && err == syscall.Errno(183) {
		procCloseHandle.Call(h)
		return nil, errors.New("shared mapping already exists")
	}
	access := uintptr(4)
	if create {
		access = 2
	}
	a, _, e := mapView.Call(h, access, 0, 0, uintptr(size))
	if a == 0 {
		procCloseHandle.Call(h)
		return nil, fmt.Errorf("MapViewOfFile: %v", e)
	}
	return &ipcMapping{h, a, unsafe.Slice((*byte)(unsafe.Pointer(a)), size)}, nil
}
func (m *ipcMapping) close() {
	if m != nil && m.handle != 0 {
		unmapView.Call(m.address)
		procCloseHandle.Call(m.handle)
		m.handle = 0
		m.data = nil
	}
}
func frameSize(w, h int) (int, error) {
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return 0, fmt.Errorf("invalid frame dimensions %dx%d", w, h)
	}
	return w * h * 4, nil
}

// A private job ensures that a crash/exit of the parent cannot leave an
// ordinary capture child alive. Assignment is mandatory before any COM RPC.
func attachCaptureJob(pid int) (uintptr, error) {
	j, _, e := createJob.Call(0, 0)
	if j == 0 {
		return 0, fmt.Errorf("CreateJobObject: %v", e)
	}
	// JOBOBJECT_EXTENDED_LIMIT_INFORMATION, Windows amd64, 144 bytes.
	var info [18]uint64
	info[2] = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	r, _, e := setJob.Call(j, 9, uintptr(unsafe.Pointer(&info[0])), unsafe.Sizeof(info))
	if r == 0 {
		procCloseHandle.Call(j)
		return 0, fmt.Errorf("SetInformationJobObject: %v", e)
	}
	h, e := syscall.OpenProcess(0x101, false, uint32(pid))
	if e != nil {
		procCloseHandle.Call(j)
		return 0, e
	}
	defer syscall.CloseHandle(h)
	r, _, e = assignJob.Call(j, uintptr(h))
	if r == 0 {
		procCloseHandle.Call(j)
		return 0, fmt.Errorf("AssignProcessToJobObject: %v", e)
	}
	return j, nil
}

type captureProcess struct {
	cmd       *exec.Cmd
	in, out   *os.File
	enc       *gob.Encoder
	dec       *gob.Decoder
	done      chan struct{}
	job       uintptr
	mapping   *ipcMapping
	name, key string
	dead      bool
}

// These maps are used only by the parent's original camera policy thread.
var unfinishedCapture = map[string]<-chan struct{}{}

func captureStillExiting(key string) bool {
	if done, ok := unfinishedCapture[key]; ok {
		select {
		case <-done:
			delete(unfinishedCapture, key)
		default:
			return true
		}
	}
	return false
}
func startCaptureProcess(key string) (*captureProcess, error) {
	if captureStillExiting(key) || resetStillRunning(key) {
		return nil, fmt.Errorf("device operation still exiting: %s", key)
	}
	path, e := os.Executable()
	if e != nil {
		return nil, e
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("capture executable path is not absolute")
	}
	var nonce [16]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return nil, e
	}
	cr, pw, e := os.Pipe()
	if e != nil {
		return nil, e
	}
	pr, cw, e := os.Pipe()
	if e != nil {
		cr.Close()
		pw.Close()
		return nil, e
	}
	args := []string{"--capture-worker"}
	if debugEnabled {
		args = append(args, "--debug")
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin = cr
	cmd.Stdout = cw
	if debugEnabled {
		cmd.Stderr = log.Writer()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if e = cmd.Start(); e != nil {
		cr.Close()
		pw.Close()
		pr.Close()
		cw.Close()
		return nil, e
	}
	cr.Close()
	cw.Close()
	p := &captureProcess{cmd: cmd, in: pw, out: pr, enc: gob.NewEncoder(pw), dec: gob.NewDecoder(pr), done: make(chan struct{}), name: fmt.Sprintf(`Local\tCamView_Frame_%x`, nonce), key: key}
	go func() { _ = cmd.Wait(); close(p.done) }()
	p.job, e = attachCaptureJob(cmd.Process.Pid)
	if e != nil {
		p.terminate()
		return nil, e
	}
	if debugEnabled {
		log.Printf("WORKER START pid=%d key=%q", cmd.Process.Pid, key)
	}
	return p, nil
}
func (p *captureProcess) terminate() bool {
	if p == nil {
		return true
	}
	if !p.dead {
		p.dead = true
		_ = p.cmd.Process.Kill()
		if p.job != 0 {
			procCloseHandle.Call(p.job)
			p.job = 0
		}
		// Do not wait for a pipe-close implementation to finish a blocked I/O.
		go func() { p.in.Close(); p.out.Close() }()
		p.mapping.close()
	}
	select {
	case <-p.done:
		if debugEnabled {
			log.Printf("WORKER EXIT pid=%d", p.cmd.Process.Pid)
		}
		return true
	case <-time.After(1500 * time.Millisecond):
		unfinishedCapture[p.key] = p.done
		if debugEnabled {
			log.Printf("WORKER EXIT PENDING pid=%d; no overlapping open/reset", p.cmd.Process.Pid)
		}
		return false
	}
}
func (p *captureProcess) call(q ipcRequest, timeout time.Duration) (ipcReply, error) {
	if p.dead {
		return ipcReply{}, errWorkerStopped
	}
	stopCh := app.stopped
	if q.Op == "close" {
		stopCh = nil
	} // allow a clean Stop/Release on window exit
	select {
	case <-stopCh:
		if q.Op != "read" {
			p.terminate()
		}
		return ipcReply{}, errWorkerStopped
	default:
	}
	type result struct {
		r ipcReply
		e error
	}
	ch := make(chan result, 1)
	go func() {
		var r ipcReply
		e := p.enc.Encode(q)
		if e == nil {
			e = p.dec.Decode(&r)
		}
		ch <- result{r, e}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	start := time.Now()
	if q.Op == "read" {
		// Do not put a status banner on every normal frame. Only delayed read RPCs.
		slow := time.AfterFunc(4*time.Second, func() {
			if debugEnabled {
				log.Printf("WORKER READ WAIT pid=%d", p.cmd.Process.Pid)
			}
		})
		defer slow.Stop()
	}
	select {
	case v := <-ch:
		if debugEnabled && q.Op != "read" {
			log.Printf("WORKER RPC pid=%d op=%s elapsed=%s", p.cmd.Process.Pid, q.Op, time.Since(start).Round(time.Millisecond))
		}
		if v.e != nil {
			p.terminate()
			return ipcReply{}, fmt.Errorf("capture worker %s IPC: %w", q.Op, v.e)
		}
		if v.r.Error != "" {
			return v.r, errors.New(v.r.Error)
		}
		return v.r, nil
	case <-timer.C:
		if debugEnabled {
			log.Printf("WORKER TIMEOUT pid=%d operation=%s after=%s", p.cmd.Process.Pid, q.Op, timeout)
		}
		p.terminate()
		return ipcReply{}, fmt.Errorf("%w: %s", errWorkerTimeout, q.Op)
	case <-stopCh:
		if q.Op == "read" {
			select {
			case <-ch:
				return ipcReply{}, errWorkerStopped
			case <-time.After(200 * time.Millisecond):
			}
		}
		p.terminate()
		return ipcReply{}, errWorkerStopped
	}
}
func (p *captureProcess) close() {
	if p == nil {
		return
	}
	if !p.dead {
		timeout := workerDeadline
		select {
		case <-app.stopped:
			timeout = 2 * time.Second
		default:
		}
		_, _ = p.call(ipcRequest{Op: "close"}, timeout)
		select {
		case <-p.done:
		case <-time.After(500 * time.Millisecond):
		}
	}
	p.terminate()
}
func isolatedListCameras() ([]cameraSource, error) {
	finish := beginCameraOperation("Scanning cameras...")
	defer finish()
	p, e := startCaptureProcess("enumeration")
	if e != nil {
		return nil, e
	}
	defer p.terminate()
	r, e := p.call(ipcRequest{Op: "list"}, workerDeadline)
	if e != nil {
		return nil, e
	}
	out := make([]cameraSource, 0, len(r.Devices))
	for _, d := range r.Devices {
		out = append(out, cameraSource{name: d.Preference.Name, id: d.Preference.ID, directShow: true, dshowIndex: d.Index})
	}
	return out, nil
}
func isolatedOpenCamera(device cameraSource, requested int, saved resolutionPreference, history []resolutionPreference) (*dsCapture, error) {
	finish := beginCameraOperation("Connecting camera...")
	defer finish()
	p, e := startCaptureProcess(cameraReservationName(device))
	if e != nil {
		return nil, e
	}
	r, e := p.call(ipcRequest{Op: "open", Device: device.preference(), Index: device.dshowIndex, Requested: requested, Saved: saved, Evidence: history, Mapping: p.name}, workerDeadline)
	if e != nil {
		p.terminate()
		return nil, e
	}
	size, e := frameSize(r.Width, r.Height)
	if e == nil {
		p.mapping, e = newIPCMapping(p.name, size, false)
	}
	if e != nil {
		p.terminate()
		return nil, e
	}
	return &dsCapture{remote: p, width: r.Width, height: r.Height, fps: r.FPS, format: r.Format, topDown: r.TopDown, wireSubtype: r.Wire, sourceMode: r.Mode, formats: r.Formats, selectedFormat: r.Selected, started: time.Now()}, nil
}
func (ds *dsCapture) readRemoteFrame() error {
	if time.Now().Before(ds.nextRead) {
		time.Sleep(5 * time.Millisecond)
		return nil
	}
	ds.nextRead = time.Now().Add(33 * time.Millisecond)
	r, e := ds.remote.call(ipcRequest{Op: "read"}, workerDeadline)
	if e != nil {
		return e
	}
	if r.Frame {
		setFrame(ds.remote.mapping.data, ds.width, ds.height, r.TopDown)
		ds.lastFrameAt = time.Now()
		if !ds.firstFrame {
			ds.firstFrame = true
			setAwaitingCameraFrame(false)
			setStatus(fmt.Sprintf("DirectShow %s: first worker frame (%dx%d)", ds.format.String(), ds.width, ds.height))
		}
	}
	return nil
}

// Child process entry point. No GUI, settings, reservation acquisition, or
// automatic camera selection. Hold a reference to the parent's named mutex
// until actual child exit so another tCamView cannot open a dying device.
func captureChild() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, 0)
	if e := hresult(hr); e != nil {
		return e
	}
	defer procCoUninitialize.Call()
	enc, dec := gob.NewEncoder(os.Stdout), gob.NewDecoder(os.Stdin)
	var ds *dsCapture
	var mapping *ipcMapping
	var guard uintptr
	var dev cameraSource
	defer func() {
		if ds != nil {
			ds.close()
		}
		mapping.close()
		if guard != 0 {
			procCloseHandle.Call(guard)
		}
	}()
	for {
		var q ipcRequest
		if e := dec.Decode(&q); e != nil {
			return e
		}
		var r ipcReply
		var err error
		switch q.Op {
		case "list":
			var list []cameraSource
			list, err = listAllCameras()
			for _, d := range list {
				r.Devices = append(r.Devices, ipcDevice{d.preference(), d.dshowIndex})
			}
		case "open":
			if ds != nil {
				err = errors.New("worker already opened")
				break
			}
			dev = cameraSource{name: q.Device.Name, id: q.Device.ID, directShow: true, dshowIndex: q.Index}
			if dev.id == "" {
				err = errors.New("device identity missing")
				break
			}
			if manualCameraBlocked(dev, true) {
				s := strPtr(cameraReservationName(dev))
				guard, _, _ = procOpenMutexW.Call(synchronizeAccess, 0, uintptr(unsafe.Pointer(s)))
				runtime.KeepAlive(s)
				if guard == 0 {
					err = errors.New("parent camera reservation missing")
					break
				}
			}
			ds, err = openDShowCameraWithRetry(q.Index, q.Device, q.Requested, q.Saved, q.Evidence)
			if err != nil {
				break
			}
			var size int
			size, err = frameSize(ds.width, ds.height)
			if err == nil {
				mapping, err = newIPCMapping(q.Mapping, size, true)
			}
			if err != nil {
				break
			}
			r = ipcReply{Width: ds.width, Height: ds.height, FPS: ds.fps, Format: ds.format, TopDown: ds.topDown, Wire: ds.wireSubtype, Mode: ds.sourceMode, Formats: ds.formats, Selected: ds.selectedFormat}
		case "read":
			if ds == nil || mapping == nil {
				err = errors.New("worker not opened")
				break
			}
			workerFrameSink = func(b []byte, w, h int, td bool) {
				if len(b) == len(mapping.data) && w == ds.width && h == ds.height {
					copy(mapping.data, b)
					r.Frame = true
					r.TopDown = td
				}
			}
			ds.nextRead = time.Time{} // parent controls polling cadence
			err = ds.readFrame()
			workerFrameSink = nil
			r.FirstFrame = ds.firstFrame
		case "formats":
			if ds == nil {
				err = errors.New("worker not opened")
			} else {
				r.Formats, r.Selected, err = ds.refreshVideoFormats(dev, q.Evidence)
				if err == nil {
					ds.formats, ds.selectedFormat = r.Formats, r.Selected
				}
			}
		case "close":
			if ds != nil {
				ds.close()
				ds = nil
			}
			return enc.Encode(r)
		default:
			err = errors.New("unknown capture operation")
		}
		if err != nil {
			r.Error = err.Error()
		}
		if e := enc.Encode(r); e != nil {
			return e
		}
	}
}
