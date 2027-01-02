package backends

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestOpenMeteoWMOCodesAndDescriptions(t *testing.T) {
	cases := []struct {
		code     int
		wantCode iface.WeatherCode
		wantDesc string
	}{
		{0, iface.CodeSunny, "Clear sky"},
		{3, iface.CodeVeryCloudy, "Overcast"},
		{61, iface.CodeLightShowers, "Slight rain"},
		{71, iface.CodeLightSnow, "Slight snow fall"},
		{73, iface.CodeLightSnow, "Moderate snow fall"},
		{75, iface.CodeHeavySnow, "Heavy snow fall"},
		{77, iface.CodeLightSnow, "Snow grains"},
		{80, iface.CodeLightShowers, "Slight rain showers"},
		{81, iface.CodeLightShowers, "Moderate rain showers"},
		{82, iface.CodeHeavyShowers, "Violent rain showers"},
		{85, iface.CodeLightSnowShowers, "Slight snow showers"},
		{86, iface.CodeHeavySnowShowers, "Heavy snow showers"},
		{95, iface.CodeThunderyShowers, "Thunderstorm"},
		{96, iface.CodeThunderyHeavyRain, "Thunderstorm with slight hail"},
		{99, iface.CodeThunderyHeavyRain, "Thunderstorm with heavy hail"},
	}

	c := &openmeteoConfig{}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).Unix()
	for _, tc := range cases {
		cur := parseOpenMeteoCurrent(openmeteoCurrent{Time: now, WeatherCode: intPtr(tc.code)}, time.UTC)
		if cur.Code != tc.wantCode || cur.Desc != tc.wantDesc {
			t.Errorf("current(code=%d): got (%v, %q), want (%v, %q)", tc.code, cur.Code, cur.Desc, tc.wantCode, tc.wantDesc)
		}
		days := c.parseDaily(openmeteoHourly{Time: []int64{now}, WeatherCode: []*int{intPtr(tc.code)}}, 1, time.UTC)
		if len(days) != 1 || days[0].Slots[0].Code != tc.wantCode || days[0].Slots[0].Desc != tc.wantDesc {
			t.Errorf("daily(code=%d): got %+v", tc.code, days)
		}
	}
}

func TestOpenMeteoNilFieldsAndUnits(t *testing.T) {
	unknown := parseOpenMeteoCurrent(openmeteoCurrent{WeatherCode: intPtr(999)}, time.UTC)
	if unknown.Code != iface.CodeUnknown || unknown.TempC != nil || unknown.FeelsLikeC != nil || unknown.WinddirDegree != nil {
		t.Errorf("expected unknown/nil optional fields, got %+v", unknown)
	}
	omittedCode := parseOpenMeteoCurrent(openmeteoCurrent{}, time.UTC)
	if omittedCode.Code != iface.CodeUnknown || omittedCode.Desc != "" {
		t.Errorf("expected unknown/empty when weather_code omitted, got %+v", omittedCode)
	}

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).Unix()
	cur := parseOpenMeteoCurrent(openmeteoCurrent{
		Time:                now,
		Interval:            900,
		Temperature2M:       floatPtr(18.5),
		ApparentTemperature: floatPtr(17.0),
		RelativeHumidity2M:  intPtr(65),
		Precipitation:       floatPtr(2.5),
		WeatherCode:         intPtr(61),
		WindSpeed10M:        floatPtr(14.0),
		WindGusts10M:        floatPtr(25.0),
		WindDirection10M:    intPtr(180),
	}, time.UTC)
	assertApprox(t, "current PrecipM", *cur.PrecipM, 0.01) // 2.5 mm in 15 minutes
	assertApprox(t, "current WindspeedKmph", *cur.WindspeedKmph, 14.0)
	assertApprox(t, "current WindGustKmph", *cur.WindGustKmph, 25.0)
	if *cur.Humidity != 65 || cur.Desc != "Slight rain" {
		t.Errorf("unexpected current: %+v", cur)
	}
}

