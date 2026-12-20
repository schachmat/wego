package backends

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPirateWeatherNon2xxRedactsAPIKey(t *testing.T) {
	const secret = "pw-super-secret"
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("error for key " + secret))
		}))
		orig := pirateweatherURI
		pirateweatherURI = srv.URL

		c := &pirateweatherConfig{apiKey: secret}
		_, err := c.Fetch("40.748,-73.985", 1)

		pirateweatherURI = orig
		srv.Close()

		if err == nil {
			t.Fatalf("status %d: expected error", status)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("status %d: secret leaked in error: %v", status, err)
		}
	}
}
