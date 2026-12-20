package iface

import (
	"context"
	"io"
	"log"
	"time"
)

type WeatherCode int

const (
	CodeUnknown WeatherCode = iota
	CodeCloudy
	CodeFog
	CodeHeavyRain
	CodeHeavyShowers
	CodeHeavySnow
	CodeHeavySnowShowers
	CodeLightRain
	CodeLightShowers
	CodeLightSleet
	CodeLightSleetShowers
	CodeLightSnow
	CodeLightSnowShowers
	CodePartlyCloudy
	CodeSunny
	CodeThunderyHeavyRain
	CodeThunderyShowers
	CodeThunderySnowShowers
	CodeVeryCloudy
)

// AllWeatherCodes returns every defined WeatherCode constant in declaration order.
func AllWeatherCodes() []WeatherCode {
	return []WeatherCode{
		CodeUnknown,
		CodeCloudy,
		CodeFog,
		CodeHeavyRain,
		CodeHeavyShowers,
		CodeHeavySnow,
		CodeHeavySnowShowers,
		CodeLightRain,
		CodeLightShowers,
		CodeLightSleet,
		CodeLightSleetShowers,
		CodeLightSnow,
		CodeLightSnowShowers,
		CodePartlyCloudy,
		CodeSunny,
		CodeThunderyHeavyRain,
		CodeThunderyShowers,
		CodeThunderySnowShowers,
		CodeVeryCloudy,
	}
}

type Cond struct {
	// Time is the time, where this weather condition applies.
	Time time.Time

	// Code is the general weather condition and must be one the WeatherCode
	// constants.
	Code WeatherCode

	// Desc is a short string describing the condition. It should be just one
	// sentence.
	Desc string

	// TempC is the temperature in degrees celsius.
	TempC *float32

	// FeelsLikeC is the felt temperature (with windchill effect e.g.) in
	// degrees celsius.
	FeelsLikeC *float32

	// ChanceOfRainPercent is the probability of rain or snow. It must be in the
	// range [0, 100].
	ChanceOfRainPercent *int

	// PrecipM is the precipitation amount in meters(!) per hour. Must be >= 0.
	PrecipM *float32

	// VisibleDistM is the visibility range in meters(!). It must be >= 0.
	VisibleDistM *float32

	// WindspeedKmph is the average wind speed in kilometers per hour. The value
	// must be >= 0.
	WindspeedKmph *float32

	// WindGustKmph is the maximum temporary wind speed in kilometers per
	// hour. It should be > WindspeedKmph.
	WindGustKmph *float32

	// WinddirDegree is the direction the wind is blowing from on a clock
	// oriented circle with 360 degrees. 0 means the wind is blowing from north,
	// 90 means the wind is blowing from east, 180 means the wind is blowing
	// from south and 270 means the wind is blowing from west. The value must be
	// in the range [0, 359].
	WinddirDegree *int

	// Humidity is the *relative* humidity and must be in [0, 100].
	Humidity *int
}

type Astro struct {
	Moonrise time.Time
	Moonset  time.Time
	Sunrise  time.Time
	Sunset   time.Time
}

type Day struct {
	// Date is the date of this Day.
	Date time.Time

	// Slots is a slice of conditions for different times of day. They should be
	// ordered by the contained Time field.
	Slots []Cond

	// Astronomy contains planetary data.
	Astronomy Astro
}

type LatLon struct {
	Latitude  float32
	Longitude float32
}

type Alert struct {
	Title       string
	Severity    string
	Description string
	Expires     time.Time
	URI         string
}

type Data struct {
	Current  Cond
	Forecast []Day
	Location string
	GeoLoc   *LatLon
	Alerts   []Alert `json:"Alerts,omitempty"`
}

type UnitSystem int

const (
	UnitsMetric UnitSystem = iota
	UnitsImperial
	UnitsSi
	UnitsMetricMs
	UnitsMetricBft
	UnitsImperialBft
)

// beaufortScale converts wind speed in km/h to the Beaufort number (0-12)
// using standard WMO thresholds.
func beaufortScale(spdKmph float32) float32 {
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

func (u UnitSystem) Temp(tempC float32) (res float32, unit string) {
	switch u {
	case UnitsMetric, UnitsMetricMs, UnitsMetricBft:
		return tempC, "°C"
	case UnitsImperial, UnitsImperialBft:
		return tempC*1.8 + 32, "°F"
	case UnitsSi:
		return tempC + 273.15, "K"
	}
	log.Fatalln("Unknown unit system:", u)
	return
}

func (u UnitSystem) Speed(spdKmph float32) (res float32, unit string) {
	switch u {
	case UnitsMetric:
		return spdKmph, "km/h"
	case UnitsImperial:
		return spdKmph / 1.609344, "mph"
	case UnitsSi, UnitsMetricMs:
		return spdKmph / 3.6, "m/s"
	case UnitsMetricBft, UnitsImperialBft:
		return beaufortScale(spdKmph), "Bft"
	}
	log.Fatalln("Unknown unit system:", u)
	return
}

func (u UnitSystem) Distance(distM float32) (res float32, unit string) {
	switch u {
	case UnitsMetric, UnitsSi, UnitsMetricMs, UnitsMetricBft:
		if distM < 1 {
			return distM * 1000, "mm"
		} else if distM < 1000 {
			return distM, "m"
		} else {
			return distM / 1000, "km"
		}
	case UnitsImperial, UnitsImperialBft:
		res, unit = distM/0.0254, "in"
		if res < 3*12 { // 1yd = 3ft, 1ft = 12in
			return
		} else if res < 8*10*22*36 { //1mi = 8fur, 1fur = 10ch, 1ch = 22yd
			return res / 36, "yd"
		} else {
			return res / 8 / 10 / 22 / 36, "mi"
		}
	}
	log.Fatalln("Unknown unit system:", u)
	return
}

type Backend interface {
	Setup()
	Fetch(ctx context.Context, location string, numdays int) (Data, error)
}

type Frontend interface {
	Setup()
	Render(w io.Writer, weather Data, unitSystem UnitSystem) error
}

var (
	AllBackends  = make(map[string]Backend)
	AllFrontends = make(map[string]Frontend)
)
