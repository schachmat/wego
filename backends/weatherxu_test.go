package backends

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestWeatherXuFetchLocations(t *testing.T) {
	geoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer geoSrv.Close()

	origGeoURI, origCache := geocodeURI, geocodeCacheDir
	geocodeURI = geoSrv.URL + "?name=%s"
	geocodeCacheDir = t.TempDir()
	defer func() {
		geocodeURI = origGeoURI
		geocodeCacheDir = origCache
	}()

	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"success":true,"data":{"dt":1700000000,"latitude":21.033333,"longitude":105.849998,"currently":{"icon":"clear"},"daily":{"data":[]},"hourly":{"data":[]}}}`))
	}))
	defer srv.Close()

	cfg := &weatherxuConfig{apiKey: "test-key", baseURL: srv.URL + "?%s&units=metric"}
	if _, err := cfg.Fetch(context.Background(), "21.033333,105.849998", 1); err != nil {
		t.Fatalf("unexpected error for valid coords: %v", err)
	}
	if gotQuery != "lat=21.033333&lon=105.849998&units=metric" {
		t.Errorf("got query %q, want %q", gotQuery, "lat=21.033333&lon=105.849998&units=metric")
	}

	if _, err := cfg.Fetch(context.Background(), "-33,151", 1); err != nil {
		t.Fatalf("unexpected error for negative integer coords: %v", err)
	}
	if gotQuery != "lat=-33&lon=151&units=metric" {
		t.Errorf("got query %q, want %q", gotQuery, "lat=-33&lon=151&units=metric")
	}

	for _, bad := range []string{",", "Hanoi", "21.03,"} {
		if _, err := cfg.Fetch(context.Background(), bad, 1); err == nil {
			t.Errorf("expected error for invalid location %q", bad)
		}
	}
}

func TestWeatherXuUnitConversions(t *testing.T) {
	cfg := &weatherxuConfig{}

	t.Run("current conditions", func(t *testing.T) {
		cur := weatherxuCurrent{
			Temperature:         float64Ptr(22.5),
			ApparentTemperature: float64Ptr(21.0),
			Humidity:            float64Ptr(0.65),
			Visibility:          float64Ptr(10000),
			WindSpeed:           float64Ptr(5.0),  // m/s -> 18.0 km/h
			WindGust:            float64Ptr(10.0), // m/s -> 36.0 km/h
			WindDirection:       float64Ptr(180),
			PrecipIntensity:     float64Ptr(2.5), // mm/h -> 0.0025 m/h
			Icon:                "partly_cloudy",
		}
		cond := cfg.parseCurCond(1700000000, cur, time.UTC)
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
		hr := weatherxuHourlyData{
			ForecastStart:       1700003600,
			Temperature:         float64Ptr(18.0),
			ApparentTemperature: float64Ptr(17.5),
			Humidity:            float64Ptr(0.80),
			Visibility:          float64Ptr(8500),
			WindSpeed:           float64Ptr(4.0), // m/s -> 14.4 km/h
			WindGust:            float64Ptr(8.0), // m/s -> 28.8 km/h
			WindDirection:       float64Ptr(270),
			PrecipIntensity:     float64Ptr(1.5), // mm/h -> 0.0015 m/h
			PrecipProbability:   float64Ptr(0.45),
			Icon:                "light_rain",
		}
		cond := cfg.parseCurCondHourly(hr, time.UTC)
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

	t.Run("omitted optional fields stay nil", func(t *testing.T) {
		cur := cfg.parseCurCond(1700000000, weatherxuCurrent{Icon: "clear"}, time.UTC)
		if cur.TempC != nil || cur.FeelsLikeC != nil || cur.Humidity != nil ||
			cur.VisibleDistM != nil || cur.WindspeedKmph != nil || cur.WindGustKmph != nil ||
			cur.WinddirDegree != nil || cur.PrecipM != nil {
			t.Errorf("expected nil optional fields on current, got %+v", cur)
		}
		hr := cfg.parseCurCondHourly(weatherxuHourlyData{ForecastStart: 1700003600, Icon: "clear"}, time.UTC)
		if hr.TempC != nil || hr.FeelsLikeC != nil || hr.Humidity != nil ||
			hr.VisibleDistM != nil || hr.WindspeedKmph != nil || hr.WindGustKmph != nil ||
			hr.WinddirDegree != nil || hr.PrecipM != nil || hr.ChanceOfRainPercent != nil {
			t.Errorf("expected nil optional fields on hourly, got %+v", hr)
		}
	})
}

func TestWeatherXuFetchAndNumdays(t *testing.T) {
	payload := loadFixture(t, "weatherxu/forecast.json")

	var gotAPIKey, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAPIKey = r.Header.Get("X-API-KEY")
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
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
		{numdays: 3, wantLen: 3},
	} {
		cfg := &weatherxuConfig{
			apiKeyFile: keyFile,
			baseURL:    srv.URL + "?%s&units=metric",
		}
		data, err := cfg.Fetch(context.Background(), "21.03,105.85", tc.numdays)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotAPIKey != "secret-from-file" {
			t.Errorf("got X-API-KEY %q, want %q", gotAPIKey, "secret-from-file")
		}
		if !strings.Contains(gotQuery, "units=metric") {
			t.Errorf("expected units=metric in query %q", gotQuery)
		}
		if data.Current.Time.Location().String() != "Asia/Ho_Chi_Minh" {
			t.Errorf("expected Asia/Ho_Chi_Minh timezone, got %s", data.Current.Time.Location())
		}
		if len(data.Forecast) != tc.wantLen {
			t.Errorf("numdays=%d: got %d forecast days, want %d", tc.numdays, len(data.Forecast), tc.wantLen)
		}
		if tc.wantLen >= 1 {
			if !data.Forecast[0].Astronomy.Sunrise.Equal(time.Unix(1700003000, 0)) {
				t.Errorf("day 0 sunrise mismatch: %v", data.Forecast[0].Astronomy.Sunrise)
			}
			if !data.Forecast[0].Astronomy.Sunset.Equal(time.Unix(1700043000, 0)) {
				t.Errorf("day 0 sunset mismatch: %v", data.Forecast[0].Astronomy.Sunset)
			}
		}
		if tc.wantLen >= 3 {
			if !data.Forecast[2].Astronomy.Sunrise.IsZero() || !data.Forecast[2].Astronomy.Sunset.IsZero() {
				t.Errorf("expected zero sunrise/sunset for 0 timestamps, got %+v", data.Forecast[2].Astronomy)
			}
		}
	}

	if loc := weatherxuLocation("", 3600); loc.String() != "" {
		_, off := time.Unix(0, 0).In(loc).Zone()
		if off != 3600 {
			t.Errorf("expected offset 3600, got %d", off)
		}
	}
	if loc := weatherxuLocation("No/SuchZone", 0); loc != time.UTC {
		t.Errorf("expected UTC fallback, got %v", loc)
	}
}

func TestWeatherXuFetchErrors(t *testing.T) {
	t.Run("non-2xx HTTP status redacts API key", func(t *testing.T) {
		const secret = "bad-key-secret"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("invalid api key " + secret))
		}))
		defer srv.Close()

		cfg := &weatherxuConfig{}
		_, err := cfg.fetch(context.Background(), srv.URL+"?key="+secret, secret)
		if err == nil {
			t.Fatal("expected error for 401 status, got nil")
		}
		if !strings.Contains(err.Error(), "401") {
			t.Errorf("expected status code in error, got %q", err.Error())
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret leaked in error: %q", err.Error())
		}
	})

	t.Run("success false API error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":false,"error":{"statusCode":400,"message":"bad coordinates"}}`))
		}))
		defer srv.Close()

		cfg := &weatherxuConfig{}
		_, err := cfg.fetch(context.Background(), srv.URL, "some-key")
		if err == nil {
			t.Fatal("expected error for success=false, got nil")
		}
		if !strings.Contains(err.Error(), "bad coordinates") {
			t.Errorf("expected API message in error, got %q", err.Error())
		}
	})
}

func float64Ptr(v float64) *float64 { return &v }
