package frontends

import (
	"strings"
	"testing"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

func TestSunAstroHelpers(t *testing.T) {
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	sunrise := day.Add(4*time.Hour + 45*time.Minute)
	sunset := day.Add(21*time.Hour + 30*time.Minute)

	tests := []struct {
		name      string
		astro     iface.Astro
		wantHas   bool
		wantPlain string
		wantMD    string
	}{
		{"zero", iface.Astro{}, false, "", ""},
		{"equal", iface.Astro{Sunrise: sunrise, Sunset: sunrise}, false, "", ""},
		{"sunrise only", iface.Astro{Sunrise: sunrise}, false, "", ""},
		{"sunset only", iface.Astro{Sunset: sunset}, false, "", ""},
		{
			"valid",
			iface.Astro{Sunrise: sunrise, Sunset: sunset},
			true,
			"Sunrise: 04:45  Sunset: 21:30",
			"🌅 Sunrise: 04:45 | 🌇 Sunset: 21:30",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasSunAstro(tc.astro); got != tc.wantHas {
				t.Errorf("hasSunAstro: got %v, want %v", got, tc.wantHas)
			}
			if got := formatSunAstroPlain(tc.astro); got != tc.wantPlain {
				t.Errorf("formatSunAstroPlain: got %q, want %q", got, tc.wantPlain)
			}
			if tc.wantPlain != "" && runewidth.StringWidth(tc.wantPlain) > 30 {
				t.Errorf("expected plain astro line <= 30 chars, got %d", runewidth.StringWidth(tc.wantPlain))
			}
			if got := formatSunAstroMarkdown(tc.astro); got != tc.wantMD {
				t.Errorf("formatSunAstroMarkdown: got %q, want %q", got, tc.wantMD)
			}
		})
	}
}

func TestAATPrintDayAstronomy(t *testing.T) {
	day := sampleStackDay()
	sunrise := day.Date.Add(4*time.Hour + 45*time.Minute)
	sunset := day.Date.Add(21*time.Hour + 30*time.Minute)

	for _, tc := range []struct {
		name    string
		compact bool
		width   int
	}{
		{"normal wide", false, 140},
		{"normal narrow", false, 40},
		{"compact wide", true, 140},
		{"compact narrow", true, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withTerminalWidth(t, tc.width, true)
			cfg := &aatConfig{compact: tc.compact, unit: iface.UnitsMetric}

			withoutLines, err := cfg.printDay(day)
			if err != nil {
				t.Fatalf("printDay failed: %v", err)
			}
			without := strings.Join(withoutLines, "\n")
			if strings.Contains(without, "Sunrise:") {
				t.Errorf("did not expect sunrise line when astronomy is zero:\n%s", without)
			}

			withAstro := day
			withAstro.Astronomy = iface.Astro{Sunrise: sunrise, Sunset: sunset}
			outLines, err := cfg.printDay(withAstro)
			if err != nil {
				t.Fatalf("printDay failed: %v", err)
			}
			out := strings.Join(outLines, "\n")
			if !strings.Contains(out, "Sunrise: 04:45  Sunset: 21:30") {
				t.Errorf("expected sunrise/sunset line in output:\n%s", out)
			}
		})
	}
}

func TestMarkdownPrintDayAstronomy(t *testing.T) {
	day := sampleStackDay()
	cfg := &mdConfig{unit: iface.UnitsMetric}

	withoutLines, err := cfg.printDay(day)
	if err != nil {
		t.Fatalf("printDay failed: %v", err)
	}
	without := strings.Join(withoutLines, "\n")
	if strings.Contains(without, "Sunrise:") {
		t.Errorf("did not expect sunrise line when astronomy is zero:\n%s", without)
	}

	withAstro := day
	withAstro.Astronomy = iface.Astro{
		Sunrise: day.Date.Add(4*time.Hour + 45*time.Minute),
		Sunset:  day.Date.Add(21*time.Hour + 30*time.Minute),
	}
	outLines, err := cfg.printDay(withAstro)
	if err != nil {
		t.Fatalf("printDay failed: %v", err)
	}
	out := strings.Join(outLines, "\n")
	if !strings.Contains(out, "🌅 Sunrise: 04:45 | 🌇 Sunset: 21:30") {
		t.Errorf("expected markdown sunrise/sunset line in output:\n%s", out)
	}
}
