package backends

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWeatherAPIEscapesLocationAndParsesFullFields(t *testing.T) {
	var gotQ, gotEvil string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQ = r.URL.Query().Get("q")
		gotEvil = r.URL.Query().Get("evil")
		_, _ = w.Write([]byte(`{
			"location": {"name": "New York", "country": "US", "lat": 40.71, "lon": -74.01, "tz_id": "UTC"},
			"current": {
				"last_updated_epoch": 1781524800,
				"temp_c": 22.0,
				"feelslike_c": 21.5,
				"humidity": 60,
				"condition": {"code": 1000, "text": "Sunny"},
				"wind_kph": 12.0,
				"gust_kph": 24.0,
				"wind_degree": 180,
				"precip_mm": 2.5,
				"vis_km": 10.0
			},
			"forecast": {
				"forecastday": [
					{
						"date": "2026-06-15",
						"date_epoch": 1781481600,
						"astro": {
							"sunrise": "05:24 AM",
							"sunset": "08:29 PM",
							"moonrise": "06:10 AM",
							"moonset": "No moonset"
						},
						"hour": [
							{
								"time_epoch": 1781524800,
								"temp_c": 22.0,
								"feelslike_c": 21.5,
								"humidity": 55,
								"condition": {"code": 1183, "text": "Light rain"},
								"wind_kph": 10.0,
								"gust_kph": 18.0,
								"wind_degree": 200,
								"chance_of_rain": 40,
								"precip_mm": 1.2,
								"vis_km": 8.5
							}
						]
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	orig := weatherApiURI
	weatherApiURI = srv.URL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s"
	defer func() { weatherApiURI = orig }()

	c := &weatherApiConfig{apiKey: "wa-secret", lang: "en"}
	got, err := c.Fetch("New York&evil=1", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotQ != "New York&evil=1" || gotEvil != "" {
		t.Errorf("query escaping failed: q=%q evil=%q", gotQ, gotEvil)
	}
	if got.GeoLoc == nil {
		t.Fatal("expected GeoLoc to be populated")
	}
	assertApprox(t, "Latitude", got.GeoLoc.Latitude, 40.71)
	assertApprox(t, "Longitude", got.GeoLoc.Longitude, -74.01)

	if got.Current.ChanceOfRainPercent != nil {
		t.Errorf("expected nil Current.ChanceOfRainPercent, got %d", *got.Current.ChanceOfRainPercent)
	}
	if got.Current.Time.IsZero() || got.Current.Time.Unix() != 1781524800 {
		t.Errorf("Current.Time: got %v, want unix 1781524800", got.Current.Time)
	}
	assertApprox(t, "Current.PrecipM", *got.Current.PrecipM, 0.0025)
	assertApprox(t, "Current.VisibleDistM", *got.Current.VisibleDistM, 10000)
	assertApprox(t, "Current.WindGustKmph", *got.Current.WindGustKmph, 24.0)

	if len(got.Forecast) != 1 || len(got.Forecast[0].Slots) != 1 {
		t.Fatalf("unexpected forecast shape: %+v", got.Forecast)
	}
	astro := got.Forecast[0].Astronomy
	if astro.Sunrise.Hour() != 5 || astro.Sunrise.Minute() != 24 {
		t.Errorf("Sunrise: got %v, want 05:24", astro.Sunrise)
	}
	if astro.Sunset.Hour() != 20 || astro.Sunset.Minute() != 29 {
		t.Errorf("Sunset: got %v, want 20:29", astro.Sunset)
	}
	if astro.Moonrise.Hour() != 6 || astro.Moonrise.Minute() != 10 {
		t.Errorf("Moonrise: got %v, want 06:10", astro.Moonrise)
	}
	if !astro.Moonset.IsZero() {
		t.Errorf("Moonset: got %v, want zero time for 'No moonset'", astro.Moonset)
	}

	slot := got.Forecast[0].Slots[0]
	assertApprox(t, "slot.PrecipM", *slot.PrecipM, 0.0012)
	assertApprox(t, "slot.VisibleDistM", *slot.VisibleDistM, 8500)
	assertApprox(t, "slot.WindGustKmph", *slot.WindGustKmph, 18.0)
}

func TestWeatherAPINon2xxRedactsAPIKey(t *testing.T) {
	const secret = "wa-super-secret"
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("error for key " + secret))
		}))
		orig := weatherApiURI
		weatherApiURI = srv.URL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s"

		c := &weatherApiConfig{apiKey: secret, lang: "en"}
		_, err := c.Fetch("London", 1)

		weatherApiURI = orig
		srv.Close()

		if err == nil {
			t.Fatalf("status %d: expected error", status)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("status %d: secret leaked in error: %v", status, err)
		}
	}
}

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
