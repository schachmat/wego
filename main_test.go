package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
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
	p1 := cacheFilePath("owm", "40.748,-73.985", 3, "en")
	p2 := cacheFilePath("owm", "40.748,-73.985", 3, "en")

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

	if cacheFilePath("openmeteo", "40.748,-73.985", 3, "en") == p1 {
		t.Error("expected different path for different backend")
	}
	if cacheFilePath("owm", "52.52,13.405", 3, "en") == p1 {
		t.Error("expected different path for different location")
	}
	if cacheFilePath("owm", "40.748,-73.985", 5, "en") == p1 {
		t.Error("expected different path for different numdays")
	}
	if cacheFilePath("owm", "40.748,-73.985", 3, "de") == p1 {
		t.Error("expected different path for different lang")
	}
}

func TestResolveLanguage(t *testing.T) {
	tests := []struct {
		name                   string
		globalLang             string
		backendLang            string
		globalCLI, backendCLI  bool
		wantUI, wantEffBackend string
	}{
		{"both empty", "", "", false, false, "en", ""},
		{"global CLI only", "de", "", true, false, "de", "de"},
		{"global config only", "fr", "", false, false, "fr", "fr"},
		{"backend CLI only", "", "pt_br", false, true, "pt_br", "pt_br"},
		{"backend config only", "", "es", false, false, "es", "es"},
		{"global CLI and backend CLI", "de", "en", true, true, "de", "en"},
		{"global CLI overrides backend config", "de", "en", true, false, "de", "de"},
		{"backend CLI overrides global config", "de", "fr", false, true, "de", "fr"},
		{"both in config backend wins for backend", "de", "fr", false, false, "de", "fr"},
		{"clearing global CLI leaves backend empty", "", "", true, false, "en", ""},
		{"clearing global CLI keeps backend config", "", "es", true, false, "es", "es"},
		{"whitespace trimmed", " de ", " fr ", false, true, "de", "fr"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotUI, gotBE := resolveLanguage(tc.globalLang, tc.backendLang, tc.globalCLI, tc.backendCLI)
			if gotUI != tc.wantUI || gotBE != tc.wantEffBackend {
				t.Errorf("resolveLanguage(%q, %q, %v, %v) = (%q, %q), want (%q, %q)",
					tc.globalLang, tc.backendLang, tc.globalCLI, tc.backendCLI,
					gotUI, gotBE, tc.wantUI, tc.wantEffBackend)
			}
		})
	}
}

type fakeLangBackend struct {
	lang       string
	fetches    int
	lastLang   string
	returnData func(lang string) iface.Data
}

func (f *fakeLangBackend) Setup() {
	flag.StringVar(&f.lang, "fake-lang", "", "fake backend lang")
}

func (f *fakeLangBackend) Lang() string        { return f.lang }
func (f *fakeLangBackend) SetLang(lang string) { f.lang = lang }

func (f *fakeLangBackend) Fetch(_ context.Context, _ string, _ int) (iface.Data, error) {
	f.fetches++
	f.lastLang = f.lang
	if f.returnData != nil {
		return f.returnData(f.lang), nil
	}
	temp := float32(20)
	desc := "lang=" + f.lang
	return iface.Data{
		Location: "Fake City",
		Current:  iface.Cond{Code: iface.CodeSunny, Desc: desc, TempC: &temp},
	}, nil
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

		if err := saveCache(path, want, time.Minute); err != nil {
			t.Fatalf("saveCache failed: %v", err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat cache file failed: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Errorf("cache permissions: got %o, want 0600", perm)
		}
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
		if err := saveCache(path, iface.Data{Location: "Old"}, -time.Second); err != nil {
			t.Fatalf("saveCache failed: %v", err)
		}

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

	t.Run("unwritable path returns error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nonexistent", "subdir", "cache.json")
		if err := saveCache(path, iface.Data{Location: "Nowhere"}, time.Minute); err == nil {
			t.Fatal("expected error for unwritable cache path")
		}
	})
}

