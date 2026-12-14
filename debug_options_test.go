package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLaunchOptions(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		debug   bool
		path    string
		invalid bool
	}{
		{nil, false, "", false}, {[]string{"--debug"}, true, "", false}, {[]string{"--debug", "--log", "a b.log"}, true, "a b.log", false},
		{[]string{"--log", "x"}, false, "x", true}, {[]string{"--debug", "--log"}, true, "", true}, {[]string{"--unknown"}, false, "", true},
	} {
		o, e := parseLaunchOptions(tc.args)
		if (e != nil) != tc.invalid || (!tc.invalid && (o.debug != tc.debug || o.logPath != tc.path)) {
			t.Fatalf("%v: %+v %v", tc.args, o, e)
		}
	}
}
func TestResetLaunchOptions(t *testing.T) {
	for _, args := range [][]string{{"-r"}, {"--reset-settings"}, {"-r", "--debug"}, {"--debug", "--log", "a.log", "--reset-settings"}} {
		o, err := parseLaunchOptions(args)
		if err != nil || !o.resetSettings {
			t.Fatalf("%v: %+v %v", args, o, err)
		}
	}
	for _, args := range [][]string{nil, {"--debug"}} {
		o, err := parseLaunchOptions(args)
		if err != nil || o.resetSettings {
			t.Fatalf("%v: %+v %v", args, o, err)
		}
	}
	if _, err := parseLaunchOptions([]string{"--debug", "--log", "-r"}); err == nil {
		t.Fatal("reset flag consumed as log path")
	}
}
func TestDebugLogDoesNotOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "debug.log")
	f, _, err := openDebugLog(p)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("old")
	f.Close()
	if f, _, err = openDebugLog(p); err == nil {
		f.Close()
		t.Fatal("existing log overwritten")
	}
	b, _ := os.ReadFile(p)
	if string(b) != "old" {
		t.Fatal(string(b))
	}
}
func TestBoundedLogConcurrent(t *testing.T) {
	var b bytes.Buffer
	w := &boundedLog{dst: &b, remaining: 128}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := []byte(strings.Repeat("a", 20))
			if n, e := w.Write(p); n != len(p) || e != nil {
				t.Errorf("write %d %v", n, e)
			}
		}()
	}
	wg.Wait()
	if b.Len() > 128 || !strings.Contains(b.String(), "Log limit reached") {
		t.Fatalf("size=%d: %s", b.Len(), b.String())
	}
}
