package backends

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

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
