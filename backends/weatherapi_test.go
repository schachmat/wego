package backends

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestWeatherAPIParseCurrentAndNilFields(t *testing.T) {
	c := &weatherapiConfig{}

	cur := weatherapiCurrent{
		TempC:         floatPtr(20),
		FeelsLikeC:    floatPtr(19),
		Humidity:      intPtr(50),
		WindspeedKmph: floatPtr(15),
		WinddirDegree: intPtr(90),
	}
	cur.Condition.Code = 1000
	cur.Condition.Desc = "Sunny"
	got := c.parseCurrent(cur, time.UTC)
	if got.Code != iface.CodeSunny || *got.WindspeedKmph != 15 || got.ChanceOfRainPercent != nil {
		t.Errorf("unexpected current cond: %+v", got)
	}

	var empty weatherapiCurrent
	empty.Condition.Code = 9999
	gotEmpty := c.parseCurrent(empty, time.UTC)
	if gotEmpty.Code != iface.CodeUnknown || gotEmpty.TempC != nil || gotEmpty.Humidity != nil ||
		gotEmpty.WindspeedKmph != nil || gotEmpty.WinddirDegree != nil || gotEmpty.ChanceOfRainPercent != nil {
		t.Errorf("expected nil optional fields, got %+v", gotEmpty)
	}
}

func TestWeatherAPIFetchFixtureAlertsAndEscaping(t *testing.T) {
	fixture := loadFixture(t, "weatherapi/forecast.json")
	var gotQ, gotEvil, gotAlerts string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQ = r.URL.Query().Get("q")
		gotEvil = r.URL.Query().Get("evil")
		gotAlerts = r.URL.Query().Get("alerts")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := &weatherapiConfig{
		apiKey:  "wa-secret",
		lang:    "en",
		baseURL: srv.URL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s",
	}

	got, err := c.Fetch(context.Background(), "New York&evil=1", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotQ != "New York&evil=1" || gotEvil != "" || gotAlerts != "yes" {
		t.Errorf("unexpected query params: q=%q evil=%q alerts=%q", gotQ, gotEvil, gotAlerts)
	}
	if got.GeoLoc == nil {
		t.Fatal("expected GeoLoc")
	}
	assertApprox(t, "Latitude", got.GeoLoc.Latitude, 40.71)
	assertApprox(t, "Longitude", got.GeoLoc.Longitude, -74.01)
	if got.Current.ChanceOfRainPercent != nil || got.Current.Time.Unix() != 1781524800 {
		t.Errorf("unexpected current time/cor: %+v", got.Current)
	}
	assertApprox(t, "Current.PrecipM", *got.Current.PrecipM, 0.0025)
	assertApprox(t, "Current.VisibleDistM", *got.Current.VisibleDistM, 10000)
	assertApprox(t, "Current.WindGustKmph", *got.Current.WindGustKmph, 24.0)

	if len(got.Forecast) != 1 || len(got.Forecast[0].Slots) != 1 {
		t.Fatalf("unexpected forecast: %+v", got.Forecast)
	}
	astro := got.Forecast[0].Astronomy
	if astro.Sunrise.Hour() != 5 || astro.Sunrise.Minute() != 24 || astro.Sunset.Hour() != 20 || astro.Sunset.Minute() != 29 ||
		astro.Moonrise.Hour() != 6 || astro.Moonrise.Minute() != 10 || !astro.Moonset.IsZero() {
		t.Errorf("unexpected astro: %+v", astro)
	}
	slot := got.Forecast[0].Slots[0]
	assertApprox(t, "slot.PrecipM", *slot.PrecipM, 0.0012)
	assertApprox(t, "slot.VisibleDistM", *slot.VisibleDistM, 8500)
	assertApprox(t, "slot.WindGustKmph", *slot.WindGustKmph, 18.0)

	if len(got.Alerts) != 2 || got.Alerts[0].Title != "Thunderstorm Watch" || got.Alerts[1].Description != "Coastal Advisory" {
		t.Errorf("unexpected alerts: %+v", got.Alerts)
	}

	d0, err := c.Fetch(context.Background(), "New York", 0)
	if err != nil || len(d0.Forecast) != 0 {
		t.Errorf("numdays=0: forecast=%d err=%v", len(d0.Forecast), err)
	}
}

func TestWeatherAPIFetchErrorsRedactSecret(t *testing.T) {
	const secret = "wa-super-secret"
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("error for key " + secret))
		}))
		c := &weatherapiConfig{apiKey: secret, lang: "en", baseURL: srv.URL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s"}
		_, err := c.Fetch(context.Background(), "London", 1)
		srv.Close()
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Fatalf("status %d unexpected error: %v", status, err)
		}
	}

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	}))
	defer badSrv.Close()
	c := &weatherapiConfig{apiKey: secret, lang: "en", baseURL: badSrv.URL + "/?key=%s&q=%s&days=%s&lang=%s"}
	if _, err := c.Fetch(context.Background(), "London", 1); err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("malformed JSON unexpected error: %v", err)
	}
}

