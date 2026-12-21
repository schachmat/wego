package frontends

import (
	"fmt"
	"strings"
	"testing"

	"github.com/schachmat/wego/iface"
)

func TestRoundHelpers(t *testing.T) {
	intCases := []struct {
		in   float32
		want int
	}{
		{-0.7, -1},
		{-0.5, -1},
		{-0.4, 0},
		{0.0, 0},
		{0.4, 0},
		{0.5, 1},
		{1.5, 2},
	}
	for _, tc := range intCases {
		if got := roundInt(tc.in); got != tc.want {
			t.Errorf("roundInt(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}

	tenthCases := []struct {
		in   float32
		want string
	}{
		{-0.04, "0.0"},
		{-0.05, "-0.1"},
		{0.0, "0.0"},
		{0.25, "0.3"},
		{1.24, "1.2"},
		{1.25, "1.3"},
	}
	for _, tc := range tenthCases {
		if got := fmt.Sprintf("%.1f", roundTenths(tc.in)); got != tc.want {
			t.Errorf("fmt.Sprintf(roundTenths(%v)) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFrontendsRounding(t *testing.T) {
	origDual := dualTemp
	defer func() { dualTemp = origDual }()

	t.Run("temperature rounding and no negative zero", func(t *testing.T) {
		dualTemp = false
		aat := &aatConfig{unit: iface.UnitsMetric}
		emoji := &emojiConfig{unit: iface.UnitsMetric}
		md := &mdConfig{unit: iface.UnitsMetric}

		cases := []struct {
			temp float32
			want string
		}{
			{-0.7, "-1 °C"},
			{-0.4, "0 °C"},
			{0.5, "1 °C"},
		}
		for _, tc := range cases {
			cond := iface.Cond{TempC: floatPtr(tc.temp)}
			if got := strings.TrimSpace(stripANSI(aat.formatTemp(cond))); got != tc.want {
				t.Errorf("aat temp(%v) = %q, want %q", tc.temp, got, tc.want)
			}
			if got := strings.TrimSpace(stripANSI(emoji.formatTemp(cond))); got != tc.want {
				t.Errorf("emoji temp(%v) = %q, want %q", tc.temp, got, tc.want)
			}
			if got := md.formatTemp(cond); got != tc.want {
				t.Errorf("md temp(%v) = %q, want %q", tc.temp, got, tc.want)
			}
		}

		// SI Kelvin rounding: 0.5 + 273.15 = 273.65 -> 274 K
		siMD := &mdConfig{unit: iface.UnitsSi}
		if got := siMD.formatTemp(iface.Cond{TempC: floatPtr(0.5)}); got != "274 K" {
			t.Errorf("si md temp(0.5) = %q, want %q", got, "274 K")
		}
	})

	t.Run("dual temp rounding", func(t *testing.T) {
		dualTemp = true
		aat := &aatConfig{unit: iface.UnitsMetric}
		emoji := &emojiConfig{unit: iface.UnitsMetric}
		md := &mdConfig{unit: iface.UnitsMetric}

		// 19.6 C = 67.28 F -> 20 / 67
		c1 := iface.Cond{TempC: floatPtr(19.6)}
		if got := md.formatTemp(c1); got != "20 °C / 67 °F" {
			t.Errorf("md dualTemp(19.6) = %q, want %q", got, "20 °C / 67 °F")
		}
		if got := strings.TrimSpace(stripANSI(aat.formatTemp(c1))); got != "20°C / 67°F" {
			t.Errorf("aat dualTemp(19.6) = %q, want %q", got, "20°C / 67°F")
		}
		if got := strings.TrimSpace(stripANSI(emoji.formatTemp(c1))); got != "20°C/67°F" {
			t.Errorf("emoji dualTemp(19.6) = %q, want %q", got, "20°C/67°F")
		}

		// 19.9 C = 67.82 F -> 20 / 68
		c2 := iface.Cond{TempC: floatPtr(19.9)}
		if got := md.formatTemp(c2); got != "20 °C / 68 °F" {
			t.Errorf("md dualTemp(19.9) = %q, want %q", got, "20 °C / 68 °F")
		}

		// -22.5 C = -8.5 F -> -23 / -9, also on CPUs that can fuse the
		// multiplication and the addition of the conversion
		c3 := iface.Cond{TempC: floatPtr(-22.5)}
		if got := md.formatTemp(c3); got != "-23 °C / -9 °F" {
			t.Errorf("md dualTemp(-22.5) = %q, want %q", got, "-23 °C / -9 °F")
		}
		if got := strings.TrimSpace(stripANSI(aat.formatTemp(c3))); got != "-23°C / -9°F" {
			t.Errorf("aat dualTemp(-22.5) = %q, want %q", got, "-23°C / -9°F")
		}
		c4 := iface.Cond{TempC: floatPtr(-17.8), FeelsLikeC: floatPtr(-22.5)}
		if got := md.formatTemp(c4); got != "-18 (-23) °C / 0 (-9) °F" {
			t.Errorf("md dualTemp(-17.8, -22.5) = %q, want %q", got, "-18 (-23) °C / 0 (-9) °F")
		}
	})

	t.Run("wind visibility and rain rounding", func(t *testing.T) {
		dualTemp = false
		aatMetric := &aatConfig{unit: iface.UnitsMetric}
		mdMetric := &mdConfig{unit: iface.UnitsMetric}
		mdMS := &mdConfig{unit: iface.UnitsMetricMs}
		mdImp := &mdConfig{unit: iface.UnitsImperial}

		windCond := iface.Cond{WindspeedKmph: floatPtr(10.5), WinddirDegree: intPtr(0)}
		if got := mdMetric.formatWind(windCond); got != "↓ 11 km/h" {
			t.Errorf("md metric wind(10.5) = %q, want %q", got, "↓ 11 km/h")
		}
		if got := strings.TrimSpace(stripANSI(aatMetric.formatWind(windCond))); got != "↓ 11 km/h" {
			t.Errorf("aat metric wind(10.5) = %q, want %q", got, "↓ 11 km/h")
		}
		if got := mdMS.formatWind(iface.Cond{WindspeedKmph: floatPtr(10), WinddirDegree: intPtr(0)}); got != "↓ 3 m/s" {
			t.Errorf("md metric-ms wind(10) = %q, want %q", got, "↓ 3 m/s")
		}
		if got := mdImp.formatWind(iface.Cond{WindspeedKmph: floatPtr(11), WinddirDegree: intPtr(0)}); got != "↓ 7 mph" {
			t.Errorf("md imperial wind(11) = %q, want %q", got, "↓ 7 mph")
		}

		if got := mdMetric.formatVisibility(iface.Cond{VisibleDistM: floatPtr(1500)}); got != "2 km" {
			t.Errorf("md visibility(1500) = %q, want %q", got, "2 km")
		}
		if got := strings.TrimSpace(stripANSI(aatMetric.formatVisibility(iface.Cond{VisibleDistM: floatPtr(1500)}))); got != "2 km" {
			t.Errorf("aat visibility(1500) = %q, want %q", got, "2 km")
		}
		if got := mdMetric.formatVisibility(iface.Cond{VisibleDistM: floatPtr(1400)}); got != "1 km" {
			t.Errorf("md visibility(1400) = %q, want %q", got, "1 km")
		}

		if got := mdMetric.formatRain(iface.Cond{PrecipM: floatPtr(0.00025)}); got != "0.3 mm/h" {
			t.Errorf("md rain(0.00025) = %q, want %q", got, "0.3 mm/h")
		}
		if got := strings.TrimSpace(stripANSI(aatMetric.formatRain(iface.Cond{PrecipM: floatPtr(0.00025)}))); got != "0.3 mm/h" {
			t.Errorf("aat rain(0.00025) = %q, want %q", got, "0.3 mm/h")
		}
		if got := mdMetric.formatRain(iface.Cond{PrecipM: floatPtr(-0.00001)}); got != "0.0 mm/h" {
			t.Errorf("md rain(-0.00001) = %q, want %q", got, "0.0 mm/h")
		}
		if got := strings.TrimSpace(stripANSI(aatMetric.formatRain(iface.Cond{PrecipM: floatPtr(-0.00001)}))); got != "0.0 mm/h" {
			t.Errorf("aat rain(-0.00001) = %q, want %q", got, "0.0 mm/h")
		}
	})
}
