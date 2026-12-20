package backends

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWWOFetchEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			_, _ = w.Write([]byte(`{"search_api":{"result":[{"latitude":"52.52","longitude":"13.405"}]}}`))
		case "/weather":
			_, _ = w.Write([]byte(`{
				"data": {
					"request": [{"type": "City", "query": "Berlin, Germany"}],
					"current_condition": [{
						"weatherCode": "113",
						"temp_C": "20",
						"weatherDesc": [{"value": "Sunny"}],
						"lang_de": [{"value": "Sonnig"}]
					}],
					"weather": [{
						"date": "2026-06-01",
						"hourly": [{
							"time": "1200",
							"weatherCode": "116",
							"tempC": "21",
							"weatherDesc": [{"value": "Partly cloudy"}],
							"lang_de": [{"value": "Teilweise bewölkt"}]
						}]
					}]
				}
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origSuri, origWuri := wwoSuri, wwoWuri
	wwoSuri = srv.URL + "/search?"
	wwoWuri = srv.URL + "/weather?"
	defer func() {
		wwoSuri = origSuri
		wwoWuri = origWuri
	}()

	keyFile := writeTempKeyFile(t, "wwo-secret")
	c := &wwoConfig{apiKeyFile: keyFile, language: "de"}
	data, err := c.Fetch("Berlin", 1)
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
		t.Errorf("unexpected forecast: %+v", data.Forecast)
	}
}
