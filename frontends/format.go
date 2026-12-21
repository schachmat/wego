package frontends

import (
	"fmt"
	"math"

	"github.com/schachmat/wego/iface"
)

type colorThreshold struct {
	max   float32
	color int
}

var tempColorTable = []colorThreshold{
	{-15, 21}, {-12, 27}, {-9, 33}, {-6, 39}, {-3, 45},
	{0, 51}, {2, 50}, {4, 49}, {6, 48}, {8, 47},
	{10, 46}, {13, 82}, {16, 118}, {19, 154}, {22, 190},
	{25, 226}, {28, 220}, {31, 214}, {34, 208}, {37, 202},
}

// On dark terminals the deep-blue palette entries (21, 27) have very low
// contrast against the background. Shift cold-temperature entries brighter.
var brightColdColors = []int{33, 39, 45, 51, 51}

var windColorTable = []colorThreshold{
	{0, 46}, {4, 82}, {7, 118}, {10, 154}, {13, 190},
	{16, 226}, {20, 220}, {24, 214}, {28, 208}, {32, 202},
}

var windArrows = []string{"↓", "↙", "←", "↖", "↑", "↗", "→", "↘"}

func tempColor(tempC float32, dark bool) int {
	for i, c := range tempColorTable {
		if tempC < c.max {
			if dark && i < len(brightColdColors) {
				return brightColdColors[i]
			}
			return c.color
		}
	}
	return 196
}

func colorTempVal(tempForColor, val float32, dark bool) string {
	return fmt.Sprintf("\033[38;5;%03dm%d\033[0m", tempColor(tempForColor, dark), roundInt(val))
}

func windColor(spdKmph float32) int {
	for _, c := range windColorTable {
		if spdKmph < c.max {
			return c.color
		}
	}
	return 196
}

func windArrow(deg *int, bold bool) string {
	if deg == nil {
		return "?"
	}
	d := ((*deg % 360) + 360) % 360
	arrow := windArrows[((d+22)%360)/45]
	if bold {
		return "\033[1m" + arrow + "\033[0m"
	}
	return arrow
}

// fahrenheit converts a temperature in degrees Celsius for --dual-temp the
// same way iface.Units.Temp does, so that both show the same value.
func fahrenheit(tempC float32) float32 {
	f, _ := iface.UnitsImperial.Temp(tempC)
	return f
}

func fmtTempColored(cond iface.Cond, u iface.Units, width int, dualSep string) string {
	dark := darkBackground()
	if dualTemp {
		if cond.TempC == nil {
			return padWidth("? °C"+dualSep+"°F", width)
		}
		t := *cond.TempC
		f := fahrenheit(t)
		return padWidth(fmt.Sprintf("%s°C%s%s°F", colorTempVal(t, t, dark), dualSep, colorTempVal(t, f, dark)), width)
	}

	_, unit := u.Temp(0.0)
	if cond.TempC == nil {
		return padWidth(fmt.Sprintf("? %s", unit), width)
	}

	t := *cond.TempC
	tv, _ := u.Temp(t)
	if cond.FeelsLikeC != nil {
		fl := *cond.FeelsLikeC
		flv, _ := u.Temp(fl)
		return padWidth(fmt.Sprintf("%s (%s) %s", colorTempVal(t, tv, dark), colorTempVal(fl, flv, dark), unit), width)
	}
	return padWidth(fmt.Sprintf("%s %s", colorTempVal(t, tv, dark), unit), width)
}

func fmtTempPlain(cond iface.Cond, u iface.Units) string {
	if dualTemp {
		if cond.TempC == nil {
			return "? °C / °F"
		}
		t := *cond.TempC
		if cond.FeelsLikeC != nil {
			fl := *cond.FeelsLikeC
			return fmt.Sprintf("%d (%d) °C / %d (%d) °F", roundInt(t), roundInt(fl), roundInt(fahrenheit(t)), roundInt(fahrenheit(fl)))
		}
		return fmt.Sprintf("%d °C / %d °F", roundInt(t), roundInt(fahrenheit(t)))
	}

	_, unit := u.Temp(0.0)
	if cond.TempC == nil {
		return fmt.Sprintf("? %s", unit)
	}

	t := *cond.TempC
	tv, _ := u.Temp(t)
	if cond.FeelsLikeC != nil {
		flv, _ := u.Temp(*cond.FeelsLikeC)
		return fmt.Sprintf("%d (%d) %s", roundInt(tv), roundInt(flv), unit)
	}
	return fmt.Sprintf("%d %s", roundInt(tv), unit)
}

func fmtWind(cond iface.Cond, u iface.Units, colored bool) string {
	dir := windArrow(cond.WinddirDegree, colored)
	if cond.WindspeedKmph == nil {
		return dir
	}
	fmtSpd := func(spdKmph float32) string {
		s, _ := u.Speed(spdKmph)
		if colored {
			return fmt.Sprintf("\033[38;5;%03dm%d\033[0m", windColor(spdKmph), roundInt(s))
		}
		return fmt.Sprintf("%d", roundInt(s))
	}

	_, unit := u.Speed(0.0)
	s := *cond.WindspeedKmph
	if cond.WindGustKmph != nil {
		if g := *cond.WindGustKmph; g > s {
			return fmt.Sprintf("%s %s – %s %s", dir, fmtSpd(s), fmtSpd(g), unit)
		}
	}
	return fmt.Sprintf("%s %s %s", dir, fmtSpd(s), unit)
}

func fmtVisibility(cond iface.Cond, u iface.Units) string {
	if cond.VisibleDistM == nil {
		return ""
	}
	v, unit := u.Distance(*cond.VisibleDistM)
	return fmt.Sprintf("%d %s", roundInt(v), unit)
}

func fmtRain(cond iface.Cond, u iface.Units, sep string) string {
	if cond.PrecipM != nil {
		v, unit := u.Distance(*cond.PrecipM)
		unit += "/h" // it's the same in all unit systems
		if cond.ChanceOfRainPercent != nil {
			return fmt.Sprintf("%.1f %s%s%d%%", roundTenths(v), unit, sep, *cond.ChanceOfRainPercent)
		}
		return fmt.Sprintf("%.1f %s", roundTenths(v), unit)
	}
	if cond.ChanceOfRainPercent != nil {
		return fmt.Sprintf("%d%%", *cond.ChanceOfRainPercent)
	}
	return ""
}

func fmtGeo(coords *iface.LatLon, show bool) string {
	if !show || coords == nil {
		return ""
	}
	lat, lon := "N", "E"
	if coords.Latitude < 0 {
		lat = "S"
	}
	if coords.Longitude < 0 {
		lon = "W"
	}
	return fmt.Sprintf(" (%.1f°%s %.1f°%s)", math.Abs(float64(coords.Latitude)), lat, math.Abs(float64(coords.Longitude)), lon)
}
