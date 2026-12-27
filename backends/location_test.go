package backends

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestIsLatLonAndParseLatLon(t *testing.T) {
	for _, valid := range []string{"40.748,-73.985", "52,13", "-33.8688,151.2093", " 59.91,10.75 ", "-90,-180", "90,180"} {
		if !isLatLon(valid) {
			t.Errorf("expected isLatLon(%q) == true", valid)
		}
	}
	for _, invalid := range []string{
		"Paris", "Los Angeles", "", ",", "1,", "48.85,", ",2.35", "48.85, 2.35",
		"91,0", "-91,0", "0,181", "0,-181", "NaN,0", "Inf,0", "0,-Inf", "1e1,20", "1_0,20",
	} {
		if isLatLon(invalid) {
			t.Errorf("expected isLatLon(%q) == false", invalid)
		}
	}

	q, err := latLonQuery("48.8566,2.3522", "latitude", "longitude")
	if err != nil || q != "latitude=48.8566&longitude=2.3522" {
		t.Errorf("latLonQuery valid: got (%q, %v)", q, err)
	}
	if _, err := latLonQuery("bad", "lat", "lon"); err == nil {
		t.Error("expected error for invalid latLonQuery input")
	}
}

func TestGeocodeLocationAndCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Query().Get("name") {
		case "Los Angeles":
			_, _ = w.Write([]byte(`{"results":[{"name":"Los Angeles","country_code":"US","latitude":34.0522,"longitude":-118.2437}]}`))
		case "NoCountry":
			_, _ = w.Write([]byte(`{"results":[{"name":"Nowhere","latitude":1.0,"longitude":2.0}]}`))
		case "UnknownCity":
			_, _ = w.Write([]byte(`{"results":[]}`))
		case "ServerError":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte(`{"results":[]}`))
		}
	}))
	defer srv.Close()

	origURI, origCache := geocodeURI, geocodeCacheDir
	geocodeURI = srv.URL + "?name=%s"
	geocodeCacheDir = t.TempDir()
	defer func() {
		geocodeURI = origURI
		geocodeCacheDir = origCache
	}()

	// First lookup hits HTTP server.
	lat, lon, name, err := GeocodeLocation(context.Background(), "Los Angeles")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertApprox(t, "lat", lat, 34.0522)
	assertApprox(t, "lon", lon, -118.2437)
	if name != "Los Angeles, US" {
		t.Errorf("displayName: got %q, want %q", name, "Los Angeles, US")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", got)
	}

	// Second lookup (case-insensitive) hits disk cache.
	lat2, lon2, name2, err := GeocodeLocation(context.Background(), "los angeles")
	if err != nil {
		t.Fatalf("unexpected cached error: %v", err)
	}
	assertApprox(t, "cached lat", lat2, 34.0522)
	assertApprox(t, "cached lon", lon2, -118.2437)
	if name2 != "Los Angeles, US" {
		t.Errorf("cached displayName: got %q, want %q", name2, "Los Angeles, US")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected cache hit (still 1 HTTP call), got %d", got)
	}

	// Raw coordinates skip HTTP completely.
	coords, disp, err := ResolveLatLon(context.Background(), "40.748,-73.985")
	if err != nil || coords != "40.748,-73.985" || disp != "40.748,-73.985" {
		t.Errorf("ResolveLatLon raw coords: got (%q, %q, %v)", coords, disp, err)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 0 HTTP calls for raw coords, got %d", got)
	}

	// Result without country_code uses plain name.
	if _, _, plainName, err := GeocodeLocation(context.Background(), "NoCountry"); err != nil || plainName != "Nowhere" {
		t.Errorf("NoCountry: got (%q, %v), want (%q, nil)", plainName, err, "Nowhere")
	}

	// Empty results, non-200 status, and empty input return errors.
	if _, _, _, err := GeocodeLocation(context.Background(), "UnknownCity"); err == nil {
		t.Error("expected error for empty geocode results")
	}
	if _, _, _, err := GeocodeLocation(context.Background(), "ServerError"); err == nil {
		t.Error("expected error for non-200 geocode status")
	}
	if _, _, _, err := GeocodeLocation(context.Background(), "   "); err == nil {
		t.Error("expected error for empty location")
	}
}