func TestRegisteredPlugins(t *testing.T) {
	wantBackends := []string{
		"owm",
		"openmeteo",
		"smhi",
		"weatherapi",
		"weatherxu",
		"pirateweather",
		"caiyun",
		"wwo",
		"yrno",
		"json",
	}
	if len(iface.AllBackends) != len(wantBackends) {
		t.Errorf("got %d registered backends, want %d", len(iface.AllBackends), len(wantBackends))
	}
	for _, name := range wantBackends {
		if _, ok := iface.AllBackends[name]; !ok {
			t.Errorf("expected backend %q to be registered", name)
		}
	}

	wantFrontends := []string{
		"aat",
		"emoji",
		"md",
		"json",
	}
	if len(iface.AllFrontends) != len(wantFrontends) {
		t.Errorf("got %d registered frontends, want %d", len(iface.AllFrontends), len(wantFrontends))
	}
	for _, name := range wantFrontends {
		if _, ok := iface.AllFrontends[name]; !ok {
			t.Errorf("expected frontend %q to be registered", name)
		}
	}
}

func TestWritePluginLists(t *testing.T) {
	var buf bytes.Buffer
	writePluginLists(&buf)
	out := buf.String()
	if !strings.Contains(out, "Available backends:") || !strings.Contains(out, "owm") || !strings.Contains(out, "yrno") {
		t.Errorf("unexpected backends output: %q", out)
	}
	if strings.Contains(out, "openweathermap") || strings.Contains(out, "yr.no") {
		t.Errorf("did not expect old backend keys in output: %q", out)
	}
	if !strings.Contains(out, "Available frontends:") || !strings.Contains(out, "aat") || !strings.Contains(out, "md") {
		t.Errorf("unexpected frontends output: %q", out)
	}
	if strings.Contains(out, "ascii-art-table") || strings.Contains(out, "markdown") {
		t.Errorf("did not expect old frontend keys in output: %q", out)
	}
}

func TestBuildManPage(t *testing.T) {
	fs := flag.NewFlagSet("test-man", flag.ContinueOnError)
	fs.String("location", "40.748,-73.985", "LOCATION to query")

	page := buildManPage(fs)
	unescaped := strings.ReplaceAll(page, `\&`, "")
	for _, want := range []string{
		"wego",
		"Configuration",
		"0600",
		"location",
		"SEE ALSO",
		"https://schachmat.github.io/wego/",
		"https://github.com/schachmat/wego",
	} {
		if !strings.Contains(unescaped, want) {
			t.Errorf("expected man page to contain %q", want)
		}
	}
}

