package backends

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

const floatTol = 1e-3

func assertApprox(t *testing.T, label string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > floatTol {
		t.Errorf("%s: got %v, want %v (tol %v)", label, got, want, floatTol)
	}
}

func floatPtr(v float32) *float32 { return &v }
func intPtr(v int) *int           { return &v }

// --- JSON backend ---

func TestJSONBackendFetch(t *testing.T) {
	day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	fixture := iface.Data{
		Location: "Fixture City",
		Forecast: []iface.Day{
			{Date: day},
			{Date: day.AddDate(0, 0, 1)},
			{Date: day.AddDate(0, 0, 2)},
		},
	}
	raw, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "weather.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}

	b := &jsnConfig{}
	if got, err := b.Fetch(path, 2); err != nil || len(got.Forecast) != 2 || got.Location != "Fixture City" {
		t.Errorf("Fetch(path, 2): got location=%q days=%d err=%v, want 2", got.Location, len(got.Forecast), err)
	}
	if got, err := b.Fetch(path, 5); err != nil || len(got.Forecast) != 3 {
		t.Errorf("Fetch(path, 5): got %d days err=%v, want 3", len(got.Forecast), err)
	}
	if got, err := b.Fetch(path, 0); err != nil || len(got.Forecast) != 0 {
		t.Errorf("Fetch(path, 0): got %d days err=%v, want 0", len(got.Forecast), err)
	}
}

// --- OpenWeatherMap ---

