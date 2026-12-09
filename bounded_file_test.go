package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadBoundedFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	if _, err := readBoundedFile(p, 4); !os.IsNotExist(err) {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.WriteFile(p, []byte("1234"), 0600); err != nil {
		t.Fatal(err)
	}
	if b, err := readBoundedFile(p, 4); err != nil || string(b) != "1234" {
		t.Fatalf("boundary: %q %v", b, err)
	}
	if _, err := readBoundedFile(p, 3); err == nil {
		t.Fatal("oversized file accepted")
	}
	if _, err := readBoundedFile(dir, 4); err == nil {
		t.Fatal("directory accepted")
	}
}
