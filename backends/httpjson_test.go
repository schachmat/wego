package backends

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchJSONAndHeadersAndRedaction(t *testing.T) {
	const secret = "httpjson-secret"

	t.Run("200 decodes JSON and sends headers and debug logs to log", func(t *testing.T) {
		var gotHeader string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHeader = r.Header.Get("X-Test")
			_, _ = w.Write([]byte(`{"msg":"ok"}`))
		}))
		defer srv.Close()

		var out struct {
			Msg string `json:"msg"`
		}
		var err error
		logOut := captureLogOutput(t, func() {
			err = fetchJSONWithHeaders(context.Background(), srv.URL+"?key="+secret, secret, map[string]string{"X-Test": "yes"}, true, &out)
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotHeader != "yes" || out.Msg != "ok" {
			t.Errorf("got header=%q msg=%q", gotHeader, out.Msg)
		}
		if strings.Contains(logOut, secret) || !strings.Contains(logOut, "REDACTED") {
			t.Errorf("expected redacted debug log, got %q", logOut)
		}
	})

	t.Run("non-2xx returns httpStatusError with capped redacted body", func(t *testing.T) {
		longBody := strings.Repeat("x", 600) + secret
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(longBody))
		}))
		defer srv.Close()

		var out map[string]any
		err := fetchJSON(context.Background(), srv.URL+"?key="+secret, secret, false, &out)
		var statusErr *httpStatusError
		if !errors.As(err, &statusErr) {
			t.Fatalf("expected *httpStatusError, got %T (%v)", err, err)
		}
		if statusErr.StatusCode != http.StatusUnauthorized {
			t.Errorf("status code: got %d, want 401", statusErr.StatusCode)
		}
		msg := err.Error()
		if strings.Contains(msg, secret) {
			t.Errorf("secret leaked in error: %s", msg)
		}
		if !strings.Contains(msg, "...") {
			t.Errorf("expected truncated snippet with ellipsis, got %s", msg)
		}
	})

	t.Run("empty body non-2xx formats cleanly", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		err := fetchJSON(context.Background(), srv.URL, "", false, &map[string]any{})
		if err == nil || !strings.Contains(err.Error(), "404") {
			t.Fatalf("expected 404 error, got %v", err)
		}
	})

	t.Run("transport error redacts secret", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		rawURL := srv.URL + "?key=" + secret
		srv.Close()

		err := fetchJSON(context.Background(), rawURL, secret, false, &map[string]any{})
		if err == nil {
			t.Fatal("expected transport error")
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret leaked in transport error: %v", err)
		}
	})

	t.Run("invalid JSON wraps error with safe URL", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{bad`))
		}))
		defer srv.Close()

		err := fetchJSON(context.Background(), srv.URL+"?key="+secret, secret, false, &map[string]any{})
		if err == nil || !strings.Contains(err.Error(), "parse json") || strings.Contains(err.Error(), secret) {
			t.Fatalf("unexpected parse error: %v", err)
		}
	})
}
