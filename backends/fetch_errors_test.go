package backends

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestFetchMissingAPIKeysAndFiles(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "does-not-exist.key")

	tests := []struct {
		name    string
		backend iface.Backend
		loc     string
	}{
		{"owm missing key", &owmConfig{}, "Berlin"},
		{"owm missing key file", &owmConfig{apiKeyFile: missingFile}, "Berlin"},
		{"openmeteo missing key file", &openmeteoConfig{apiKeyFile: missingFile}, "52.52,13.405"},
		{"caiyun missing key", &caiyunConfig{}, "39.9,116.4"},
		{"caiyun missing key file", &caiyunConfig{apiKeyFile: missingFile}, "39.9,116.4"},
		{"weatherapi missing key", &weatherapiConfig{}, "London"},
		{"weatherapi missing key file", &weatherapiConfig{apiKeyFile: missingFile}, "London"},
		{"pirateweather missing key", &pirateweatherConfig{}, "40.748,-73.985"},
		{"pirateweather missing key file", &pirateweatherConfig{apiKeyFile: missingFile}, "40.748,-73.985"},
		{"wwo missing key", &wwoConfig{}, "Berlin"},
		{"wwo missing key file", &wwoConfig{apiKeyFile: missingFile}, "Berlin"},
		{"weatherxu missing key", &weatherxuConfig{}, "21.03,105.85"},
		{"weatherxu missing key file", &weatherxuConfig{apiKeyFile: missingFile}, "21.03,105.85"},
		{"yrno missing user agent", &yrnoConfig{}, "59.91,10.75"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.backend.Fetch(context.Background(), tc.loc, 1); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}

func TestFetchInvalidInputs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer srv.Close()

	origURI, origCache := geocodeURI, geocodeCacheDir
	geocodeURI = srv.URL + "?name=%s"
	geocodeCacheDir = t.TempDir()
	defer func() {
		geocodeURI = origURI
		geocodeCacheDir = origCache
	}()

	badJSON := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(badJSON, []byte("{not json"), 0600); err != nil {
		t.Fatal(err)
	}
	missingJSON := filepath.Join(t.TempDir(), "missing.json")

	tests := []struct {
		name    string
		backend iface.Backend
		loc     string
		days    int
	}{
		{"openmeteo invalid location", &openmeteoConfig{}, "Paris", 1},
		{"smhi invalid location", &smhiConfig{}, "Stockholm", 1},
		{"yrno invalid location", &yrnoConfig{userAgent: "test/1.0"}, "Oslo", 1},
		{"weatherxu invalid location", &weatherxuConfig{apiKey: "k"}, "Hanoi", 1},
		{"caiyun invalid location", &caiyunConfig{apiKey: "k"}, "Beijing", 1},
		{"json missing file", &jsonConfig{}, missingJSON, 1},
		{"json malformed file", &jsonConfig{}, badJSON, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.backend.Fetch(context.Background(), tc.loc, tc.days); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}

func TestFetchZeroAndNegativeDays(t *testing.T) {
	stubTimezone(t, "UTC")
	owmFix := loadFixture(t, "owm/forecast.json")
	omFix := loadFixture(t, "openmeteo/forecast.json")
	smhiFix := loadFixture(t, "smhi/forecast.json")
	yrnoFix := loadFixture(t, "yrno/forecast.json")
	waFix := loadFixture(t, "weatherapi/forecast.json")
	pwFix := loadFixture(t, "pirateweather/forecast.json")
	wxFix := loadFixture(t, "weatherxu/forecast.json")
	cyFix := loadFixture(t, "caiyun/forecast.json")
	wwoFix := loadFixture(t, "wwo/forecast.json")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/owm":
			_, _ = w.Write(owmFix)
		case "/openmeteo":
			_, _ = w.Write(omFix)
		case "/smhi":
			_, _ = w.Write(smhiFix)
		case "/yrno":
			_, _ = w.Write(yrnoFix)
		case "/weatherapi":
			_, _ = w.Write(waFix)
		case "/weatherxu":
			_, _ = w.Write(wxFix)
		case "/caiyun":
			if r.URL.Query().Get("granu") == "realtime" {
				_, _ = w.Write([]byte(`{"status":"ok","timezone":"UTC"}`))
				return
			}
			_, _ = w.Write(cyFix)
		case "/wwo/weather":
			_, _ = w.Write(wwoFix)
		case "/wwo/search":
			_, _ = w.Write([]byte(`{"search_api":{"result":[{"latitude":"52.52","longitude":"13.405"}]}}`))
		default:
			if strings.HasPrefix(r.URL.Path, "/pirateweather/") {
				_, _ = w.Write(pwFix)
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Format-string baseURLs need valid verbs matching each backend's fmt.Sprintf call.
	cases := []struct {
		name    string
		backend iface.Backend
		loc     string
	}{
		{"owm", &owmConfig{apiKey: "k", baseURL: srv.URL + "/owm?%s&appid=%s&lang=%s"}, "Berlin"},
		{"openmeteo", &openmeteoConfig{baseURL: srv.URL + "/openmeteo?"}, "52.52,13.405"},
		{"smhi", &smhiConfig{baseURL: srv.URL + "/smhi?lon=%s&lat=%s"}, "59.33,18.07"},
		{"yrno", &yrnoConfig{userAgent: "wego-test/1.0", baseURL: srv.URL + "/yrno?%s"}, "59.91,10.75"},
		{"weatherapi", &weatherapiConfig{apiKey: "k", baseURL: srv.URL + "/weatherapi?key=%s&q=%s&days=%s&lang=%s"}, "London"},
		{"pirateweather", &pirateweatherConfig{apiKey: "k", baseURL: srv.URL + "/pirateweather"}, "40.748,-73.985"},
		{"weatherxu", &weatherxuConfig{apiKey: "k", baseURL: srv.URL + "/weatherxu?%s"}, "21.03,105.85"},
		{"caiyun", &caiyunConfig{apiKey: "k", lang: "en", baseURL: srv.URL + "/caiyun?key=%s&loc=%s&lang=%s&d=%s&h=%s&b=%s&granu=%s"}, "39.9,116.4"},
		{"wwo", &wwoConfig{apiKey: "k", language: "de", baseURL: srv.URL + "/wwo/weather?", searchBaseURL: srv.URL + "/wwo/search?"}, "Berlin"},
		{"json", &jsonConfig{}, filepath.Join("testdata", "json", "sample.json")},
	}

	for _, tc := range cases {
		for _, numdays := range []int{0, -1} {
			got, err := tc.backend.Fetch(context.Background(), tc.loc, numdays)
			if err != nil {
				t.Errorf("%s numdays=%d: unexpected error: %v", tc.name, numdays, err)
				continue
			}
			if len(got.Forecast) != 0 {
				t.Errorf("%s numdays=%d: got %d forecast days, want 0", tc.name, numdays, len(got.Forecast))
			}
		}
	}
}

func TestFetchContextDeadlineAndCancellation(t *testing.T) {
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
			_, _ = w.Write([]byte(`{}`))
		case <-r.Context().Done():
		}
	}))
	defer slowSrv.Close()

	t.Run("geocoder respects deadline", func(t *testing.T) {
		origURI, origCache := geocodeURI, geocodeCacheDir
		geocodeURI = slowSrv.URL + "?name=%s"
		geocodeCacheDir = t.TempDir()
		defer func() {
			geocodeURI = origURI
			geocodeCacheDir = origCache
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		om := &openmeteoConfig{baseURL: slowSrv.URL + "?"}
		_, err := om.Fetch(ctx, "SlowCity", 1)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
	})

	t.Run("weather fetch respects deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		owm := &owmConfig{apiKey: "k", baseURL: slowSrv.URL + "?%s&appid=%s&lang=%s"}
		_, err := owm.Fetch(ctx, "Berlin", 1)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
	})

	t.Run("json backend respects canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := (&jsonConfig{}).Fetch(ctx, filepath.Join("testdata", "json", "sample.json"), 1)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}
