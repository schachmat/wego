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

func TestOWMErrorResponseUnmarshal(t *testing.T) {
	t.Run("string cod", func(t *testing.T) {
		err := owmErrorResponseHandler([]byte(`{"cod":"404","message":"city not found"}`), "http://example.test")
		if err == nil || !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "city not found") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("numeric cod", func(t *testing.T) {
		var r owmErrorResponse
		if err := json.Unmarshal([]byte(`{"cod":401,"message":"Invalid API key"}`), &r); err != nil {
			t.Fatalf("unexpected unmarshal error: %v", err)
		}
		if r.Code != "401" || r.Message != "Invalid API key" {
			t.Errorf("got %+v", r)
		}
	})

	t.Run("invalid cod type", func(t *testing.T) {
		var r owmErrorResponse
		if err := json.Unmarshal([]byte(`{"cod":true,"message":"bad"}`), &r); err == nil {
			t.Fatal("expected error for boolean cod")
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		err := owmErrorResponseHandler([]byte(`{invalid`), "http://example.test")
		if err == nil || !strings.Contains(err.Error(), "unable to unmarshal error response") {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestOWMParseCond(t *testing.T) {
	c := &owmConfig{}
	loc := time.FixedZone("", -8*3600)

	t.Run("all fields including rain and snow combined", func(t *testing.T) {
		var b owmDataBlock
		b.Dt = 1700000000
		b.Main.TempC = floatPtr(18.5)
		b.Main.FeelsLikeC = floatPtr(17.0)
		b.Main.Humidity = intPtr(65)
		b.Weather = []struct {
			Description string `json:"description"`
			ID          int    `json:"id"`
		}{{Description: "light rain", ID: 500}}
		b.Wind.Speed = floatPtr(5)
		b.Wind.Gust = floatPtr(8)
		b.Wind.Deg = floatPtr(270)
		b.Visibility = floatPtr(10000)
		b.Pop = floatPtr(0.35)
		b.Rain.MM3h = floatPtr(4.5)
		b.Snow.MM3h = floatPtr(1.5)

		cond := c.parseCond(b, loc)
		if cond.Code != iface.CodeLightShowers || cond.Desc != "light rain" {
			t.Errorf("got code=%v desc=%q", cond.Code, cond.Desc)
		}
		assertApprox(t, "TempC", *cond.TempC, 18.5)
		assertApprox(t, "FeelsLikeC", *cond.FeelsLikeC, 17.0)
		if *cond.Humidity != 65 || *cond.WinddirDegree != 270 {
			t.Errorf("humidity=%d winddir=%d", *cond.Humidity, *cond.WinddirDegree)
		}
		assertApprox(t, "WindspeedKmph", *cond.WindspeedKmph, 18.0)
		assertApprox(t, "WindGustKmph", *cond.WindGustKmph, 28.8)
		assertApprox(t, "VisibleDistM", *cond.VisibleDistM, 10000)
		if *cond.ChanceOfRainPercent != 35 {
			t.Errorf("ChanceOfRainPercent: got %d, want 35", *cond.ChanceOfRainPercent)
		}
		assertApprox(t, "PrecipM", *cond.PrecipM, 0.002)
		if _, offset := cond.Time.Zone(); offset != -8*3600 {
			t.Errorf("expected timezone offset -28800, got %d", offset)
		}
	})

	t.Run("calm wind 0.0 preserved while omitted fields stay nil", func(t *testing.T) {
		var calm owmDataBlock
		calm.Dt = 1700000000
		calm.Wind.Speed = floatPtr(0)
		condCalm := c.parseCond(calm, time.UTC)
		if condCalm.WindspeedKmph == nil || *condCalm.WindspeedKmph != 0 {
			t.Errorf("expected calm WindspeedKmph=0, got %v", condCalm.WindspeedKmph)
		}

		empty := owmDataBlock{Dt: 1700000000}
		condEmpty := c.parseCond(empty, time.UTC)
		if condEmpty.Code != iface.CodeUnknown || condEmpty.Desc != "" {
			t.Errorf("expected unknown/empty, got (%v, %q)", condEmpty.Code, condEmpty.Desc)
		}
		if condEmpty.TempC != nil || condEmpty.FeelsLikeC != nil || condEmpty.Humidity != nil ||
			condEmpty.WindspeedKmph != nil || condEmpty.WindGustKmph != nil || condEmpty.WinddirDegree != nil ||
			condEmpty.VisibleDistM != nil || condEmpty.ChanceOfRainPercent != nil || condEmpty.PrecipM != nil {
			t.Errorf("expected all optional fields nil, got %+v", condEmpty)
		}
	})
}

func TestOWMFetchEndToEndAndFixture(t *testing.T) {
	fixture := loadFixture(t, "owm/forecast.json")
	var gotQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQueries = append(gotQueries, r.URL.RawQuery)
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	keyFile := writeTempKeyFile(t, "owm-secret")
	c := &owmConfig{apiKeyFile: keyFile, lang: "de", baseURL: srv.URL + "/data/2.5/forecast?%s&appid=%s&units=metric&lang=%s"}

	data, err := c.Fetch(context.Background(), "San Francisco", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data.Location != "San Francisco, US" {
		t.Errorf("Location: got %q, want %q", data.Location, "San Francisco, US")
	}
	if data.GeoLoc == nil {
		t.Fatal("expected GeoLoc")
	}
	assertApprox(t, "Latitude", data.GeoLoc.Latitude, 37.7749)
	assertApprox(t, "Longitude", data.GeoLoc.Longitude, -122.4194)
	assertApprox(t, "Current.PrecipM (rain+snow)", *data.Current.PrecipM, 0.0015)
	if len(data.Forecast) != 2 {
		t.Fatalf("got %d forecast days, want 2", len(data.Forecast))
	}
	if _, offset := data.Current.Time.Zone(); offset != -28800 {
		t.Errorf("expected city timezone offset -28800, got %d", offset)
	}
	if !data.Forecast[0].Astronomy.Sunrise.Equal(time.Unix(1611415194, 0)) {
		t.Errorf("Sunrise mismatch: %v", data.Forecast[0].Astronomy.Sunrise)
	}
	if data.Forecast[1].Slots[0].WindspeedKmph == nil || *data.Forecast[1].Slots[0].WindspeedKmph != 0 {
		t.Errorf("expected calm wind 0.0 on day 1 slot 0, got %v", data.Forecast[1].Slots[0].WindspeedKmph)
	}

	if _, err := c.Fetch(context.Background(), "10115", 0); err != nil {
		t.Fatalf("zip fetch error: %v", err)
	}
	if _, err := c.Fetch(context.Background(), "94040,us", 0); err != nil {
		t.Fatalf("zip+country fetch error: %v", err)
	}
	dCoords, err := c.Fetch(context.Background(), "52.52,13.405", 0)
	if err != nil {
		t.Fatalf("coords fetch error: %v", err)
	}
	if len(dCoords.Forecast) != 0 {
		t.Errorf("numdays=0 expected empty forecast, got %d", len(dCoords.Forecast))
	}
	if !strings.Contains(gotQueries[0], "q=San+Francisco") ||
		!strings.Contains(gotQueries[1], "zip=10115") ||
		!strings.Contains(gotQueries[2], "zip=94040%2Cus") ||
		!strings.Contains(gotQueries[3], "lat=52.52&lon=13.405") {
		t.Errorf("unexpected queries: %v", gotQueries)
	}
}

func TestOWMFetchErrorsAndRedaction(t *testing.T) {
	const secret = "owm-super-secret-key"
	c := &owmConfig{apiKey: secret, debug: true}

	t.Run("closed server redacts secret in error and log", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		rawURL := srv.URL + "?appid=" + secret
		srv.Close()

		var err error
		var logOut string
		stdout := captureBackendStdout(t, func() {
			logOut = captureLogOutput(t, func() {
				_, err = c.fetch(context.Background(), rawURL, secret)
			})
		})
		if err == nil || stdout != "" {
			t.Fatalf("err=%v stdout=%q", err, stdout)
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(logOut, secret) {
			t.Errorf("secret leaked: err=%v log=%s", err, logOut)
		}
		if !strings.Contains(err.Error(), "REDACTED") || !strings.Contains(logOut, "REDACTED") {
			t.Errorf("expected REDACTED: err=%v log=%s", err, logOut)
		}
	})

	t.Run("401 numeric cod and 404 string cod", func(t *testing.T) {
		srv401 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"cod":401,"message":"Invalid API key"}`))
		}))
		defer srv401.Close()

		if _, err := c.fetch(context.Background(), srv401.URL+"?appid="+secret, secret); err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), secret) {
			t.Fatalf("401 unexpected error: %v", err)
		}

		srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"cod":"404","message":"city not found"}`))
		}))
		defer srv404.Close()

		if _, err := c.fetch(context.Background(), srv404.URL, secret); err == nil || !strings.Contains(err.Error(), "city not found") {
			t.Fatalf("404 unexpected error: %v", err)
		}
	})

	t.Run("invalid JSON and cod not 200", func(t *testing.T) {
		srvBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		}))
		defer srvBad.Close()
		if _, err := c.fetch(context.Background(), srvBad.URL+"?appid="+secret, secret); err == nil || !strings.Contains(err.Error(), "parse json") || strings.Contains(err.Error(), secret) {
			t.Fatalf("invalid JSON unexpected error: %v", err)
		}

		srvCod := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"cod":"500","list":[]}`))
		}))
		defer srvCod.Close()
		if _, err := c.fetch(context.Background(), srvCod.URL, secret); err == nil || !strings.Contains(err.Error(), "erroneous response") {
			t.Fatalf("bad cod unexpected error: %v", err)
		}
	})
}
