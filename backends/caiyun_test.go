package backends

import (
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/schachmat/wego/iface"
)

func TestCaiyunDebugDefaultsFalse(t *testing.T) {
	orig := flag.CommandLine
	flag.CommandLine = flag.NewFlagSet("test-caiyun", flag.ContinueOnError)
	defer func() { flag.CommandLine = orig }()

	c := &caiyunConfig{}
	c.Setup()

	f := flag.Lookup("caiyun-debug")
	if f == nil {
		t.Fatal("expected caiyun-debug flag to be registered")
	}
	if f.DefValue != "false" {
		t.Errorf("caiyun-debug default: got %q, want %q", f.DefValue, "false")
	}
}

func TestCaiyunSkyconMapping(t *testing.T) {
	expected := map[string]iface.WeatherCode{
		"CLEAR_DAY":           iface.CodeSunny,
		"CLEAR_NIGHT":         iface.CodeSunny,
		"PARTLY_CLOUDY_DAY":   iface.CodePartlyCloudy,
		"PARTLY_CLOUDY_NIGHT": iface.CodePartlyCloudy,
		"CLOUDY":              iface.CodeCloudy,
		"LIGHT_RAIN":          iface.CodeLightRain,
		"MODERATE_RAIN":       iface.CodeLightRain,
		"HEAVY_RAIN":          iface.CodeHeavyRain,
		"STORM_RAIN":          iface.CodeHeavyRain,
		"FOG":                 iface.CodeFog,
		"LIGHT_SNOW":          iface.CodeLightSnow,
		"HEAVY_SNOW":          iface.CodeHeavySnow,
		"DUST":                iface.CodeUnknown,
		"WIND":                iface.CodeUnknown,
	}
	for skycon, want := range expected {
		if got, ok := caiyunCodes[skycon]; !ok || got != want {
			t.Errorf("caiyunCodes[%q] = (%v, %v), want (%v, true)", skycon, got, ok, want)
		}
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

	raw := loadFixture(t, "caiyun/forecast.json")
	var p caiyunWeather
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

func TestParseCaiyunData(t *testing.T) {
	raw := loadFixture(t, "caiyun/forecast.json")

	var payload caiyunWeather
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
	assertApprox(t, "Current.WindspeedKmph", *got.Current.WindspeedKmph, 12.0)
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
	assertApprox(t, "slot.WindspeedKmph", *slot.WindspeedKmph, 10.0)
	assertApprox(t, "slot.VisibleDistM", *slot.VisibleDistM, 8200)
	assertApprox(t, "slot.PrecipM", *slot.PrecipM, 0.005)
}

func TestParseCaiyunDataAdcodesAndPartialPayload(t *testing.T) {
	t.Run("two adcodes and omitted optional fields stay nil", func(t *testing.T) {
		var p caiyunWeather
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
		if got.Current.ChanceOfRainPercent != nil || got.Current.TempC != nil ||
			got.Current.FeelsLikeC != nil || got.Current.Humidity != nil ||
			got.Current.VisibleDistM != nil || got.Current.WindspeedKmph != nil ||
			got.Current.WinddirDegree != nil || got.Current.PrecipM != nil {
			t.Errorf("expected nil optional fields on partial payload, got %+v", got.Current)
		}
		if got.GeoLoc != nil {
			t.Errorf("expected nil GeoLoc for empty Location slice")
		}
	})

	t.Run("no adcodes leaves location empty", func(t *testing.T) {
		var p caiyunWeather
		p.Timezone = "UTC"
		got, err := parseCaiyunData(&p, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Location != "" {
			t.Errorf("Location: got %q, want empty string", got.Location)
		}
	})
}

func TestCaiyunFetchEndToEnd(t *testing.T) {
	fixture := loadFixture(t, "caiyun/forecast.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "granu=realtime,minutely") {
			_, _ = w.Write(fixture)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","timezone":"UTC"}`))
	}))
	defer srv.Close()

	keyFile := writeTempKeyFile(t, "cy-secret")
	c := &caiyunConfig{
		apiKeyFile: keyFile,
		lang:       "en",
		baseURL:    srv.URL + "/v2.6/%s/%s/weather?lang=%s&dailysteps=%s&hourlysteps=%s&alert=true&unit=metric:v2&begin=%s&granu=%s",
	}
	data, err := c.Fetch(context.Background(), "39.9,116.4", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if data.Location != "北京市东城区" {
		t.Errorf("Location: got %q, want %q", data.Location, "北京市东城区")
	}
	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 39.9)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, 116.4)
	if data.Current.Code != iface.CodeLightRain {
		t.Errorf("Current.Code: got %v, want %v", data.Current.Code, iface.CodeLightRain)
	}
	assertApprox(t, "Current.TempC", *data.Current.TempC, 23.5)
	if len(data.Forecast) != 1 || len(data.Forecast[0].Slots) < 1 {
		t.Errorf("unexpected forecast: %+v", data.Forecast)
	}
}