func TestGeocodeIntegrationOpenMeteoAndYrNo(t *testing.T) {
	stubTimezone(t, "Europe/Oslo")
	geoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("name") {
		case "Paris":
			_, _ = w.Write([]byte(`{"results":[{"name":"Paris","country_code":"FR","latitude":48.8566,"longitude":2.3522}]}`))
		case "Oslo":
			_, _ = w.Write([]byte(`{"results":[{"name":"Oslo","country_code":"NO","latitude":59.9139,"longitude":10.7522}]}`))
		default:
			_, _ = w.Write([]byte(`{"results":[]}`))
		}
	}))
	defer geoSrv.Close()

	origGeoURI, origCache := geocodeURI, geocodeCacheDir
	geocodeURI = geoSrv.URL + "?name=%s"
	geocodeCacheDir = t.TempDir()
	defer func() {
		geocodeURI = origGeoURI
		geocodeCacheDir = origCache
	}()

	var omQuery string
	omSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		omQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"latitude":48.8566,"longitude":2.3522,"current":{"time":1700000000,"temperature_2m":15,"weather_code":0},"hourly":{"time":[],"weather_code":[]}}`))
	}))
	defer omSrv.Close()

	omData, err := (&openmeteoConfig{baseURL: omSrv.URL + "?"}).Fetch(context.Background(), "Paris", 1)
	if err != nil {
		t.Fatalf("openmeteo Fetch(Paris) error: %v", err)
	}
	if !strings.Contains(omQuery, "latitude=48.8566&longitude=2.3522") {
		t.Errorf("expected geocoded coords in openmeteo query, got %q", omQuery)
	}
	if omData.Location != "Paris, FR" || omData.Current.Code != iface.CodeSunny {
		t.Errorf("unexpected openmeteo data: location=%q code=%v", omData.Location, omData.Current.Code)
	}

	var yrQuery string
	yrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		yrQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"properties":{"timeseries":[{"time":"2026-06-01T12:00:00Z","data":{"instant":{"details":{"air_temperature":14}},"next_1_hours":{"summary":{"symbol_code":"clearsky_day"}}}}]}}`))
	}))
	defer yrSrv.Close()

	yrData, err := (&yrnoConfig{userAgent: "wego-test/1.0", baseURL: yrSrv.URL + "?%s"}).Fetch(context.Background(), "Oslo", 1)
	if err != nil {
		t.Fatalf("yrno Fetch(Oslo) error: %v", err)
	}
	if !strings.Contains(yrQuery, "lat=59.9139&lon=10.7522") {
		t.Errorf("expected geocoded coords in yrno query, got %q", yrQuery)
	}
	if yrData.Location != "Oslo, NO" || yrData.Current.Code != iface.CodeSunny {
		t.Errorf("unexpected yrno data: location=%q code=%v", yrData.Location, yrData.Current.Code)
	}
}

func TestGeocodeCacheDefaultDir(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmpDir)

	origCache := geocodeCacheDir
	geocodeCacheDir = ""
	defer func() { geocodeCacheDir = origCache }()

	p := geocodeCachePath("Paris")
	wantDir := filepath.Join(tmpDir, "wego")
	if filepath.Dir(p) != wantDir {
		t.Fatalf("geocodeCachePath dir: got %q, want %q", filepath.Dir(p), wantDir)
	}
	base := filepath.Base(p)
	if !strings.HasPrefix(base, "wego-geocode-") || !strings.HasSuffix(base, ".json") {
		t.Fatalf("unexpected cache filename: %q", base)
	}

	want := geocodeCacheEntry{
		Expires:     time.Now().Add(time.Hour),
		Lat:         48.8566,
		Lon:         2.3522,
		DisplayName: "Paris, FR",
	}
	saveGeocodeCache(p, want)

	got, ok := loadGeocodeCache(p)
	if !ok {
		t.Fatalf("expected cache file created at %q to load successfully", p)
	}
	if got.DisplayName != want.DisplayName {
		t.Errorf("DisplayName: got %q, want %q", got.DisplayName, want.DisplayName)
	}
}