func TestOWMErrorResponseUnmarshal(t *testing.T) {
	t.Run("string cod", func(t *testing.T) {
		err := openWeatherErrorReponseHandler([]byte(`{"cod":"404","message":"city not found"}`), "http://example.test")
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "city not found") {
			t.Errorf("unexpected error string: %v", err)
		}
	})

	t.Run("numeric cod", func(t *testing.T) {
		var r openWeatherErrorReponse
		if err := json.Unmarshal([]byte(`{"cod":401,"message":"Invalid API key"}`), &r); err != nil {
			t.Fatalf("unexpected unmarshal error: %v", err)
		}
		if r.Code != "401" || r.Message != "Invalid API key" {
			t.Errorf("got %+v", r)
		}
	})

	t.Run("invalid cod type", func(t *testing.T) {
		var r openWeatherErrorReponse
		if err := json.Unmarshal([]byte(`{"cod":true,"message":"bad"}`), &r); err == nil {
			t.Fatal("expected error for boolean cod")
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		err := openWeatherErrorReponseHandler([]byte(`{invalid`), "http://example.test")
		if err == nil || !strings.Contains(err.Error(), "unable to unmarshal error response") {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestOWMParseCond(t *testing.T) {
	c := &openWeatherConfig{}

	makeBlock := func(id int, desc string, windMs, rainMM3h float32) dataBlock {
		var b dataBlock
		b.Dt = 1700000000
		b.Main.TempC = 18.5
		b.Main.FeelsLikeC = 17.0
		b.Main.Humidity = 65
		b.Weather = []struct {
			Description string `json:"description"`
			ID          int    `json:"id"`
		}{{Description: desc, ID: id}}
		b.Wind.Speed = windMs
		b.Wind.Deg = 270
		b.Rain.MM3h = rainMM3h
		return b
	}

	cond, err := c.parseCond(makeBlock(500, "light rain", 5, 6))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cond.Code != iface.CodeLightShowers {
		t.Errorf("Code: got %v, want %v", cond.Code, iface.CodeLightShowers)
	}
	if cond.Desc != "light rain" {
		t.Errorf("Desc: got %q, want %q", cond.Desc, "light rain")
	}
	assertApprox(t, "TempC", *cond.TempC, 18.5)
	assertApprox(t, "FeelsLikeC", *cond.FeelsLikeC, 17.0)
	if *cond.Humidity != 65 {
		t.Errorf("Humidity: got %d, want 65", *cond.Humidity)
	}
	if *cond.WinddirDegree != 270 {
		t.Errorf("WinddirDegree: got %d, want 270", *cond.WinddirDegree)
	}
	assertApprox(t, "WindspeedKmph", *cond.WindspeedKmph, 18.0)
	assertApprox(t, "PrecipM", *cond.PrecipM, 0.002)
	if !cond.Time.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("Time: got %v, want %v", cond.Time, time.Unix(1700000000, 0))
	}

	// Unknown weather code, zero wind speed, zero rain
	condZero, err := c.parseCond(makeBlock(9999, "mystery", 0, 0))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if condZero.Code != iface.CodeUnknown {
		t.Errorf("Code: got %v, want %v", condZero.Code, iface.CodeUnknown)
	}
	if condZero.WindspeedKmph != nil {
		t.Errorf("expected nil WindspeedKmph for zero wind, got %v", *condZero.WindspeedKmph)
	}
	if condZero.PrecipM != nil {
		t.Errorf("expected nil PrecipM for zero rain, got %v", *condZero.PrecipM)
	}
}

func TestOWMParseDaily(t *testing.T) {
	c := &openWeatherConfig{}
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)

	makeBlock := func(t time.Time) dataBlock {
		var b dataBlock
		b.Dt = t.Unix()
		b.Weather = []struct {
			Description string `json:"description"`
			ID          int    `json:"id"`
		}{{Description: "clear", ID: 800}}
		return b
	}

	t.Run("numdays zero returns empty", func(t *testing.T) {
		if got := c.parseDaily([]dataBlock{makeBlock(base)}, 0); len(got) != 0 {
			t.Fatalf("got %d days, want 0", len(got))
		}
	})

	t.Run("single day is flushed", func(t *testing.T) {
		days := c.parseDaily([]dataBlock{makeBlock(base), makeBlock(base.Add(3 * time.Hour))}, 3)
		if len(days) != 1 || len(days[0].Slots) != 2 {
			t.Fatalf("got %d days (%+v), want 1 day with 2 slots", len(days), days)
		}
	})

	t.Run("final day flushed when numdays exceeds available days", func(t *testing.T) {
		days := c.parseDaily([]dataBlock{
			makeBlock(base),
			makeBlock(base.Add(3 * time.Hour)),
			makeBlock(base.AddDate(0, 0, 1)),
		}, 5)
		if len(days) != 2 {
			t.Fatalf("got %d days, want 2", len(days))
		}
		if len(days[0].Slots) != 2 || len(days[1].Slots) != 1 {
			t.Errorf("unexpected slot counts: day0=%d day1=%d", len(days[0].Slots), len(days[1].Slots))
		}
	})

	t.Run("caps output at numdays", func(t *testing.T) {
		blocks := []dataBlock{
			makeBlock(base),
			makeBlock(base.Add(3 * time.Hour)),
			makeBlock(base.AddDate(0, 0, 1)),
			makeBlock(base.AddDate(0, 0, 2)),
		}
		days := c.parseDaily(blocks, 2)
		if len(days) != 2 {
			t.Fatalf("got %d days, want 2", len(days))
		}
		if len(days[0].Slots) != 2 || len(days[1].Slots) != 1 {
			t.Errorf("unexpected slot counts: day0=%d day1=%d", len(days[0].Slots), len(days[1].Slots))
		}
	})
}

func TestOWMFetchHTTP(t *testing.T) {
	c := &openWeatherConfig{}

	t.Run("200 OK", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"cod":"200","city":{"name":"Berlin","country":"DE"},"list":[]}`))
		}))
		defer srv.Close()

		resp, err := c.fetch(srv.URL)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.City.Name != "Berlin" || resp.City.Country != "DE" {
			t.Errorf("unexpected city: %+v", resp.City)
		}
	})

	t.Run("401 numeric cod", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"cod":401,"message":"Invalid API key"}`))
		}))
		defer srv.Close()

		_, err := c.fetch(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("expected 401 error, got %v", err)
		}
	})

	t.Run("404 string cod", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"cod":"404","message":"city not found"}`))
		}))
		defer srv.Close()

		_, err := c.fetch(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "city not found") {
			t.Fatalf("expected city not found error, got %v", err)
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		}))
		defer srv.Close()

		_, err := c.fetch(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "unable to unmarshal") {
			t.Fatalf("expected unmarshal error, got %v", err)
		}
	})

	t.Run("200 with cod not 200", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"cod":"500","list":[]}`))
		}))
		defer srv.Close()

		_, err := c.fetch(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "erroneous response body") {
			t.Fatalf("expected erroneous body error, got %v", err)
		}
	})
}