func TestCaiyunHTTPSAndQueryParams(t *testing.T) {
	if !strings.HasPrefix(caiyunDefaultURI, "https://") {
		t.Fatalf("expected caiyunDefaultURI to use https://, got %q", caiyunDefaultURI)
	}

	var gotPhase1Granu, gotPhase1Fields, gotDailySteps string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("granu") == "realtime" {
			gotPhase1Granu = q.Get("granu")
			gotPhase1Fields = q.Get("fields")
			gotDailySteps = q.Get("dailysteps")
			_, _ = w.Write([]byte(`{"status":"ok","timezone":"UTC"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","timezone":"UTC","result":{"realtime":{"skycon":"CLEAR_DAY","wind":{},"precipitation":{"local":{}}},"minutely":{},"hourly":{},"daily":{}}}`))
	}))
	defer srv.Close()

	c := &caiyunConfig{
		apiKey:  "cy-test-key",
		lang:    "en",
		baseURL: srv.URL + "/v2.6/%s/%s/weather?lang=%s&dailysteps=%s&hourlysteps=%s&alert=true&unit=metric:v2&begin=%s&granu=%s",
	}
	got, err := c.Fetch(context.Background(), "39.9,116.4", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPhase1Granu != "realtime" || gotPhase1Fields != "temperature" || gotDailySteps != "1" {
		t.Errorf("phase 1 query params: granu=%q fields=%q dailysteps=%q, want realtime/temperature/1", gotPhase1Granu, gotPhase1Fields, gotDailySteps)
	}
	if got.Location != "39.9,116.4" {
		t.Errorf("fallback Location: got %q, want %q", got.Location, "39.9,116.4")
	}
}

func TestCaiyunNon2xxRedactsAPIKey(t *testing.T) {
	const secret = "cy-super-secret"
	for _, phase := range []string{"phase1", "phase2"} {
		t.Run(phase, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				isPhase1 := r.URL.Query().Get("granu") == "realtime"
				if (phase == "phase1" && isPhase1) || (phase == "phase2" && !isPhase1) {
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte("bad key " + secret))
					return
				}
				_, _ = w.Write([]byte(`{"status":"ok","timezone":"UTC"}`))
			}))
			defer srv.Close()

			c := &caiyunConfig{
				apiKey:  secret,
				lang:    "en",
				baseURL: srv.URL + "/v2.6/%s/%s/weather?lang=%s&dailysteps=%s&hourlysteps=%s&alert=true&unit=metric:v2&begin=%s&granu=%s",
			}
			_, err := c.Fetch(context.Background(), "39.9,116.4", 0)
			if err == nil {
				t.Fatal("expected error for 401 response")
			}
			if !strings.Contains(err.Error(), "401") {
				t.Errorf("expected status 401 in error, got %v", err)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("secret leaked in error: %v", err)
			}
		})
	}
}

func TestCaiyunBoundsChecks(t *testing.T) {
	baseJSON := loadFixture(t, "caiyun/forecast.json")

	load := func(t *testing.T) *caiyunWeather {
		t.Helper()
		var p caiyunWeather
		if err := json.Unmarshal(baseJSON, &p); err != nil {
			t.Fatal(err)
		}
		return &p
	}

	t.Run("numdays exceeding available daily caps safely", func(t *testing.T) {
		p := load(t)
		got, err := parseCaiyunData(p, 5)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got.Forecast) != 1 {
			t.Errorf("got %d days, want 1", len(got.Forecast))
		}
	})

	cases := []struct {
		name   string
		mutate func(*caiyunWeather)
		want   string
	}{
		{"empty daily temperature", func(p *caiyunWeather) { p.Result.Daily.Temperature = nil }, "missing daily temperature"},
		{"short astro", func(p *caiyunWeather) { p.Result.Daily.Astro = nil }, "incomplete daily astro"},
		{"short visibility", func(p *caiyunWeather) { p.Result.Hourly.Visibility = nil }, "visibility"},
		{"short humidity", func(p *caiyunWeather) { p.Result.Hourly.Humidity = nil }, "humidity"},
		{"short wind", func(p *caiyunWeather) { p.Result.Hourly.Wind = nil }, "wind"},
		{"short skycon", func(p *caiyunWeather) { p.Result.Hourly.Skycon = nil }, "skycon"},
		{"short precipitation", func(p *caiyunWeather) { p.Result.Hourly.Precipitation = nil }, "precipitation"},
		{"short apparent_temperature", func(p *caiyunWeather) { p.Result.Hourly.ApparentTemperature = nil }, "apparent_temperature"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := load(t)
			tc.mutate(p)
			_, err := parseCaiyunData(p, 1)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}
