package backends

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

const yrnoDefaultURI = "https://api.met.no/weatherapi/locationforecast/2.0/compact?%s"

type yrnoConfig struct {
	userAgent string
	debug     bool
	baseURL   string
}

type yrnoResponse struct {
	Properties struct {
		Timeseries []yrnoEntry `json:"timeseries"`
	} `json:"properties"`
}

type yrnoPeriod struct {
	Summary struct {
		SymbolCode string `json:"symbol_code"`
	} `json:"summary"`
	Details struct {
		Precipitation *float32 `json:"precipitation_amount"`
	} `json:"details"`
}

type yrnoEntry struct {
	Dt   string `json:"time"`
	Data struct {
		Instant struct {
			Details struct {
				AirPressure       *float32 `json:"air_pressure_at_sea_level"`
				TempC             *float32 `json:"air_temperature"`
				RelativeHumidity  *float32 `json:"relative_humidity"`
				WindSpeed         *float32 `json:"wind_speed"`
				WindFromDirection *float32 `json:"wind_from_direction"`
			} `json:"details"`
		} `json:"instant"`
		NextOneHour    *yrnoPeriod `json:"next_1_hours"`
		NextSixHours   *yrnoPeriod `json:"next_6_hours"`
		NextTwelveHour *yrnoPeriod `json:"next_12_hours"`
	} `json:"data"`
}