func TestOpenMeteoFetchFixtureTimezoneAndB9SunriseAlignment(t *testing.T) {
	fixture := loadFixture(t, "openmeteo/forecast.json")
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := &openmeteoConfig{apiKey: "om-test-key", baseURL: srv.URL + "/v1/forecast?"}
	data, err := c.Fetch(context.Background(), "35.6762,139.6503", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"latitude=35.6762&longitude=139.6503", "timezone=auto", "apikey=om-test-key", "forecast_days=2"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("expected query to contain %q, got %q", want, gotQuery)
		}
	}
	if _, offset := data.Current.Time.Zone(); offset != 9*3600 {
		t.Errorf("expected Asia/Tokyo offset +32400, got %d", offset)
	}
	assertApprox(t, "current PrecipM", *data.Current.PrecipM, 0.004) // 1 mm in 15 minutes
	if len(data.Forecast) != 2 {
		t.Fatalf("got %d days, want 2", len(data.Forecast))
	}
	if !data.Forecast[0].Astronomy.Sunrise.Equal(time.Unix(1780255800, 0)) {
		t.Errorf("day 0 sunrise mismatch: %v", data.Forecast[0].Astronomy.Sunrise)
	}
	if !data.Forecast[1].Astronomy.Sunrise.Equal(time.Unix(1780342200, 0)) {
		t.Errorf("day 1 sunrise mismatch: %v", data.Forecast[1].Astronomy.Sunrise)
	}

	// B9: daily sunrise matched by calendar date even when hourly skips day 0.
	forecast := []iface.Day{{Date: time.Date(2026, 6, 2, 12, 0, 0, 0, time.FixedZone("JST", 9*3600))}}
	attachOpenMeteoAstro(forecast, openmeteoDaily{
		Time:    []int64{1780239600, 1780326000}, // June 1 JST, June 2 JST
		Sunrise: []int64{1780255800, 1780342200},
		Sunset:  []int64{1780307400, 1780393800},
	}, time.FixedZone("JST", 9*3600))
	if !forecast[0].Astronomy.Sunrise.Equal(time.Unix(1780342200, 0)) {
		t.Errorf("expected day 1 sunrise matched by date, got %v", forecast[0].Astronomy.Sunrise)
	}

	// numdays <= 0 returns current only with no error.
	d0, err := c.Fetch(context.Background(), "35.6762,139.6503", 0)
	if err != nil || len(d0.Forecast) != 0 {
		t.Errorf("numdays=0: forecast=%d err=%v", len(d0.Forecast), err)
	}
	if !strings.Contains(gotQuery, "forecast_days=1") {
		t.Errorf("expected forecast_days=1 sent for numdays=0, got %q", gotQuery)
	}
}

func TestOpenMeteoShortDailySlicesAndOffsetFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := openmeteoResponse{
			Latitude:             48.8566,
			Longitude:            2.3522,
			UtcOffsetSeconds:     7200,
			TimezoneAbbreviation: "CEST",
			Timezone:             "Invalid/Zone",
			Current:              openmeteoCurrent{Time: 1780315200, WeatherCode: intPtr(0)},
			Hourly:               openmeteoHourly{Time: []int64{1780315200, 1780401600}, WeatherCode: []*int{intPtr(0), intPtr(1)}},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	data, err := (&openmeteoConfig{baseURL: srv.URL + "?"}).Fetch(context.Background(), "48.8566,2.3522", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, offset := data.Current.Time.Zone(); offset != 7200 {
		t.Errorf("expected offset fallback +7200, got %d", offset)
	}
	if len(data.Forecast) != 2 {
		t.Errorf("expected 2 days with empty Daily slices, got %d", len(data.Forecast))
	}
}

func TestOpenMeteoNullHourlyWeatherCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"latitude": 48.8566,
			"longitude": 2.3522,
			"timezone": "UTC",
			"current": {"time": 1780315200, "weather_code": null},
			"hourly": {
				"time": [1780315200, 1780318800, 1780322400],
				"weather_code": [null, 0, 61]
			}
		}`))
	}))
	defer srv.Close()

	data, err := (&openmeteoConfig{baseURL: srv.URL + "?"}).Fetch(context.Background(), "48.8566,2.3522", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data.Current.Code != iface.CodeUnknown || data.Current.Desc != "" {
		t.Errorf("current(null): got (%v, %q), want (%v, %q)", data.Current.Code, data.Current.Desc, iface.CodeUnknown, "")
	}
	if len(data.Forecast) != 1 || len(data.Forecast[0].Slots) != 3 {
		t.Fatalf("unexpected forecast shape: %+v", data.Forecast)
	}

	want := []struct {
		code iface.WeatherCode
		desc string
	}{
		{iface.CodeUnknown, ""},
		{iface.CodeSunny, "Clear sky"},
		{iface.CodeLightShowers, "Slight rain"},
	}
	for i, tc := range want {
		slot := data.Forecast[0].Slots[i]
		if slot.Code != tc.code || slot.Desc != tc.desc {
			t.Errorf("slot %d: got (%v, %q), want (%v, %q)", i, slot.Code, slot.Desc, tc.code, tc.desc)
		}
	}
}
