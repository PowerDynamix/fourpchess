package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOpenSansFontData(t *testing.T) {
	// Run from repo root even though `go test` sets cwd to package directory.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir %s: %v", root, err)
	}
	defer func() { _ = os.Chdir(wd) }()

	data, err := loadOpenSansFontData()
	if err != nil {
		t.Fatalf("loadOpenSansFontData failed: %v", err)
	}
	if len(data) < 50_000 {
		t.Fatalf("expected valid TTF payload, got %d bytes", len(data))
	}
}
