package backends

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestOWMParseCondExtendedFields(t *testing.T) {
	c := &openWeatherConfig{}

	t.Run("visibility, pop, and wind gust populated", func(t *testing.T) {
		var b dataBlock
		b.Dt = 1700000000
		b.Weather = []struct {
			Description string `json:"description"`
			ID          int    `json:"id"`
		}{{Description: "clear sky", ID: 800}}
		b.Wind.Speed = 3.0
		b.Wind.Gust = floatPtr(8.0)
		b.Visibility = floatPtr(10000)
		b.Pop = floatPtr(0.35)

		cond, err := c.parseCond(b)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.VisibleDistM == nil {
			t.Fatal("expected VisibleDistM")
		}
		assertApprox(t, "VisibleDistM", *cond.VisibleDistM, 10000)
		if cond.ChanceOfRainPercent == nil || *cond.ChanceOfRainPercent != 35 {
			t.Errorf("ChanceOfRainPercent: got %v, want 35", cond.ChanceOfRainPercent)
		}
		if cond.WindGustKmph == nil {
			t.Fatal("expected WindGustKmph")
		}
		assertApprox(t, "WindGustKmph", *cond.WindGustKmph, 28.8)
	})

	t.Run("pop boundaries 0 and 1", func(t *testing.T) {
		for _, tc := range []struct {
			pop  float32
			want int
		}{{0, 0}, {1.0, 100}} {
			b := dataBlock{Pop: floatPtr(tc.pop)}
			cond, err := c.parseCond(b)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cond.ChanceOfRainPercent == nil || *cond.ChanceOfRainPercent != tc.want {
				t.Errorf("pop=%v: got %v, want %d", tc.pop, cond.ChanceOfRainPercent, tc.want)
			}
		}
	})

	t.Run("nil optional fields and empty weather slice", func(t *testing.T) {
		b := dataBlock{Dt: 1700000000}
		cond, err := c.parseCond(b)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cond.Code != iface.CodeUnknown || cond.Desc != "" {
			t.Errorf("expected unknown code and empty desc, got (%v, %q)", cond.Code, cond.Desc)
		}
		if cond.VisibleDistM != nil || cond.ChanceOfRainPercent != nil || cond.WindGustKmph != nil {
			t.Errorf("expected nil optional fields, got %+v", cond)
		}
	})
}

func TestOWMFetchExtendedFields(t *testing.T) {
	var gotQ, gotRawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQ = r.URL.Query().Get("q")
		gotRawQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{
			"cod": "200",
			"city": {
				"name": "San Francisco",
				"country": "US",
				"coord": {"lat": 37.7749, "lon": -122.4194},
				"sunrise": 1611415194,
				"sunset": 1611451383
			},
			"list": [{
				"dt": 1611468000,
				"main": {"temp": 9.02, "feels_like": 6.94, "humidity": 80},
				"weather": [{"id": 800, "description": "clear sky"}],
				"wind": {"speed": 1.59, "gust": 4.0, "deg": 290},
				"visibility": 10000,
				"pop": 0.25
			}]
		}`))
	}))
	defer srv.Close()

	orig := openweatherURI
	openweatherURI = srv.URL + "/data/2.5/forecast?%s&appid=%s&units=metric&lang=%s"
	defer func() { openweatherURI = orig }()

	c := &openWeatherConfig{apiKey: "owm-test-key", lang: "en"}
	data, err := c.Fetch("San Francisco", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotQ != "San Francisco" || gotRawQuery == "" {
		t.Errorf("expected query q=San Francisco, got q=%q raw=%q", gotQ, gotRawQuery)
	}

	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc to be set")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 37.7749)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, -122.4194)

	if data.Current.VisibleDistM == nil || *data.Current.VisibleDistM != 10000 {
		t.Errorf("Current.VisibleDistM: got %v, want 10000", data.Current.VisibleDistM)
	}
	if data.Current.ChanceOfRainPercent == nil || *data.Current.ChanceOfRainPercent != 25 {
		t.Errorf("Current.ChanceOfRainPercent: got %v, want 25", data.Current.ChanceOfRainPercent)
	}
	if data.Current.WindGustKmph == nil {
		t.Fatal("expected Current.WindGustKmph")
	}
	assertApprox(t, "Current.WindGustKmph", *data.Current.WindGustKmph, 14.4)

	if len(data.Forecast) != 1 || len(data.Forecast[0].Slots) != 1 {
		t.Fatalf("expected 1 forecast day with 1 slot, got %+v", data.Forecast)
	}
	slot := data.Forecast[0].Slots[0]
	if slot.VisibleDistM == nil || *slot.VisibleDistM != 10000 {
		t.Errorf("slot.VisibleDistM: got %v, want 10000", slot.VisibleDistM)
	}
	if !data.Forecast[0].Astronomy.Sunrise.Equal(time.Unix(1611415194, 0)) {
		t.Errorf("Sunrise mismatch: got %v", data.Forecast[0].Astronomy.Sunrise)
	}
	if !data.Forecast[0].Astronomy.Sunset.Equal(time.Unix(1611451383, 0)) {
		t.Errorf("Sunset mismatch: got %v", data.Forecast[0].Astronomy.Sunset)
	}
}
