package frontends

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	origVal, hadVal := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("failed to unset %s: %v", key, err)
	}
	t.Cleanup(func() {
		if hadVal {
			_ = os.Setenv(key, origVal)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

func renderToString(t *testing.T, fe iface.Frontend, data iface.Data, unit iface.UnitSystem) string {
	t.Helper()
	var buf bytes.Buffer
	if err := fe.Render(&buf, data, unit); err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	return buf.String()
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func floatPtr(v float32) *float32 { return &v }
func intPtr(v int) *int           { return &v }

func TestIsMonochrome(t *testing.T) {
	orig := monochrome
	defer func() { monochrome = orig }()

	t.Run("default false", func(t *testing.T) {
		monochrome = false
		unsetEnv(t, "NO_COLOR")
		if isMonochrome() {
			t.Error("expected false when monochrome flag is false and NO_COLOR is unset")
		}
	})

	t.Run("flag true", func(t *testing.T) {
		monochrome = true
		unsetEnv(t, "NO_COLOR")
		if !isMonochrome() {
			t.Error("expected true when monochrome flag is true")
		}
	})

	t.Run("NO_COLOR set non-empty", func(t *testing.T) {
		monochrome = false
		t.Setenv("NO_COLOR", "1")
		if !isMonochrome() {
			t.Error("expected true when NO_COLOR=1")
		}
	})

	t.Run("NO_COLOR set empty", func(t *testing.T) {
		monochrome = false
		t.Setenv("NO_COLOR", "")
		if !isMonochrome() {
			t.Error("expected true when NO_COLOR is present even if empty")
		}
	})
}

func TestDarkBackground(t *testing.T) {
	t.Run("unset defaults to true", func(t *testing.T) {
		unsetEnv(t, "COLORFGBG")
		if !darkBackground() {
			t.Error("expected true when COLORFGBG is unset")
		}
	})

	tests := []struct {
		value string
		want  bool
	}{
		{"", true},
		{"15;0", true},
		{"15;6", true},
		{"15;7", false},
		{"15;8", true},
		{"0;15", false},
		{"7;default;0", true},
		{"0;default;15", false},
		{"7;default", true},
		{"bad", true},
	}

	for _, tc := range tests {
		t.Run("value_"+tc.value, func(t *testing.T) {
			t.Setenv("COLORFGBG", tc.value)
			if got := darkBackground(); got != tc.want {
				t.Errorf("COLORFGBG=%q: got %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

func TestAllWeatherCodesSupported(t *testing.T) {
	aat := &aatConfig{unit: iface.UnitsMetric}
	emoji := &emojiConfig{unit: iface.UnitsMetric}
	md := &mdConfig{unit: iface.UnitsMetric}

	for _, code := range iface.AllWeatherCodes() {
		cond := iface.Cond{Code: code, Desc: "Test"}
		if lines, err := aat.formatCond(make([]string, 5), cond, false); err != nil || len(lines) != 5 {
			t.Errorf("aatConfig.formatCond(code=%d): got %d lines err=%v, want 5", code, len(lines), err)
		}
		if lines, err := emoji.formatCond(make([]string, 2), cond, false); err != nil || len(lines) != 2 {
			t.Errorf("emojiConfig.formatCond(code=%d): got %d lines err=%v, want 2", code, len(lines), err)
		}
		if content, icon, err := md.formatCond(cond, false); err != nil || len(content) != 5 || icon == "" {
			t.Errorf("mdConfig.formatCond(code=%d): got %d lines icon=%q err=%v", code, len(content), icon, err)
		}
	}
}

func TestAatPad(t *testing.T) {
	ansiEsc := regexp.MustCompile("\033.*?m")

	tests := []struct {
		name    string
		in      string
		mustLen int
	}{
		{"shorter plain", "hi", 10},
		{"exact plain", "hello", 5},
		{"longer plain", "hello world", 5},
		{"shorter with ANSI", "\033[38;5;046m20\033[0m °C", 15},
		{"exact with ANSI", "\033[1mabcde\033[0m", 5},
		{"longer with ANSI", "\033[38;5;196m12\033[0m (\033[38;5;202m34\033[0m) °C", 8},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := aatPad(tc.in, tc.mustLen)
			visible := ansiEsc.ReplaceAllLiteralString(got, "")
			if w := runewidth.StringWidth(visible); w != tc.mustLen {
				t.Errorf("visible width of %q (from %q) = %d, want %d", visible, got, w, tc.mustLen)
			}
		})
	}
}

func TestMdPad(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		mustLen int
		want    string
	}{
		{"shorter", "abc", 6, "abc   "},
		{"exact", "abcde", 5, "abcde"},
		{"longer", "abcdefgh", 5, "abcde"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mdPad(tc.in, tc.mustLen)
			if got != tc.want {
				t.Errorf("mdPad(%q, %d) = %q, want %q", tc.in, tc.mustLen, got, tc.want)
			}
			if w := runewidth.StringWidth(got); w != tc.mustLen {
				t.Errorf("width = %d, want %d", w, tc.mustLen)
			}
		})
	}
}

func TestFormattersNilSafetyAndValues(t *testing.T) {
	aat := &aatConfig{unit: iface.UnitsMetric}
	emoji := &emojiConfig{unit: iface.UnitsMetric}
	md := &mdConfig{unit: iface.UnitsMetric}

	t.Run("all optional fields nil", func(t *testing.T) {
		ansiEsc := regexp.MustCompile("\033.*?m")
		empty := iface.Cond{}
		if got := aat.formatTemp(empty); !strings.Contains(got, "? °C") {
			t.Errorf("aat.formatTemp(empty) = %q", got)
		}
		if got := emoji.formatTemp(empty); !strings.Contains(got, "? °C") {
			t.Errorf("emoji.formatTemp(empty) = %q", got)
		}
		if got := md.formatTemp(empty); got != "? °C" {
			t.Errorf("md.formatTemp(empty) = %q, want %q", got, "? °C")
		}
		if got := aat.formatWind(empty); !strings.Contains(got, "?") {
			t.Errorf("aat.formatWind(empty) = %q", got)
		}
		if got := md.formatWind(empty); got != "?" {
			t.Errorf("md.formatWind(empty) = %q, want %q", got, "?")
		}
		if got := strings.TrimSpace(ansiEsc.ReplaceAllLiteralString(aat.formatVisibility(empty), "")); got != "" {
			t.Errorf("aat.formatVisibility(empty) = %q", got)
		}
		if got := md.formatVisibility(empty); got != "" {
			t.Errorf("md.formatVisibility(empty) = %q", got)
		}
		if got := strings.TrimSpace(ansiEsc.ReplaceAllLiteralString(aat.formatRain(empty), "")); got != "" {
			t.Errorf("aat.formatRain(empty) = %q", got)
		}
		if got := md.formatRain(empty); got != "" {
			t.Errorf("md.formatRain(empty) = %q", got)
		}
	})

	t.Run("partial temp combinations", func(t *testing.T) {
		onlyTemp := iface.Cond{TempC: floatPtr(12)}
		if got := md.formatTemp(onlyTemp); got != "12 °C" {
			t.Errorf("got %q, want %q", got, "12 °C")
		}
		withFeels := iface.Cond{TempC: floatPtr(12), FeelsLikeC: floatPtr(9)}
		if got := md.formatTemp(withFeels); got != "12 (9) °C" {
			t.Errorf("got %q, want %q", got, "12 (9) °C")
		}
		if got := aat.formatTemp(onlyTemp); !strings.Contains(got, "12") || strings.Contains(got, "(") {
			t.Errorf("unexpected aat temp without feels like: %q", got)
		}
		if got := aat.formatTemp(withFeels); !strings.Contains(got, "(") {
			t.Errorf("expected feels like in aat temp: %q", got)
		}
	})

	t.Run("wind speed and gust combinations", func(t *testing.T) {
		onlySpd := iface.Cond{WindspeedKmph: floatPtr(10), WinddirDegree: intPtr(0)}
		if got := md.formatWind(onlySpd); got != "↓ 10 km/h" {
			t.Errorf("got %q, want %q", got, "↓ 10 km/h")
		}
		gustEqual := iface.Cond{WindspeedKmph: floatPtr(10), WindGustKmph: floatPtr(10), WinddirDegree: intPtr(0)}
		if got := md.formatWind(gustEqual); got != "↓ 10 km/h" {
			t.Errorf("expected gust equal to speed to be omitted, got %q", got)
		}
		gustLess := iface.Cond{WindspeedKmph: floatPtr(10), WindGustKmph: floatPtr(8), WinddirDegree: intPtr(0)}
		if got := md.formatWind(gustLess); got != "↓ 10 km/h" {
			t.Errorf("expected gust less than speed to be omitted, got %q", got)
		}
		gustGreater := iface.Cond{WindspeedKmph: floatPtr(10), WindGustKmph: floatPtr(25), WinddirDegree: intPtr(0)}
		if got := md.formatWind(gustGreater); got != "↓ 10 – 25 km/h" {
			t.Errorf("got %q, want %q", got, "↓ 10 – 25 km/h")
		}
		if got := aat.formatWind(gustGreater); !strings.Contains(got, "–") {
			t.Errorf("expected gust range in aat wind: %q", got)
		}
	})

	t.Run("wind direction buckets", func(t *testing.T) {
		cases := []struct {
			deg  int
			want string
		}{
			{0, "↓"},
			{45, "↙"},
			{90, "←"},
			{135, "↖"},
			{180, "↑"},
			{225, "↗"},
			{270, "→"},
			{315, "↘"},
			{359, "↓"},
		}
		for _, tc := range cases {
			c := iface.Cond{WinddirDegree: intPtr(tc.deg)}
			if got := md.formatWind(c); got != tc.want {
				t.Errorf("md.formatWind(deg=%d) = %q, want %q", tc.deg, got, tc.want)
			}
			if got := aat.formatWind(c); !strings.Contains(got, tc.want) {
				t.Errorf("aat.formatWind(deg=%d) = %q, want arrow %q", tc.deg, got, tc.want)
			}
		}
	})

	t.Run("rain combinations", func(t *testing.T) {
		precipOnly := iface.Cond{PrecipM: floatPtr(0.002)}
		if got := md.formatRain(precipOnly); got != "2.0 mm/h" {
			t.Errorf("got %q, want %q", got, "2.0 mm/h")
		}
		if got := aat.formatRain(precipOnly); !strings.Contains(got, "2.0 mm/h") || strings.Contains(got, "|") {
			t.Errorf("unexpected aat precipOnly: %q", got)
		}

		chanceOnly := iface.Cond{ChanceOfRainPercent: intPtr(70)}
		if got := md.formatRain(chanceOnly); got != "70%" {
			t.Errorf("got %q, want %q", got, "70%")
		}
		if got := aat.formatRain(chanceOnly); !strings.Contains(got, "70%") {
			t.Errorf("unexpected aat chanceOnly: %q", got)
		}

		both := iface.Cond{PrecipM: floatPtr(0.002), ChanceOfRainPercent: intPtr(70)}
		if got := md.formatRain(both); got != "2.0 mm/h 70%" {
			t.Errorf("got %q, want %q", got, "2.0 mm/h 70%")
		}
		if got := aat.formatRain(both); !strings.Contains(got, "2.0 mm/h | 70%") {
			t.Errorf("unexpected aat both: %q", got)
		}
	})

	t.Run("cold temperature dark vs light palette shift", func(t *testing.T) {
		cold := iface.Cond{TempC: floatPtr(-20)}

		t.Setenv("COLORFGBG", "15;0")
		if got := aat.formatTemp(cold); !strings.Contains(got, "\033[38;5;033m") {
			t.Errorf("dark aat.formatTemp(-20) expected color 033, got %q", got)
		}
		if got := emoji.formatTemp(cold); !strings.Contains(got, "\033[38;5;033m") {
			t.Errorf("dark emoji.formatTemp(-20) expected color 033, got %q", got)
		}

		t.Setenv("COLORFGBG", "0;15")
		if got := aat.formatTemp(cold); !strings.Contains(got, "\033[38;5;021m") {
			t.Errorf("light aat.formatTemp(-20) expected color 021, got %q", got)
		}
		if got := emoji.formatTemp(cold); !strings.Contains(got, "\033[38;5;021m") {
			t.Errorf("light emoji.formatTemp(-20) expected color 021, got %q", got)
		}
	})
}

func TestFormatGeo(t *testing.T) {
	ne := &iface.LatLon{Latitude: 40.7, Longitude: 74.0}
	sw := &iface.LatLon{Latitude: -40.7, Longitude: -74.0}

	aatOff := &aatConfig{coords: false}
	aatOn := &aatConfig{coords: true}
	mdOff := &mdConfig{coords: false}
	mdOn := &mdConfig{coords: true}

	if got := aatOff.formatGeo(ne); got != "" {
		t.Errorf("aatOff.formatGeo = %q, want empty", got)
	}
	if got := aatOn.formatGeo(nil); got != "" {
		t.Errorf("aatOn.formatGeo(nil) = %q, want empty", got)
	}
	if got := aatOn.formatGeo(ne); got != " (40.7°N 74.0°E)" {
		t.Errorf("aatOn.formatGeo(ne) = %q, want %q", got, " (40.7°N 74.0°E)")
	}
	if got := aatOn.formatGeo(sw); got != " (40.7°S 74.0°W)" {
		t.Errorf("aatOn.formatGeo(sw) = %q, want %q", got, " (40.7°S 74.0°W)")
	}

	if got := mdOff.formatGeo(ne); got != "" {
		t.Errorf("mdOff.formatGeo = %q, want empty", got)
	}
	if got := mdOn.formatGeo(nil); got != "" {
		t.Errorf("mdOn.formatGeo(nil) = %q, want empty", got)
	}
	if got := mdOn.formatGeo(ne); got != " (40.7°N 74.0°E)" {
		t.Errorf("mdOn.formatGeo(ne) = %q, want %q", got, " (40.7°N 74.0°E)")
	}
	if got := mdOn.formatGeo(sw); got != " (40.7°S 74.0°W)" {
		t.Errorf("mdOn.formatGeo(sw) = %q, want %q", got, " (40.7°S 74.0°W)")
	}
}

func sampleWeatherData() iface.Data {
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	slotHours := []int{3, 8, 12, 19, 23}
	slots := make([]iface.Cond, 0, len(slotHours))
	for _, h := range slotHours {
		slots = append(slots, iface.Cond{
			Time:                day.Add(time.Duration(h) * time.Hour),
			Code:                iface.CodePartlyCloudy,
			Desc:                "Partly cloudy",
			TempC:               floatPtr(float32(10 + h)),
			FeelsLikeC:          floatPtr(float32(9 + h)),
			ChanceOfRainPercent: intPtr(20),
			PrecipM:             floatPtr(0.001),
			VisibleDistM:        floatPtr(10000),
			WindspeedKmph:       floatPtr(12),
			WindGustKmph:        floatPtr(20),
			WinddirDegree:       intPtr(180),
			Humidity:            intPtr(55),
		})
	}
	return iface.Data{
		Location: "Berlin, DE",
		GeoLoc:   &iface.LatLon{Latitude: 52.52, Longitude: 13.405},
		Current: iface.Cond{
			Time:                day.Add(12 * time.Hour),
			Code:                iface.CodeSunny,
			Desc:                "Sunny",
			TempC:               floatPtr(22),
			FeelsLikeC:          floatPtr(21),
			ChanceOfRainPercent: intPtr(5),
			PrecipM:             floatPtr(0),
			VisibleDistM:        floatPtr(15000),
			WindspeedKmph:       floatPtr(10),
			WinddirDegree:       intPtr(90),
			Humidity:            intPtr(45),
		},
		Forecast: []iface.Day{
			{
				Date:  day,
				Slots: slots,
				Astronomy: iface.Astro{
					Sunrise:  day.Add(4*time.Hour + 45*time.Minute),
					Sunset:   day.Add(21*time.Hour + 30*time.Minute),
					Moonrise: day.Add(22 * time.Hour),
					Moonset:  day.Add(5 * time.Hour),
				},
			},
		},
	}
}

func TestFrontendsRender(t *testing.T) {
	origMono := monochrome
	defer func() { monochrome = origMono }()
	data := sampleWeatherData()

	t.Run("ascii-art-table normal and coords", func(t *testing.T) {
		monochrome = false
		unsetEnv(t, "NO_COLOR")
		c := &aatConfig{coords: true}
		out := renderToString(t, c, data, iface.UnitsMetric)
		if !strings.Contains(out, "Weather for Berlin, DE (52.5°N 13.4°E)") {
			t.Errorf("missing header with coords:\n%s", out)
		}
		if !strings.Contains(out, "Morning") || !strings.Contains(out, "Night") {
			t.Errorf("missing forecast table headers:\n%s", out)
		}
	})

	t.Run("ascii-art-table compact", func(t *testing.T) {
		monochrome = false
		unsetEnv(t, "NO_COLOR")
		c := &aatConfig{compact: true}
		out := renderToString(t, c, data, iface.UnitsMetric)
		if !strings.Contains(out, "Mon 15. Jun") || !strings.Contains(out, "Morning") {
			t.Errorf("missing compact forecast output:\n%s", out)
		}
	})

	t.Run("ascii-art-table monochrome via NO_COLOR", func(t *testing.T) {
		monochrome = false
		t.Setenv("NO_COLOR", "1")
		c := &aatConfig{}
		out := renderToString(t, c, data, iface.UnitsMetric)
		if strings.Contains(out, "\033[") {
			t.Errorf("expected no ANSI escape sequences under NO_COLOR, got:\n%q", out)
		}
	})

	t.Run("ascii-art-table empty forecast", func(t *testing.T) {
		monochrome = false
		t.Setenv("NO_COLOR", "1")
		empty := data
		empty.Forecast = nil
		c := &aatConfig{}
		out := renderToString(t, c, empty, iface.UnitsMetric)
		if strings.Contains(out, "Morning") {
			t.Errorf("did not expect forecast table when Forecast is nil:\n%s", out)
		}
	})

	t.Run("emoji with forecast and astronomy", func(t *testing.T) {
		monochrome = false
		unsetEnv(t, "NO_COLOR")
		c := &emojiConfig{}
		out := renderToString(t, c, data, iface.UnitsMetric)
		if !strings.Contains(out, "Weather for Berlin, DE") {
			t.Errorf("missing header:\n%s", out)
		}
		if !strings.Contains(out, "rise") || !strings.Contains(out, "noon") || !strings.Contains(out, "set") {
			t.Errorf("missing astronomy info:\n%s", out)
		}
		if !strings.Contains(out, "5:00AM") {
			t.Errorf("expected formatted moonset 5:00AM in output:\n%s", out)
		}
		if strings.Contains(out, "+0000 UTC") {
			t.Errorf("unexpected raw timestamp in moonset output:\n%s", out)
		}
		if !strings.Contains(out, "Morning") {
			t.Errorf("missing forecast table:\n%s", out)
		}
	})

	t.Run("emoji empty forecast", func(t *testing.T) {
		monochrome = false
		t.Setenv("NO_COLOR", "1")
		empty := data
		empty.Forecast = nil
		c := &emojiConfig{}
		out := renderToString(t, c, empty, iface.UnitsMetric)
		if strings.Contains(out, "Morning") {
			t.Errorf("did not expect forecast table when Forecast is nil:\n%s", out)
		}
	})

	t.Run("markdown with coords", func(t *testing.T) {
		c := &mdConfig{coords: true}
		out := renderToString(t, c, data, iface.UnitsMetric)
		if !strings.Contains(out, "## Weather for Berlin, DE (52.5°N 13.4°E)") {
			t.Errorf("missing markdown header with coords:\n%s", out)
		}
		if !strings.Contains(out, "|") || !strings.Contains(out, "### Forecast for Mon Jun 15") {
			t.Errorf("missing markdown table:\n%s", out)
		}
	})

	t.Run("markdown empty forecast", func(t *testing.T) {
		empty := data
		empty.Forecast = nil
		c := &mdConfig{}
		out := renderToString(t, c, empty, iface.UnitsMetric)
		if strings.Contains(out, "### Forecast for") {
			t.Errorf("did not expect forecast section when Forecast is nil:\n%s", out)
		}
	})

	t.Run("json indented and compact round-trip", func(t *testing.T) {
		indented := renderToString(t, &jsnConfig{noIndent: false}, data, iface.UnitsMetric)
		if !strings.HasSuffix(indented, "\n") {
			t.Errorf("expected trailing newline in indented json output")
		}
		if !strings.Contains(indented, "\t") {
			t.Errorf("expected tab indentation in json output")
		}
		var roundTrip1 iface.Data
		if err := json.Unmarshal([]byte(indented), &roundTrip1); err != nil {
			t.Fatalf("failed to unmarshal indented json: %v", err)
		}
		if roundTrip1.Location != data.Location || len(roundTrip1.Forecast) != len(data.Forecast) {
			t.Errorf("round-trip mismatch: got %+v", roundTrip1)
		}

		compact := renderToString(t, &jsnConfig{noIndent: true}, data, iface.UnitsMetric)
		if !strings.HasSuffix(compact, "\n") {
			t.Errorf("expected trailing newline in compact json output")
		}
		if trimmed := strings.TrimSuffix(compact, "\n"); strings.Contains(trimmed, "\n") || strings.Contains(trimmed, "\t") {
			t.Errorf("expected single-line output when noIndent=true, got %q", compact)
		}
		var roundTrip2 iface.Data
		if err := json.Unmarshal([]byte(compact), &roundTrip2); err != nil {
			t.Fatalf("failed to unmarshal compact json: %v", err)
		}
		if roundTrip2.Location != data.Location || len(roundTrip2.Forecast) != len(data.Forecast) {
			t.Errorf("round-trip mismatch: got %+v", roundTrip2)
		}
	})
}

func TestFrontendFlagsRegistered(t *testing.T) {
	origCommandLine := flag.CommandLine
	flag.CommandLine = flag.NewFlagSet("test-frontends", flag.ContinueOnError)
	defer func() { flag.CommandLine = origCommandLine }()

	(&aatConfig{}).Setup()
	(&emojiConfig{}).Setup()
	(&mdConfig{}).Setup()
	(&jsnConfig{}).Setup()

	for _, name := range []string{"aat-coords", "aat-compact", "md-coords", "jsn-no-indent"} {
		if flag.Lookup(name) == nil {
			t.Errorf("expected flag %q to be registered", name)
		}
	}
}

func TestEmojiPrintDayZeroTimeSlot(t *testing.T) {
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	d := iface.Day{
		Date: day,
		Slots: []iface.Cond{
			{
				Time:  day, // 00:00 UTC: distance 8h from Morning, equal to zero time.Time
				Code:  iface.CodeSunny,
				Desc:  "MidnightSun",
				TempC: floatPtr(12),
			},
		},
	}

	c := &emojiConfig{unit: iface.UnitsMetric}
	lines, err := c.printDay(d)
	if err != nil {
		t.Fatalf("printDay failed: %v", err)
	}
	out := strings.Join(lines, "\n")
	if !strings.Contains(out, "MidnightSun") {
		t.Errorf("expected 00:00 UTC slot to be selected when cols are zero-valued:\n%s", out)
	}
}

func TestWindDirNormalization(t *testing.T) {
	aat := &aatConfig{unit: iface.UnitsMetric}
	md := &mdConfig{unit: iface.UnitsMetric}
	cases := []struct {
		deg  int
		want string
	}{
		{-1, "↓"},
		{-45, "↘"},
		{-90, "→"},
		{-360, "↓"},
		{-725, "↓"},
		{360, "↓"},
		{405, "↙"},
	}
	for _, tc := range cases {
		cond := iface.Cond{WinddirDegree: intPtr(tc.deg)}
		if got := md.formatWind(cond); got != tc.want {
			t.Errorf("md.formatWind(deg=%d) = %q, want %q", tc.deg, got, tc.want)
		}
		if got := aat.formatWind(cond); !strings.Contains(got, tc.want) {
			t.Errorf("aat.formatWind(deg=%d) = %q, want arrow %q", tc.deg, got, tc.want)
		}
	}
}

func TestEmojiPrintAstroZeroChecks(t *testing.T) {
	c := &emojiConfig{unit: iface.UnitsMetric}
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	t1 := day.Add(5 * time.Hour)
	t1OtherZone := t1.In(time.FixedZone("UTC+2", 2*3600))
	t2 := day.Add(21 * time.Hour)

	empties := []struct {
		name  string
		astro iface.Astro
	}{
		{"all zero", iface.Astro{}},
		{"only sunrise", iface.Astro{Sunrise: t1}},
		{"only sunset", iface.Astro{Sunset: t2}},
		{"only moonrise", iface.Astro{Moonrise: t1}},
		{"only moonset", iface.Astro{Moonset: t2}},
		{"equal sun in different zones", iface.Astro{Sunrise: t1, Sunset: t1OtherZone}},
		{"equal moon in different zones", iface.Astro{Moonrise: t1, Moonset: t1OtherZone}},
	}
	for _, tc := range empties {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := c.printAstro(&buf, tc.astro); err != nil {
				t.Fatalf("printAstro failed: %v", err)
			}
			if buf.Len() != 0 {
				t.Errorf("expected empty output for %s, got %q", tc.name, buf.String())
			}
		})
	}

	t.Run("valid sun and moon", func(t *testing.T) {
		var buf bytes.Buffer
		if err := c.printAstro(&buf, iface.Astro{
			Sunrise:  t1,
			Sunset:   t2,
			Moonrise: day.Add(22 * time.Hour),
			Moonset:  day.Add(6 * time.Hour),
		}); err != nil {
			t.Fatalf("printAstro failed: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "1:00PM") {
			t.Errorf("expected solar noon 1:00PM in output, got %q", out)
		}
		if !strings.Contains(out, "6:00AM") {
			t.Errorf("expected moonset 6:00AM in output, got %q", out)
		}
	})
}

func TestMarkdownEscapesPipeInTableCells(t *testing.T) {
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	d := iface.Day{
		Date: day,
		Slots: []iface.Cond{
			{Time: day.Add(8 * time.Hour), Code: iface.CodeSunny, Desc: "Sun|Cloud"},
			{Time: day.Add(12 * time.Hour), Code: iface.CodeSunny, Desc: strings.Repeat("a", 21) + "|x"},
			{Time: day.Add(19 * time.Hour), Code: iface.CodeSunny, Desc: "Clear"},
			{Time: day.Add(23 * time.Hour), Code: iface.CodeSunny, Desc: "Calm"},
		},
	}

	md := &mdConfig{unit: iface.UnitsMetric}
	lines, err := md.printDay(d)
	if err != nil {
		t.Fatalf("printDay failed: %v", err)
	}
	foundEscaped := false
	for _, line := range lines {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		if strings.Contains(line, `Sun\|Cloud`) {
			foundEscaped = true
		}
		// Count unescaped '|' characters (should be 5 for a 4-column markdown table).
		unescaped := 0
		for i := 0; i < len(line); i++ {
			if line[i] == '|' && (i == 0 || line[i-1] != '\\') {
				unescaped++
			}
		}
		if unescaped != 5 {
			t.Errorf("expected 5 unescaped '|' separators, got %d in %q", unescaped, line)
		}
	}
	if !foundEscaped {
		t.Errorf("expected escaped pipe in markdown table:\n%s", strings.Join(lines, "\n"))
	}
}

func TestSlotSelectionUsesLocalTimeOfDay(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, loc)
	d := iface.Day{
		Date: day,
		Slots: []iface.Cond{
			{Time: time.Date(2026, 6, 15, 8, 0, 0, 0, loc), Code: iface.CodeSunny, Desc: "SLOT_MORN"},
			{Time: time.Date(2026, 6, 15, 12, 0, 0, 0, loc), Code: iface.CodeSunny, Desc: "SLOT_NOON"},
			{Time: time.Date(2026, 6, 15, 19, 0, 0, 0, loc), Code: iface.CodeSunny, Desc: "SLOT_EVEN"},
			{Time: time.Date(2026, 6, 15, 23, 0, 0, 0, loc), Code: iface.CodeSunny, Desc: "SLOT_NITE"},
		},
	}

	wantOrder := []string{"SLOT_MORN", "SLOT_NOON", "SLOT_EVEN", "SLOT_NITE"}
	withTerminalWidth(t, 140, true)

	aatLines, err := (&aatConfig{unit: iface.UnitsMetric}).printDay(d)
	if err != nil {
		t.Fatalf("aat printDay failed: %v", err)
	}
	aatOut := stripANSI(strings.Join(aatLines, "\n"))
	assertInOrder(t, aatOut, wantOrder)

	emojiLines, err := (&emojiConfig{unit: iface.UnitsMetric}).printDay(d)
	if err != nil {
		t.Fatalf("emoji printDay failed: %v", err)
	}
	emojiOut := stripANSI(strings.Join(emojiLines, "\n"))
	assertInOrder(t, emojiOut, wantOrder)

	mdLines, err := (&mdConfig{unit: iface.UnitsMetric}).printDay(d)
	if err != nil {
		t.Fatalf("md printDay failed: %v", err)
	}
	mdOut := strings.Join(mdLines, "\n")
	assertInOrder(t, mdOut, wantOrder)
}

func TestFrontendsRenderErrors(t *testing.T) {
	badCode := iface.WeatherCode(999)
	badCurrent := sampleWeatherData()
	badCurrent.Current.Code = badCode

	badForecast := sampleWeatherData()
	badForecast.Forecast[0].Slots[1].Code = badCode

	for _, tc := range []struct {
		name string
		fe   iface.Frontend
	}{
		{"aat", &aatConfig{}},
		{"emoji", &emojiConfig{}},
		{"md", &mdConfig{}},
	} {
		var buf bytes.Buffer
		if err := tc.fe.Render(&buf, badCurrent, iface.UnitsMetric); err == nil {
			t.Errorf("%s: expected error for unknown current WeatherCode", tc.name)
		}
		buf.Reset()
		if err := tc.fe.Render(&buf, badForecast, iface.UnitsMetric); err == nil {
			t.Errorf("%s: expected error for unknown forecast WeatherCode", tc.name)
		}
	}

	// Verify 2-col and 1-col forecast error propagation on aat and emoji.
	for _, w := range []int{70, 40} {
		withTerminalWidth(t, w, true)
		var buf bytes.Buffer
		if err := (&aatConfig{}).Render(&buf, badForecast, iface.UnitsMetric); err == nil {
			t.Errorf("aat width=%d: expected error for unknown forecast WeatherCode", w)
		}
		buf.Reset()
		if err := (&emojiConfig{}).Render(&buf, badForecast, iface.UnitsMetric); err == nil {
			t.Errorf("emoji width=%d: expected error for unknown forecast WeatherCode", w)
		}
	}
	withTerminalWidth(t, 70, true)
	var cbuf bytes.Buffer
	if err := (&aatConfig{compact: true}).Render(&cbuf, badForecast, iface.UnitsMetric); err != nil {
		t.Errorf("aat compact skips icons and should not fail on unknown WeatherCode, got %v", err)
	}

	data := sampleWeatherData()
	for _, tc := range []struct {
		name string
		fe   iface.Frontend
	}{
		{"aat", &aatConfig{}},
		{"emoji", &emojiConfig{}},
		{"md", &mdConfig{}},
		{"json", &jsnConfig{}},
	} {
		if err := tc.fe.Render(failingWriter{}, data, iface.UnitsMetric); err == nil {
			t.Errorf("%s: expected write error from failingWriter", tc.name)
		}
	}

	// Also exercise renderWriter branches and errWriter short-circuiting.
	var buf bytes.Buffer
	if w := renderWriter(&buf, false); w != &buf {
		t.Errorf("expected plain buffer writer when stripColor=false")
	}
	if w := renderWriter(&buf, true); w == &buf {
		t.Errorf("expected non-colorable wrapper when stripColor=true")
	}
	if w := renderWriter(os.Stdout, false); w == nil {
		t.Error("expected non-nil colorable writer for *os.File")
	}

	ew := newErrWriter(failingWriter{}, true)
	ew.printf("hello")
	ew.printf("again")
	ew.println("world")
	if ew.Err() == nil {
		t.Error("expected errWriter to retain error through NewNonColorable")
	}
	// Trigger direct errWriter error path too (e.g. non-stripped writer).
	ew2 := newErrWriter(failingWriter{}, false)
	ew2.printf("fail")
	if ew2.Err() == nil {
		t.Error("expected direct errWriter to retain error")
	}
}