// --- Open-Meteo ---

func TestOpenMeteoParseCurCond(t *testing.T) {
	c := parseCurCond(curCond{
		Time:                1700000000,
		Temperature2M:       floatPtr(14.5),
		ApparentTemperature: floatPtr(13.0),
		WeatherCode:         61,
		WindDirection10M:    intPtr(120),
	})
	if c.Code != iface.CodeLightShowers {
		t.Errorf("Code: got %v, want %v", c.Code, iface.CodeLightShowers)
	}
	assertApprox(t, "TempC", *c.TempC, 14.5)
	assertApprox(t, "FeelsLikeC", *c.FeelsLikeC, 13.0)
	if *c.WinddirDegree != 120 {
		t.Errorf("WinddirDegree: got %d, want 120", *c.WinddirDegree)
	}

	unknown := parseCurCond(curCond{WeatherCode: 999})
	if unknown.Code != iface.CodeUnknown {
		t.Errorf("Code: got %v, want %v", unknown.Code, iface.CodeUnknown)
	}
	if unknown.TempC != nil || unknown.FeelsLikeC != nil || unknown.WinddirDegree != nil {
		t.Errorf("expected nil optional pointers, got %+v", unknown)
	}
}

func TestOpenMeteoParseDaily(t *testing.T) {
	cfg := &openmeteoConfig{}
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local)
	d1a := base
	d1b := base.Add(3 * time.Hour)
	d2 := base.AddDate(0, 0, 1)
	d3 := base.AddDate(0, 0, 2)

	t.Run("single day is flushed", func(t *testing.T) {
		days := cfg.parseDaily(Hourly{
			Time:                []int64{d1a.Unix(), d1b.Unix()},
			WeatherCode:         []int{0, 1},
			Temperature2M:       []*float32{floatPtr(10), floatPtr(15)},
			ApparentTemperature: []*float32{floatPtr(9), floatPtr(14)},
			WindDirection10M:    []*int{intPtr(0), intPtr(90)},
		})
		if len(days) != 1 || len(days[0].Slots) != 2 {
			t.Fatalf("got %d days (%+v), want 1 day with 2 slots", len(days), days)
		}
	})

	t.Run("all three days including final day are returned", func(t *testing.T) {
		days := cfg.parseDaily(Hourly{
			Time:                []int64{d1a.Unix(), d1b.Unix(), d2.Unix(), d3.Unix()},
			WeatherCode:         []int{0, 1, 45, 51},
			Temperature2M:       []*float32{floatPtr(10), floatPtr(15), floatPtr(12), floatPtr(8)},
			ApparentTemperature: []*float32{floatPtr(9), floatPtr(14), floatPtr(11), floatPtr(7)},
			WindDirection10M:    []*int{intPtr(0), intPtr(90), intPtr(180), intPtr(270)},
		})
		if len(days) != 3 {
			t.Fatalf("got %d days, want 3", len(days))
		}
		if len(days[0].Slots) != 2 || len(days[1].Slots) != 1 || len(days[2].Slots) != 1 {
			t.Errorf("unexpected slot counts: day0=%d day1=%d day2=%d", len(days[0].Slots), len(days[1].Slots), len(days[2].Slots))
		}
		if days[0].Slots[0].Code != iface.CodeSunny || days[0].Slots[1].Code != iface.CodePartlyCloudy {
			t.Errorf("unexpected day 0 codes: %v, %v", days[0].Slots[0].Code, days[0].Slots[1].Code)
		}
		if days[1].Slots[0].Code != iface.CodeFog || days[2].Slots[0].Code != iface.CodeLightRain {
			t.Errorf("unexpected day 1/2 codes: %v, %v", days[1].Slots[0].Code, days[2].Slots[0].Code)
		}
	})
}

