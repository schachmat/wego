package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseConfig(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	comment := fs.Int("#comment", 3, "comment test")
	asse := fs.Int("asse", 3, "assignment with =")
	assc := fs.Int("assc", 3, "assignment with :")
	city := fs.String("location", "default", "city name")
	aliases := fs.String("location-aliases", "", "aliases containing =")
	url := fs.String("url", "", "value containing :")
	dup := fs.Int("dup", 3, "duplicate entries")
	shorthand := fs.Int("shorthand", 3, "shorthand test")
	fs.IntVar(shorthand, "s", 3, "shorthand test (shorthand)")
	num := fs.Int("num", 1, "integer flag")

	const input = `
#comment=4
   # indented comment=5
   
no-delimiter-line
=empty-key
:also-empty-key
asse=4
assc:4
location = New York
location-aliases=home=40.7,-74.0;work=52.5,13.4
url=http://example.com:8080/path
dup=4
dup=5
s=4
obs=4
obsdup=4
obsdup=5
num=not-an-int
`

	obsKeys, err := parseConfig(fs, strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if *comment != 3 {
		t.Errorf("#comment flag should not be populated, got %d", *comment)
	}
	if *asse != 4 {
		t.Errorf("asse: got %d, want 4", *asse)
	}
	if *assc != 4 {
		t.Errorf("assc: got %d, want 4", *assc)
	}
	if *city != "New York" {
		t.Errorf("location: got %q, want %q", *city, "New York")
	}
	if *aliases != "home=40.7,-74.0;work=52.5,13.4" {
		t.Errorf("location-aliases: got %q, want %q", *aliases, "home=40.7,-74.0;work=52.5,13.4")
	}
	if *url != "http://example.com:8080/path" {
		t.Errorf("url: got %q, want %q", *url, "http://example.com:8080/path")
	}
	if *dup != 5 {
		t.Errorf("dup: got %d, want 5", *dup)
	}
	if *shorthand != 4 {
		t.Errorf("shorthand: got %d, want 4", *shorthand)
	}
	if *num != 1 {
		t.Errorf("num: got %d, want 1 (unchanged on invalid value)", *num)
	}
	if obsKeys["obs"] != "4" {
		t.Errorf("obs: got %q, want %q", obsKeys["obs"], "4")
	}
	if obsKeys["obsdup"] != "5" {
		t.Errorf("obsdup: got %q, want %q", obsKeys["obsdup"], "5")
	}
	if obsKeys["num"] != "not-an-int" {
		t.Errorf("num invalid value: got %q, want %q", obsKeys["num"], "not-an-int")
	}
	if _, ok := obsKeys[""]; ok {
		t.Errorf("empty key should be ignored, got %+v", obsKeys)
	}
}

func TestWriteConfig(t *testing.T) {
	t.Run("empty flagset writes empty output", func(t *testing.T) {
		fs := flag.NewFlagSet("empty", flag.ContinueOnError)
		var buf bytes.Buffer
		writeConfig(fs, &buf, map[string]string{})
		if buf.Len() != 0 {
			t.Errorf("expected empty output, got %q", buf.String())
		}
	})

	t.Run("deduplicates shorthands and formats multiline usage", func(t *testing.T) {
		fs := flag.NewFlagSet("dedup", flag.ContinueOnError)
		shorthand := fs.Int("shorthand", 3, "shorthand test")
		fs.IntVar(shorthand, "s", 3, "shorthand test (shorthand)")
		fs.IntVar(shorthand, "really-long-hand", 3, "`NUM` test\n    \tindented line\nbare line")

		var buf bytes.Buffer
		writeConfig(fs, &buf, nil)
		want := "\n# NUM test\n# indented line\n# bare line (default 3)\nreally-long-hand=3\n"
		if buf.String() != want {
			t.Errorf("got:\n%q\nwant:\n%q", buf.String(), want)
		}
	})

	t.Run("writes obsolete keys sorted deterministically", func(t *testing.T) {
		fs := flag.NewFlagSet("obs", flag.ContinueOnError)
		var buf bytes.Buffer
		obs := map[string]string{
			"zeta":  "last",
			"alpha": "first",
			"mid":   "middle",
		}
		writeConfig(fs, &buf, obs)
		want := "\n\n# The following options are probably deprecated and not used currently!\nalpha=first\nmid=middle\nzeta=last\n"
		if buf.String() != want {
			t.Errorf("got:\n%q\nwant:\n%q", buf.String(), want)
		}
	})
}

func TestParseConfigAndFlags(t *testing.T) {
	t.Run("first run creates config with 0600 permissions, header, comments, and defaults", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		fs := flag.NewFlagSet("wego", flag.ContinueOnError)
		backend := fs.String("backend", "owm", "`BACKEND` to use")
		days := fs.Int("days", 3, "number of days")

		var stderr bytes.Buffer
		if err := parseConfigAndFlags(fs, cfgPath, nil, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if stderr.Len() != 0 {
			t.Errorf("expected no stderr warning, got %q", stderr.String())
		}
		if *backend != "owm" || *days != 3 {
			t.Errorf("unexpected defaults: backend=%q days=%d", *backend, *days)
		}

		info, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatalf("expected config file to be created: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Errorf("permissions: got %o, want 0600", perm)
		}

		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		content := string(raw)
		for _, want := range []string{
			configHeader,
			"# BACKEND to use (default owm)",
			"backend=owm",
			"# number of days (default 3)",
			"days=3",
		} {
			if !strings.Contains(content, want) {
				t.Errorf("expected config to contain %q, got:\n%s", want, content)
			}
		}
	})

	t.Run("CLI flags including shorthand override config without persisting", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		if err := os.WriteFile(cfgPath, []byte("backend=smhi\ndays=5\n"), 0600); err != nil {
			t.Fatal(err)
		}

		fs := flag.NewFlagSet("wego", flag.ContinueOnError)
		backend := fs.String("backend", "owm", "backend")
		fs.StringVar(backend, "b", "owm", "backend (shorthand)")
		days := fs.Int("days", 3, "days")
		units := fs.String("units", "metric", "units")

		var stderr bytes.Buffer
		if err := parseConfigAndFlags(fs, cfgPath, []string{"-b", "json", "-days", "2"}, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if *backend != "json" {
			t.Errorf("backend: got %q, want %q", *backend, "json")
		}
		if *days != 2 {
			t.Errorf("days: got %d, want 2", *days)
		}
		if *units != "metric" {
			t.Errorf("units: got %q, want %q", *units, "metric")
		}

		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		content := string(raw)
		if !strings.Contains(content, "backend=smhi\n") {
			t.Errorf("expected config to preserve backend=smhi, got:\n%s", content)
		}
		if !strings.Contains(content, "days=5\n") {
			t.Errorf("expected config to preserve days=5, got:\n%s", content)
		}
		if !strings.Contains(content, "units=metric\n") {
			t.Errorf("expected config to add units=metric, got:\n%s", content)
		}
	})

	t.Run("idempotent second run does not rewrite unchanged config", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		newFS := func() *flag.FlagSet {
			fs := flag.NewFlagSet("wego", flag.ContinueOnError)
			fs.String("backend", "owm", "backend")
			fs.Int("days", 3, "days")
			return fs
		}

		var stderr bytes.Buffer
		if err := parseConfigAndFlags(newFS(), cfgPath, nil, &stderr); err != nil {
			t.Fatalf("first run failed: %v", err)
		}
		firstBytes, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}

		infoBefore, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		stderr.Reset()
		if err := parseConfigAndFlags(newFS(), cfgPath, nil, &stderr); err != nil {
			t.Fatalf("second run failed: %v", err)
		}
		if stderr.Len() != 0 {
			t.Errorf("expected no stderr output, got %q", stderr.String())
		}
		secondBytes, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(firstBytes, secondBytes) {
			t.Errorf("config changed on idempotent second run:\nbefore:\n%s\nafter:\n%s", firstBytes, secondBytes)
		}
		infoAfter, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if !infoBefore.ModTime().Equal(infoAfter.ModTime()) {
			t.Errorf("expected unchanged config file not to be rewritten (mtime changed from %v to %v)", infoBefore.ModTime(), infoAfter.ModTime())
		}
	})

	t.Run("upgrade appends new flag while preserving existing values", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		fs1 := flag.NewFlagSet("wego", flag.ContinueOnError)
		old := fs1.String("old", "default-old", "old flag")
		var stderr bytes.Buffer
		if err := parseConfigAndFlags(fs1, cfgPath, nil, &stderr); err != nil {
			t.Fatal(err)
		}
		if *old != "default-old" {
			t.Fatalf("unexpected old=%q", *old)
		}

		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		updated := strings.ReplaceAll(string(raw), "old=default-old", "old=custom-old")
		if err := os.WriteFile(cfgPath, []byte(updated), 0600); err != nil {
			t.Fatal(err)
		}

		fs2 := flag.NewFlagSet("wego", flag.ContinueOnError)
		old2 := fs2.String("old", "default-old", "old flag")
		added := fs2.Int("new", 7, "new flag")
		if err := parseConfigAndFlags(fs2, cfgPath, nil, &stderr); err != nil {
			t.Fatal(err)
		}
		if *old2 != "custom-old" || *added != 7 {
			t.Errorf("got old=%q new=%d, want custom-old and 7", *old2, *added)
		}
		afterRaw, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		after := string(afterRaw)
		if !strings.Contains(after, "old=custom-old\n") || !strings.Contains(after, "new=7\n") {
			t.Errorf("unexpected upgraded config:\n%s", after)
		}
	})

	t.Run("obsolete keys are preserved and warning printed to stderr", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		if err := os.WriteFile(cfgPath, []byte("keep=yes\nremoved=oldval\n"), 0600); err != nil {
			t.Fatal(err)
		}

		fs := flag.NewFlagSet("wego", flag.ContinueOnError)
		keep := fs.String("keep", "no", "kept flag")

		var stderr bytes.Buffer
		if err := parseConfigAndFlags(fs, cfgPath, nil, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if *keep != "yes" {
			t.Errorf("keep: got %q, want %q", *keep, "yes")
		}
		if !strings.Contains(stderr.String(), "WARNING: wego was probably updated") || !strings.Contains(stderr.String(), cfgPath) {
			t.Errorf("expected update warning in stderr, got %q", stderr.String())
		}

		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "deprecated") || !strings.Contains(string(raw), "removed=oldval\n") {
			t.Errorf("expected obsolete key preserved in config, got:\n%s", raw)
		}
	})

	t.Run("renamed 3.0 keys print hint without aliasing and stay idempotent", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		if err := os.WriteFile(cfgPath, []byte("weather-api-key=secret\njsn-no-indent=true\n"), 0600); err != nil {
			t.Fatal(err)
		}

		newFS := func() (*flag.FlagSet, *string, *bool) {
			fs := flag.NewFlagSet("wego", flag.ContinueOnError)
			key := fs.String("weatherapi-api-key", "", "weatherapi api key")
			noIndent := fs.Bool("json-no-indent", false, "json no indent")
			return fs, key, noIndent
		}

		fs1, key1, noIndent1 := newFS()
		var stderr bytes.Buffer
		if err := parseConfigAndFlags(fs1, cfgPath, nil, &stderr); err != nil {
			t.Fatalf("first run failed: %v", err)
		}
		if *key1 != "" {
			t.Errorf("expected no automatic aliasing to weatherapi-api-key, got %q", *key1)
		}
		if *noIndent1 {
			t.Error("expected no automatic aliasing to json-no-indent")
		}
		if !strings.Contains(stderr.String(), `renamed to "weatherapi-api-key" in wego 3.0`) {
			t.Errorf("expected weatherapi rename hint in stderr, got %q", stderr.String())
		}
		if !strings.Contains(stderr.String(), `renamed to "json-no-indent" in wego 3.0`) {
			t.Errorf("expected json-no-indent rename hint in stderr, got %q", stderr.String())
		}
		firstRaw, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"# renamed to weatherapi-api-key in wego 3.0\nweather-api-key=secret\n",
			"# renamed to json-no-indent in wego 3.0\njsn-no-indent=true\n",
		} {
			if !strings.Contains(string(firstRaw), want) {
				t.Errorf("expected %q in config, got:\n%s", want, firstRaw)
			}
		}

		infoBefore, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		fs2, _, _ := newFS()
		stderr.Reset()
		if err := parseConfigAndFlags(fs2, cfgPath, nil, &stderr); err != nil {
			t.Fatalf("second run failed: %v", err)
		}
		infoAfter, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if !infoBefore.ModTime().Equal(infoAfter.ModTime()) {
			t.Errorf("expected unchanged config file not to be rewritten (mtime changed from %v to %v)", infoBefore.ModTime(), infoAfter.ModTime())
		}
	})

	t.Run("fs.Visit only reports CLI flags and not config file flags", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		if err := os.WriteFile(cfgPath, []byte("alias=home\nlocation=Berlin\ndays=5\n"), 0600); err != nil {
			t.Fatal(err)
		}

		fs := flag.NewFlagSet("wego", flag.ContinueOnError)
		alias := fs.String("alias", "", "alias")
		location := fs.String("location", "default", "location")
		days := fs.Int("days", 3, "days")

		var stderr bytes.Buffer
		if err := parseConfigAndFlags(fs, cfgPath, []string{"-location", "Paris"}, &stderr); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if *alias != "home" || *location != "Paris" || *days != 5 {
			t.Fatalf("unexpected values: alias=%q location=%q days=%d", *alias, *location, *days)
		}

		visited := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})
		if len(visited) != 1 || !visited["location"] {
			t.Errorf("expected only 'location' to be visited, got %+v", visited)
		}
	})

	t.Run("returns error when flagset already parsed", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "wegorc")
		fs := flag.NewFlagSet("wego", flag.ContinueOnError)
		if err := fs.Parse(nil); err != nil {
			t.Fatal(err)
		}
		if err := parseConfigAndFlags(fs, cfgPath, nil, nil); err == nil || !strings.Contains(err.Error(), "already") {
			t.Errorf("expected already-parsed error, got %v", err)
		}
	})

	t.Run("returns error when config path cannot be opened", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "missing-dir", "wegorc")
		fs := flag.NewFlagSet("wego", flag.ContinueOnError)
		if err := parseConfigAndFlags(fs, cfgPath, nil, nil); err == nil {
			t.Fatal("expected error for missing parent directory")
		}
	})
}
