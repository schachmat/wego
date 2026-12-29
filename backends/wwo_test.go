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

func TestWWOParseDayInvalidDateUsesFallbackForSlots(t *testing.T) {
	day := wwoParseDay(wwoDay{
		Date:   "bad-date",
		Hourly: []wwoCond{{TmpCode: 113, TmpTime: intPtr(900)}},
	}, 1)
	if day.Date.IsZero() {
		t.Fatal("expected non-zero fallback day date")
	}
	if len(day.Slots) != 1 {
		t.Fatalf("expected 1 slot, got %d", len(day.Slots))
	}
	slotTime := day.Slots[0].Time
	if slotTime.Year() != day.Date.Year() || slotTime.Month() != day.Date.Month() || slotTime.Day() != day.Date.Day() {
		t.Errorf("slot date %v does not match fallback day date %v", slotTime, day.Date)
	}
	if slotTime.Hour() != 9 || slotTime.Minute() != 0 {
		t.Errorf("slot time: got %02d:%02d, want 09:00", slotTime.Hour(), slotTime.Minute())
	}
}

func TestWWOUnmarshalLang(t *testing.T) {
	body := loadFixture(t, "wwo/forecast.json")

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

func TestWWOFetchEndToEnd(t *testing.T) {
	fixture := loadFixture(t, "wwo/forecast.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			_, _ = w.Write([]byte(`{"search_api":{"result":[{"latitude":"52.52","longitude":"13.405"}]}}`))
		case "/weather":
			_, _ = w.Write(fixture)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	keyFile := writeTempKeyFile(t, "wwo-secret")
	c := &wwoConfig{
		apiKeyFile:    keyFile,
		language:      "de",
		baseURL:       srv.URL + "/weather?",
		searchBaseURL: srv.URL + "/search?",
	}
	data, err := c.Fetch(context.Background(), "Berlin", 1)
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
		t.Fatalf("unexpected forecast: %+v", data.Forecast)
	}
	want := iface.Astro{
		Sunrise:  time.Date(2026, 6, 1, 4, 49, 0, 0, time.UTC),
		Sunset:   time.Date(2026, 6, 1, 21, 19, 0, 0, time.UTC),
		Moonrise: time.Date(2026, 6, 1, 22, 10, 0, 0, time.UTC),
	}
	if got := data.Forecast[0].Astronomy; got != want {
		t.Errorf("Astronomy: got %+v, want %+v", got, want)
	}
}

func TestWWOFetchReturnsJSONParseErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{not json`))
	}))
	defer srv.Close()

	for _, lang := range []string{"", "de"} {
		t.Run("lang="+lang, func(t *testing.T) {
			c := &wwoConfig{
				apiKey:        "wwo-secret",
				language:      lang,
				baseURL:       srv.URL + "/weather?",
				searchBaseURL: srv.URL + "/search?",
			}
			_, err := c.Fetch(context.Background(), "Berlin", 1)
			if err == nil || !strings.Contains(err.Error(), "unable to parse weather data") {
				t.Fatalf("lang=%q: expected parse error, got %v", lang, err)
			}
		})
	}
}
