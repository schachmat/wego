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
		system   UnitSystem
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
		{"si negative", UnitsSi, -10, 263.16, "K"},
		{"si zero", UnitsSi, 0, 273.16, "K"},
		{"si room", UnitsSi, 20, 293.16, "K"},
		{"si boiling", UnitsSi, 100, 373.16, "K"},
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
		system   UnitSystem
		spdKmph  float32
		wantVal  float32
		wantUnit string
	}{
		{"metric zero", UnitsMetric, 0, 0, "km/h"},
		{"metric 36", UnitsMetric, 36, 36, "km/h"},
		{"metric 16.09", UnitsMetric, 16.09, 16.09, "km/h"},
		{"imperial zero", UnitsImperial, 0, 0, "mph"},
		{"imperial 36", UnitsImperial, 36, 36 / 1.609, "mph"},
		{"imperial 16.09", UnitsImperial, 16.09, 10, "mph"},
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
		system   UnitSystem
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