func TestResolveTimezoneCacheAndFallback(t *testing.T) {
	requests := stubTimezone(t, "Asia/Kathmandu")
	for _, coords := range []string{"27.7172,85.324", "27.6883,85.3491"} {
		if loc := ResolveTimezone(context.Background(), coords); loc.String() != "Asia/Kathmandu" {
			t.Errorf("got %v, want Asia/Kathmandu", loc)
		}
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("got %d requests, want 1 (second lookup from the cache)", got)
	}

	timezoneURI = "http://127.0.0.1:0/?%s"
	var loc *time.Location
	logged := captureLogOutput(t, func() {
		loc = ResolveTimezone(context.Background(), "34.05,-118.24")
	})
	if loc != time.UTC || !strings.Contains(logged, "time zone") {
		t.Errorf("failed lookup: got %v, log %q", loc, logged)
	}
}

// The columns of a day are picked by the hour of its slots, so slots and days
// have to be in the time of the place and not in UTC.
func TestUTCOnlyBackendsUseLocalTime(t *testing.T) {
	// 2026-12-20 18:00 to 2026-12-22 17:00 in Los Angeles
	start := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC)
	var yrno, smhi []string
	for h := range 48 {
		ts := start.Add(time.Duration(h) * time.Hour).Format(time.RFC3339)
		yrno = append(yrno, fmt.Sprintf(`{"time":%q,"data":{"instant":{"details":{"air_temperature":%d}}}}`, ts, h))
		smhi = append(smhi, fmt.Sprintf(`{"time":%q,"data":{"air_temperature":%d}}`, ts, h))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/yrno") {
			_, _ = fmt.Fprintf(w, `{"properties":{"timeseries":[%s]}}`, strings.Join(yrno, ","))
			return
		}
		_, _ = fmt.Fprintf(w, `{"timeSeries":[%s]}`, strings.Join(smhi, ","))
	}))
	defer srv.Close()
	stubTimezone(t, "America/Los_Angeles")

	for name, backend := range map[string]iface.Backend{
		"yrno": &yrnoConfig{userAgent: "wego-test/1.0", baseURL: srv.URL + "/yrno?%s"},
		"smhi": &smhiConfig{baseURL: srv.URL + "/smhi/%s/%s"},
	} {
		t.Run(name, func(t *testing.T) {
			data, err := backend.Fetch(context.Background(), "34.05,-118.24", 5)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if zone := data.Current.Time.Location().String(); zone != "America/Los_Angeles" {
				t.Errorf("Current.Time is in %s", zone)
			}
			if len(data.Forecast) != 3 {
				t.Fatalf("got %d days, want 3", len(data.Forecast))
			}
			for i, want := range []struct {
				date     string
				slots    int
				noonTemp float32
			}{
				{"2026-12-20", 6, -1},
				{"2026-12-21", 24, 18},
				{"2026-12-22", 18, 42},
			} {
				day := data.Forecast[i]
				if got := day.Date.Format(time.DateOnly); got != want.date || len(day.Slots) != want.slots {
					t.Errorf("day %d: got %s with %d slots, want %s with %d", i, got, len(day.Slots), want.date, want.slots)
				}
				for _, s := range day.Slots {
					if s.Time.Hour() == 12 && *s.TempC != want.noonTemp {
						t.Errorf("%s 12:00: got %v degrees, want %v", want.date, *s.TempC, want.noonTemp)
					}
				}
			}
		})
	}
}
