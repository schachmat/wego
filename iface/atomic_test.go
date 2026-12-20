package iface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")

	if err := WriteFileAtomic(path, []byte(`{"v":1}`), 0600); err != nil {
		t.Fatalf("WriteFileAtomic create failed: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("permissions: got %o, want 0600", perm)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"v":1}` {
		t.Errorf("content: got %q, want %q", got, `{"v":1}`)
	}

	if err := WriteFileAtomic(path, []byte(`{"v":2}`), 0600); err != nil {
		t.Fatalf("WriteFileAtomic overwrite failed: %v", err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"v":2}` {
		t.Errorf("overwritten content: got %q, want %q", got, `{"v":2}`)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".wego-tmp-") {
			t.Errorf("leftover temp file %q", e.Name())
		}
	}

	missing := filepath.Join(dir, "no-such-dir", "file.json")
	if err := WriteFileAtomic(missing, []byte("x"), 0600); err == nil {
		t.Error("expected error when parent directory does not exist")
	}

	// Renaming a file onto an existing directory fails and cleans up the temp file.
	targetDir := filepath.Join(dir, "target-dir")
	if err := os.Mkdir(targetDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(targetDir, []byte("x"), 0600); err == nil {
		t.Error("expected error when renaming onto an existing directory")
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".wego-tmp-") {
			t.Errorf("leftover temp file after rename failure: %q", e.Name())
		}
	}
}
