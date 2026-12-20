package backends

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestParseOpenMeteoLocation(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"48.8566,2.3522", "latitude=48.8566&longitude=2.3522"},
		{"-33.8688,-70.6693", "latitude=-33.8688&longitude=-70.6693"},
		{"52,13", "latitude=52&longitude=13"},
	}
	for _, tc := range valid {
		got, err := parseOpenMeteoLocation(tc.in)
		if err != nil {
			t.Errorf("parseOpenMeteoLocation(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("parseOpenMeteoLocation(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	for _, bad := range []string{"Paris", "", ",", "48.85,", ",2.35", "48.85, 2.35"} {
		if _, err := parseOpenMeteoLocation(bad); err == nil {
			t.Errorf("parseOpenMeteoLocation(%q) expected error, got nil", bad)
		}
	}
}

func TestOpenMeteoWMOCodesAndDescriptions(t *testing.T) {
	cases := []struct {
		code     int
		wantCode iface.WeatherCode
		wantDesc string
	}{
		{0, iface.CodeSunny, "Clear sky"},
		{3, iface.CodeVeryCloudy, "Overcast"},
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

	cfg := &openmeteoConfig{}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local).Unix()
	for _, tc := range cases {
		cur := parseCurCond(curCond{Time: now, WeatherCode: tc.code})
		if cur.Code != tc.wantCode || cur.Desc != tc.wantDesc {
			t.Errorf("parseCurCond(code=%d): got (%v, %q), want (%v, %q)", tc.code, cur.Code, cur.Desc, tc.wantCode, tc.wantDesc)
		}

		days := cfg.parseDaily(Hourly{Time: []int64{now}, WeatherCode: []int{tc.code}})
		if len(days) != 1 || days[0].Slots[0].Code != tc.wantCode || days[0].Slots[0].Desc != tc.wantDesc {
			t.Errorf("parseDaily(code=%d): got %+v, want (%v, %q)", tc.code, days, tc.wantCode, tc.wantDesc)
		}
	}
}

func TestOpenMeteoFullFieldNormalization(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local).Unix()
	cur := parseCurCond(curCond{
		Time:                now,
		Temperature2M:       floatPtr(18.5),
		ApparentTemperature: floatPtr(17.0),
		RelativeHumidity2M:  intPtr(65),
		Precipitation:       floatPtr(2.5),
		WeatherCode:         61,
		WindSpeed10M:        floatPtr(14.0),
		WindGusts10M:        floatPtr(25.0),
		WindDirection10M:    intPtr(180),
	})
	if *cur.Humidity != 65 {
		t.Errorf("Humidity: got %d, want 65", *cur.Humidity)
	}
	assertApprox(t, "current PrecipM", *cur.PrecipM, 0.0025)
	assertApprox(t, "current WindspeedKmph", *cur.WindspeedKmph, 14.0)
	assertApprox(t, "current WindGustKmph", *cur.WindGustKmph, 25.0)
	if cur.Desc != "Slight rain" {
		t.Errorf("Desc: got %q, want %q", cur.Desc, "Slight rain")
	}

	cfg := &openmeteoConfig{}
	days := cfg.parseDaily(Hourly{
		Time:                     []int64{now},
		Temperature2M:            []*float32{floatPtr(16.0)},
		ApparentTemperature:      []*float32{floatPtr(15.0)},
		RelativeHumidity2M:       []*int{intPtr(70)},
		Precipitation:            []*float32{floatPtr(4.0)},
		PrecipitationProbability: []*int{intPtr(80)},
		Visibility:               []*float32{floatPtr(9500)},
		WeatherCode:              []int{80},
		WindSpeed10M:             []*float32{floatPtr(12.0)},
		WindGusts10M:             []*float32{floatPtr(22.0)},
		WindDirection10M:         []*int{intPtr(270)},
	})
	if len(days) != 1 || len(days[0].Slots) != 1 {
		t.Fatalf("unexpected forecast shape: %+v", days)
	}
	s := days[0].Slots[0]
	if *s.Humidity != 70 || *s.ChanceOfRainPercent != 80 {
		t.Errorf("humidity=%d cor=%d, want 70/80", *s.Humidity, *s.ChanceOfRainPercent)
	}
	assertApprox(t, "slot PrecipM", *s.PrecipM, 0.004)
	assertApprox(t, "slot VisibleDistM", *s.VisibleDistM, 9500)
	assertApprox(t, "slot WindspeedKmph", *s.WindspeedKmph, 12.0)
	assertApprox(t, "slot WindGustKmph", *s.WindGustKmph, 22.0)
	if s.Desc != "Slight rain showers" {
		t.Errorf("slot Desc: got %q", s.Desc)
	}
}

func TestOpenMeteoFetchFieldsAndShortDailySlices(t *testing.T) {
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)
	d2 := base.AddDate(0, 0, 1)
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		resp := openmeteoResponse{
			Latitude:  48.8566,
			Longitude: 2.3522,
			Current: curCond{
				Time:               base.Unix(),
				Temperature2M:      floatPtr(20),
				RelativeHumidity2M: intPtr(55),
				Precipitation:      floatPtr(1.0),
				WeatherCode:        95,
				WindSpeed10M:       floatPtr(10),
				WindGusts10M:       floatPtr(20),
			},
			Hourly: Hourly{
				Time:        []int64{base.Unix(), d2.Unix()},
				WeatherCode: []int{95, 71},
			},
			Daily: Daily{}, // intentionally empty to verify bounds checking
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	orig := openmeteoURI
	openmeteoURI = srv.URL + "/v1/forecast?"
	defer func() { openmeteoURI = orig }()

	cfg := &openmeteoConfig{apiKey: "om-test-key"}
	data, err := cfg.Fetch("48.8566,2.3522", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, want := range []string{"apikey=om-test-key", "relative_humidity_2m", "precipitation_probability", "visibility", "wind_speed_10m", "wind_gusts_10m"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("expected query to contain %q, got %s", want, gotQuery)
		}
	}
	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc to be populated")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 48.8566)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, 2.3522)
	if data.Current.Code != iface.CodeThunderyShowers || data.Current.Desc != "Thunderstorm" {
		t.Errorf("unexpected current: %+v", data.Current)
	}
	if len(data.Forecast) != 2 {
		t.Errorf("expected 2 forecast days without panic on empty Daily slices, got %d", len(data.Forecast))
	}
}
