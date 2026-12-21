package iface

import (
	"fmt"
	"strings"
)

// TempUnit selects the display unit for temperatures.
type TempUnit int

const (
	TempCelsius TempUnit = iota
	TempFahrenheit
	TempKelvin
)

// SpeedUnit selects the display unit for wind speeds.
type SpeedUnit int

const (
	SpeedKmph SpeedUnit = iota
	SpeedMph
	SpeedMs
	SpeedBeaufort
)

// DistUnit selects the display unit system for distances and precipitation.
type DistUnit int

const (
	DistMetric DistUnit = iota
	DistImperial
)

// Units holds the display unit selection for each physical dimension.
// The zero value corresponds to UnitsMetric.
type Units struct {
	TempUnit  TempUnit
	SpeedUnit SpeedUnit
	DistUnit  DistUnit
}

// Preset unit combinations matching the --units flag.
var (
	UnitsMetric      = Units{TempUnit: TempCelsius, SpeedUnit: SpeedKmph, DistUnit: DistMetric}
	UnitsImperial    = Units{TempUnit: TempFahrenheit, SpeedUnit: SpeedMph, DistUnit: DistImperial}
	UnitsSi          = Units{TempUnit: TempKelvin, SpeedUnit: SpeedMs, DistUnit: DistMetric}
	UnitsMetricMs    = Units{TempUnit: TempCelsius, SpeedUnit: SpeedMs, DistUnit: DistMetric}
	UnitsMetricBft   = Units{TempUnit: TempCelsius, SpeedUnit: SpeedBeaufort, DistUnit: DistMetric}
	UnitsImperialBft = Units{TempUnit: TempFahrenheit, SpeedUnit: SpeedBeaufort, DistUnit: DistImperial}
)

// Beaufort converts wind speed in km/h to the Beaufort number (0-12)
// using standard WMO thresholds.
func Beaufort(spdKmph float32) int {
	switch {
	case spdKmph < 1:
		return 0
	case spdKmph < 6:
		return 1
	case spdKmph < 12:
		return 2
	case spdKmph < 20:
		return 3
	case spdKmph < 29:
		return 4
	case spdKmph < 39:
		return 5
	case spdKmph < 50:
		return 6
	case spdKmph < 62:
		return 7
	case spdKmph < 75:
		return 8
	case spdKmph < 89:
		return 9
	case spdKmph < 103:
		return 10
	case spdKmph < 118:
		return 11
	default:
		return 12
	}
}

// Temp converts a temperature in degrees Celsius to u.TempUnit.
func (u Units) Temp(tempC float32) (res float32, unit string) {
	switch u.TempUnit {
	case TempFahrenheit:
		// The conversion keeps the compiler from fusing the multiplication
		// and the addition into one instruction on CPUs that have it (e.g.
		// arm64). The fused result for -22.5 °C is a bit above -8.5 °F and
		// would be shown as -8 °F instead of -9 °F.
		return float32(tempC*1.8) + 32, "°F"
	case TempKelvin:
		return tempC + 273.15, "K"
	default:
		return tempC, "°C"
	}
}

// Speed converts a wind speed in km/h to u.SpeedUnit.
func (u Units) Speed(spdKmph float32) (res float32, unit string) {
	switch u.SpeedUnit {
	case SpeedMph:
		return spdKmph / 1.609344, "mph"
	case SpeedMs:
		return spdKmph / 3.6, "m/s"
	case SpeedBeaufort:
		return float32(Beaufort(spdKmph)), "Bft"
	default:
		return spdKmph, "km/h"
	}
}

// Distance converts a distance in meters to u.DistUnit, auto-scaling to an
// appropriate unit (mm/m/km for metric, in/yd/mi for imperial).
func (u Units) Distance(distM float32) (res float32, unit string) {
	switch u.DistUnit {
	case DistImperial:
		res, unit = distM/0.0254, "in"
		if res < 3*12 { // 1yd = 3ft, 1ft = 12in
			return
		} else if res < 8*10*22*36 { // 1mi = 8fur, 1fur = 10ch, 1ch = 22yd
			return res / 36, "yd"
		} else {
			return res / 8 / 10 / 22 / 36, "mi"
		}
	default:
		if distM < 1 {
			return distM * 1000, "mm"
		} else if distM < 1000 {
			return distM, "m"
		} else {
			return distM / 1000, "km"
		}
	}
}

// ParseUnits parses a --units preset name into Units.
func ParseUnits(name string) (Units, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "metric":
		return UnitsMetric, nil
	case "imperial":
		return UnitsImperial, nil
	case "si":
		return UnitsSi, nil
	case "metric-ms":
		return UnitsMetricMs, nil
	case "metric-bft":
		return UnitsMetricBft, nil
	case "imperial-bft":
		return UnitsImperialBft, nil
	default:
		return Units{}, fmt.Errorf("unknown unit system %q (valid: metric, imperial, si, metric-ms, metric-bft, imperial-bft)", name)
	}
}

// ParseTempUnit parses a temperature unit name (c, f, k and full names).
func ParseTempUnit(name string) (TempUnit, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "c", "celsius":
		return TempCelsius, nil
	case "f", "fahrenheit":
		return TempFahrenheit, nil
	case "k", "kelvin":
		return TempKelvin, nil
	default:
		return TempCelsius, fmt.Errorf("unknown temperature unit %q (valid: c, f, k)", name)
	}
}

// ParseSpeedUnit parses a wind speed unit name (kmh, mph, ms, bft and aliases).
func ParseSpeedUnit(name string) (SpeedUnit, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "kmh", "km/h", "kmph":
		return SpeedKmph, nil
	case "mph":
		return SpeedMph, nil
	case "ms", "m/s":
		return SpeedMs, nil
	case "bft", "beaufort":
		return SpeedBeaufort, nil
	default:
		return SpeedKmph, fmt.Errorf("unknown wind unit %q (valid: kmh, mph, ms, bft)", name)
	}
}

// ParseDistUnit parses a distance/precipitation unit name (metric, imperial).
func ParseDistUnit(name string) (DistUnit, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "metric", "km", "m":
		return DistMetric, nil
	case "imperial", "mi":
		return DistImperial, nil
	default:
		return DistMetric, fmt.Errorf("unknown distance unit %q (valid: metric, imperial)", name)
	}
}

// ResolveUnits parses the preset name and applies any non-empty per-dimension
// overrides.
func ResolveUnits(preset, tempUnit, windUnit, distUnit string) (Units, error) {
	u, err := ParseUnits(preset)
	if err != nil {
		return Units{}, err
	}
	if strings.TrimSpace(tempUnit) != "" {
		t, err := ParseTempUnit(tempUnit)
		if err != nil {
			return Units{}, err
		}
		u.TempUnit = t
	}
	if strings.TrimSpace(windUnit) != "" {
		s, err := ParseSpeedUnit(windUnit)
		if err != nil {
			return Units{}, err
		}
		u.SpeedUnit = s
	}
	if strings.TrimSpace(distUnit) != "" {
		d, err := ParseDistUnit(distUnit)
		if err != nil {
			return Units{}, err
		}
		u.DistUnit = d
	}
	return u, nil
}
