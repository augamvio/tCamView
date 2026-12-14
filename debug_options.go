package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Runtime diagnostics are disabled by default. The worker receives its own
// --debug flag and writes only to stderr, never to the control pipe.
var debugEnabled bool

const debugLogLimit int64 = 16 * 1024 * 1024

type launchOptions struct {
	debug         bool
	logPath       string
	resetSettings bool
}

func parseLaunchOptions(args []string) (launchOptions, error) {
	var opt launchOptions
	const usage = "Usage: tCamView.exe [-r | --reset-settings] [--debug [--log FILE]]"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-r", "--reset-settings":
			opt.resetSettings = true
		case "--debug":
			opt.debug = true
		case "--log":
			if opt.logPath != "" || i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || (strings.HasPrefix(args[i+1], "--") || args[i+1] == "-r") {
				return opt, errors.New(usage)
			}
			i++
			opt.logPath = args[i]
		default:
			return opt, fmt.Errorf("Unknown option %q. %s", args[i], usage)
		}
	}
	if opt.logPath != "" && !opt.debug {
		return opt, errors.New("--log requires --debug")
	}
	return opt, nil
}
func openDebugLog(path string) (*os.File, string, error) {
	if path == "" {
		root, err := os.UserCacheDir()
		if err != nil {
			return nil, "", err
		}
		dir := filepath.Join(root, "tCamView", "logs")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return nil, "", err
		}
		path = filepath.Join(dir, fmt.Sprintf("tCamView_%s_%d.log", time.Now().Format("20060102_150405_000000000"), os.Getpid()))
	}
	// Never overwrite existing files, including logs belonging to another run.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	return f, path, err
}

// Bound both GUI and relayed worker output to a single file per run. Continue
// consuming writes when full, so a full log cannot block the capture worker.
type boundedLog struct {
	mu        sync.Mutex
	dst       io.Writer
	remaining int64
	stopped   bool
}

func (w *boundedLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	if w.stopped {
		return n, nil
	}
	marker := []byte("\n[Log limit reached; further diagnostics omitted.]\n")
	if int64(n)+int64(len(marker)) > w.remaining {
		if int64(len(marker)) <= w.remaining {
			_, _ = w.dst.Write(marker)
		}
		w.stopped = true
		return n, nil
	}
	wrote, err := w.dst.Write(p)
	w.remaining -= int64(wrote)
	if err != nil || wrote != n {
		w.stopped = true
	}
	return n, nil
}
