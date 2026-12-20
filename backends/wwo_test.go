package backends

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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

func TestWWOFetchReturnsJSONParseErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{not json`))
	}))
	defer srv.Close()

	origW, origS := wwoWuri, wwoSuri
	wwoWuri = srv.URL + "/weather?"
	wwoSuri = srv.URL + "/search?"
	defer func() {
		wwoWuri = origW
		wwoSuri = origS
	}()

	for _, lang := range []string{"", "de"} {
		t.Run("lang="+lang, func(t *testing.T) {
			c := &wwoConfig{apiKey: "wwo-secret", language: lang}
			_, err := c.Fetch("Berlin", 1)
			if err == nil || !strings.Contains(err.Error(), "unable to parse weather data") {
				t.Fatalf("lang=%q: expected parse error, got %v", lang, err)
			}
		})
	}
}
