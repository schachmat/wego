package backends

import (
	"encoding/json"
	"testing"

	"github.com/schachmat/wego/iface"
)

func TestParseCaiyunData(t *testing.T) {
	raw := []byte(`{
		"status": "ok",
		"timezone": "UTC",
		"location": [39.9, 116.4],
		"result": {
			"alert": {"adcodes": [{"name": "北京市"}, {"name": "北京市"}, {"name": "东城区"}]},
			"realtime": {
				"temperature": 23.5,
				"apparent_temperature": 22.0,
				"humidity": 0.45,
				"skycon": "LIGHT_RAIN",
				"visibility": 10.5,
				"wind": {"speed": 12.0, "direction": 180.0},
				"precipitation": {"local": {"intensity": 3.0}}
			},
			"minutely": {"description": "Light rain", "probability": [0.65, 0.2]},
			"hourly": {
				"description": "Rainy",
				"temperature": [{"datetime": "2026-06-01T12:00+00:00", "value": 21.0}],
				"apparent_temperature": [{"datetime": "2026-06-01T12:00+00:00", "value": 20.0}],
				"humidity": [{"datetime": "2026-06-01T12:00+00:00", "value": 0.72}],
				"visibility": [{"datetime": "2026-06-01T12:00+00:00", "value": 8.2}],
				"wind": [{"datetime": "2026-06-01T12:00+00:00", "speed": 10.0, "direction": 90.0}],
				"skycon": [{"datetime": "2026-06-01T12:00+00:00", "value": "HEAVY_RAIN"}],
				"precipitation": [{"datetime": "2026-06-01T12:00+00:00", "value": 5.0}]
			},
			"daily": {
				"temperature": [{"date": "2026-06-01T00:00+00:00", "max": 25, "min": 14, "avg": 19}],
				"astro": [{"date": "2026-06-01T00:00+00:00", "sunrise": {"time": "05:15"}, "sunset": {"time": "19:45"}}]
			}
		}
	}`)

	var payload CaiyunWeather
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("failed to unmarshal fixture: %v", err)
	}

	got, err := parseCaiyunData(&payload, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.Location != "北京市东城区" {
		t.Errorf("Location: got %q, want %q", got.Location, "北京市东城区")
	}
	if got.GeoLoc == nil {
		t.Fatal("expected GeoLoc")
	}
	assertApprox(t, "Latitude", got.GeoLoc.Latitude, 39.9)
	assertApprox(t, "Longitude", got.GeoLoc.Longitude, 116.4)
	if got.Current.Code != iface.CodeLightRain {
		t.Errorf("Current.Code: got %v, want %v", got.Current.Code, iface.CodeLightRain)
	}
	if *got.Current.Humidity != 45 {
		t.Errorf("Current.Humidity: got %d, want 45", *got.Current.Humidity)
	}
	if *got.Current.ChanceOfRainPercent != 65 {
		t.Errorf("ChanceOfRainPercent: got %d, want 65", *got.Current.ChanceOfRainPercent)
	}
	assertApprox(t, "Current.PrecipM", *got.Current.PrecipM, 0.003)
	assertApprox(t, "Current.VisibleDistM", *got.Current.VisibleDistM, 10500)

	if len(got.Forecast) != 1 || len(got.Forecast[0].Slots) != 1 {
		t.Fatalf("unexpected forecast shape: %+v", got.Forecast)
	}
	astro := got.Forecast[0].Astronomy
	if astro.Sunrise.Hour() != 5 || astro.Sunrise.Minute() != 15 {
		t.Errorf("Sunrise: got %v, want 05:15", astro.Sunrise)
	}
	if astro.Sunset.Hour() != 19 || astro.Sunset.Minute() != 45 {
		t.Errorf("Sunset: got %v, want 19:45", astro.Sunset)
	}

	slot := got.Forecast[0].Slots[0]
	if slot.Code != iface.CodeHeavyRain {
		t.Errorf("slot.Code: got %v, want %v", slot.Code, iface.CodeHeavyRain)
	}
	if *slot.Humidity != 72 {
		t.Errorf("slot.Humidity: got %d, want 72", *slot.Humidity)
	}
	assertApprox(t, "slot.VisibleDistM", *slot.VisibleDistM, 8200)
	assertApprox(t, "slot.PrecipM", *slot.PrecipM, 0.005)
}

func TestParseCaiyunDataAdcodesAndPartialPayload(t *testing.T) {
	t.Run("two adcodes", func(t *testing.T) {
		var p CaiyunWeather
		p.Timezone = "UTC"
		p.Result.Alert.Adcodes = []struct {
			Adcode int    `json:"adcode"`
			Name   string `json:"name"`
		}{{Name: "广东省"}, {Name: "深圳市"}}
		got, err := parseCaiyunData(&p, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Location != "广东省深圳市" {
			t.Errorf("Location: got %q, want %q", got.Location, "广东省深圳市")
		}
		if got.Current.ChanceOfRainPercent != nil {
			t.Errorf("expected nil ChanceOfRainPercent for empty Probability slice")
		}
		if got.GeoLoc != nil {
			t.Errorf("expected nil GeoLoc for empty Location slice")
		}
	})

	t.Run("no adcodes fallback", func(t *testing.T) {
		var p CaiyunWeather
		p.Timezone = "UTC"
		got, err := parseCaiyunData(&p, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Location != "第三红岸基地" {
			t.Errorf("Location: got %q, want default fallback", got.Location)
		}
	})
}
