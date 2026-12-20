package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestResolveConfigPath(t *testing.T) {
	t.Run("WEGORC takes highest precedence", func(t *testing.T) {
		tmp := t.TempDir()
		xdgHome := filepath.Join(tmp, "xdg")
		home := filepath.Join(tmp, "home")
		custom := filepath.Join(tmp, "custom", "my.wegorc")

		xdgCfg := filepath.Join(xdgHome, "wego", "wegorc")
		if err := os.MkdirAll(filepath.Dir(xdgCfg), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(xdgCfg, []byte(""), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".wegorc"), []byte(""), 0600); err != nil {
			t.Fatal(err)
		}

		t.Setenv("WEGORC", custom)
		t.Setenv("XDG_CONFIG_HOME", xdgHome)
		t.Setenv("HOME", home)

		got, err := resolveConfigPath()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != custom {
			t.Fatalf("got %q, want %q", got, custom)
		}
	})

	t.Run("existing XDG config takes precedence over legacy HOME", func(t *testing.T) {
		tmp := t.TempDir()
		xdgHome := filepath.Join(tmp, "xdg")
		home := filepath.Join(tmp, "home")

		xdgCfg := filepath.Join(xdgHome, "wego", "wegorc")
		if err := os.MkdirAll(filepath.Dir(xdgCfg), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(xdgCfg, []byte(""), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".wegorc"), []byte(""), 0600); err != nil {
			t.Fatal(err)
		}

		t.Setenv("WEGORC", "")
		t.Setenv("XDG_CONFIG_HOME", xdgHome)
		t.Setenv("HOME", home)

		got, err := resolveConfigPath()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != xdgCfg {
			t.Fatalf("got %q, want %q", got, xdgCfg)
		}
	})

	t.Run("falls back to existing legacy HOME/.wegorc", func(t *testing.T) {
		tmp := t.TempDir()
		xdgHome := filepath.Join(tmp, "xdg")
		home := filepath.Join(tmp, "home")
		legacy := filepath.Join(home, ".wegorc")

		if err := os.MkdirAll(home, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(legacy, []byte(""), 0600); err != nil {
			t.Fatal(err)
		}

		t.Setenv("WEGORC", "")
		t.Setenv("XDG_CONFIG_HOME", xdgHome)
		t.Setenv("HOME", home)

		got, err := resolveConfigPath()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != legacy {
			t.Fatalf("got %q, want %q", got, legacy)
		}
	})

	t.Run("creates default XDG directory when neither config exists", func(t *testing.T) {
		tmp := t.TempDir()
		xdgHome := filepath.Join(tmp, "xdg")
		home := filepath.Join(tmp, "home")
		if err := os.MkdirAll(home, 0755); err != nil {
			t.Fatal(err)
		}

		t.Setenv("WEGORC", "")
		t.Setenv("XDG_CONFIG_HOME", xdgHome)
		t.Setenv("HOME", home)

		want := filepath.Join(xdgHome, "wego", "wegorc")
		got, err := resolveConfigPath()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		info, err := os.Stat(filepath.Dir(want))
		if err != nil {
			t.Fatalf("expected config directory to be created: %v", err)
		}
		if !info.IsDir() {
			t.Fatalf("expected %q to be a directory", filepath.Dir(want))
		}
	})
}

func TestCacheFilePath(t *testing.T) {
	p1 := cacheFilePath("openweathermap", "40.748,-73.985", 3)
	p2 := cacheFilePath("openweathermap", "40.748,-73.985", 3)

	if p1 != p2 {
		t.Fatalf("expected deterministic path, got %q and %q", p1, p2)
	}
	if filepath.Dir(p1) != filepath.Clean(os.TempDir()) {
		t.Errorf("expected path inside %q, got %q", os.TempDir(), p1)
	}
	base := filepath.Base(p1)
	if !strings.HasPrefix(base, "wego-cache-") || !strings.HasSuffix(base, ".json") {
		t.Errorf("unexpected cache filename %q", base)
	}

	if cacheFilePath("openmeteo", "40.748,-73.985", 3) == p1 {
		t.Error("expected different path for different backend")
	}
	if cacheFilePath("openweathermap", "52.52,13.405", 3) == p1 {
		t.Error("expected different path for different location")
	}
	if cacheFilePath("openweathermap", "40.748,-73.985", 5) == p1 {
		t.Error("expected different path for different numdays")
	}
}

func TestSaveAndLoadCache(t *testing.T) {
	t.Run("round-trip hit", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "cache.json")
		temp := float32(21.5)
		want := iface.Data{
			Location: "Berlin, DE",
			GeoLoc:   &iface.LatLon{Latitude: 52.52, Longitude: 13.405},
			Current: iface.Cond{
				Time:  time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
				Code:  iface.CodeSunny,
				Desc:  "Clear sky",
				TempC: &temp,
			},
			Forecast: []iface.Day{
				{
					Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
					Slots: []iface.Cond{
						{
							Time:  time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
							Code:  iface.CodePartlyCloudy,
							Desc:  "Partly cloudy",
							TempC: &temp,
						},
					},
				},
			},
		}

		saveCache(path, want, time.Minute)
		got, hit := loadCache(path)
		if !hit {
			t.Fatal("expected cache hit")
		}
		if got.Location != want.Location {
			t.Errorf("Location: got %q, want %q", got.Location, want.Location)
		}
		if got.GeoLoc == nil || *got.GeoLoc != *want.GeoLoc {
			t.Errorf("GeoLoc: got %+v, want %+v", got.GeoLoc, want.GeoLoc)
		}
		if got.Current.Code != want.Current.Code || got.Current.Desc != want.Current.Desc {
			t.Errorf("Current: got %+v, want %+v", got.Current, want.Current)
		}
		if got.Current.TempC == nil || *got.Current.TempC != *want.Current.TempC {
			t.Errorf("Current.TempC: got %v, want %v", got.Current.TempC, want.Current.TempC)
		}
		if len(got.Forecast) != 1 || len(got.Forecast[0].Slots) != 1 {
			t.Fatalf("Forecast length mismatch: got %+v", got.Forecast)
		}
	})

	t.Run("expired entry returns miss", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "expired.json")
		saveCache(path, iface.Data{Location: "Old"}, -time.Second)

		if _, hit := loadCache(path); hit {
			t.Fatal("expected cache miss for expired entry")
		}
	})

	t.Run("missing file returns miss", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.json")
		if _, hit := loadCache(path); hit {
			t.Fatal("expected cache miss for missing file")
		}
	})

	t.Run("corrupt JSON returns miss", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "corrupt.json")
		if err := os.WriteFile(path, []byte("{not valid json"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, hit := loadCache(path); hit {
			t.Fatal("expected cache miss for corrupt JSON")
		}
	})

	t.Run("unwritable path does not panic", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nonexistent", "subdir", "cache.json")
		saveCache(path, iface.Data{Location: "Nowhere"}, time.Minute)
	})
}

func TestRegisteredPlugins(t *testing.T) {
	wantBackends := []string{
		"openweathermap",
		"openmeteo",
		"smhi",
		"weatherapi",
		"weatherxu",
		"pirateweather.net",
		"caiyunapp.com",
		"worldweatheronline",
		"yr.no",
		"json",
	}
	for _, name := range wantBackends {
		if _, ok := iface.AllBackends[name]; !ok {
			t.Errorf("expected backend %q to be registered", name)
		}
	}

	wantFrontends := []string{
		"ascii-art-table",
		"emoji",
		"markdown",
		"json",
	}
	for _, name := range wantFrontends {
		if _, ok := iface.AllFrontends[name]; !ok {
			t.Errorf("expected frontend %q to be registered", name)
		}
	}
}
