package backends

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPClientHasTimeout(t *testing.T) {
	if httpClient.Timeout <= 0 {
		t.Fatalf("expected positive default HTTP timeout, got %v", httpClient.Timeout)
	}
	if httpClient.Timeout != 15*time.Second {
		t.Errorf("expected 15s default timeout, got %v", httpClient.Timeout)
	}
}

func TestHTTPClientTimeoutEnforced(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-done
	}))
	defer func() {
		close(done)
		srv.Close()
	}()

	orig := httpClient
	httpClient = &http.Client{Timeout: 50 * time.Millisecond}
	defer func() { httpClient = orig }()

	start := time.Now()
	_, err := (&owmConfig{}).fetch(context.Background(), srv.URL, "")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected timeout error from slow server, got nil")
	}
	if elapsed > 2*time.Second {
		t.Errorf("expected prompt timeout, took %v", elapsed)
	}
}
