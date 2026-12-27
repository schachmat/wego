package backends

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestYrNoParseCond(t *testing.T) {
	cfg := &yrnoConfig{}

	t.Run("next_1_hours preferred", func(t *testing.T) {
		var entry yrnoEntry
		entry.Dt = "2026-12-20T12:00:00Z"
		entry.Data.Instant.Details.TempC = floatPtr(10)
		entry.Data.Instant.Details.RelativeHumidity = floatPtr(80)
		entry.Data.Instant.Details.WindSpeed = floatPtr(5)
		entry.Data.Instant.Details.WindFromDirection = floatPtr(180)
		entry.Data.NextOneHour = &yrnoPeriod{}
		entry.Data.NextOneHour.Summary.SymbolCode = "rainshowers_day"
		entry.Data.NextOneHour.Details.Precipitation = floatPtr(1.2)
		entry.Data.NextSixHours = &yrnoPeriod{}
		entry.Data.NextSixHours.Summary.SymbolCode = "clearsky_day"
		entry.Data.NextSixHours.Details.Precipitation = floatPtr(6.0)

		cond, err := cfg.parseCond(entry)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.Code != iface.CodeHeavyShowers || cond.Desc != "Rain showers" {
			t.Errorf("got (%v, %q)", cond.Code, cond.Desc)
		}
		assertApprox(t, "TempC", *cond.TempC, 10)
		if *cond.Humidity != 80 {
			t.Errorf("Humidity: got %d", *cond.Humidity)
		}
		assertApprox(t, "WindspeedKmph", *cond.WindspeedKmph, 18.0)
		if math.Abs(float64(*cond.PrecipM-0.0012)) > 1e-6 {
			t.Errorf("PrecipM: got %v, want 0.0012", *cond.PrecipM)
		}
	})

	t.Run("next_6_hours fallback divides precip by 6 and 1000", func(t *testing.T) {
		var entry yrnoEntry
		entry.Dt = "2026-12-23T12:00:00Z"
		entry.Data.NextSixHours = &yrnoPeriod{}
		entry.Data.NextSixHours.Summary.SymbolCode = "partlycloudy_day"
		entry.Data.NextSixHours.Details.Precipitation = floatPtr(6.0)

		cond, err := cfg.parseCond(entry)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.Code != iface.CodePartlyCloudy || cond.Desc != "Partly cloudy" || cond.TempC != nil {
			t.Errorf("unexpected cond: %+v", cond)
		}
		if math.Abs(float64(*cond.PrecipM-0.001)) > 1e-6 {
			t.Errorf("PrecipM: got %v, want 0.001", *cond.PrecipM)
		}
	})

	t.Run("next_12_hours symbol fallback leaves PrecipM nil", func(t *testing.T) {
		var entry yrnoEntry
		entry.Dt = "2026-12-27T12:00:00Z"
		entry.Data.NextTwelveHour = &yrnoPeriod{}
		entry.Data.NextTwelveHour.Summary.SymbolCode = "fog"

		cond, err := cfg.parseCond(entry)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.Code != iface.CodeFog || cond.Desc != "Fog" || cond.PrecipM != nil {
			t.Errorf("unexpected cond: %+v", cond)
		}
	})

	t.Run("invalid RFC3339 timestamp returns error", func(t *testing.T) {
		if _, err := cfg.parseCond(yrnoEntry{Dt: "not-a-timestamp"}); err == nil {
			t.Fatal("expected error for invalid timestamp")
		}
	})
}

func TestYrNoParseDaily(t *testing.T) {
	cfg := &yrnoConfig{}
	entries := []yrnoEntry{
		{Dt: "2026-12-20T09:00:00Z"},
		{Dt: "2026-12-20T15:00:00Z"},
		{Dt: "2026-12-21T09:00:00Z"},
		{Dt: "2026-12-22T09:00:00Z"},
	}

	days := cfg.parseDaily(entries, 5, time.UTC)
	if len(days) != 3 || len(days[0].Slots) != 2 || len(days[1].Slots) != 1 || len(days[2].Slots) != 1 {
		t.Fatalf("unexpected days: %+v", days)
	}
	if capped := cfg.parseDaily(entries, 2, time.UTC); len(capped) != 2 {
		t.Fatalf("capped: got %d, want 2", len(capped))
	}
}

func TestYrNoFetchEndToEndAndErrors(t *testing.T) {
	stubTimezone(t, "Europe/Oslo")
	fixture := loadFixture(t, "yrno/forecast.json")
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := &yrnoConfig{userAgent: "wego-test/1.0", baseURL: srv.URL + "?%s"}
	d0, err := c.Fetch(context.Background(), "59.91,10.75", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotUA != "wego-test/1.0" || d0.GeoLoc == nil || d0.Current.Code != iface.CodeSunny || len(d0.Forecast) != 0 {
		t.Errorf("unexpected d0: ua=%q geoloc=%v code=%v forecast=%d", gotUA, d0.GeoLoc, d0.Current.Code, len(d0.Forecast))
	}
	d2, err := c.Fetch(context.Background(), "59.91,10.75", 2)
	if err != nil || len(d2.Forecast) != 2 {
		t.Fatalf("d2: len=%d err=%v", len(d2.Forecast), err)
	}

	t.Run("returns error on non-2xx status", func(t *testing.T) {
		errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("403 Forbidden: missing user agent"))
		}))
		defer errSrv.Close()

		if _, err := (&yrnoConfig{}).fetch(context.Background(), errSrv.URL); err == nil || !strings.Contains(err.Error(), "403") {
			t.Fatalf("expected 403 error, got %v", err)
		}
	})
}
