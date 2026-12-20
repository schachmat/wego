package frontends

import (
	"flag"
	"strings"
	"testing"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

func withLang(t *testing.T, lang string) {
	t.Helper()
	orig := uiLang
	uiLang = lang
	t.Cleanup(func() { uiLang = orig })
}

func TestNormalizeAndEffectiveLang(t *testing.T) {
	origUILang := uiLang
	defer func() { uiLang = origUILang }()

	tests := []struct {
		raw  string
		want string
	}{
		{"en", "en"},
		{"DE", "de"},
		{"de-DE", "de"},
		{"pt_br", "pt"},
		{"pt-BR", "pt"},
		{"zh_CN", "zh"},
		{"ja_JP", "ja"},
		{"unknown", "en"},
		{"", "en"},
	}
	for _, tc := range tests {
		if got := normalizeLang(tc.raw); got != tc.want {
			t.Errorf("normalizeLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	origFlags := flag.CommandLine
	fs := flag.NewFlagSet("test-lang", flag.ContinueOnError)
	fs.String("owm-lang", "pt_br", "test backend lang")
	flag.CommandLine = fs
	defer func() { flag.CommandLine = origFlags }()

	uiLang = ""
	if got := effectiveLang(); got != "pt" {
		t.Errorf("effectiveLang() fallback to owm-lang: got %q, want %q", got, "pt")
	}

	uiLang = "de"
	if got := effectiveLang(); got != "de" {
		t.Errorf("effectiveLang() explicit -lang: got %q, want %q", got, "de")
	}

	waFS := flag.NewFlagSet("test-wa-lang", flag.ContinueOnError)
	waFS.String("weatherapi-lang", "fr", "test backend lang")
	flag.CommandLine = waFS
	uiLang = ""
	if got := effectiveLang(); got != "fr" {
		t.Errorf("effectiveLang() fallback to weatherapi-lang: got %q, want %q", got, "fr")
	}
}

func TestCenterText(t *testing.T) {
	cases := []struct {
		in    string
		width int
	}{
		{"Morning", 15},
		{"Mañana", 11},
		{"朝", 15},
		{"Mezzogiorno", 11},
		{"VeryLongLabelExceedingWidth", 10},
	}
	for _, tc := range cases {
		got := centerText(tc.in, tc.width)
		if w := runewidth.StringWidth(got); w != tc.width {
			t.Errorf("centerText(%q, %d) = %q (width %d), want width %d", tc.in, tc.width, got, w, tc.width)
		}
	}
}

func TestI18nFrontendsRenderAndBorders(t *testing.T) {
	origMono := monochrome
	defer func() { monochrome = origMono }()
	monochrome = false
	t.Setenv("NO_COLOR", "1")

	data := sampleWeatherData()
	data.Forecast[0].Astronomy = iface.Astro{
		Sunrise:  time.Date(2026, 6, 15, 5, 0, 0, 0, time.UTC),
		Sunset:   time.Date(2026, 6, 15, 20, 0, 0, 0, time.UTC),
		Moonrise: time.Date(2026, 6, 15, 21, 0, 0, 0, time.UTC),
		Moonset:  time.Date(2026, 6, 15, 6, 0, 0, 0, time.UTC),
	}

	for _, tc := range []struct {
		lang       string
		wantHeader string
		wantSlot   string
		wantRise   string
	}{
		{"pt_br", "Tempo para", "Manhã", "Nascer"},
		{"de", "Wetter für", "Morgen", "Aufgang"},
		{"ja", "天気：", "朝", "日の出"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			withLang(t, tc.lang)

			for _, mode := range []struct {
				name      string
				compact   bool
				termWidth int
				wantWidth int
			}{
				{"aat 4-col", false, 140, 125},
				{"aat 2-col", false, 70, 63},
				{"aat 1-col", false, 40, 32},
				{"aat compact 4-col", true, 140, 73},
			} {
				withTerminalWidth(t, mode.termWidth, true)
				out := captureStdout(t, func() { (&aatConfig{compact: mode.compact}).Render(data, iface.UnitsMetric) })
				if !strings.Contains(out, tc.wantHeader) || !strings.Contains(out, tc.wantSlot) || !strings.Contains(out, tc.wantRise) {
					t.Errorf("%s (%s): missing expected strings (%q, %q, %q):\n%s", mode.name, tc.lang, tc.wantHeader, tc.wantSlot, tc.wantRise, out)
				}
				for _, line := range strings.Split(out, "\n") {
					if strings.HasPrefix(line, "│") || strings.HasPrefix(line, "┌") || strings.HasPrefix(line, "├") || strings.HasPrefix(line, "└") {
						if w := runewidth.StringWidth(stripANSI(line)); w != mode.wantWidth {
							t.Errorf("%s (%s): line width %d != %d: %q", mode.name, tc.lang, w, mode.wantWidth, stripANSI(line))
						}
					}
				}
			}

			for _, mode := range []struct {
				name      string
				termWidth int
				wantWidth int
			}{
				{"emoji 4-col", 80, 65},
				{"emoji 2-col", 40, 33},
				{"emoji 1-col", 20, 17},
			} {
				withTerminalWidth(t, mode.termWidth, true)
				emojiOut := captureStdout(t, func() { (&emojiConfig{}).Render(data, iface.UnitsMetric) })
				if !strings.Contains(emojiOut, tc.wantHeader) || !strings.Contains(emojiOut, tc.wantSlot) {
					t.Errorf("%s (%s): missing translated text:\n%s", mode.name, tc.lang, emojiOut)
				}
				for _, line := range strings.Split(emojiOut, "\n") {
					if strings.HasPrefix(line, "┌") || strings.HasPrefix(line, "├") || strings.HasPrefix(line, "└") {
						if w := runewidth.StringWidth(stripANSI(line)); w != mode.wantWidth {
							t.Errorf("%s (%s): border width %d != %d: %q", mode.name, tc.lang, w, mode.wantWidth, stripANSI(line))
						}
					}
				}
			}

			mdOut := captureStdout(t, func() { (&mdConfig{}).Render(data, iface.UnitsMetric) })
			if !strings.Contains(mdOut, tc.wantHeader) || !strings.Contains(mdOut, tc.wantSlot) || !strings.Contains(mdOut, tc.wantRise) {
				t.Errorf("markdown (%s): missing translated strings:\n%s", tc.lang, mdOut)
			}
		})
	}
}
