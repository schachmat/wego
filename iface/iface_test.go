package iface

import (
	"math"
	"testing"
)

const floatTol = 1e-3

func assertApprox(t *testing.T, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > floatTol {
		t.Errorf("got %v, want %v (tolerance %v)", got, want, floatTol)
	}
}

func TestUnitSystemTemp(t *testing.T) {
	tests := []struct {
		name     string
		system   Units
		tempC    float32
		wantVal  float32
		wantUnit string
	}{
		{"metric negative", UnitsMetric, -10, -10, "°C"},
		{"metric zero", UnitsMetric, 0, 0, "°C"},
		{"metric room", UnitsMetric, 20, 20, "°C"},
		{"metric boiling", UnitsMetric, 100, 100, "°C"},
		{"metric-ms negative", UnitsMetricMs, -10, -10, "°C"},
		{"metric-ms zero", UnitsMetricMs, 0, 0, "°C"},
		{"metric-ms room", UnitsMetricMs, 20, 20, "°C"},
		{"metric-ms boiling", UnitsMetricMs, 100, 100, "°C"},
		{"imperial negative", UnitsImperial, -10, 14, "°F"},
		{"imperial zero", UnitsImperial, 0, 32, "°F"},
		{"imperial room", UnitsImperial, 20, 68, "°F"},
		{"imperial boiling", UnitsImperial, 100, 212, "°F"},
		{"si negative", UnitsSi, -10, 263.15, "K"},
		{"si zero", UnitsSi, 0, 273.15, "K"},
		{"si room", UnitsSi, 20, 293.15, "K"},
		{"si boiling", UnitsSi, 100, 373.15, "K"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotVal, gotUnit := tc.system.Temp(tc.tempC)
			if gotUnit != tc.wantUnit {
				t.Errorf("unit: got %q, want %q", gotUnit, tc.wantUnit)
			}
			assertApprox(t, gotVal, tc.wantVal)
		})
	}
}

func TestUnitSystemSpeed(t *testing.T) {
	tests := []struct {
		name     string
		system   Units
		spdKmph  float32
		wantVal  float32
		wantUnit string
	}{
		{"metric zero", UnitsMetric, 0, 0, "km/h"},
		{"metric 36", UnitsMetric, 36, 36, "km/h"},
		{"metric 16.09", UnitsMetric, 16.09, 16.09, "km/h"},
		{"imperial zero", UnitsImperial, 0, 0, "mph"},
		{"imperial 36", UnitsImperial, 36, 36 / 1.609344, "mph"},
		{"imperial 16.09", UnitsImperial, 16.09, 16.09 / 1.609344, "mph"},
		{"imperial 16.09344 exact 10mph", UnitsImperial, 16.09344, 10, "mph"},
		{"si zero", UnitsSi, 0, 0, "m/s"},
		{"si 36", UnitsSi, 36, 10, "m/s"},
		{"si 16.09", UnitsSi, 16.09, 16.09 / 3.6, "m/s"},
		{"metric-ms zero", UnitsMetricMs, 0, 0, "m/s"},
		{"metric-ms 36", UnitsMetricMs, 36, 10, "m/s"},
		{"metric-ms 16.09", UnitsMetricMs, 16.09, 16.09 / 3.6, "m/s"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotVal, gotUnit := tc.system.Speed(tc.spdKmph)
			if gotUnit != tc.wantUnit {
				t.Errorf("unit: got %q, want %q", gotUnit, tc.wantUnit)
			}
			assertApprox(t, gotVal, tc.wantVal)
		})
	}
}

