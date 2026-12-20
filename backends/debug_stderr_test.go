package backends

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	_ "github.com/schachmat/wego/frontends"
	"github.com/schachmat/wego/iface"
)

func TestDebugOutputLeavesJSONFrontendStdoutValid(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, srvURL string) (iface.Backend, string)
		body  string
	}{
		{
			name: "openweathermap",
			body: `{"cod":"200","city":{"name":"Berlin","country":"DE"},"list":[{"dt":1781524800,"main":{"temp":20,"feels_like":19,"humidity":50},"weather":[{"id":800,"description":"clear sky"}],"wind":{"speed":3,"deg":180}}]}`,
			setup: func(t *testing.T, srvURL string) (iface.Backend, string) {
				orig := openweatherURI
				openweatherURI = srvURL + "/data/2.5/forecast?%s&appid=%s&units=metric&lang=%s"
				t.Cleanup(func() { openweatherURI = orig })
				return &openWeatherConfig{apiKey: "test-key", lang: "en", debug: true}, "Berlin"
			},
		},
		{
			name: "openmeteo",
			body: `{"current":{"time":1781524800,"temperature_2m":20,"apparent_temperature":19,"weather_code":0,"wind_direction_10m":180},"hourly":{"time":[1781524800],"weather_code":[0],"temperature_2m":[20],"apparent_temperature":[19],"wind_direction_10m":[180]},"daily":{"sunrise":[1781500000],"sunset":[1781550000]}}`,
			setup: func(t *testing.T, srvURL string) (iface.Backend, string) {
				orig := openmeteoURI
				openmeteoURI = srvURL + "/v1/forecast?"
				t.Cleanup(func() { openmeteoURI = orig })
				return &openmeteoConfig{debug: true}, "52.52,13.405"
			},
		},
		{
			name: "weatherapi",
			body: `{"location":{"name":"London","country":"UK"},"current":{"temp_c":16,"feelslike_c":15,"humidity":60,"condition":{"code":1000,"text":"Sunny"},"wind_kph":12,"wind_degree":90}}`,
			setup: func(t *testing.T, srvURL string) (iface.Backend, string) {
				orig := weatherApiURI
				weatherApiURI = srvURL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s"
				t.Cleanup(func() { weatherApiURI = orig })
				return &weatherApiConfig{apiKey: "test-key", lang: "en", debug: true}, "London"
			},
		},
		{
			name: "weatherxu",
			body: `{"success":true,"data":{"currently":{"icon":"clear","temperature":20,"apparentTemperature":19,"humidity":0.5,"windSpeed":3,"windDirection":180},"hourly":{"data":[]},"daily":{"data":[]}}}`,
			setup: func(t *testing.T, srvURL string) (iface.Backend, string) {
				return &weatherXuConfig{apiKey: "test-key", debug: true, baseURI: srvURL + "?%s"}, "21.03,105.85"
			},
		},
		{
			name: "yr.no",
			body: `{"properties":{"timeseries":[{"time":"2026-06-15T12:00:00Z","data":{"instant":{"details":{"air_temperature":18,"relative_humidity":55,"wind_speed":3,"wind_from_direction":180}},"next_1_hours":{"summary":{"symbol_code":"clearsky_day"},"details":{"precipitation_amount":0}}}}]}}`,
			setup: func(t *testing.T, srvURL string) (iface.Backend, string) {
				return &yrNoConfig{userAgent: "wego-test/1.0", debug: true, baseURI: srvURL + "?%s"}, "59.91,10.75"
			},
		},
	}

	jsonFE, ok := iface.AllFrontends["json"]
	if !ok {
		t.Fatal("json frontend not registered")
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			be, loc := tc.setup(t, srv.URL)

			var data iface.Data
			var err error
			var logOut string
			stdout := captureBackendStdout(t, func() {
				logOut = captureLogOutput(t, func() {
					data, err = be.Fetch(loc, 1)
					if err == nil {
						jsonFE.Render(data, iface.UnitsMetric)
					}
				})
			})
			if err != nil {
				t.Fatalf("%s: unexpected fetch error: %v", tc.name, err)
			}
			if logOut == "" {
				t.Errorf("%s: expected debug output in log/stderr, got empty", tc.name)
			}
			var parsed iface.Data
			if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
				t.Fatalf("%s: stdout is not valid JSON with debug enabled: %v\nstdout: %s", tc.name, err, stdout)
			}
			if parsed.Location == "" {
				t.Errorf("%s: expected non-empty Location in rendered JSON", tc.name)
			}
		})
	}
}
