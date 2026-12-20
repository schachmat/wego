package backends

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/schachmat/wego/iface"
)

func TestParseWeatherXuLocation(t *testing.T) {
	tests := []struct {
		name     string
		location string
		want     string
		wantErr  bool
	}{
		{
			name:     "valid positive coordinates",
			location: "21.033333,105.849998",
			want:     "lat=21.033333&lon=105.849998",
		},
		{
			name:     "valid negative integer coordinates",
			location: "-33,151",
			want:     "lat=-33&lon=151",
		},
		{
			name:     "empty comma rejected",
			location: ",",
			wantErr:  true,
		},
		{
			name:     "city name rejected",
			location: "Hanoi",
			wantErr:  true,
		},
		{
			name:     "missing longitude rejected",
			location: "21.03,",
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseWeatherXuLocation(tc.location)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.location, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.location, err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWeatherXuUnitConversions(t *testing.T) {
	cfg := &weatherXuConfig{}

	t.Run("current conditions", func(t *testing.T) {
		cur := weatherXuCurrent{
			Temperature:         22.5,
			ApparentTemperature: 21.0,
			Humidity:            0.65,
			Visibility:          10000,
			WindSpeed:           5.0,  // m/s -> 18.0 km/h
			WindGust:            10.0, // m/s -> 36.0 km/h
			WindDirection:       180,
			PrecipIntensity:     2.5, // mm/h -> 0.0025 m/h
			Icon:                "partly_cloudy",
		}
		cond := cfg.parseCurCond(1700000000, cur)
		if cond.Code != iface.CodePartlyCloudy {
			t.Errorf("got code %v, want %v", cond.Code, iface.CodePartlyCloudy)
		}
		if cond.TempC == nil || *cond.TempC != 22.5 {
			t.Errorf("got TempC %v, want 22.5", cond.TempC)
		}
		if cond.FeelsLikeC == nil || *cond.FeelsLikeC != 21.0 {
			t.Errorf("got FeelsLikeC %v, want 21.0", cond.FeelsLikeC)
		}
		if cond.Humidity == nil || *cond.Humidity != 65 {
			t.Errorf("got Humidity %v, want 65", cond.Humidity)
		}
		if cond.VisibleDistM == nil || *cond.VisibleDistM != 10000 {
			t.Errorf("got VisibleDistM %v, want 10000", cond.VisibleDistM)
		}
		if cond.WindspeedKmph == nil || math.Abs(float64(*cond.WindspeedKmph-18.0)) > 1e-4 {
			t.Errorf("got WindspeedKmph %v, want 18.0", cond.WindspeedKmph)
		}
		if cond.WindGustKmph == nil || math.Abs(float64(*cond.WindGustKmph-36.0)) > 1e-4 {
			t.Errorf("got WindGustKmph %v, want 36.0", cond.WindGustKmph)
		}
		if cond.WinddirDegree == nil || *cond.WinddirDegree != 180 {
			t.Errorf("got WinddirDegree %v, want 180", cond.WinddirDegree)
		}
		if cond.PrecipM == nil || math.Abs(float64(*cond.PrecipM-0.0025)) > 1e-6 {
			t.Errorf("got PrecipM %v, want 0.0025", cond.PrecipM)
		}
	})

	t.Run("hourly conditions", func(t *testing.T) {
		hr := weatherXuHourlyData{
			ForecastStart:       1700003600,
			Temperature:         18.0,
			ApparentTemperature: 17.5,
			Humidity:            0.80,
			Visibility:          8500,
			WindSpeed:           4.0, // m/s -> 14.4 km/h
			WindGust:            8.0, // m/s -> 28.8 km/h
			WindDirection:       270,
			PrecipIntensity:     1.5, // mm/h -> 0.0015 m/h
			PrecipProbability:   0.45,
			Icon:                "light_rain",
		}
		cond := cfg.parseCurCondHourly(hr)
		if cond.Code != iface.CodeLightShowers {
			t.Errorf("got code %v, want %v", cond.Code, iface.CodeLightShowers)
		}
		if cond.WindspeedKmph == nil || math.Abs(float64(*cond.WindspeedKmph-14.4)) > 1e-4 {
			t.Errorf("got WindspeedKmph %v, want 14.4", cond.WindspeedKmph)
		}
		if cond.WindGustKmph == nil || math.Abs(float64(*cond.WindGustKmph-28.8)) > 1e-4 {
			t.Errorf("got WindGustKmph %v, want 28.8", cond.WindGustKmph)
		}
		if cond.PrecipM == nil || math.Abs(float64(*cond.PrecipM-0.0015)) > 1e-6 {
			t.Errorf("got PrecipM %v, want 0.0015", cond.PrecipM)
		}
		if cond.ChanceOfRainPercent == nil || *cond.ChanceOfRainPercent != 45 {
			t.Errorf("got ChanceOfRainPercent %v, want 45", cond.ChanceOfRainPercent)
		}
	})
}

func TestWeatherXuFetchAndNumdays(t *testing.T) {
	payload := `{
		"success": true,
		"data": {
			"dt": 1700000000,
			"latitude": 21.03,
			"longitude": 105.85,
			"currently": {"temperature": 20, "windSpeed": 2, "windGust": 4, "precipIntensity": 1, "humidity": 0.5, "visibility": 10000, "icon": "clear"},
			"daily": {"data": [
				{"forecastStart": 1700000000, "forecastEnd": 1700086399},
				{"forecastStart": 1700086400, "forecastEnd": 1700172799},
				{"forecastStart": 1700172800, "forecastEnd": 1700259199}
			]},
			"hourly": {"data": [
				{"forecastStart": 1700003600, "temperature": 21, "icon": "clear"},
				{"forecastStart": 1700090000, "temperature": 22, "icon": "clear"},
				{"forecastStart": 1700176400, "temperature": 23, "icon": "clear"}
			]}
		}
	}`

	var gotAPIKey, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAPIKey = r.Header.Get("X-API-KEY")
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	keyFile := filepath.Join(t.TempDir(), "weatherxu.key")
	if err := os.WriteFile(keyFile, []byte("secret-from-file\n"), 0600); err != nil {
		t.Fatalf("failed to write temp key file: %v", err)
	}

	for _, tc := range []struct {
		numdays int
		wantLen int
	}{
		{numdays: 0, wantLen: 0},
		{numdays: 1, wantLen: 1},
		{numdays: 2, wantLen: 2},
	} {
		cfg := &weatherXuConfig{
			apiKeyFile: keyFile,
			baseURI:    srv.URL + "?%s&units=metric",
		}
		data, err := cfg.Fetch("21.03,105.85", tc.numdays)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotAPIKey != "secret-from-file" {
			t.Errorf("got X-API-KEY %q, want %q", gotAPIKey, "secret-from-file")
		}
		if !strings.Contains(gotQuery, "units=metric") {
			t.Errorf("expected units=metric in query %q", gotQuery)
		}
		if len(data.Forecast) != tc.wantLen {
			t.Errorf("numdays=%d: got %d forecast days, want %d", tc.numdays, len(data.Forecast), tc.wantLen)
		}
	}
}

func TestWeatherXuFetchErrors(t *testing.T) {
	t.Run("non-2xx HTTP status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("invalid api key"))
		}))
		defer srv.Close()

		cfg := &weatherXuConfig{apiKey: "bad-key"}
		_, err := cfg.fetch(srv.URL)
		if err == nil {
			t.Fatal("expected error for 401 status, got nil")
		}
		if !strings.Contains(err.Error(), "401") {
			t.Errorf("expected status code in error, got %q", err.Error())
		}
	})

	t.Run("success false API error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":false,"error":{"statusCode":400,"message":"bad coordinates"}}`))
		}))
		defer srv.Close()

		cfg := &weatherXuConfig{apiKey: "some-key"}
		_, err := cfg.fetch(srv.URL)
		if err == nil {
			t.Fatal("expected error for success=false, got nil")
		}
		if !strings.Contains(err.Error(), "bad coordinates") {
			t.Errorf("expected API message in error, got %q", err.Error())
		}
	})
}