func TestUnitSystemDistance(t *testing.T) {
	tests := []struct {
		name     string
		system   Units
		distM    float32
		wantVal  float32
		wantUnit string
	}{
		// Metric
		{"metric zero", UnitsMetric, 0, 0, "mm"},
		{"metric sub-meter", UnitsMetric, 0.5, 500, "mm"},
		{"metric 1m boundary", UnitsMetric, 1, 1, "m"},
		{"metric 999m", UnitsMetric, 999, 999, "m"},
		{"metric 1000m boundary", UnitsMetric, 1000, 1, "km"},
		{"metric 1609.344m", UnitsMetric, 1609.344, 1.609344, "km"},

		// SI
		{"si zero", UnitsSi, 0, 0, "mm"},
		{"si sub-meter", UnitsSi, 0.5, 500, "mm"},
		{"si 1m boundary", UnitsSi, 1, 1, "m"},
		{"si 999m", UnitsSi, 999, 999, "m"},
		{"si 1000m boundary", UnitsSi, 1000, 1, "km"},

		// Metric-ms
		{"metric-ms zero", UnitsMetricMs, 0, 0, "mm"},
		{"metric-ms sub-meter", UnitsMetricMs, 0.5, 500, "mm"},
		{"metric-ms 1m boundary", UnitsMetricMs, 1, 1, "m"},
		{"metric-ms 999m", UnitsMetricMs, 999, 999, "m"},
		{"metric-ms 1000m boundary", UnitsMetricMs, 1000, 1, "km"},

		// Imperial
		{"imperial zero", UnitsImperial, 0, 0, "in"},
		{"imperial 1in", UnitsImperial, 0.0254, 1, "in"},
		{"imperial 0.5m", UnitsImperial, 0.5, 0.5 / 0.0254, "in"},
		{"imperial 1yd boundary", UnitsImperial, 0.9144, 1, "yd"},
		{"imperial 999m", UnitsImperial, 999, 999 / 0.9144, "yd"},
		{"imperial 1000m", UnitsImperial, 1000, 1000 / 0.9144, "yd"},
		{"imperial 1mi boundary", UnitsImperial, 1609.344, 1, "mi"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotVal, gotUnit := tc.system.Distance(tc.distM)
			if gotUnit != tc.wantUnit {
				t.Errorf("unit: got %q, want %q", gotUnit, tc.wantUnit)
			}
			assertApprox(t, gotVal, tc.wantVal)
		})
	}
}

func TestBeaufortUnitSystems(t *testing.T) {
	bftCases := []struct {
		kmph float32
		want float32
	}{
		{0, 0},
		{0.9, 0},
		{1, 1},
		{5.9, 1},
		{6, 2},
		{12, 3},
		{20, 4},
		{29, 5},
		{39, 6},
		{50, 7},
		{62, 8},
		{75, 9},
		{89, 10},
		{103, 11},
		{118, 12},
		{150, 12},
	}

	for _, tc := range bftCases {
		if v, u := UnitsMetricBft.Speed(tc.kmph); v != tc.want || u != "Bft" {
			t.Errorf("UnitsMetricBft.Speed(%v) = (%v, %q), want (%v, %q)", tc.kmph, v, u, tc.want, "Bft")
		}
		if v, u := UnitsImperialBft.Speed(tc.kmph); v != tc.want || u != "Bft" {
			t.Errorf("UnitsImperialBft.Speed(%v) = (%v, %q), want (%v, %q)", tc.kmph, v, u, tc.want, "Bft")
		}
	}

	if v, u := UnitsMetricBft.Temp(20); v != 20 || u != "°C" {
		t.Errorf("UnitsMetricBft.Temp(20) = (%v, %q)", v, u)
	}
	if v, u := UnitsImperialBft.Temp(20); v != 68 || u != "°F" {
		t.Errorf("UnitsImperialBft.Temp(20) = (%v, %q)", v, u)
	}
	if v, u := UnitsMetricBft.Distance(1000); v != 1 || u != "km" {
		t.Errorf("UnitsMetricBft.Distance(1000) = (%v, %q)", v, u)
	}
	if v, u := UnitsImperialBft.Distance(1609.344); u != "mi" {
		t.Errorf("UnitsImperialBft.Distance(1609.344) = (%v, %q)", v, u)
	}
}

