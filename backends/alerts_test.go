package backends

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWeatherAPIAlerts(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{
			"location": {"name": "Miami", "country": "US"},
			"current": {"temp_c": 28, "condition": {"code": 1087, "text": "Thunder"}},
			"alerts": {
				"alert": [
					{
						"headline": "Severe Thunderstorm Watch",
						"severity": "Severe",
						"event": "Thunderstorm Watch",
						"desc": "Strong winds expected.",
						"expires": "2026-06-15T20:00:00Z"
					},
					{
						"headline": "Coastal Advisory",
						"severity": "Minor"
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	orig := weatherApiURI
	weatherApiURI = srv.URL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s"
	defer func() { weatherApiURI = orig }()

	data, err := (&weatherApiConfig{apiKey: "test-key", lang: "en"}).Fetch("Miami", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(gotQuery, "alerts=yes") {
		t.Errorf("expected alerts=yes in query, got %q", gotQuery)
	}
	if len(data.Alerts) != 2 {
		t.Fatalf("expected 2 alerts, got %d", len(data.Alerts))
	}
	if data.Alerts[0].Title != "Thunderstorm Watch" || data.Alerts[0].Severity != "Severe" || data.Alerts[0].Description != "Strong winds expected." {
		t.Errorf("unexpected first alert: %+v", data.Alerts[0])
	}
	if data.Alerts[0].Expires.IsZero() {
		t.Error("expected parsed Expires timestamp")
	}
	if data.Alerts[1].Title != "Coastal Advisory" || data.Alerts[1].Description != "Coastal Advisory" {
		t.Errorf("expected headline fallback on second alert, got %+v", data.Alerts[1])
	}
}

func TestPirateWeatherAlerts(t *testing.T) {
	alerts := parsePirateweatherAlerts([]pirateweatherAlert{
		{
			Title:       "Winter Storm Warning",
			Severity:    "warning",
			Description: "Heavy snow tonight.",
			Expires:     1781553600,
			URI:         "https://alerts.weather.gov/123",
		},
	})
	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert, got %d", len(alerts))
	}
	a := alerts[0]
	if a.Title != "Winter Storm Warning" || a.Severity != "warning" || a.URI != "https://alerts.weather.gov/123" {
		t.Errorf("unexpected alert: %+v", a)
	}
	if !a.Expires.Equal(time.Unix(1781553600, 0)) {
		t.Errorf("Expires mismatch: got %v", a.Expires)
	}
	if parsePirateweatherAlerts(nil) != nil {
		t.Error("expected nil for empty alerts")
	}
}

func TestCaiyunAlertsAndSeverity(t *testing.T) {
	cases := map[string]string{
		"01":   "Advisory",
		"0202": "Watch",
		"0903": "Warning",
		"1204": "Extreme",
		"0999": "",
		"x":    "",
	}
	for code, want := range cases {
		if got := caiyunAlertSeverity(code); got != want {
			t.Errorf("caiyunAlertSeverity(%q) = %q, want %q", code, got, want)
		}
	}

	raw := []byte(`{
		"status": "ok",
		"timezone": "UTC",
		"result": {
			"alert": {
				"content": [{
					"code": "0903",
					"title": "Heavy Rain Warning",
					"description": "Expect heavy rainfall."
				}]
			},
			"realtime": {"temperature": 20, "skycon": "HEAVY_RAIN", "wind": {}, "precipitation": {"local": {}}},
			"minutely": {"description": "Rain", "probability": [0.9]},
			"hourly": {"description": "Rain"}
		}
	}`)
	var p CaiyunWeather
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	got, err := parseCaiyunData(&p, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Alerts) != 1 || got.Alerts[0].Title != "Heavy Rain Warning" || got.Alerts[0].Severity != "Warning" {
		t.Errorf("unexpected caiyun alerts: %+v", got.Alerts)
	}
}
