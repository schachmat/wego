package backends

import (
	"bytes"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const floatTol = 1e-3

func assertApprox(t *testing.T, label string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > floatTol {
		t.Errorf("%s: got %v, want %v (tol %v)", label, got, want, floatTol)
	}
}

func floatPtr(v float32) *float32 { return ptr(v) }
func intPtr(v int) *int           { return ptr(v) }

func writeTempKeyFile(t *testing.T, key string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "api.key")
	if err := os.WriteFile(p, []byte(key+"\n"), 0600); err != nil {
		t.Fatalf("failed to write key file: %v", err)
	}
	return p
}

func loadFixture(t *testing.T, relPath string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", relPath))
	if err != nil {
		t.Fatalf("failed to load fixture %s: %v", relPath, err)
	}
	return data
}

func captureBackendStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()

	fn()

	_ = w.Close()
	os.Stdout = orig
	<-done
	_ = r.Close()
	return buf.String()
}

func captureLogOutput(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(orig)
	fn()
	return buf.String()
}
