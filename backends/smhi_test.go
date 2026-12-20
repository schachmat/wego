package backends

import (
	"io"
	"net/http"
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

func TestSMHIParseCurrentSelectsLatestPastSlot(t *testing.T) {
	c := &smhiConfig{}
	now := time.Now().UTC()

	t.Run("picks latest slot at or before now", func(t *testing.T) {
		resp := &smhiResponse{
			TimeSeries: []*smhiTimeSeries{
				{Time: now.Add(-2 * time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: 10, SymbolCode: 6}},
				{Time: now.Add(-10 * time.Minute).Format(time.RFC3339), Data: smhiData{AirTemperature: 15, SymbolCode: 1}},
				{Time: now.Add(time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: 20, SymbolCode: 3}},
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
	})

	t.Run("all future slots picks first entry", func(t *testing.T) {
		resp := &smhiResponse{
			TimeSeries: []*smhiTimeSeries{
				{Time: now.Add(time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: 18, SymbolCode: 3}},
				{Time: now.Add(2 * time.Hour).Format(time.RFC3339), Data: smhiData{AirTemperature: 21, SymbolCode: 1}},
			},
		}
		got, err := c.parseCurrent(resp)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertApprox(t, "TempC", *got.TempC, 18)
	})

	t.Run("empty timeseries errors", func(t *testing.T) {
		if _, err := c.parseCurrent(&smhiResponse{}); err == nil {
			t.Fatal("expected error for empty timeSeries")
		}
	})
}

func TestSMHIParseForecastKeepsFinalDayAndConsistentUTC(t *testing.T) {
	c := &smhiConfig{}
	resp := &smhiResponse{
		TimeSeries: []*smhiTimeSeries{
			{Time: "2026-06-01T22:00:00Z", Data: smhiData{AirTemperature: 12, SymbolCode: 1}},
			{Time: "2026-06-01T23:00:00Z", Data: smhiData{AirTemperature: 11, SymbolCode: 1}},
			{Time: "2026-06-02T00:00:00Z", Data: smhiData{AirTemperature: 10, SymbolCode: 3}},
			{Time: "2026-06-02T01:00:00Z", Data: smhiData{AirTemperature: 9, SymbolCode: 3}},
		},
	}

	days, err := c.parseForecast(resp, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(days) != 2 {
		t.Fatalf("got %d days, want 2 (final day must be kept)", len(days))
	}
	if days[0].Date.Format("2006-01-02") != "2026-06-01" || len(days[0].Slots) != 2 {
		t.Errorf("day 0: date=%v slots=%d, want 2026-06-01 with 2 slots", days[0].Date, len(days[0].Slots))
	}
	if days[1].Date.Format("2006-01-02") != "2026-06-02" || len(days[1].Slots) != 2 {
		t.Errorf("day 1: date=%v slots=%d, want 2026-06-02 with 2 slots", days[1].Date, len(days[1].Slots))
	}

	zeroDays, err := c.parseForecast(resp, 0)
	if err != nil {
		t.Fatalf("unexpected error for numDays=0: %v", err)
	}
	if len(zeroDays) != 0 {
		t.Errorf("numDays=0: got %d days, want 0", len(zeroDays))
	}
}

func TestSMHIFetchClosesBodyOnNon200(t *testing.T) {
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

	c := &smhiConfig{}
	if _, err := c.fetch("https://example.invalid/data.json"); err == nil {
		t.Fatal("expected error for HTTP 500")
	}
	if !body.closed {
		t.Error("expected response body to be closed on non-200 status")
	}
}