func TestBeaufortAndZeroAndMixedUnits(t *testing.T) {
	for _, tc := range []struct {
		kmph float32
		want int
	}{
		{-5, 0},
		{0, 0},
		{0.9, 0},
		{1, 1},
		{5.9, 1},
		{6, 2},
		{12, 3},
		{20, 4},
		{29, 5},
		{39, 6},
		{50, 7},
		{62, 8},
		{75, 9},
		{89, 10},
		{103, 11},
		{118, 12},
		{150, 12},
	} {
		if got := Beaufort(tc.kmph); got != tc.want {
			t.Errorf("Beaufort(%v) = %d, want %d", tc.kmph, got, tc.want)
		}
	}

	var zero Units
	if zero != UnitsMetric {
		t.Fatalf("zero Units = %+v, want UnitsMetric %+v", zero, UnitsMetric)
	}
	if v, u := zero.Temp(20); v != 20 || u != "°C" {
		t.Errorf("zero.Temp(20) = (%v, %q)", v, u)
	}
	if v, u := zero.Speed(10); v != 10 || u != "km/h" {
		t.Errorf("zero.Speed(10) = (%v, %q)", v, u)
	}
	if v, u := zero.Distance(1000); v != 1 || u != "km" {
		t.Errorf("zero.Distance(1000) = (%v, %q)", v, u)
	}

	// Mixed per-dimension combinations
	mixed1 := Units{TempUnit: TempFahrenheit, SpeedUnit: SpeedMs, DistUnit: DistMetric}
	if v, u := mixed1.Temp(0); v != 32 || u != "°F" {
		t.Errorf("mixed1.Temp(0) = (%v, %q)", v, u)
	}
	if v, u := mixed1.Speed(36); u != "m/s" || math.Abs(float64(v-10)) > floatTol {
		t.Errorf("mixed1.Speed(36) = (%v, %q)", v, u)
	}
	if v, u := mixed1.Distance(500); v != 500 || u != "m" {
		t.Errorf("mixed1.Distance(500) = (%v, %q)", v, u)
	}

	mixed2 := Units{TempUnit: TempCelsius, SpeedUnit: SpeedBeaufort, DistUnit: DistImperial}
	if v, u := mixed2.Temp(20); v != 20 || u != "°C" {
		t.Errorf("mixed2.Temp(20) = (%v, %q)", v, u)
	}
	if v, u := mixed2.Speed(25); v != 4 || u != "Bft" {
		t.Errorf("mixed2.Speed(25) = (%v, %q)", v, u)
	}
	if v, u := mixed2.Distance(1609.344); u != "mi" || math.Abs(float64(v-1)) > floatTol {
		t.Errorf("mixed2.Distance(1609.344) = (%v, %q)", v, u)
	}

	mixed3 := Units{TempUnit: TempKelvin, SpeedUnit: SpeedMph, DistUnit: DistImperial}
	if v, u := mixed3.Temp(0); u != "K" || math.Abs(float64(v-273.15)) > floatTol {
		t.Errorf("mixed3.Temp(0) = (%v, %q)", v, u)
	}
	if v, u := mixed3.Speed(16.09344); u != "mph" || math.Abs(float64(v-10)) > floatTol {
		t.Errorf("mixed3.Speed(16.09344) = (%v, %q)", v, u)
	}
	if v, u := mixed3.Distance(0.0254); u != "in" || math.Abs(float64(v-1)) > floatTol {
		t.Errorf("mixed3.Distance(0.0254) = (%v, %q)", v, u)
	}

	// Out-of-range enum values safely default to metric instead of exiting.
	invalid := Units{TempUnit: TempUnit(99), SpeedUnit: SpeedUnit(99), DistUnit: DistUnit(99)}
	if _, u := invalid.Temp(10); u != "°C" {
		t.Errorf("invalid.Temp unit = %q, want °C", u)
	}
	if _, u := invalid.Speed(10); u != "km/h" {
		t.Errorf("invalid.Speed unit = %q, want km/h", u)
	}
	if _, u := invalid.Distance(10); u != "m" {
		t.Errorf("invalid.Distance unit = %q, want m", u)
	}
}

