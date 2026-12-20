package frontends

import "flag"

var dualTemp bool

func init() {
	flag.BoolVar(&dualTemp, "dual-temp", false, "Display temperatures in both °C and °F")
}