var (
	// descriptions from https://github.com/metno/weathericons/blob/main/weather/legend.csv
	yrnoDescs = map[string]string{
		"clearsky":                     "Clear sky",
		"fair":                         "Fair",
		"partlycloudy":                 "Partly cloudy",
		"cloudy":                       "Cloudy",
		"lightrainshowers":             "Light rain showers",
		"rainshowers":                  "Rain showers",
		"heavyrainshowers":             "Heavy rain showers",
		"lightrainshowersandthunder":   "Light rain showers and thunder",
		"rainshowersandthunder":        "Rain showers and thunder",
		"heavyrainshowersandthunder":   "Heavy rain showers and thunder",
		"lightsleetshowers":            "Light sleet showers",
		"sleetshowers":                 "Sleet showers",
		"heavysleetshowers":            "Heavy sleet showers",
		"lightssleetshowersandthunder": "Light sleet showers and thunder",
		"sleetshowersandthunder":       "Sleet showers and thunder",
		"heavysleetshowersandthunder":  "Heavy sleet showers and thunder",
		"lightsnowshowers":             "Light snow showers",
		"snowshowers":                  "Snow showers",
		"heavysnowshowers":             "Heavy snow showers",
		"lightssnowshowersandthunder":  "Light snow showers and thunder",
		"snowshowersandthunder":        "Snow showers and thunder",
		"heavysnowshowersandthunder":   "Heavy snow showers and thunder",
		"lightrain":                    "Light rain",
		"rain":                         "Rain",
		"heavyrain":                    "Heavy rain",
		"lightrainandthunder":          "Light rain and thunder",
		"rainandthunder":               "Rain and thunder",
		"heavyrainandthunder":          "Heavy rain and thunder",
		"lightsleet":                   "Light sleet",
		"sleet":                        "Sleet",
		"heavysleet":                   "Heavy sleet",
		"lightsleetandthunder":         "Light sleet and thunder",
		"sleetandthunder":              "Sleet and thunder",
		"heavysleetandthunder":         "Heavy sleet and thunder",
		"lightsnow":                    "Light snow",
		"snow":                         "Snow",
		"heavysnow":                    "Heavy snow",
		"lightsnowandthunder":          "Light snow and thunder",
		"snowandthunder":               "Snow and thunder",
		"heavysnowandthunder":          "Heavy snow and thunder",
		"fog":                          "Fog",
	}

	// codes from https://api.met.no/weatherapi/locationforecast/2.0/swagger
	yrnoCodes = map[string]iface.WeatherCode{
		"clearsky_day":                               iface.CodeSunny,
		"clearsky_night":                             iface.CodeSunny,
		"clearsky_polartwilight":                     iface.CodeSunny,
		"fair_day":                                   iface.CodeSunny,
		"fair_night":                                 iface.CodeCloudy,
		"fair_polartwilight":                         iface.CodeCloudy,
		"lightssnowshowersandthunder_day":            iface.CodeThunderySnowShowers,
		"lightssnowshowersandthunder_night":          iface.CodeThunderySnowShowers,
		"lightssnowshowersandthunder_polartwilight":  iface.CodeThunderySnowShowers,
		"lightsnowshowers_day":                       iface.CodeLightSnowShowers,
		"lightsnowshowers_night":                     iface.CodeLightSnowShowers,
		"lightsnowshowers_polartwilight":             iface.CodeLightSnowShowers,
		"heavyrainandthunder":                        iface.CodeThunderyHeavyRain,
		"heavysnowandthunder":                        iface.CodeThunderySnowShowers,
		"rainandthunder":                             iface.CodeThunderyHeavyRain,
		"heavysleetshowersandthunder_day":            iface.CodeThunderySnowShowers,
		"heavysleetshowersandthunder_night":          iface.CodeThunderySnowShowers,
		"heavysleetshowersandthunder_polartwilight":  iface.CodeThunderySnowShowers,
		"heavysnow":                                  iface.CodeHeavySnow,
		"heavyrainshowers_day":                       iface.CodeHeavyRain,
		"heavyrainshowers_night":                     iface.CodeHeavyRain,
		"heavyrainshowers_polartwilight":             iface.CodeHeavyRain,
		"lightsleet":                                 iface.CodeLightSleet,
		"heavyrain":                                  iface.CodeHeavyRain,
		"lightrainshowers_day":                       iface.CodeLightShowers,
		"lightrainshowers_night":                     iface.CodeLightShowers,
		"lightrainshowers_polartwilight":             iface.CodeLightShowers,
		"heavysleetshowers_day":                      iface.CodeHeavySnowShowers,
		"heavysleetshowers_night":                    iface.CodeHeavySnowShowers,
		"heavysleetshowers_polartwilight":            iface.CodeHeavySnowShowers,
		"lightsleetshowers_day":                      iface.CodeLightSleetShowers,
		"lightsleetshowers_night":                    iface.CodeLightSleetShowers,
		"lightsleetshowers_polartwilight":            iface.CodeLightSleetShowers,
		"snow":                                       iface.CodeLightSnow,
		"heavyrainshowersandthunder_day":             iface.CodeThunderyHeavyRain,
		"heavyrainshowersandthunder_night":           iface.CodeThunderyHeavyRain,
		"heavyrainshowersandthunder_polartwilight":   iface.CodeThunderyHeavyRain,
		"snowshowers_day":                            iface.CodeHeavySnowShowers,
		"snowshowers_night":                          iface.CodeHeavySnowShowers,
		"snowshowers_polartwilight":                  iface.CodeHeavySnowShowers,
		"fog":                                        iface.CodeFog,
		"snowshowersandthunder_day":                  iface.CodeThunderySnowShowers,
		"snowshowersandthunder_night":                iface.CodeThunderySnowShowers,
		"snowshowersandthunder_polartwilight":        iface.CodeThunderySnowShowers,
		"lightsnowandthunder":                        iface.CodeThunderySnowShowers,
		"heavysleetandthunder":                       iface.CodeThunderySnowShowers,
		"lightrain":                                  iface.CodeLightRain,
		"rainshowersandthunder_day":                  iface.CodeThunderyShowers,
		"rainshowersandthunder_night":                iface.CodeThunderyShowers,
		"rainshowersandthunder_polartwilight":        iface.CodeThunderyShowers,
		"rain":                                       iface.CodeHeavyRain,
		"lightsnow":                                  iface.CodeLightSnow,
		"lightrainshowersandthunder_day":             iface.CodeThunderyShowers,
		"lightrainshowersandthunder_night":           iface.CodeThunderyShowers,
		"lightrainshowersandthunder_polartwilight":   iface.CodeThunderyShowers,
		"heavysleet":                                 iface.CodeHeavySnowShowers,
		"sleetandthunder":                            iface.CodeThunderySnowShowers,
		"lightrainandthunder":                        iface.CodeThunderyHeavyRain,
		"sleet":                                      iface.CodeLightSleet,
		"lightssleetshowersandthunder_day":           iface.CodeThunderySnowShowers,
		"lightssleetshowersandthunder_night":         iface.CodeThunderySnowShowers,
		"lightssleetshowersandthunder_polartwilight": iface.CodeThunderySnowShowers,
		"lightsleetandthunder":                       iface.CodeThunderySnowShowers,
		"partlycloudy_day":                           iface.CodePartlyCloudy,
		"partlycloudy_night":                         iface.CodePartlyCloudy,
		"partlycloudy_polartwilight":                 iface.CodePartlyCloudy,
		"sleetshowersandthunder_day":                 iface.CodeThunderySnowShowers,
		"sleetshowersandthunder_night":               iface.CodeThunderySnowShowers,
		"sleetshowersandthunder_polartwilight":       iface.CodeThunderySnowShowers,
		"rainshowers_day":                            iface.CodeHeavyShowers,
		"rainshowers_night":                          iface.CodeHeavyShowers,
		"rainshowers_polartwilight":                  iface.CodeHeavyShowers,
		"snowandthunder":                             iface.CodeThunderySnowShowers,
		"sleetshowers_day":                           iface.CodeLightSleetShowers,
		"sleetshowers_night":                         iface.CodeLightSleetShowers,
		"sleetshowers_polartwilight":                 iface.CodeLightSleetShowers,
		"cloudy":                                     iface.CodeCloudy,
		"heavysnowshowersandthunder_day":             iface.CodeThunderySnowShowers,
		"heavysnowshowersandthunder_night":           iface.CodeThunderySnowShowers,
		"heavysnowshowersandthunder_polartwilight":   iface.CodeThunderySnowShowers,
		"heavysnowshowers_day":                       iface.CodeHeavySnowShowers,
		"heavysnowshowers_night":                     iface.CodeHeavySnowShowers,
		"heavysnowshowers_polartwilight":             iface.CodeHeavySnowShowers,
	}
)

