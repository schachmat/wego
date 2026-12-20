package backends

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func writeTempKeyFile(t *testing.T, key string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "api.key")
	if err := os.WriteFile(p, []byte(key+"\n"), 0600); err != nil {
		t.Fatalf("failed to write key file: %v", err)
	}
	return p
}

func TestOWMFetchEndToEnd(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)
	sunrise := base.Add(-6 * time.Hour).Unix()
	sunset := base.Add(8 * time.Hour).Unix()

	var gotQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQueries = append(gotQueries, r.URL.RawQuery)
		resp := openWeatherResponse{Cod: "200"}
		resp.City.Name = "Berlin"
		resp.City.Country = "DE"
		resp.City.SunRise = sunrise
		resp.City.SunSet = sunset
		for _, ts := range []int64{base.Unix(), base.AddDate(0, 0, 1).Unix()} {
			var b dataBlock
			b.Dt = ts
			b.Main.TempC = 20
			b.Main.FeelsLikeC = 19
			b.Main.Humidity = 50
			b.Weather = []struct {
				Description string `json:"description"`
				ID          int    `json:"id"`
			}{{Description: "clear sky", ID: 800}}
			b.Wind.Speed = 3
			b.Wind.Deg = 180
			resp.List = append(resp.List, b)
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	orig := openweatherURI
	openweatherURI = srv.URL + "/data/2.5/forecast?%s&appid=%s&units=metric&lang=%s"
	defer func() { openweatherURI = orig }()

	keyFile := writeTempKeyFile(t, "owm-secret")
	c := &openWeatherConfig{apiKeyFile: keyFile, lang: "de"}

	// city, zip, and lat,lon query shapes
	dataCity, err := c.Fetch("Berlin", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dataCity.Location != "Berlin, DE" {
		t.Errorf("Location: got %q, want %q", dataCity.Location, "Berlin, DE")
	}
	if len(dataCity.Forecast) != 1 {
		t.Fatalf("Forecast len: got %d, want 1", len(dataCity.Forecast))
	}
	if !dataCity.Forecast[0].Astronomy.Sunrise.Equal(time.Unix(sunrise, 0)) {
		t.Errorf("Sunrise: got %v, want %v", dataCity.Forecast[0].Astronomy.Sunrise, time.Unix(sunrise, 0))
	}
	if !dataCity.Forecast[0].Astronomy.Sunset.Equal(time.Unix(sunset, 0)) {
		t.Errorf("Sunset: got %v, want %v", dataCity.Forecast[0].Astronomy.Sunset, time.Unix(sunset, 0))
	}

	if _, err := c.Fetch("10115", 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	dataCoords, err := c.Fetch("52.52,13.405", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(dataCoords.Forecast) != 0 {
		t.Errorf("numdays=0 expected empty forecast, got %d", len(dataCoords.Forecast))
	}

	if len(gotQueries) != 3 {
		t.Fatalf("expected 3 requests, got %d", len(gotQueries))
	}
	if !strings.Contains(gotQueries[0], "q=Berlin") || !strings.Contains(gotQueries[0], "appid=owm-secret") || !strings.Contains(gotQueries[0], "lang=de") {
		t.Errorf("unexpected city query: %s", gotQueries[0])
	}
	if !strings.Contains(gotQueries[1], "zip=10115") {
		t.Errorf("unexpected zip query: %s", gotQueries[1])
	}
	if !strings.Contains(gotQueries[2], "lat=52.52&lon=13.405") {
		t.Errorf("unexpected coords query: %s", gotQueries[2])
	}
}

func TestOpenMeteoFetchEndToEnd(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)
	sunrise := base.Add(-6 * time.Hour).Unix()
	sunset := base.Add(8 * time.Hour).Unix()

	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		resp := openmeteoResponse{
			Current: curCond{
				Time:                base.Unix(),
				Temperature2M:       floatPtr(21),
				ApparentTemperature: floatPtr(20),
				WeatherCode:         0,
				WindDirection10M:    intPtr(90),
			},
			Hourly: Hourly{
				Time:                []int64{base.Unix()},
				WeatherCode:         []int{0},
				Temperature2M:       []*float32{floatPtr(21)},
				ApparentTemperature: []*float32{floatPtr(20)},
				WindDirection10M:    []*int{intPtr(90)},
			},
			Daily: Daily{
				Sunrise: []int64{sunrise},
				Sunset:  []int64{sunset},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	orig := openmeteoURI
	openmeteoURI = srv.URL + "/v1/forecast?"
	defer func() { openmeteoURI = orig }()

	c := &openmeteoConfig{}
	data, err := c.Fetch("52.52,13.405", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(gotQuery, "latitude=52.52&longitude=13.405") || !strings.Contains(gotQuery, "forecast_days=1") {
		t.Errorf("unexpected query: %s", gotQuery)
	}
	if data.Current.Code != iface.CodeSunny {
		t.Errorf("Current.Code: got %v, want %v", data.Current.Code, iface.CodeSunny)
	}
	if len(data.Forecast) != 1 {
		t.Fatalf("Forecast len: got %d, want 1", len(data.Forecast))
	}
	if !data.Forecast[0].Astronomy.Sunrise.Equal(time.Unix(sunrise, 0)) {
		t.Errorf("Sunrise: got %v, want %v", data.Forecast[0].Astronomy.Sunrise, time.Unix(sunrise, 0))
	}
	if !data.Forecast[0].Astronomy.Sunset.Equal(time.Unix(sunset, 0)) {
		t.Errorf("Sunset: got %v, want %v", data.Forecast[0].Astronomy.Sunset, time.Unix(sunset, 0))
	}
}

func TestSMHIFetchEndToEnd(t *testing.T) {
	now := time.Now().UTC()
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		resp := smhiResponse{
			Geometry: smhiGeometry{Coordinates: []float32{18.068, 59.329}},
			TimeSeries: []*smhiTimeSeries{
				{
					Time: now.Format(time.RFC3339),
					Data: smhiData{AirTemperature: 14, SymbolCode: 1, WindSpeed: 3, VisibilityInAir: 10},
				},
				{
					Time: now.Add(24 * time.Hour).Format(time.RFC3339),
					Data: smhiData{AirTemperature: 16, SymbolCode: 3, WindSpeed: 4, VisibilityInAir: 12},
				},
				{
					Time: now.Add(48 * time.Hour).Format(time.RFC3339),
					Data: smhiData{AirTemperature: 12, SymbolCode: 18, WindSpeed: 5, VisibilityInAir: 8},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	orig := smhiWuri
	smhiWuri = srv.URL + "/lon/%s/lat/%s/data.json"
	defer func() { smhiWuri = orig }()

	c := &smhiConfig{}
	data, err := c.Fetch("59.329,18.068", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotPath != "/lon/18.068/lat/59.329/data.json" {
		t.Errorf("path: got %q, want %q", gotPath, "/lon/18.068/lat/59.329/data.json")
	}
	if !strings.Contains(data.Location, "SMHI") {
		t.Errorf("expected SMHI suffix in Location, got %q", data.Location)
	}
	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc to be set")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 59.329)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, 18.068)
	if data.Current.Code != iface.CodeSunny {
		t.Errorf("Current.Code: got %v, want %v", data.Current.Code, iface.CodeSunny)
	}
	if len(data.Forecast) != 2 {
		t.Errorf("Forecast len: got %d, want 2", len(data.Forecast))
	}
}

func TestWeatherAPIFetchEndToEnd(t *testing.T) {
	var gotQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQueries = append(gotQueries, r.URL.RawQuery)
		_, _ = w.Write([]byte(`{
			"location": {"name": "London", "country": "UK"},
			"current": {"temp_c": 16, "feelslike_c": 15, "humidity": 60, "condition": {"code": 1000, "text": "Sunny"}, "wind_kph": 12, "wind_degree": 90, "chance_of_rain": 0},
			"forecast": {
				"forecastday": [
					{"date_epoch": 1700000000, "hour": [{"time_epoch": 1700000000, "temp_c": 16, "condition": {"code": 1000, "text": "Sunny"}}]},
					{"date_epoch": 1700086400, "hour": [{"time_epoch": 1700086400, "temp_c": 14, "condition": {"code": 1183, "text": "Light rain"}}]},
					{"date_epoch": 1700172800, "hour": [{"time_epoch": 1700172800, "temp_c": 12, "condition": {"code": 1006, "text": "Cloudy"}}]}
				]
			}
		}`))
	}))
	defer srv.Close()

	orig := weatherApiURI
	weatherApiURI = srv.URL + "/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=no&lang=%s"
	defer func() { weatherApiURI = orig }()

	keyFile := writeTempKeyFile(t, "wapi-secret")
	c := &weatherApiConfig{apiKeyFile: keyFile, lang: "fr"}

	d0, err := c.Fetch("London", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d0.Location != "London, UK" || len(d0.Forecast) != 0 {
		t.Errorf("numdays=0: got location=%q forecast=%d", d0.Location, len(d0.Forecast))
	}
	d2, err := c.Fetch("London", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(d2.Forecast) != 2 || d2.Current.Code != iface.CodeSunny {
		t.Errorf("numdays=2: got forecast=%d current=%v", len(d2.Forecast), d2.Current.Code)
	}

	if len(gotQueries) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(gotQueries))
	}
	if !strings.Contains(gotQueries[1], "key=wapi-secret") || !strings.Contains(gotQueries[1], "q=London") || !strings.Contains(gotQueries[1], "days=2") || !strings.Contains(gotQueries[1], "lang=fr") {
		t.Errorf("unexpected query: %s", gotQueries[1])
	}
}

func TestPirateWeatherFetchEndToEnd(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		pw := pirateweather{
			Latitude:  40.748,
			Longitude: -73.985,
			Currently: pirateweatherCurrently{
				Time:        uint(base.Unix()),
				Summary:     "Clear",
				Icon:        iconClearDay,
				Temperature: 22,
				Visibility:  10,
				WindSpeed:   4,
				Humidity:    0.5,
			},
		}
		pw.Hourly.Data = []pirateweatherHourlyData{
			{Time: uint(base.Unix()), Icon: iconClearDay, Temperature: 22},
			{Time: uint(base.AddDate(0, 0, 1).Unix()), Icon: iconRain, Temperature: 18},
		}
		_ = json.NewEncoder(w).Encode(pw)
	}))
	defer srv.Close()

	orig := pirateweatherURI
	pirateweatherURI = srv.URL + "/forecast"
	defer func() { pirateweatherURI = orig }()

	keyFile := writeTempKeyFile(t, "pw-secret")
	c := &pirateweatherConfig{apiKeyFile: keyFile}
	data, err := c.Fetch("40.748,-73.985", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotPath != "/forecast/pw-secret/40.748,-73.985" {
		t.Errorf("path: got %q", gotPath)
	}
	if gotQuery != "extend=hourly&units=si" {
		t.Errorf("query: got %q", gotQuery)
	}
	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 40.748)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, -73.985)
	if data.Current.Code != iface.CodeSunny || len(data.Forecast) != 2 {
		t.Errorf("unexpected data: code=%v forecast=%d", data.Current.Code, len(data.Forecast))
	}
}

func TestWWOFetchEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			_, _ = w.Write([]byte(`{"search_api":{"result":[{"latitude":"52.52","longitude":"13.405"}]}}`))
		case "/weather":
			_, _ = w.Write([]byte(`{
				"data": {
					"request": [{"type": "City", "query": "Berlin, Germany"}],
					"current_condition": [{
						"weatherCode": "113",
						"temp_C": "20",
						"weatherDesc": [{"value": "Sunny"}],
						"lang_de": [{"value": "Sonnig"}]
					}],
					"weather": [{
						"date": "2026-06-01",
						"hourly": [{
							"time": "1200",
							"weatherCode": "116",
							"tempC": "21",
							"weatherDesc": [{"value": "Partly cloudy"}],
							"lang_de": [{"value": "Teilweise bewölkt"}]
						}]
					}]
				}
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origSuri, origWuri := wwoSuri, wwoWuri
	wwoSuri = srv.URL + "/search?"
	wwoWuri = srv.URL + "/weather?"
	defer func() {
		wwoSuri = origSuri
		wwoWuri = origWuri
	}()

	keyFile := writeTempKeyFile(t, "wwo-secret")
	c := &wwoConfig{apiKeyFile: keyFile, language: "de"}
	data, err := c.Fetch("Berlin", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if data.Location != "City: Berlin, Germany" {
		t.Errorf("Location: got %q", data.Location)
	}
	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc from search endpoint")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 52.52)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, 13.405)
	if data.Current.Desc != "Sonnig" {
		t.Errorf("Current.Desc: got %q, want %q", data.Current.Desc, "Sonnig")
	}
	if len(data.Forecast) != 1 || data.Forecast[0].Slots[0].Desc != "Teilweise bewölkt" {
		t.Errorf("unexpected forecast: %+v", data.Forecast)
	}
}

func TestCaiyunFetchEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "granu=realtime,minutely") {
			_, _ = w.Write([]byte(`{
				"status": "ok",
				"timezone": "UTC",
				"location": [39.9, 116.4],
				"result": {
					"alert": {"adcodes": [{"name": "北京市"}, {"name": "北京市"}, {"name": "东城区"}]},
					"realtime": {
						"temperature": 23.5,
						"apparent_temperature": 22.0,
						"humidity": 0.45,
						"skycon": "CLEAR_DAY",
						"visibility": 10.0,
						"wind": {"speed": 12.0, "direction": 180.0},
						"precipitation": {"local": {"intensity": 0.0}}
					},
					"minutely": {"description": "Clear", "probability": [0.1, 0.0]},
					"hourly": {
						"description": "Mostly clear",
						"temperature": [{"datetime": "2026-06-01T12:00+00:00", "value": 24.0}],
						"apparent_temperature": [{"datetime": "2026-06-01T12:00+00:00", "value": 23.0}],
						"humidity": [{"datetime": "2026-06-01T12:00+00:00", "value": 0.4}],
						"visibility": [{"datetime": "2026-06-01T12:00+00:00", "value": 10.0}],
						"wind": [{"datetime": "2026-06-01T12:00+00:00", "speed": 10.0, "direction": 180.0}],
						"skycon": [{"datetime": "2026-06-01T12:00+00:00", "value": "CLEAR_DAY"}],
						"precipitation": [{"datetime": "2026-06-01T12:00+00:00", "value": 0.0}]
					},
					"daily": {
						"temperature": [{"date": "2026-06-01T00:00+00:00", "max": 26, "min": 15, "avg": 20}],
						"astro": [{"date": "2026-06-01T00:00+00:00", "sunrise": {"time": "05:00"}, "sunset": {"time": "19:30"}}]
					}
				}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","timezone":"UTC"}`))
	}))
	defer srv.Close()

	orig := CAIYUNAPI
	CAIYUNAPI = srv.URL + "/v2.6/%s/%s/weather?lang=%s&dailysteps=%s&hourlysteps=%s&alert=true&unit=metric:v2&begin=%s&granu=%s"
	defer func() { CAIYUNAPI = orig }()

	keyFile := writeTempKeyFile(t, "cy-secret")
	c := &CaiyunConfig{apiKeyFile: keyFile, lang: "en", debug: false}
	data, err := c.Fetch("39.9,116.4", 1)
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
	if data.Current.Code != iface.CodeSunny {
		t.Errorf("Current.Code: got %v, want %v", data.Current.Code, iface.CodeSunny)
	}
	assertApprox(t, "Current.TempC", *data.Current.TempC, 23.5)
	if len(data.Forecast) != 1 || len(data.Forecast[0].Slots) < 1 {
		t.Errorf("unexpected forecast: %+v", data.Forecast)
	}
}

func TestYrNoFetchEndToEnd(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{
			"properties": {
				"timeseries": [
					{
						"time": "2026-06-01T12:00:00Z",
						"data": {
							"instant": {"details": {"air_temperature": 17.5, "relative_humidity": 55, "wind_speed": 3.0, "wind_from_direction": 180}},
							"next_1_hours": {"summary": {"symbol_code": "clearsky_day"}, "details": {"precipitation_amount": 0}}
						}
					},
					{
						"time": "2026-06-02T12:00:00Z",
						"data": {
							"instant": {"details": {"air_temperature": 15.0, "relative_humidity": 65, "wind_speed": 4.0, "wind_from_direction": 200}},
							"next_1_hours": {"summary": {"symbol_code": "rain"}, "details": {"precipitation_amount": 2.0}}
						}
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	c := &yrNoConfig{userAgent: "wego-test/1.0", baseURI: srv.URL + "?%s"}

	d0, err := c.Fetch("59.91,10.75", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotUA != "wego-test/1.0" {
		t.Errorf("User-Agent: got %q, want %q", gotUA, "wego-test/1.0")
	}
	if d0.GeoLoc == nil {
		t.Fatal("expected GeoLoc")
	}
	assertApprox(t, "Latitude", d0.GeoLoc.Latitude, 59.91)
	assertApprox(t, "Longitude", d0.GeoLoc.Longitude, 10.75)
	if d0.Current.Code != iface.CodeSunny || len(d0.Forecast) != 0 {
		t.Errorf("numdays=0: code=%v forecast=%d", d0.Current.Code, len(d0.Forecast))
	}

	d2, err := c.Fetch("59.91,10.75", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(d2.Forecast) != 2 {
		t.Errorf("numdays=2: got %d days, want 2", len(d2.Forecast))
	}
}
