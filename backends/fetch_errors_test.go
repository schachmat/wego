package backends

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/schachmat/wego/iface"
)

func TestFetchMissingAPIKeysAndFiles(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "does-not-exist.key")

	tests := []struct {
		name    string
		backend iface.Backend
		loc     string
	}{
		{"owm missing key", &openWeatherConfig{}, "Berlin"},
		{"owm missing key file", &openWeatherConfig{apiKeyFile: missingFile}, "Berlin"},
		{"openmeteo missing key file", &openmeteoConfig{apiKeyFile: missingFile}, "52.52,13.405"},
		{"caiyun missing key", &CaiyunConfig{}, "39.9,116.4"},
		{"caiyun missing key file", &CaiyunConfig{apiKeyFile: missingFile}, "39.9,116.4"},
		{"weatherapi missing key", &weatherApiConfig{}, "London"},
		{"weatherapi missing key file", &weatherApiConfig{apiKeyFile: missingFile}, "London"},
		{"pirateweather missing key", &pirateweatherConfig{}, "40.748,-73.985"},
		{"pirateweather missing key file", &pirateweatherConfig{apiKeyFile: missingFile}, "40.748,-73.985"},
		{"wwo missing key", &wwoConfig{}, "Berlin"},
		{"wwo missing key file", &wwoConfig{apiKeyFile: missingFile}, "Berlin"},
		{"weatherxu missing key", &weatherXuConfig{}, "21.03,105.85"},
		{"weatherxu missing key file", &weatherXuConfig{apiKeyFile: missingFile}, "21.03,105.85"},
		{"yr.no missing user agent", &yrNoConfig{}, "59.91,10.75"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.backend.Fetch(tc.loc, 1); err == nil {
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
		{"yr.no invalid location", &yrNoConfig{userAgent: "test/1.0"}, "Oslo", 1},
		{"weatherxu invalid location", &weatherXuConfig{apiKey: "k"}, "Hanoi", 1},
		{"caiyun invalid location", &CaiyunConfig{apiKey: "k"}, "Beijing", 1},
		{"json missing file", &jsnConfig{}, missingJSON, 1},
		{"json malformed file", &jsnConfig{}, badJSON, 1},
		{"openmeteo zero days", &openmeteoConfig{}, "52.52,13.405", 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.backend.Fetch(tc.loc, tc.days); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
