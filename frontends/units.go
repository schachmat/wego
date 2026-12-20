package frontends

import (
	"flag"
	"math"
)

var dualTemp bool

func init() {
	flag.BoolVar(&dualTemp, "dual-temp", false, "Display temperatures in both °C and °F")
}

// roundInt rounds v to the nearest integer (half away from zero) and
// guarantees 0 instead of -0.
func roundInt(v float32) int {
	r := int(math.Round(float64(v)))
	if r == 0 {
		return 0
	}
	return r
}

// roundTenths rounds v to one decimal place (half away from zero) and
// normalizes -0.0 to 0.0 so formatted output never shows "-0.0".
func roundTenths(v float32) float64 {
	r := math.Round(float64(v)*10) / 10
	if r == 0 {
		return 0
	}
	return r
}
