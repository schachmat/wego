package backends

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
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

// stubTimezone makes ResolveTimezone answer with zone for the rest of the test
// instead of asking Open-Meteo, and returns a counter of the requests made.
// It accepts only coordinates that are rounded to one decimal.
func stubTimezone(t *testing.T, zone string) *atomic.Int32 {
	t.Helper()
	requests := new(atomic.Int32)
	exact := regexp.MustCompile(`\.\d\d`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if exact.MatchString(r.URL.RawQuery) {
			t.Errorf("exact coordinates in the time zone lookup: %s", r.URL.RawQuery)
		}
		_, _ = fmt.Fprintf(w, `{"timezone":%q}`, zone)
	}))
	origURI, origCache := timezoneURI, geocodeCacheDir
	timezoneURI = srv.URL + "?%s"
	geocodeCacheDir = t.TempDir()
	t.Cleanup(func() {
		srv.Close()
		timezoneURI = origURI
		geocodeCacheDir = origCache
	})
	return requests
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
