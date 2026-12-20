package backends

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

// --- JSON backend ---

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

	b := &jsnConfig{}
	if got, err := b.Fetch(path, 2); err != nil || len(got.Forecast) != 2 || got.Location != "Fixture City" {
		t.Errorf("Fetch(path, 2): got location=%q days=%d err=%v, want 2", got.Location, len(got.Forecast), err)
	}
	if got, err := b.Fetch(path, 5); err != nil || len(got.Forecast) != 3 {
		t.Errorf("Fetch(path, 5): got %d days err=%v, want 3", len(got.Forecast), err)
	}
	if got, err := b.Fetch(path, 0); err != nil || len(got.Forecast) != 0 {
		t.Errorf("Fetch(path, 0): got %d days err=%v, want 0", len(got.Forecast), err)
	}
}
