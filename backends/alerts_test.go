package backends

import (
	"encoding/json"
	"testing"
	"time"
)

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
