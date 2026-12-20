package backends

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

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
		if got := pirateweatherCodes[tc.icon]; got != tc.want {
			t.Errorf("icon %q: got %v, want %v", tc.icon, got, tc.want)
		}
	}
}

func TestPirateWeatherParseCondAndNilFields(t *testing.T) {
	cur := pirateweatherCondData{
		Time:                1700000000,
		Summary:             "Rain",
		Icon:                iconRain,
		Temperature:         floatPtr(12.5),
		ApparentTemperature: floatPtr(10.5),
		PrecipProbability:   floatPtr(0.75),
		PrecipIntensity:     floatPtr(3.2),
		Visibility:          floatPtr(8.5),
		WindSpeed:           floatPtr(5.0),
		WindGust:            floatPtr(9.0),
		WindBearing:         floatPtr(215.9),
		Humidity:            floatPtr(0.82),
	}
	cond := cur.toCond(time.UTC)
	if cond.Code != iface.CodeLightRain || cond.Desc != "Rain" {
		t.Errorf("got code=%v desc=%q", cond.Code, cond.Desc)
	}
	assertApprox(t, "TempC", *cond.TempC, 12.5)
	assertApprox(t, "FeelsLikeC", *cond.FeelsLikeC, 10.5)
	assertApprox(t, "PrecipM", *cond.PrecipM, 0.0032)
	assertApprox(t, "VisibleDistM", *cond.VisibleDistM, 8500)
	assertApprox(t, "WindspeedKmph", *cond.WindspeedKmph, 18.0)
	assertApprox(t, "WindGustKmph", *cond.WindGustKmph, 32.4)
	if *cond.ChanceOfRainPercent != 75 || *cond.WinddirDegree != 215 || *cond.Humidity != 82 {
		t.Errorf("unexpected ints: cor=%d dir=%d hum=%d", *cond.ChanceOfRainPercent, *cond.WinddirDegree, *cond.Humidity)
	}

	empty := (pirateweatherCondData{Time: 1700000000}).toCond(time.UTC)
	if empty.TempC != nil || empty.FeelsLikeC != nil || empty.PrecipM != nil ||
		empty.VisibleDistM != nil || empty.WindspeedKmph != nil || empty.WindGustKmph != nil ||
		empty.WinddirDegree != nil || empty.Humidity != nil || empty.ChanceOfRainPercent != nil {
		t.Errorf("expected nil optional fields, got %+v", empty)
	}
}

func TestPirateWeatherFetchFixtureTimezoneAstroAndAlerts(t *testing.T) {
	fixture := loadFixture(t, "pirateweather/forecast.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := &pirateweatherConfig{apiKey: "pw-secret", baseURL: srv.URL}
	data, err := c.Fetch(context.Background(), "40.748,-73.985", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 40.748)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, -73.985)
	if data.Current.Time.Location().String() != "America/New_York" {
		t.Errorf("expected America/New_York timezone, got %s", data.Current.Time.Location())
	}
	if len(data.Forecast) != 2 || len(data.Forecast[0].Slots) != 2 || len(data.Forecast[1].Slots) != 1 {
		t.Fatalf("unexpected forecast shape: %+v", data.Forecast)
	}
	if !data.Forecast[0].Astronomy.Sunrise.Equal(time.Unix(1780306080, 0)) {
		t.Errorf("day 0 sunrise mismatch: %v", data.Forecast[0].Astronomy.Sunrise)
	}
	if !data.Forecast[1].Astronomy.Sunset.Equal(time.Unix(1780446400, 0)) {
		t.Errorf("day 1 sunset mismatch: %v", data.Forecast[1].Astronomy.Sunset)
	}
	if len(data.Alerts) != 1 || data.Alerts[0].Title != "Winter Storm Warning" || !data.Alerts[0].Expires.Equal(time.Unix(1781553600, 0)) {
		t.Errorf("unexpected alerts: %+v", data.Alerts)
	}
	if parsePirateweatherAlerts(nil) != nil {
		t.Error("expected nil for empty alerts")
	}

	d0, err := c.Fetch(context.Background(), "40.748,-73.985", 0)
	if err != nil || len(d0.Forecast) != 0 {
		t.Errorf("numdays=0: forecast=%d err=%v", len(d0.Forecast), err)
	}
}

func TestPirateWeatherNon2xxRedactsAPIKey(t *testing.T) {
	const secret = "pw-super-secret"
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("error for key " + secret))
		}))
		c := &pirateweatherConfig{apiKey: secret, baseURL: srv.URL}
		_, err := c.Fetch(context.Background(), "40.748,-73.985", 1)
		srv.Close()
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Fatalf("status %d unexpected error: %v", status, err)
		}
	}
}