func TestWeatherAPIDayDateNegativeUTCOffset(t *testing.T) {
	// WeatherAPI returns date_epoch as UTC midnight for the forecast day
	// (2026-06-15T00:00:00Z = 1781481600), which is 2026-06-14 20:00 in
	// America/New_York. Day.Date must preserve the local calendar date
	// "2026-06-15" rather than shifting back to June 14.
	payload := `{
		"location": {
			"name": "New York",
			"country": "United States of America",
			"lat": 40.71,
			"lon": -74.01,
			"tz_id": "America/New_York"
		},
		"current": {
			"last_updated_epoch": 1781524800,
			"temp_c": 22.0,
			"condition": {"code": 1000, "text": "Sunny"}
		},
		"forecast": {
			"forecastday": [
				{
					"date": "2026-06-15",
					"date_epoch": 1781481600,
					"astro": {"sunrise": "05:24 AM", "sunset": "08:29 PM"},
					"hour": [
						{"time_epoch": 1781524800, "temp_c": 22.0, "condition": {"code": 1000, "text": "Sunny"}}
					]
				},
				{
					"date": "",
					"date_epoch": 1781611200,
					"hour": []
				}
			]
		}
	}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	c := &weatherapiConfig{
		apiKey:  "wa-key",
		baseURL: srv.URL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s",
	}
	got, err := c.Fetch(context.Background(), "New York", 2)
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if len(got.Forecast) != 2 {
		t.Fatalf("expected 2 forecast days, got %d", len(got.Forecast))
	}

	d0 := got.Forecast[0]
	if gotDate := d0.Date.Format("2006-01-02"); gotDate != "2026-06-15" {
		t.Errorf("day 0 Date = %s (%v), want 2026-06-15", gotDate, d0.Date)
	}
	if d0.Date.Location().String() != "America/New_York" {
		t.Errorf("day 0 Location = %q, want America/New_York", d0.Date.Location())
	}
	if gotSunrise := d0.Astronomy.Sunrise.Format("2006-01-02 15:04"); gotSunrise != "2026-06-15 05:24" {
		t.Errorf("day 0 Sunrise = %s, want 2026-06-15 05:24", gotSunrise)
	}

	// Fallback to date_epoch when date string is empty.
	d1 := got.Forecast[1]
	if d1.Date.IsZero() || d1.Date.Unix() != 1781611200 {
		t.Errorf("day 1 fallback Date = %v (unix %d), want unix 1781611200", d1.Date, d1.Date.Unix())
	}
}

func TestWeatherAPIParseDailyAstronomy(t *testing.T) {
	loc := time.FixedZone("UTC+10", 10*60*60)
	day := weatherapiForecastDay{
		// The forecast date falls on June 15 in the local time zone.
		DateEpoch: time.Date(2026, 6, 14, 16, 0, 0, 0, time.UTC).Unix(),
		Astro: astroTimes{
			Sunrise:  "6:12 AM",
			Sunset:   "05:47 PM",
			Moonrise: "12:00 AM",
			Moonset:  "12:00 PM",
		},
	}

	c := &weatherapiConfig{}
	got := c.parseDaily([]weatherapiForecastDay{day}, 1, loc)
	if len(got) != 1 {
		t.Fatalf("got %d forecast days, want 1", len(got))
	}
	want := iface.Astro{
		Sunrise:  time.Date(2026, 6, 15, 6, 12, 0, 0, loc),
		Sunset:   time.Date(2026, 6, 15, 17, 47, 0, 0, loc),
		Moonrise: time.Date(2026, 6, 15, 0, 0, 0, 0, loc),
		Moonset:  time.Date(2026, 6, 15, 12, 0, 0, 0, loc),
	}
	if got[0].Astronomy != want {
		t.Errorf("Astronomy = %+v, want %+v", got[0].Astronomy, want)
	}
}
