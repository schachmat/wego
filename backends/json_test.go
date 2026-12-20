package backends

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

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

	b := &jsonConfig{}
	if got, err := b.Fetch(context.Background(), path, 2); err != nil || len(got.Forecast) != 2 || got.Location != "Fixture City" {
		t.Errorf("Fetch(path, 2): got location=%q days=%d err=%v, want 2", got.Location, len(got.Forecast), err)
	}
	if got, err := b.Fetch(context.Background(), path, 5); err != nil || len(got.Forecast) != 3 {
		t.Errorf("Fetch(path, 5): got %d days err=%v, want 3", len(got.Forecast), err)
	}
	if got, err := b.Fetch(context.Background(), path, 0); err != nil || len(got.Forecast) != 0 {
		t.Errorf("Fetch(path, 0): got %d days err=%v, want 0", len(got.Forecast), err)
	}
}

func TestJSONBackendSampleFixture(t *testing.T) {
	b := &jsonConfig{}
	path := filepath.Join("testdata", "json", "sample.json")

	for _, tc := range []struct {
		numdays int
		want    int
	}{
		{-1, 0},
		{0, 0},
		{1, 1},
		{5, 2},
	} {
		got, err := b.Fetch(context.Background(), path, tc.numdays)
		if err != nil {
			t.Fatalf("Fetch(sample.json, %d) unexpected error: %v", tc.numdays, err)
		}
		if got.Location != "Berlin, DE" {
			t.Errorf("Location: got %q, want %q", got.Location, "Berlin, DE")
		}
		if got.GeoLoc == nil {
			t.Fatal("expected GeoLoc in sample fixture")
		}
		if len(got.Forecast) != tc.want {
			t.Errorf("numdays=%d: got %d days, want %d", tc.numdays, len(got.Forecast), tc.want)
		}
		if tc.want >= 1 && len(got.Forecast[0].Slots) != 4 {
			t.Errorf("expected 4 slots on day 0, got %d", len(got.Forecast[0].Slots))
		}
		if len(got.Alerts) != 1 {
			t.Errorf("expected 1 alert, got %d", len(got.Alerts))
		}
	}

	if _, err := b.Fetch(context.Background(), filepath.Join(t.TempDir(), "missing.json"), 1); err == nil || !strings.HasPrefix(err.Error(), "json: read file ") {
		t.Errorf("expected prefixed read error, got %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Fetch(context.Background(), bad, 1); err == nil || !strings.HasPrefix(err.Error(), "json: parse file ") {
		t.Errorf("expected prefixed parse error, got %v", err)
	}
}