// --- SMHI ---

func TestSMHIParsePrediction(t *testing.T) {
	c := &smhiConfig{}
	known, err := c.parsePrediction(&smhiTimeSeries{
		Time: "2026-06-01T12:00:00Z",
		Data: smhiData{
			AirTemperature:          15.5,
			WindFromDirection:       180,
			WindSpeed:               10,
			WindSpeedOfGust:         15,
			RelativeHumidity:        70,
			VisibilityInAir:         12.5,
			PrecipitationAmountMean: 2.5,
			SymbolCode:              1,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if known.Code != iface.CodeSunny || known.Desc != "Clear Sky" {
		t.Errorf("got code=%v desc=%q", known.Code, known.Desc)
	}
	assertApprox(t, "PrecipM", *known.PrecipM, 0.0025)
	assertApprox(t, "VisibleDistM", *known.VisibleDistM, 12500)
	assertApprox(t, "TempC", *known.TempC, 15.5)
	assertApprox(t, "WindspeedKmph", *known.WindspeedKmph, 36)
	assertApprox(t, "WindGustKmph", *known.WindGustKmph, 54)
	if *known.WinddirDegree != 180 || *known.Humidity != 70 {
		t.Errorf("got winddir=%d humidity=%d", *known.WinddirDegree, *known.Humidity)
	}

	unknown, err := c.parsePrediction(&smhiTimeSeries{
		Time: "2026-06-01T12:00:00Z",
		Data: smhiData{SymbolCode: 99},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if unknown.Code != iface.CodeUnknown || !strings.Contains(unknown.Desc, "99") {
		t.Errorf("expected unknown fallback mentioning 99, got code=%v desc=%q", unknown.Code, unknown.Desc)
	}
}

func TestSMHIParseForecast(t *testing.T) {
	c := &smhiConfig{}
	now := time.Now().UTC()
	var series []*smhiTimeSeries
	for d := 0; d < 12; d++ {
		series = append(series, &smhiTimeSeries{
			Time: now.Add(time.Duration(d*24) * time.Hour).Format(time.RFC3339),
			Data: smhiData{SymbolCode: 1},
		})
	}
	resp := &smhiResponse{TimeSeries: series}

	days, err := c.parseForecast(resp, 15)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(days) != 10 {
		t.Fatalf("expected cap at 10 days, got %d", len(days))
	}
	few, err := c.parseForecast(resp, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(few) != 3 {
		t.Fatalf("expected 3 days, got %d", len(few))
	}
}

func TestSMHIParseCurrent(t *testing.T) {
	c := &smhiConfig{}
	now := time.Now().UTC()
	resp := &smhiResponse{
		TimeSeries: []*smhiTimeSeries{
			{
				Time: now.Add(-time.Hour).Format(time.RFC3339),
				Data: smhiData{AirTemperature: 11.0, SymbolCode: 5},
			},
			{
				Time: now.Add(time.Hour).Format(time.RFC3339),
				Data: smhiData{AirTemperature: 22.0, SymbolCode: 1},
			},
		},
	}

	cond, err := c.parseCurrent(resp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cond.Code != iface.CodeCloudy {
		t.Errorf("Code: got %v, want %v", cond.Code, iface.CodeCloudy)
	}
	assertApprox(t, "TempC", *cond.TempC, 11.0)
}

func TestSMHIFetchHTTP(t *testing.T) {
	c := &smhiConfig{}

	t.Run("200 OK", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"geometry":{"coordinates":[18.068,59.329]},"timeSeries":[]}`))
		}))
		defer srv.Close()

		resp, err := c.fetch(srv.URL)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(resp.Geometry.Coordinates) != 2 {
			t.Errorf("unexpected coordinates: %+v", resp.Geometry.Coordinates)
		}
	})

	t.Run("out of bounds includes nordic hint", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("Requested point is out of bounds"))
		}))
		defer srv.Close()

		_, err := c.fetch(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "nordic countries") {
			t.Fatalf("expected nordic countries hint, got %v", err)
		}
	})

	t.Run("500 error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer srv.Close()

		_, err := c.fetch(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "http status 500") {
			t.Fatalf("expected 500 error, got %v", err)
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{bad`))
		}))
		defer srv.Close()

		_, err := c.fetch(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "unable to parse response") {
			t.Fatalf("expected parse error, got %v", err)
		}
	})
}

