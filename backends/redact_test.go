package backends

import (
	"flag"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
