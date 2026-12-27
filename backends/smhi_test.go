package backends

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

type trackingReadCloser struct {
	io.Reader
	closed bool
}

func (t *trackingReadCloser) Close() error {
	t.closed = true
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func f64p(v float64) *float64 { return ptr(v) }

func TestSMHIParsePrediction(t *testing.T) {
	c := &smhiConfig{}
	known, err := c.parsePrediction(&smhiTimeSeries{
		Time: "2026-06-01T12:00:00Z",
		Data: smhiData{
			AirTemperature:          f64p(15.5),
			WindFromDirection:       f64p(180),
			WindSpeed:               f64p(10),
			WindSpeedOfGust:         f64p(15),
			RelativeHumidity:        f64p(70),
			VisibilityInAir:         f64p(12.5),
			PrecipitationAmountMean: f64p(2.5),
			SymbolCode:              f64p(1),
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
		t.Errorf("winddir=%d humidity=%d", *known.WinddirDegree, *known.Humidity)
	}

	unknown, err := c.parsePrediction(&smhiTimeSeries{
		Time: "2026-06-01T12:00:00Z",
		Data: smhiData{SymbolCode: f64p(99)},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if unknown.Code != iface.CodeUnknown || !strings.Contains(unknown.Desc, "99") {
		t.Errorf("expected unknown fallback mentioning 99, got %+v", unknown)
	}
	if unknown.TempC != nil || unknown.WindspeedKmph != nil || unknown.WindGustKmph != nil ||
		unknown.WinddirDegree != nil || unknown.Humidity != nil || unknown.VisibleDistM != nil || unknown.PrecipM != nil {
		t.Errorf("expected omitted fields to remain nil, got %+v", unknown)
	}
}

func TestSMHIParseCurrentSelectsLatestPastSlot(t *testing.T) {
	c := &smhiConfig{}
	now := time.Now().UTC()

	resp := &smhiResponse{
		TimeSeries: []*smhiTimeSeries{
			{Time: now.Add(-2 * time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: f64p(10), SymbolCode: f64p(6)}},
			{Time: now.Add(-10 * time.Minute).Format(time.RFC3339), Data: smhiData{AirTemperature: f64p(15), SymbolCode: f64p(1)}},
			{Time: now.Add(time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: f64p(20), SymbolCode: f64p(3)}},
		},
	}
	got, err := c.parseCurrent(resp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertApprox(t, "TempC", *got.TempC, 15)
	if got.Code != iface.CodeSunny {
		t.Errorf("Code: got %v, want %v", got.Code, iface.CodeSunny)
	}

	futureResp := &smhiResponse{
		TimeSeries: []*smhiTimeSeries{
			{Time: now.Add(time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: f64p(18), SymbolCode: f64p(3)}},
			{Time: now.Add(2 * time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: f64p(21), SymbolCode: f64p(1)}},
		},
	}
	gotFuture, err := c.parseCurrent(futureResp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertApprox(t, "TempC future", *gotFuture.TempC, 18)

	if _, err := c.parseCurrent(&smhiResponse{}); err == nil {
		t.Fatal("expected error for empty timeSeries")
	}
}

func TestSMHIParseForecastKeepsFinalDayAndCapsAt10(t *testing.T) {
	c := &smhiConfig{}
	var series []*smhiTimeSeries
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	for d := 0; d < 12; d++ {
		series = append(series, &smhiTimeSeries{
			Time: base.AddDate(0, 0, d).Format(time.RFC3339),
			Data: smhiData{SymbolCode: f64p(1)},
		})
	}
	resp := &smhiResponse{TimeSeries: series}

	if days, err := c.parseForecast(resp, 15, time.UTC); err != nil || len(days) != 10 {
		t.Fatalf("expected cap at 10 days, got %d (err=%v)", len(days), err)
	}
	if days, err := c.parseForecast(resp, 0, time.UTC); err != nil || len(days) != 0 {
		t.Fatalf("numDays=0: got %d (err=%v)", len(days), err)
	}
}

func TestSMHIFetchEndToEndAndErrors(t *testing.T) {
	stubTimezone(t, "UTC")
	fixture := loadFixture(t, "smhi/forecast.json")
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	c := &smhiConfig{baseURL: srv.URL + "/lon/%s/lat/%s/data.json"}
	data, err := c.Fetch(context.Background(), "59.329,18.068", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/lon/18.068/lat/59.329/data.json" {
		t.Errorf("path: got %q", gotPath)
	}
	if !strings.Contains(data.Location, "SMHI") || data.GeoLoc == nil {
		t.Errorf("unexpected metadata: location=%q geoloc=%v", data.Location, data.GeoLoc)
	}
	if len(data.Forecast) != 3 {
		t.Fatalf("expected 3 days (final day flushed), got %d", len(data.Forecast))
	}

	t.Run("out of bounds includes nordic hint", func(t *testing.T) {
		errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("Requested point is out of bounds"))
		}))
		defer errSrv.Close()

		if _, err := c.fetch(context.Background(), errSrv.URL); err == nil || !strings.Contains(err.Error(), "nordic countries") {
			t.Fatalf("expected nordic countries hint, got %v", err)
		}
	})

	t.Run("closes body on non-200", func(t *testing.T) {
		body := &trackingReadCloser{Reader: strings.NewReader("server error")}
		origTransport := httpClient.Transport
		httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       body,
				Header:     make(http.Header),
			}, nil
		})
		defer func() { httpClient.Transport = origTransport }()

		if _, err := c.fetch(context.Background(), "https://example.invalid/data.json"); err == nil {
			t.Fatal("expected error for HTTP 500")
		}
		if !body.closed {
			t.Error("expected response body to be closed on non-200 status")
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{bad`))
		}))
		defer badSrv.Close()

		if _, err := c.fetch(context.Background(), badSrv.URL); err == nil || !strings.Contains(err.Error(), "parse json") {
			t.Fatalf("expected parse json error, got %v", err)
		}
	})
}
