package backends

import (
	"bytes"
	"flag"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRedactAPIKey(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		apiKey string
		want   string
	}{
		{"empty key leaves string unchanged", "https://example.test?key=abc", "", "https://example.test?key=abc"},
		{"replaces single occurrence", "https://example.test?key=secret123", "secret123", "https://example.test?key=REDACTED"},
		{"replaces multiple occurrences", "a=secret&b=secret", "secret", "a=REDACTED&b=REDACTED"},
		{"absent key leaves string unchanged", "https://example.test?q=Berlin", "secret123", "https://example.test?q=Berlin"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := RedactAPIKey(tc.in, tc.apiKey); got != tc.want {
				t.Errorf("RedactAPIKey(%q, %q) = %q, want %q", tc.in, tc.apiKey, got, tc.want)
			}
		})
	}
}

func TestCaiyunDebugDefaultsFalse(t *testing.T) {
	orig := flag.CommandLine
	flag.CommandLine = flag.NewFlagSet("test-caiyun", flag.ContinueOnError)
	defer func() { flag.CommandLine = orig }()

	c := &CaiyunConfig{}
	c.Setup()

	f := flag.Lookup("caiyun-debug")
	if f == nil {
		t.Fatal("expected caiyun-debug flag to be registered")
	}
	if f.DefValue != "false" {
		t.Errorf("caiyun-debug default: got %q, want %q", f.DefValue, "false")
	}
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

func TestOWMFetchRedactsAPIKey(t *testing.T) {
	const secret = "owm-super-secret-key"
	c := &openWeatherConfig{apiKey: secret, debug: true}

	t.Run("closed server error and debug output", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL + "?appid=" + secret
		srv.Close()

		var err error
		var logOut string
		stdout := captureBackendStdout(t, func() {
			logOut = captureLogOutput(t, func() {
				_, err = c.fetch(url)
			})
		})
		if err == nil {
			t.Fatal("expected error for closed server")
		}
		if stdout != "" {
			t.Errorf("expected no debug output on stdout, got: %q", stdout)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret leaked in error: %v", err)
		}
		if strings.Contains(logOut, secret) {
			t.Errorf("secret leaked in debug log: %s", logOut)
		}
		if !strings.Contains(err.Error(), "REDACTED") || !strings.Contains(logOut, "REDACTED") {
			t.Errorf("expected REDACTED in error (%v) and log (%s)", err, logOut)
		}
	})

	t.Run("401 error and debug output", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"cod":401,"message":"Invalid API key"}`))
		}))
		defer srv.Close()

		var err error
		var logOut string
		stdout := captureBackendStdout(t, func() {
			logOut = captureLogOutput(t, func() {
				_, err = c.fetch(srv.URL + "?appid=" + secret)
			})
		})
		if err == nil {
			t.Fatal("expected 401 error")
		}
		if stdout != "" {
			t.Errorf("expected no debug output on stdout, got: %q", stdout)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret leaked in error: %v", err)
		}
		if strings.Contains(logOut, secret) {
			t.Errorf("secret leaked in debug log: %s", logOut)
		}
	})

	t.Run("malformed JSON error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		}))
		defer srv.Close()

		var err error
		var logOut string
		stdout := captureBackendStdout(t, func() {
			logOut = captureLogOutput(t, func() {
				_, err = c.fetch(srv.URL + "?appid=" + secret)
			})
		})
		if err == nil {
			t.Fatal("expected unmarshal error")
		}
		if stdout != "" {
			t.Errorf("expected no debug output on stdout, got: %q", stdout)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret leaked in error: %v", err)
		}
		if strings.Contains(logOut, secret) {
			t.Errorf("secret leaked in debug log: %s", logOut)
		}
	})
}
