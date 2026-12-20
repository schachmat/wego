package backends

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/schachmat/wego/iface"
)

func float32Ptr(v float32) *float32 { return &v }

func TestParseYrNoLocation(t *testing.T) {
	tests := []struct {
		name      string
		location  string
		wantLat   float32
		wantLon   float32
		wantQuery string
		wantErr   bool
	}{
		{
			name:      "valid positive coordinates",
			location:  "59.91,10.75",
			wantLat:   59.91,
			wantLon:   10.75,
			wantQuery: "lat=59.91&lon=10.75",
		},
		{
			name:      "valid negative integer coordinates",
			location:  "-33,151",
			wantLat:   -33,
			wantLon:   151,
			wantQuery: "lat=-33&lon=151",
		},
		{
			name:     "empty comma rejected",
			location: ",",
			wantErr:  true,
		},
		{
			name:     "city name rejected",
			location: "Oslo",
			wantErr:  true,
		},
		{
			name:     "missing longitude rejected",
			location: "59.91,",
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lat, lon, query, err := parseYrNoLocation(tc.location)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tc.location)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.location, err)
			}
			if lat != tc.wantLat || lon != tc.wantLon || query != tc.wantQuery {
				t.Fatalf("got (%v, %v, %q), want (%v, %v, %q)", lat, lon, query, tc.wantLat, tc.wantLon, tc.wantQuery)
			}
		})
	}
}

func TestYrNoParseCond(t *testing.T) {
	cfg := &yrNoConfig{}

	t.Run("next_1_hours preferred", func(t *testing.T) {
		var entry timeSeriesEntry
		entry.Dt = "2026-12-20T12:00:00Z"
		entry.Data.Instant.Details.TempC = float32Ptr(10)
		entry.Data.Instant.Details.RelativeHumidity = float32Ptr(80)
		entry.Data.Instant.Details.WindSpeed = float32Ptr(5)
		entry.Data.Instant.Details.WindFromDirection = float32Ptr(180)
		entry.Data.NextOneHour = &yrNoPeriod{}
		entry.Data.NextOneHour.Summary.SymbolCode = "rainshowers_day"
		entry.Data.NextOneHour.Details.Precipitation = float32Ptr(1.2)
		entry.Data.NextSixHours = &yrNoPeriod{}
		entry.Data.NextSixHours.Summary.SymbolCode = "clearsky_day"
		entry.Data.NextSixHours.Details.Precipitation = float32Ptr(6.0)

		cond, err := cfg.parseCond(entry)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.Code != iface.CodeHeavyShowers {
			t.Errorf("got code %v, want %v", cond.Code, iface.CodeHeavyShowers)
		}
		if cond.Desc != "Rain showers" {
			t.Errorf("got desc %q, want %q", cond.Desc, "Rain showers")
		}
		if cond.TempC == nil || *cond.TempC != 10 {
			t.Errorf("got TempC %v, want 10", cond.TempC)
		}
		if cond.Humidity == nil || *cond.Humidity != 80 {
			t.Errorf("got Humidity %v, want 80", cond.Humidity)
		}
		if cond.WindspeedKmph == nil || math.Abs(float64(*cond.WindspeedKmph-18.0)) > 1e-4 {
			t.Errorf("got WindspeedKmph %v, want 18.0", cond.WindspeedKmph)
		}
		if cond.PrecipM == nil || math.Abs(float64(*cond.PrecipM-0.0012)) > 1e-6 {
			t.Errorf("got PrecipM %v, want 0.0012", cond.PrecipM)
		}
	})

	t.Run("next_6_hours fallback divides precip by 6 and 1000", func(t *testing.T) {
		var entry timeSeriesEntry
		entry.Dt = "2026-12-23T12:00:00Z"
		entry.Data.NextSixHours = &yrNoPeriod{}
		entry.Data.NextSixHours.Summary.SymbolCode = "partlycloudy_day"
		entry.Data.NextSixHours.Details.Precipitation = float32Ptr(6.0)

		cond, err := cfg.parseCond(entry)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.Code != iface.CodePartlyCloudy {
			t.Errorf("got code %v, want %v", cond.Code, iface.CodePartlyCloudy)
		}
		if cond.Desc != "Partly cloudy" {
			t.Errorf("got desc %q, want %q", cond.Desc, "Partly cloudy")
		}
		if cond.PrecipM == nil || math.Abs(float64(*cond.PrecipM-0.001)) > 1e-6 {
			t.Errorf("got PrecipM %v, want 0.001", cond.PrecipM)
		}
		if cond.TempC != nil {
			t.Errorf("expected nil TempC when missing, got %v", *cond.TempC)
		}
	})

	t.Run("next_12_hours symbol fallback leaves PrecipM nil", func(t *testing.T) {
		var entry timeSeriesEntry
		entry.Dt = "2026-12-27T12:00:00Z"
		entry.Data.NextTwelveHour = &yrNoPeriod{}
		entry.Data.NextTwelveHour.Summary.SymbolCode = "fog"

		cond, err := cfg.parseCond(entry)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.Code != iface.CodeFog {
			t.Errorf("got code %v, want %v", cond.Code, iface.CodeFog)
		}
		if cond.Desc != "Fog" {
			t.Errorf("got desc %q, want %q", cond.Desc, "Fog")
		}
		if cond.PrecipM != nil {
			t.Errorf("expected nil PrecipM, got %v", *cond.PrecipM)
		}
	})

	t.Run("invalid RFC3339 timestamp returns error", func(t *testing.T) {
		var entry timeSeriesEntry
		entry.Dt = "not-a-timestamp"
		if _, err := cfg.parseCond(entry); err == nil {
			t.Fatal("expected error for invalid timestamp, got nil")
		}
	})
}

