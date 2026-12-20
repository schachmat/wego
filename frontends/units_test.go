package frontends

import (
	"strings"
	"testing"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

func TestDualTempFormatting(t *testing.T) {
	orig := dualTemp
	dualTemp = true
	defer func() { dualTemp = orig }()

	aat := &aatConfig{unit: iface.UnitsMetric}
	emoji := &emojiConfig{unit: iface.UnitsMetric}
	md := &mdConfig{unit: iface.UnitsMetric}

	t.Run("nil temperature", func(t *testing.T) {
		empty := iface.Cond{}
		aatOut := stripANSI(aat.formatTemp(empty))
		if !strings.Contains(aatOut, "? °C / °F") || runewidth.StringWidth(aatOut) != 15 {
			t.Errorf("unexpected aat nil dualTemp: %q (width %d)", aatOut, runewidth.StringWidth(aatOut))
		}
		emojiOut := stripANSI(emoji.formatTemp(empty))
		if !strings.Contains(emojiOut, "? °C/°F") || runewidth.StringWidth(emojiOut) != 12 {
			t.Errorf("unexpected emoji nil dualTemp: %q (width %d)", emojiOut, runewidth.StringWidth(emojiOut))
		}
		if got := md.formatTemp(empty); got != "? °C / °F" {
			t.Errorf("unexpected md nil dualTemp: %q", got)
		}
	})

	t.Run("positive and negative temperatures", func(t *testing.T) {
		warm := iface.Cond{TempC: floatPtr(20)}
		aatWarm := stripANSI(aat.formatTemp(warm))
		if !strings.Contains(aatWarm, "20°C / 68°F") || runewidth.StringWidth(aatWarm) != 15 {
			t.Errorf("unexpected aat warm dualTemp: %q (width %d)", aatWarm, runewidth.StringWidth(aatWarm))
		}
		emojiWarm := stripANSI(emoji.formatTemp(warm))
		if !strings.Contains(emojiWarm, "20°C/68°F") || runewidth.StringWidth(emojiWarm) != 12 {
			t.Errorf("unexpected emoji warm dualTemp: %q (width %d)", emojiWarm, runewidth.StringWidth(emojiWarm))
		}
		if got := md.formatTemp(warm); got != "20 °C / 68 °F" {
			t.Errorf("unexpected md warm dualTemp: %q", got)
		}

		cold := iface.Cond{TempC: floatPtr(-10), FeelsLikeC: floatPtr(-15)}
		if got := md.formatTemp(cold); got != "-10 (-15) °C / 14 (5) °F" {
			t.Errorf("unexpected md cold dualTemp with feels-like: %q", got)
		}
		aatCold := stripANSI(aat.formatTemp(cold))
		if !strings.Contains(aatCold, "-10°C / 14°F") || runewidth.StringWidth(aatCold) != 15 {
			t.Errorf("unexpected aat cold dualTemp: %q (width %d)", aatCold, runewidth.StringWidth(aatCold))
		}
	})

	t.Run("markdown full render does not truncate dual temp", func(t *testing.T) {
		data := sampleWeatherData()
		data.Current.TempC = floatPtr(21)
		data.Current.FeelsLikeC = floatPtr(20)
		data.Forecast[0].Slots[1].TempC = floatPtr(-10)
		data.Forecast[0].Slots[1].FeelsLikeC = floatPtr(-15)
		data.Forecast[0].Slots[2].TempC = floatPtr(21)
		data.Forecast[0].Slots[2].FeelsLikeC = floatPtr(20)

		out := renderToString(t, &mdConfig{}, data, iface.UnitsMetric)
		for _, want := range []string{
			"21 (20) °C / 70 (68) °F",
			"-10 (-15) °C / 14 (5) °F",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("expected untruncated dual temp %q in markdown output:\n%s", want, out)
			}
		}
		for _, line := range strings.Split(out, "\n") {
			if !strings.HasPrefix(line, "|") {
				continue
			}
			if got := strings.Count(line, "|"); got != 5 {
				t.Errorf("expected 5 '|' column separators, got %d in %q", got, line)
			}
		}
	})
}

func TestBeaufortWindRendering(t *testing.T) {
	cond := iface.Cond{
		WindspeedKmph: floatPtr(25), // Beaufort 4
		WindGustKmph:  floatPtr(45), // Beaufort 6
		WinddirDegree: intPtr(180),
	}

	aat := &aatConfig{unit: iface.UnitsMetricBft}
	if got := stripANSI(aat.formatWind(cond)); !strings.Contains(got, "4 – 6 Bft") {
		t.Errorf("expected Beaufort wind in aat, got %q", got)
	}

	md := &mdConfig{unit: iface.UnitsImperialBft}
	if got := md.formatWind(cond); got != "↑ 4 – 6 Bft" {
		t.Errorf("expected Beaufort wind in markdown, got %q", got)
	}
}

func TestMixedPerDimensionUnitsRendering(t *testing.T) {
	origMono, origDual := monochrome, dualTemp
	t.Cleanup(func() {
		monochrome = origMono
		dualTemp = origDual
	})
	monochrome = true
	dualTemp = false

	data := sampleWeatherData()
	data.Current.TempC = floatPtr(20)
	data.Current.FeelsLikeC = floatPtr(18)
	data.Current.WindspeedKmph = floatPtr(25) // 4 Bft, ~6.9 m/s
	data.Current.WindGustKmph = floatPtr(45)  // 6 Bft, 12.5 m/s
	data.Current.VisibleDistM = floatPtr(16093.44)
	data.Current.PrecipM = floatPtr(0.002)

	t.Run("celsius beaufort imperial", func(t *testing.T) {
		u := iface.Units{TempUnit: iface.TempCelsius, SpeedUnit: iface.SpeedBeaufort, DistUnit: iface.DistImperial}
		for _, tc := range []struct {
			name string
			fe   iface.Frontend
			want []string
		}{
			{"aat", &aatConfig{}, []string{"20 (18) °C", "4 – 6 Bft", "10 mi", "0.1 in/h"}},
			{"md", &mdConfig{}, []string{"20 (18) °C", "4 – 6 Bft", "10 mi", "0.1 in/h"}},
			{"emoji", &emojiConfig{}, []string{"20 (18) °C"}},
		} {
			out := stripANSI(renderToString(t, tc.fe, data, u))
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("%s: expected %q in output:\n%s", tc.name, w, out)
				}
			}
		}
	})

	t.Run("fahrenheit ms metric", func(t *testing.T) {
		u := iface.Units{TempUnit: iface.TempFahrenheit, SpeedUnit: iface.SpeedMs, DistUnit: iface.DistMetric}
		for _, tc := range []struct {
			name string
			fe   iface.Frontend
			want []string
		}{
			{"aat", &aatConfig{}, []string{"68 (64) °F", "7 – 13 m/s", "16 km", "2.0 mm/h"}},
			{"md", &mdConfig{}, []string{"68 (64) °F", "7 – 13 m/s", "16 km", "2.0 mm/h"}},
			{"emoji", &emojiConfig{}, []string{"68 (64) °F"}},
		} {
			out := stripANSI(renderToString(t, tc.fe, data, u))
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("%s: expected %q in output:\n%s", tc.name, w, out)
				}
			}
		}
	})
}