func TestResolveUnitsCLI(t *testing.T) {
	tests := []struct {
		name               string
		preset, tu, wu, du string
		want               iface.Units
		wantErr            bool
	}{
		{"metric", "metric", "", "", "", iface.UnitsMetric, false},
		{"imperial", "imperial", "", "", "", iface.UnitsImperial, false},
		{"si", "si", "", "", "", iface.UnitsSi, false},
		{"metric-ms", "metric-ms", "", "", "", iface.UnitsMetricMs, false},
		{"metric-bft", "metric-bft", "", "", "", iface.UnitsMetricBft, false},
		{"imperial-bft", "imperial-bft", "", "", "", iface.UnitsImperialBft, false},
		{"mixed overrides", "imperial", "c", "bft", "metric", iface.Units{TempUnit: iface.TempCelsius, SpeedUnit: iface.SpeedBeaufort, DistUnit: iface.DistMetric}, false},
		{"unknown preset errors", "unknown", "", "", "", iface.Units{}, true},
		{"empty preset errors", "", "", "", "", iface.Units{}, true},
		{"unknown temp override errors", "metric", "r", "", "", iface.Units{}, true},
		{"unknown wind override errors", "metric", "", "kt", "", iface.Units{}, true},
		{"unknown dist override errors", "metric", "", "", "ft", iface.Units{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := iface.ResolveUnits(tc.preset, tc.tu, tc.wu, tc.du)
			if tc.wantErr {
				if err == nil {
					t.Errorf("expected error for (%q, %q, %q, %q), got nil", tc.preset, tc.tu, tc.wu, tc.du)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("got (%+v, %v), want (%+v, nil)", got, err, tc.want)
			}
		})
	}
}

func TestApplyPositionalArgs(t *testing.T) {
	t.Run("single digit sets numdays", func(t *testing.T) {
		loc, days := "default", 3
		posLoc := applyPositionalArgs([]string{"5"}, &loc, &days)
		if posLoc || loc != "default" || days != 5 {
			t.Errorf("got posLoc=%v loc=%q days=%d", posLoc, loc, days)
		}
	})

	t.Run("location string sets location", func(t *testing.T) {
		loc, days := "default", 3
		posLoc := applyPositionalArgs([]string{"Berlin"}, &loc, &days)
		if !posLoc || loc != "Berlin" || days != 3 {
			t.Errorf("got posLoc=%v loc=%q days=%d", posLoc, loc, days)
		}
	})

	t.Run("multi-digit zip sets location not numdays", func(t *testing.T) {
		loc, days := "default", 3
		posLoc := applyPositionalArgs([]string{"10115"}, &loc, &days)
		if !posLoc || loc != "10115" || days != 3 {
			t.Errorf("got posLoc=%v loc=%q days=%d", posLoc, loc, days)
		}
	})

	t.Run("combined args", func(t *testing.T) {
		loc, days := "default", 3
		posLoc := applyPositionalArgs([]string{"Paris", "2"}, &loc, &days)
		if !posLoc || loc != "Paris" || days != 2 {
			t.Errorf("got posLoc=%v loc=%q days=%d", posLoc, loc, days)
		}
	})
}

func runWegoCLI(t *testing.T, wegorc string, args ...string) (string, string, int) {
	t.Helper()
	t.Setenv("WEGORC", wegorc)
	t.Setenv("NO_COLOR", "1")
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func writeCLIFixture(t *testing.T, dir string) string {
	t.Helper()
	temp := float32(20)
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	data := iface.Data{
		Location: "CLI Test City",
		Current: iface.Cond{
			Time:  day.Add(12 * time.Hour),
			Code:  iface.CodeSunny,
			Desc:  "Sunny",
			TempC: &temp,
		},
		Forecast: []iface.Day{
			{Date: day, Slots: []iface.Cond{{Time: day.Add(12 * time.Hour), Code: iface.CodeSunny, Desc: "Sunny", TempC: &temp}}},
			{Date: day.AddDate(0, 0, 1), Slots: []iface.Cond{{Time: day.Add(36 * time.Hour), Code: iface.CodeCloudy, Desc: "Cloudy", TempC: &temp}}},
		},
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "fixture.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMainCLI(t *testing.T) {
	t.Run("--man prints man page even with missing config", func(t *testing.T) {
		wegorc := filepath.Join(t.TempDir(), "nonexistent-dir", "wegorc")
		stdout, stderr, code := runWegoCLI(t, wegorc, "--man")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "wego") || !strings.Contains(stdout, "Configuration") {
			t.Errorf("unexpected man output:\n%s", stdout)
		}
	})

	t.Run("--help exits 0, defaults backend to openmeteo, and lists plugins", func(t *testing.T) {
		wegorc := filepath.Join(t.TempDir(), "wegorc")
		_, stderr, code := runWegoCLI(t, wegorc, "--help")
		if code != 0 {
			t.Fatalf("expected exit 0 for --help, got %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stderr, "Available backends:") || !strings.Contains(stderr, "Available frontends:") {
			t.Errorf("expected plugin lists in --help stderr, got:\n%s", stderr)
		}
		if !strings.Contains(stderr, `(default "openmeteo")`) {
			t.Errorf("expected default backend openmeteo in --help stderr, got:\n%s", stderr)
		}
		raw, err := os.ReadFile(wegorc)
		if err != nil {
			t.Fatalf("expected generated wegorc: %v", err)
		}
		if !strings.Contains(string(raw), "backend=openmeteo\n") {
			t.Errorf("expected generated wegorc to default to backend=openmeteo, got:\n%s", raw)
		}
	})

	t.Run("unknown flag exits 1", func(t *testing.T) {
		wegorc := filepath.Join(t.TempDir(), "wegorc")
		_, _, code := runWegoCLI(t, wegorc, "--no-such-flag")
		if code != 1 {
			t.Fatalf("expected exit 1 for unknown flag, got %d", code)
		}
	})

	t.Run("unknown alias exits 1", func(t *testing.T) {
		wegorc := filepath.Join(t.TempDir(), "wegorc")
		_, stderr, code := runWegoCLI(t, wegorc, "-a", "missing-alias")
		if code != 1 {
			t.Fatalf("expected exit 1 for unknown alias, got %d (stderr: %s)", code, stderr)
		}
	})

	t.Run("missing json fixture exits 1", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		_, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--cache-ttl", "0", "-l", filepath.Join(tmp, "missing.json"))
		if code != 1 {
			t.Fatalf("expected exit 1 for fetch error, got %d (stderr: %s)", code, stderr)
		}
	})

	t.Run("json backend and json frontend", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--frontend", "json", "--cache-ttl", "0", "-l", fixture)
		if code != 0 {
			t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
		}
		var got iface.Data
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("invalid JSON output: %v\n%s", err, stdout)
		}
		if got.Location != "CLI Test City" || len(got.Forecast) != 2 {
			t.Errorf("unexpected output: location=%q days=%d", got.Location, len(got.Forecast))
		}
	})

	t.Run("positional shortcut args override location and days", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--frontend", "json", "--cache-ttl", "0", fixture, "1")
		if code != 0 {
			t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
		}
		var got iface.Data
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("invalid JSON output: %v\n%s", err, stdout)
		}
		if len(got.Forecast) != 1 {
			t.Errorf("expected 1 forecast day, got %d", len(got.Forecast))
		}
	})

	t.Run("alias resolution with markdown frontend", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		stdout, stderr, code := runWegoCLI(t, wegorc, "-a", "home", "-aliases", "home="+fixture, "--backend", "json", "--frontend", "md", "--cache-ttl", "0")
		if code != 0 {
			t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "## Weather for CLI Test City") {
			t.Errorf("unexpected markdown output:\n%s", stdout)
		}
	})

	t.Run("disk cache hit after fixture deletion", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		cachePath := cacheFilePath("json", fixture, 3, "")
		t.Cleanup(func() { _ = os.Remove(cachePath) })

		_, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--frontend", "json", "--cache-ttl", "1h", "-l", fixture)
		if code != 0 {
			t.Fatalf("first run failed exit %d (stderr: %s)", code, stderr)
		}
		if err := os.Remove(fixture); err != nil {
			t.Fatal(err)
		}

		stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--frontend", "json", "--cache-ttl", "1h", "-l", fixture)
		if code != 0 {
			t.Fatalf("cached run failed exit %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "CLI Test City") {
			t.Errorf("expected cached city in output:\n%s", stdout)
		}
	})

	t.Run("unknown backend fails", func(t *testing.T) {
		wegorc := filepath.Join(t.TempDir(), "wegorc")
		_, stderr, code := runWegoCLI(t, wegorc, "--backend", "nonexistent", "--cache-ttl", "0")
		if code == 0 {
			t.Fatal("expected non-zero exit for unknown backend")
		}
		if !strings.Contains(stderr, "could not find selected backend") {
			t.Errorf("unexpected stderr: %s", stderr)
		}
	})

	t.Run("renamed 3.0 backend normalizes to owm with warning", func(t *testing.T) {
		wegorc := filepath.Join(t.TempDir(), "wegorc")
		_, stderr, code := runWegoCLI(t, wegorc, "--backend", "openweathermap", "--cache-ttl", "0")
		if code == 0 {
			t.Fatal("expected non-zero exit for missing OWM API key")
		}
		if !strings.Contains(stderr, `backend "openweathermap" was renamed to "owm" in wego 3.0`) {
			t.Errorf("expected rename warning in stderr, got: %s", stderr)
		}
		if strings.Contains(stderr, "could not find selected backend") {
			t.Errorf("expected openweathermap to normalize to owm, got: %s", stderr)
		}
	})

	t.Run("unknown frontend fails without fetching", func(t *testing.T) {
		fake := &fakeLangBackend{}
		iface.AllBackends["fake-fe-check"] = fake
		t.Cleanup(func() { delete(iface.AllBackends, "fake-fe-check") })

		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		_, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake-fe-check", "--frontend", "nonexistent", "--cache-ttl", "0", "-l", "Berlin")
		if code == 0 {
			t.Fatal("expected non-zero exit for unknown frontend")
		}
		if !strings.Contains(stderr, "could not find selected frontend") {
			t.Errorf("unexpected stderr: %s", stderr)
		}
		if fake.fetches != 0 {
			t.Errorf("expected backend Fetch not to be called for unknown frontend, got %d call(s)", fake.fetches)
		}
	})

	t.Run("renamed 3.0 frontends succeed with warning", func(t *testing.T) {
		tmp := t.TempDir()
		fixture := writeCLIFixture(t, tmp)
		for _, tc := range []struct {
			oldName, newName, wantOut string
		}{
			{"ascii-art-table", "aat", "Weather for CLI Test City"},
			{"markdown", "md", "## Weather for CLI Test City"},
		} {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--frontend", tc.oldName, "--cache-ttl", "0", "-l", fixture)
			if code != 0 {
				t.Fatalf("%s: unexpected exit %d (stderr: %s)", tc.oldName, code, stderr)
			}
			if !strings.Contains(stdout, tc.wantOut) {
				t.Errorf("%s: expected %q in stdout:\n%s", tc.oldName, tc.wantOut, stdout)
			}
			wantWarn := `frontend "` + tc.oldName + `" was renamed to "` + tc.newName + `" in wego 3.0`
			if !strings.Contains(stderr, wantWarn) {
				t.Errorf("%s: expected warning %q in stderr, got: %s", tc.oldName, wantWarn, stderr)
			}
		}
	})

	t.Run("renamed CLI flag --jsn-no-indent warns on stderr and emits compact JSON", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--frontend", "json", "--jsn-no-indent", "--cache-ttl", "0", "-l", fixture)
		if code != 0 {
			t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stderr, "flag --jsn-no-indent was renamed to --json-no-indent in wego 3.0") {
			t.Errorf("expected flag rename warning in stderr, got: %s", stderr)
		}
		trimmed := strings.TrimSpace(stdout)
		if strings.Contains(trimmed, "\n") {
			t.Errorf("expected compact single-line JSON, got:\n%s", stdout)
		}
		var got iface.Data
		if err := json.Unmarshal([]byte(trimmed), &got); err != nil {
			t.Fatalf("expected valid JSON stdout, got error %v:\n%s", err, stdout)
		}
	})

	t.Run("old 2.x wegorc auto-migrates in place and runs silently next time", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		oldCfg := "backend=json\nfrontend=markdown\njsn-no-indent=true\ncache-ttl=0\nlocation=" + fixture + "\n"
		if err := os.WriteFile(wegorc, []byte(oldCfg), 0600); err != nil {
			t.Fatal(err)
		}

		stdout, stderr, code := runWegoCLI(t, wegorc)
		if code != 0 {
			t.Fatalf("first run failed exit %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "## Weather for CLI Test City") {
			t.Errorf("expected markdown output, got:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Note: migrated wego 3.0 config") {
			t.Errorf("expected migration note in stderr, got: %s", stderr)
		}
		raw, err := os.ReadFile(wegorc)
		if err != nil {
			t.Fatal(err)
		}
		cfgText := string(raw)
		if !strings.Contains(cfgText, "frontend=md\n") || !strings.Contains(cfgText, "json-no-indent=true\n") || strings.Contains(cfgText, "deprecated") {
			t.Errorf("unexpected migrated wegorc:\n%s", cfgText)
		}

		stdout2, stderr2, code2 := runWegoCLI(t, wegorc)
		if code2 != 0 || stderr2 != "" || !strings.Contains(stdout2, "## Weather for CLI Test City") {
			t.Errorf("expected silent clean second run: code=%d stderr=%q stdout=%q", code2, stderr2, stdout2)
		}
	})

	t.Run("config file defaults apply and CLI flags override without overwriting", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		cfg := "backend=json\nfrontend=json\ncache-ttl=0\ndays=2\nlocation=" + fixture + "\n"
		if err := os.WriteFile(wegorc, []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}

		stdout, stderr, code := runWegoCLI(t, wegorc)
		if code != 0 {
			t.Fatalf("config-driven run failed exit %d (stderr: %s)", code, stderr)
		}
		var got iface.Data
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("invalid JSON output: %v\n%s", err, stdout)
		}
		if len(got.Forecast) != 2 {
			t.Fatalf("expected 2 forecast days from config, got %d", len(got.Forecast))
		}

		stdout, stderr, code = runWegoCLI(t, wegorc, "-d", "1")
		if code != 0 {
			t.Fatalf("override run failed exit %d (stderr: %s)", code, stderr)
		}
		var overridden iface.Data
		if err := json.Unmarshal([]byte(stdout), &overridden); err != nil {
			t.Fatalf("invalid JSON output: %v\n%s", err, stdout)
		}
		if len(overridden.Forecast) != 1 {
			t.Fatalf("expected 1 forecast day from CLI override, got %d", len(overridden.Forecast))
		}

		raw, err := os.ReadFile(wegorc)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "days=2\n") {
			t.Errorf("expected days=2 to remain in config after CLI override, got:\n%s", raw)
		}
	})

	t.Run("persisted alias is cleared by explicit -l or positional location", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		fixture := writeCLIFixture(t, tmp)
		cfg := "backend=json\nfrontend=json\ncache-ttl=0\nalias=nonexistent\n"
		if err := os.WriteFile(wegorc, []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}

		stdout, stderr, code := runWegoCLI(t, wegorc, "-l", fixture)
		if code != 0 {
			t.Fatalf("explicit -l run failed exit %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "CLI Test City") {
			t.Errorf("expected fixture output for -l, got:\n%s", stdout)
		}

		stdout, stderr, code = runWegoCLI(t, wegorc, fixture)
		if code != 0 {
			t.Fatalf("positional location run failed exit %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "CLI Test City") {
			t.Errorf("expected fixture output for positional arg, got:\n%s", stdout)
		}
	})

	t.Run("invalid unit flags exit 1 before fetch", func(t *testing.T) {
		for _, args := range [][]string{
			{"--units", "bogus"},
			{"--temp-unit", "bogus"},
			{"--wind-unit", "bogus"},
			{"--dist-unit", "bogus"},
		} {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			_, stderr, code := runWegoCLI(t, wegorc, append(args, "--backend", "nonexistent", "--cache-ttl", "0")...)
			if code != 1 {
				t.Errorf("args %v: expected exit 1, got %d (stderr: %s)", args, code, stderr)
			}
			if !strings.Contains(stderr, "unknown ") {
				t.Errorf("args %v: expected unknown unit error, got: %s", args, stderr)
			}
		}
	})

	t.Run("per-dimension unit overrides apply with md frontend", func(t *testing.T) {
		tmp := t.TempDir()
		wegorc := filepath.Join(tmp, "wegorc")
		temp := float32(20)
		wind := float32(25)
		vis := float32(10000)
		day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
		data := iface.Data{
			Location: "Override City",
			Current: iface.Cond{
				Time:          day.Add(12 * time.Hour),
				Code:          iface.CodeSunny,
				Desc:          "Sunny",
				TempC:         &temp,
				WindspeedKmph: &wind,
				VisibleDistM:  &vis,
			},
		}
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		fixture := filepath.Join(tmp, "override.json")
		if err := os.WriteFile(fixture, raw, 0600); err != nil {
			t.Fatal(err)
		}

		stdout, stderr, code := runWegoCLI(t, wegorc,
			"--backend", "json", "--frontend", "md", "--cache-ttl", "0", "-l", fixture,
			"--units", "imperial", "--temp-unit", "c", "--wind-unit", "bft", "--dist-unit", "metric",
		)
		if code != 0 {
			t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
		}
		for _, want := range []string{"20 °C", "4 Bft", "10 km"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("expected %q in output:\n%s", want, stdout)
			}
		}

		stdout, stderr, code = runWegoCLI(t, wegorc,
			"--backend", "json", "--frontend", "md", "--cache-ttl", "0", "-l", fixture,
			"--units", "metric", "--wind-unit", "ms",
		)
		if code != 0 {
			t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
		}
		for _, want := range []string{"20 °C", "7 m/s", "10 km"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("expected %q in output:\n%s", want, stdout)
			}
		}
	})

	t.Run("--man includes unit override and lang flags", func(t *testing.T) {
		wegorc := filepath.Join(t.TempDir(), "wegorc")
		stdout, stderr, code := runWegoCLI(t, wegorc, "--man")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr)
		}
		for _, flagName := range []string{"fB-temp-unit", "fB-wind-unit", "fB-dist-unit", "fB-lang"} {
			if !strings.Contains(stdout, flagName) {
				t.Errorf("expected man page to contain %q", flagName)
			}
		}
	})

	t.Run("global --lang and backend *-lang wiring", func(t *testing.T) {
		fake := &fakeLangBackend{}
		iface.AllBackends["fake"] = fake
		t.Cleanup(func() { delete(iface.AllBackends, "fake") })

		t.Run("--lang de sets both UI and backend", func(t *testing.T) {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "0", "--lang", "de")
			if code != 0 {
				t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
			}
			if !strings.Contains(stdout, "## Wetter für Fake City") || !strings.Contains(stdout, "lang=de") {
				t.Errorf("unexpected output:\n%s", stdout)
			}
		})

		t.Run("--lang de --fake-lang en splits UI and backend", func(t *testing.T) {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "0", "--lang", "de", "--fake-lang", "en")
			if code != 0 {
				t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
			}
			if !strings.Contains(stdout, "## Wetter für Fake City") || !strings.Contains(stdout, "lang=en") {
				t.Errorf("unexpected output:\n%s", stdout)
			}
		})

		t.Run("--fake-lang pt_br sets both UI and backend", func(t *testing.T) {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "0", "--fake-lang", "pt_br")
			if code != 0 {
				t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
			}
			if !strings.Contains(stdout, "## Tempo para Fake City") || !strings.Contains(stdout, "lang=pt_br") {
				t.Errorf("unexpected output:\n%s", stdout)
			}
		})

		t.Run("persisted fake-lang=en overridden by CLI --lang fr", func(t *testing.T) {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			if err := os.WriteFile(wegorc, []byte("fake-lang=en\n"), 0600); err != nil {
				t.Fatal(err)
			}
			stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "0", "--lang", "fr")
			if code != 0 {
				t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
			}
			if !strings.Contains(stdout, "## Météo pour Fake City") || !strings.Contains(stdout, "lang=fr") {
				t.Errorf("unexpected output:\n%s", stdout)
			}
		})

		t.Run("persisted lang=de with empty fake-lang sets both", func(t *testing.T) {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			if err := os.WriteFile(wegorc, []byte("lang=de\nfake-lang=\n"), 0600); err != nil {
				t.Fatal(err)
			}
			stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "0")
			if code != 0 {
				t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
			}
			if !strings.Contains(stdout, "## Wetter für Fake City") || !strings.Contains(stdout, "lang=de") {
				t.Errorf("unexpected output:\n%s", stdout)
			}
		})

		t.Run("persisted owm-lang does not leak into json backend UI", func(t *testing.T) {
			tmp := t.TempDir()
			wegorc := filepath.Join(tmp, "wegorc")
			if err := os.WriteFile(wegorc, []byte("owm-lang=de\n"), 0600); err != nil {
				t.Fatal(err)
			}
			fixture := writeCLIFixture(t, tmp)
			stdout, stderr, code := runWegoCLI(t, wegorc, "--backend", "json", "--frontend", "md", "--cache-ttl", "0", "-l", fixture)
			if code != 0 {
				t.Fatalf("unexpected exit %d (stderr: %s)", code, stderr)
			}
			if !strings.Contains(stdout, "## Weather for CLI Test City") {
				t.Errorf("expected English UI header, got:\n%s", stdout)
			}
		})

		t.Run("cache separates entries by backend language", func(t *testing.T) {
			wegorc := filepath.Join(t.TempDir(), "wegorc")
			loc := "cache-lang-test-city"
			enCache := cacheFilePath("fake", loc, 3, "en")
			deCache := cacheFilePath("fake", loc, 3, "de")
			t.Cleanup(func() {
				_ = os.Remove(enCache)
				_ = os.Remove(deCache)
			})
			fake.fetches = 0

			outEN, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "1h", "-l", loc, "--lang", "en")
			if code != 0 {
				t.Fatalf("en run failed exit %d (stderr: %s)", code, stderr)
			}
			outDE, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "1h", "-l", loc, "--lang", "de")
			if code != 0 {
				t.Fatalf("de run failed exit %d (stderr: %s)", code, stderr)
			}
			if fake.fetches != 2 {
				t.Errorf("expected 2 fetches (separate cache entries), got %d", fake.fetches)
			}
			if !strings.Contains(outEN, "lang=en") || !strings.Contains(outDE, "lang=de") {
				t.Errorf("unexpected cached outputs:\nEN:\n%s\nDE:\n%s", outEN, outDE)
			}

			// Second --lang de run should hit cache.
			outDE2, stderr, code := runWegoCLI(t, wegorc, "--backend", "fake", "--frontend", "md", "--cache-ttl", "1h", "-l", loc, "--lang", "de")
			if code != 0 {
				t.Fatalf("second de run failed exit %d (stderr: %s)", code, stderr)
			}
			if fake.fetches != 2 || !strings.Contains(outDE2, "lang=de") {
				t.Errorf("expected cache hit for second de run: fetches=%d out:\n%s", fake.fetches, outDE2)
			}
		})
	})
}