// --- WeatherAPI ---

func TestWeatherAPIParseCondAndDaily(t *testing.T) {
	c := &weatherApiConfig{}

	var cur currentCond
	cur.TempC = 20
	cur.FeelsLikeC = 19
	cur.Humidity = 50
	cur.Condition.Code = 1000
	cur.Condition.Desc = "Sunny"
	cur.WindspeedKmph = floatPtr(15)
	cur.WinddirDegree = 90

	gotCur, err := c.parseCurCond(cur)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotCur.Code != iface.CodeSunny || gotCur.WindspeedKmph == nil || *gotCur.WindspeedKmph != 15 {
		t.Errorf("unexpected current cond: %+v", gotCur)
	}
	if gotCur.ChanceOfRainPercent != nil {
		t.Errorf("expected nil ChanceOfRainPercent for current conditions, got %d", *gotCur.ChanceOfRainPercent)
	}

	var curNilWind currentCond
	curNilWind.Condition.Code = 9999
	gotNil, err := c.parseCurCond(curNilWind)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotNil.Code != iface.CodeUnknown || gotNil.WindspeedKmph != nil {
		t.Errorf("unexpected nil-wind cond: %+v", gotNil)
	}

	var hour hourlyWeather
	hour.TimeEpoch = 1700000000
	hour.Condition.Code = 1183
	hour.Condition.Desc = "Light rain"
	hour.WindspeedKmph = nil
	days := c.parseDaily([]forecastBlock{
		{DateEpoch: 1700000000, Hour: []hourlyWeather{hour}},
		{DateEpoch: 1700086400, Hour: []hourlyWeather{hour}},
		{DateEpoch: 1700172800, Hour: []hourlyWeather{hour}},
	}, 2)
	if len(days) != 2 {
		t.Fatalf("got %d days, want 2", len(days))
	}
	if days[0].Slots[0].Code != iface.CodeLightRain || days[0].Slots[0].WindspeedKmph != nil {
		t.Errorf("unexpected slot: %+v", days[0].Slots[0])
	}
}