func TestParseAndResolveUnits(t *testing.T) {
	t.Run("ParseUnits", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			want Units
		}{
			{"metric", UnitsMetric},
			{" METRIC ", UnitsMetric},
			{"imperial", UnitsImperial},
			{"si", UnitsSi},
			{"SI", UnitsSi},
			{"metric-ms", UnitsMetricMs},
			{"metric-bft", UnitsMetricBft},
			{"imperial-bft", UnitsImperialBft},
		} {
			got, err := ParseUnits(tc.in)
			if err != nil || got != tc.want {
				t.Errorf("ParseUnits(%q) = (%+v, %v), want (%+v, nil)", tc.in, got, err, tc.want)
			}
		}
		for _, bad := range []string{"", "unknown", "metric-mph"} {
			if _, err := ParseUnits(bad); err == nil {
				t.Errorf("ParseUnits(%q): expected error, got nil", bad)
			}
		}
	})

	t.Run("ParseTempUnit", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			want TempUnit
		}{
			{"c", TempCelsius},
			{" Celsius ", TempCelsius},
			{"f", TempFahrenheit},
			{"FAHRENHEIT", TempFahrenheit},
			{"k", TempKelvin},
			{"kelvin", TempKelvin},
		} {
			got, err := ParseTempUnit(tc.in)
			if err != nil || got != tc.want {
				t.Errorf("ParseTempUnit(%q) = (%v, %v), want (%v, nil)", tc.in, got, err, tc.want)
			}
		}
		if _, err := ParseTempUnit("r"); err == nil {
			t.Error("ParseTempUnit(r): expected error")
		}
	})

	t.Run("ParseSpeedUnit", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			want SpeedUnit
		}{
			{"kmh", SpeedKmph},
			{"km/h", SpeedKmph},
			{"kmph", SpeedKmph},
			{" MPH ", SpeedMph},
			{"ms", SpeedMs},
			{"m/s", SpeedMs},
			{"bft", SpeedBeaufort},
			{"Beaufort", SpeedBeaufort},
		} {
			got, err := ParseSpeedUnit(tc.in)
			if err != nil || got != tc.want {
				t.Errorf("ParseSpeedUnit(%q) = (%v, %v), want (%v, nil)", tc.in, got, err, tc.want)
			}
		}
		if _, err := ParseSpeedUnit("knots"); err == nil {
			t.Error("ParseSpeedUnit(knots): expected error")
		}
	})

	t.Run("ParseDistUnit", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			want DistUnit
		}{
			{"metric", DistMetric},
			{"km", DistMetric},
			{" m ", DistMetric},
			{"imperial", DistImperial},
			{"MI", DistImperial},
		} {
			got, err := ParseDistUnit(tc.in)
			if err != nil || got != tc.want {
				t.Errorf("ParseDistUnit(%q) = (%v, %v), want (%v, nil)", tc.in, got, err, tc.want)
			}
		}
		if _, err := ParseDistUnit("parsecs"); err == nil {
			t.Error("ParseDistUnit(parsecs): expected error")
		}
	})

	t.Run("ResolveUnits", func(t *testing.T) {
		got, err := ResolveUnits("metric", "", "  ", "")
		if err != nil || got != UnitsMetric {
			t.Fatalf("ResolveUnits with empty overrides = (%+v, %v), want UnitsMetric", got, err)
		}
		got, err = ResolveUnits("imperial", "c", "bft", "metric")
		want := Units{TempUnit: TempCelsius, SpeedUnit: SpeedBeaufort, DistUnit: DistMetric}
		if err != nil || got != want {
			t.Fatalf("ResolveUnits override = (%+v, %v), want %+v", got, err, want)
		}
		for _, tc := range []struct{ p, tu, wu, du string }{
			{"bad", "", "", ""},
			{"metric", "bad", "", ""},
			{"metric", "", "bad", ""},
			{"metric", "", "", "bad"},
		} {
			if _, err := ResolveUnits(tc.p, tc.tu, tc.wu, tc.du); err == nil {
				t.Errorf("ResolveUnits(%q, %q, %q, %q): expected error", tc.p, tc.tu, tc.wu, tc.du)
			}
		}
	})
}

func TestAllWeatherCodes(t *testing.T) {
	codes := AllWeatherCodes()
	if len(codes) != 19 {
		t.Fatalf("AllWeatherCodes() len = %d, want 19", len(codes))
	}
	seen := make(map[WeatherCode]bool, len(codes))
	for _, c := range codes {
		if seen[c] {
			t.Errorf("duplicate WeatherCode %d", c)
		}
		seen[c] = true
	}
	if !seen[CodeUnknown] || !seen[CodeVeryCloudy] {
		t.Errorf("expected CodeUnknown and CodeVeryCloudy in AllWeatherCodes()")
	}
}
