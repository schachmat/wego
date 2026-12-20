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