func (c *yrnoConfig) Setup() {
	flag.StringVar(&c.userAgent, "yrno-user-agent", "", "yrno backend: the user agent to use. See https://docs.api.met.no/doc/TermsOfService.html for details")
	flag.BoolVar(&c.debug, "yrno-debug", false, "yrno backend: print raw requests and responses")
}

func (c *yrnoConfig) fetch(ctx context.Context, rawURL string) (*yrnoResponse, error) {
	var resp yrnoResponse
	headers := map[string]string{"User-Agent": c.userAgent}
	if err := fetchJSONWithHeaders(ctx, rawURL, "", headers, c.debug, &resp); err != nil {
		return nil, fmt.Errorf("yrno: %w", err)
	}
	return &resp, nil
}

func (c *yrnoConfig) parseDaily(entries []yrnoEntry, numdays int, loc *time.Location) []iface.Day {
	if numdays <= 0 {
		return nil
	}
	slots := make([]iface.Cond, 0, len(entries))
	for _, data := range entries {
		slot, err := c.parseCond(data)
		if err != nil {
			log.Println("yrno: error parsing hourly weather condition:", err)
			continue
		}
		slots = append(slots, slot)
	}
	return groupSlotsByDay(slots, numdays, loc)
}

func (c *yrnoConfig) parseCond(entry yrnoEntry) (iface.Cond, error) {
	var ret iface.Cond
	parsedTime, err := time.Parse(time.RFC3339, entry.Dt)
	if err != nil {
		return ret, fmt.Errorf("invalid timestamp %q: %w", entry.Dt, err)
	}
	ret.Time = parsedTime.UTC()
	ret.Code = iface.CodeUnknown

	details := entry.Data.Instant.Details
	if details.RelativeHumidity != nil {
		ret.Humidity = ptr(int(*details.RelativeHumidity))
	}
	if details.TempC != nil {
		ret.TempC = ptr(*details.TempC)
	}
	if details.WindFromDirection != nil {
		ret.WinddirDegree = ptr(int(*details.WindFromDirection))
	}
	if details.WindSpeed != nil {
		ret.WindspeedKmph = ptr(msToKmh(float64(*details.WindSpeed)))
	}

	var symbolCode string
	for _, p := range []*yrnoPeriod{entry.Data.NextOneHour, entry.Data.NextSixHours, entry.Data.NextTwelveHour} {
		if p != nil && p.Summary.SymbolCode != "" {
			symbolCode = p.Summary.SymbolCode
			break
		}
	}
	if symbolCode != "" {
		ret.Desc = symbolCode
		if val, ok := yrnoCodes[symbolCode]; ok {
			ret.Code = val
		}
		base := strings.ReplaceAll(symbolCode, "_day", "")
		base = strings.ReplaceAll(base, "_night", "")
		base = strings.ReplaceAll(base, "_polartwilight", "")
		if val, ok := yrnoDescs[base]; ok {
			ret.Desc = val
		}
	}

	if entry.Data.NextOneHour != nil && entry.Data.NextOneHour.Details.Precipitation != nil {
		ret.PrecipM = ptr(mmToM(float64(*entry.Data.NextOneHour.Details.Precipitation)))
	} else if entry.Data.NextSixHours != nil && entry.Data.NextSixHours.Details.Precipitation != nil {
		ret.PrecipM = ptr(mmToM(float64(*entry.Data.NextSixHours.Details.Precipitation) / 6.0))
	}
	return ret, nil
}

func (c *yrnoConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	if c.userAgent == "" {
		return iface.Data{}, fmt.Errorf("yrno: no user agent specified")
	}

	coords, displayName, err := ResolveLatLon(ctx, location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("yrno: %w", err)
	}
	lat, lon, ok := parseLatLon(coords)
	if !ok {
		return iface.Data{}, fmt.Errorf("yrno: invalid coordinates %q", coords)
	}
	locQuery, err := latLonQuery(coords, "lat", "lon")
	if err != nil {
		return iface.Data{}, fmt.Errorf("yrno: %w", err)
	}

	base := c.baseURL
	if base == "" {
		base = yrnoDefaultURI
	}
	resp, err := c.fetch(ctx, fmt.Sprintf(base, locQuery))
	if err != nil {
		return iface.Data{}, err
	}
	if len(resp.Properties.Timeseries) == 0 {
		return iface.Data{}, fmt.Errorf("yrno: no timeseries data in response")
	}

	cur, err := c.parseCond(resp.Properties.Timeseries[0])
	if err != nil {
		return iface.Data{}, fmt.Errorf("yrno: failed to parse weather data: %w", err)
	}
	loc := ResolveTimezone(ctx, coords)
	cur.Time = cur.Time.In(loc)
	ret := iface.Data{
		Current:  cur,
		Location: displayName,
		GeoLoc:   &iface.LatLon{Latitude: float32(lat), Longitude: float32(lon)},
	}
	if numdays <= 0 {
		return ret, nil
	}
	ret.Forecast = c.parseDaily(resp.Properties.Timeseries, numdays, loc)
	return ret, nil
}

func init() {
	iface.AllBackends["yrno"] = &yrnoConfig{}
}