func TestWeatherAPIFetchHTTP(t *testing.T) {
	c := &weatherApiConfig{}
	const secret = "super-secret-key"

	t.Run("200 OK", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"location":{"name":"London","country":"UK"}}`))
		}))
		defer srv.Close()

		resp, err := c.fetch(srv.URL+"?key="+secret, srv.URL+"?key=REDACTED")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.Location.Name != "London" || resp.Location.Country != "UK" {
			t.Errorf("unexpected location: %+v", resp.Location)
		}
	})

	t.Run("malformed JSON does not leak secret", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		}))
		defer srv.Close()

		safeURL := srv.URL + "?key=REDACTED"
		_, err := c.fetch(srv.URL+"?key="+secret, safeURL)
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(err.Error(), safeURL) {
			t.Errorf("expected error to contain safeURL %q, got %v", safeURL, err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret leaked in error: %v", err)
		}
	})

	t.Run("closed server does not leak secret", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL
		srv.Close()

		_, err := c.fetch(url+"?key="+secret, url+"?key=REDACTED")
		if err == nil {
			t.Fatal("expected error")
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("secret leaked in error: %v", err)
		}
	})
}

// --- PirateWeather ---

func TestPirateWeatherIconMapping(t *testing.T) {
	tests := []struct {
		icon pirateweatherIcon
		want iface.WeatherCode
	}{
		{iconClearDay, iface.CodeSunny},
		{iconClearNight, iface.CodeSunny},
		{iconRain, iface.CodeLightRain},
		{iconSnow, iface.CodeLightSnow},
		{iconSleet, iface.CodeLightSleet},
		{iconWind, iface.CodeCloudy},
		{iconFog, iface.CodeFog},
		{iconCloudy, iface.CodeCloudy},
		{iconPartlyCloudyDay, iface.CodePartlyCloudy},
		{iconPartlyCloudyNight, iface.CodePartlyCloudy},
		{iconThunderstorm, iface.CodeThunderyShowers},
		{iconHail, iface.CodeLightSleetShowers},
		{iconNone, iface.CodeUnknown},
		{pirateweatherIcon("unknown-icon"), iface.CodeUnknown},
	}

	for _, tc := range tests {
		if got := weatherCodeFromPirateweatherIcon(tc.icon); got != tc.want {
			t.Errorf("icon %q: got %v, want %v", tc.icon, got, tc.want)
		}
	}
}

func TestPirateWeatherParseCond(t *testing.T) {
	cur := &pirateweatherCurrently{
		Time:                1700000000,
		Summary:             "Rain",
		Icon:                iconRain,
		Temperature:         12.5,
		ApparentTemperature: 10.5,
		PrecipProbability:   0.75,
		PrecipIntensity:     3.2,
		Visibility:          8.5,
		WindSpeed:           5.0,
		WindGust:            9.0,
		WindBearing:         215.9,
		Humidity:            0.82,
	}
	cond := cur.toCond()
	if cond.Code != iface.CodeLightRain || cond.Desc != "Rain" {
		t.Errorf("got code=%v desc=%q", cond.Code, cond.Desc)
	}
	assertApprox(t, "TempC", *cond.TempC, 12.5)
	assertApprox(t, "FeelsLikeC", *cond.FeelsLikeC, 10.5)
	if *cond.ChanceOfRainPercent != 75 {
		t.Errorf("ChanceOfRainPercent: got %d, want 75", *cond.ChanceOfRainPercent)
	}
	assertApprox(t, "PrecipM", *cond.PrecipM, 0.0032)
	assertApprox(t, "VisibleDistM", *cond.VisibleDistM, 8500)
	assertApprox(t, "WindspeedKmph", *cond.WindspeedKmph, 18.0)
	assertApprox(t, "WindGustKmph", *cond.WindGustKmph, 32.4)
	if *cond.WinddirDegree != 215 {
		t.Errorf("WinddirDegree: got %d, want 215", *cond.WinddirDegree)
	}
	if *cond.Humidity != 82 {
		t.Errorf("Humidity: got %d, want 82", *cond.Humidity)
	}

	hr := &pirateweatherHourlyData{
		Time:            1700003600,
		Icon:            iconClearDay,
		PrecipIntensity: 1.0,
		Visibility:      10.0,
		WindSpeed:       2.0,
		WindGust:        4.0,
	}
	hrCond := hr.toCond()
	if hrCond.Code != iface.CodeSunny {
		t.Errorf("hourly Code: got %v, want %v", hrCond.Code, iface.CodeSunny)
	}
	assertApprox(t, "hourly PrecipM", *hrCond.PrecipM, 0.001)
	assertApprox(t, "hourly VisibleDistM", *hrCond.VisibleDistM, 10000)
	assertApprox(t, "hourly WindspeedKmph", *hrCond.WindspeedKmph, 7.2)
	assertApprox(t, "hourly WindGustKmph", *hrCond.WindGustKmph, 14.4)
}

func TestPirateWeatherToForecast(t *testing.T) {
	base := time.Date(2026, 6, 1, 10, 0, 0, 0, time.Local)
	pw := &pirateweather{}
	pw.Hourly.Data = []pirateweatherHourlyData{
		{Time: uint(base.Unix()), Icon: iconSunnyForTest()},
		{Time: uint(base.Add(2 * time.Hour).Unix()), Icon: iconCloudy},
		{Time: uint(base.AddDate(0, 0, 1).Unix()), Icon: iconRain},
		{Time: uint(base.AddDate(0, 0, 2).Unix()), Icon: iconSnow},
	}

	var data iface.Data
	pw.toForecast(&data, 2)
	if len(data.Forecast) != 2 {
		t.Fatalf("got %d days, want 2", len(data.Forecast))
	}
	if len(data.Forecast[0].Slots) != 2 || len(data.Forecast[1].Slots) != 1 {
		t.Errorf("unexpected slot counts: day0=%d day1=%d", len(data.Forecast[0].Slots), len(data.Forecast[1].Slots))
	}

	var allDays iface.Data
	pw.toForecast(&allDays, 5)
	if len(allDays.Forecast) != 3 {
		t.Fatalf("expected final day flushed (3 days), got %d", len(allDays.Forecast))
	}

	var empty iface.Data
	(&pirateweather{}).toForecast(&empty, 3)
	if len(empty.Forecast) != 0 {
		t.Errorf("expected 0 days for empty hourly data, got %d", len(empty.Forecast))
	}
}

func iconSunnyForTest() pirateweatherIcon { return iconClearDay }

// --- WorldWeatherOnline ---

func TestWWOParseCond(t *testing.T) {
	date := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	cond := wwoParseCond(wwoCond{
		TmpCor:        intPtr(40),
		TmpCode:       113,
		TmpDesc:       []struct{ Value string }{{Value: "Sunny"}},
		FeelsLikeC:    floatPtr(22),
		PrecipMM:      floatPtr(5.0),
		TmpTempC:      floatPtr(25),
		TmpTempC2:     floatPtr(20),
		TmpTime:       intPtr(1200),
		VisibleDistKM: floatPtr(10),
		WindGustKmph:  floatPtr(30),
		WinddirDegree: intPtr(365),
		WindspeedKmph: floatPtr(15),
	}, date)

	if cond.Code != iface.CodeSunny || cond.Desc != "Sunny" {
		t.Errorf("got code=%v desc=%q", cond.Code, cond.Desc)
	}
	assertApprox(t, "TempC precedence", *cond.TempC, 25)
	assertApprox(t, "PrecipM", *cond.PrecipM, 0.005)
	assertApprox(t, "VisibleDistM", *cond.VisibleDistM, 10000)
	if *cond.WinddirDegree != 5 {
		t.Errorf("WinddirDegree mod 360: got %d, want 5", *cond.WinddirDegree)
	}
	if cond.Time.Hour() != 12 || cond.Time.Minute() != 0 {
		t.Errorf("Time: got %v, want 12:00", cond.Time)
	}

	// Fallback to TmpTempC2, negative wind degree ignored, unknown code, nil optional fields
	for _, hhmm := range []int{0, 300, 1200, 2100} {
		tc := wwoParseCond(wwoCond{
			TmpCode:       9999,
			TmpTempC2:     floatPtr(17),
			TmpTime:       intPtr(hhmm),
			WinddirDegree: intPtr(-10),
		}, date)
		if tc.Code != iface.CodeUnknown {
			t.Errorf("Code: got %v, want %v", tc.Code, iface.CodeUnknown)
		}
		assertApprox(t, "TmpTempC2 fallback", *tc.TempC, 17)
		if tc.WinddirDegree != nil {
			t.Errorf("expected nil WinddirDegree for negative input, got %d", *tc.WinddirDegree)
		}
		if tc.PrecipM != nil || tc.VisibleDistM != nil {
			t.Errorf("expected nil precip/visibility, got %+v", tc)
		}
		if tc.Time.Hour() != hhmm/100 || tc.Time.Minute() != hhmm%100 {
			t.Errorf("hhmm=%d: got %v", hhmm, tc.Time)
		}
	}
}

func TestWWOParseDay(t *testing.T) {
	valid := wwoParseDay(wwoDay{
		Date:   "2026-06-15",
		Hourly: []wwoCond{{TmpCode: 116, TmpTime: intPtr(900)}},
	}, 0)
	if valid.Date.Format("2006-01-02") != "2026-06-15" {
		t.Errorf("Date: got %v, want 2026-06-15", valid.Date)
	}
	if len(valid.Slots) != 1 || valid.Slots[0].Code != iface.CodePartlyCloudy {
		t.Errorf("unexpected slots: %+v", valid.Slots)
	}

	invalid := wwoParseDay(wwoDay{Date: "not-a-date"}, 2)
	if invalid.Date.IsZero() {
		t.Error("expected fallback date for invalid day string")
	}
}

func TestWWOUnmarshalLang(t *testing.T) {
	body := []byte(`{
		"data": {
			"current_condition": [{
				"weatherCode": "113",
				"weatherDesc": [{"value": "Sunny"}],
				"lang_de": [{"value": "Sonnig"}]
			}],
			"weather": [{
				"date": "2026-06-01",
				"hourly": [{
					"weatherCode": "116",
					"weatherDesc": [{"value": "Partly cloudy"}],
					"lang_de": [{"value": "Teilweise bewölkt"}]
				}]
			}]
		}
	}`)

	var deResp wwoResponse
	if err := wwoUnmarshalLang(body, &deResp, "de"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := deResp.Data.CurCond[0].TmpDesc[0].Value; got != "Sonnig" {
		t.Errorf("current desc: got %q, want %q", got, "Sonnig")
	}
	if got := deResp.Data.Days[0].Hourly[0].TmpDesc[0].Value; got != "Teilweise bewölkt" {
		t.Errorf("hourly desc: got %q, want %q", got, "Teilweise bewölkt")
	}

	var frResp wwoResponse
	if err := wwoUnmarshalLang(body, &frResp, "fr"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := frResp.Data.CurCond[0].TmpDesc[0].Value; got != "Sunny" {
		t.Errorf("expected default desc preserved for missing lang_fr, got %q", got)
	}

	var badResp wwoResponse
	if err := wwoUnmarshalLang([]byte(`{invalid`), &badResp, "de"); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

// --- Caiyun ---

func TestCaiyunParseCoordinates(t *testing.T) {
	lat, lng, err := ParseCoordinates("39.9042,116.4074")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(lat-39.9042) > 1e-6 || math.Abs(lng-116.4074) > 1e-6 {
		t.Errorf("got (%v, %v)", lat, lng)
	}

	lat, lng, err = ParseCoordinates("-33.8688,-70.6693")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(lat+33.8688) > 1e-6 || math.Abs(lng+70.6693) > 1e-6 {
		t.Errorf("got (%v, %v)", lat, lng)
	}

	for _, bad := range []string{"onlyone", "1,2,3", "abc,2", "1,xyz"} {
		if _, _, err := ParseCoordinates(bad); err == nil {
			t.Errorf("expected error for %q, got nil", bad)
		}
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
		if got, ok := SkyconToIfaceCode[skycon]; !ok || got != want {
			t.Errorf("SkyconToIfaceCode[%q] = (%v, %v), want (%v, true)", skycon, got, ok, want)
		}
	}
}