func TestYrNoParseDaily(t *testing.T) {
	cfg := &yrNoConfig{}
	entries := []timeSeriesEntry{
		{Dt: "2026-12-20T09:00:00Z"},
		{Dt: "2026-12-20T15:00:00Z"},
		{Dt: "2026-12-21T09:00:00Z"},
		{Dt: "2026-12-22T09:00:00Z"},
	}

	t.Run("includes final day when numdays exceeds available days", func(t *testing.T) {
		days := cfg.parseDaily(entries, 5)
		if len(days) != 3 {
			t.Fatalf("got %d days, want 3", len(days))
		}
		if len(days[0].Slots) != 2 || len(days[1].Slots) != 1 || len(days[2].Slots) != 1 {
			t.Fatalf("unexpected slot counts: %d, %d, %d", len(days[0].Slots), len(days[1].Slots), len(days[2].Slots))
		}
	})

	t.Run("caps output at numdays", func(t *testing.T) {
		days := cfg.parseDaily(entries, 2)
		if len(days) != 2 {
			t.Fatalf("got %d days, want 2", len(days))
		}
	})
}

func TestYrNoFetch(t *testing.T) {
	t.Run("sends User-Agent and decodes response", func(t *testing.T) {
		var gotUA string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotUA = r.Header.Get("User-Agent")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"properties":{"timeseries":[{"time":"2026-12-20T12:00:00Z","data":{"instant":{"details":{"air_temperature":4.5}},"next_1_hours":{"summary":{"symbol_code":"clearsky_day"},"details":{"precipitation_amount":0}}}}]}}`))
		}))
		defer srv.Close()

		cfg := &yrNoConfig{userAgent: "wego-test/1.0 test@example.com"}
		resp, err := cfg.fetch(srv.URL)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotUA != cfg.userAgent {
			t.Errorf("got User-Agent %q, want %q", gotUA, cfg.userAgent)
		}
		if len(resp.Properties.Timeseries) != 1 {
			t.Fatalf("got %d timeseries entries, want 1", len(resp.Properties.Timeseries))
		}
	})

	t.Run("returns error on non-2xx status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("403 Forbidden: missing user agent"))
		}))
		defer srv.Close()

		cfg := &yrNoConfig{}
		_, err := cfg.fetch(srv.URL)
		if err == nil {
			t.Fatal("expected error for 403 status, got nil")
		}
		if !strings.Contains(err.Error(), "403") {
			t.Errorf("expected status code in error, got %q", err.Error())
		}
	})
}
