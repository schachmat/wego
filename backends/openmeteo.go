package backends

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

const openmeteoDefaultURI = "https://api.open-meteo.com/v1/forecast?"

type openmeteoConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
	baseURL    string
}

type openmeteoCurrent struct {
	Time                int64    `json:"time"`
	Interval            int      `json:"interval"`
	Temperature2M       *float32 `json:"temperature_2m"`
	ApparentTemperature *float32 `json:"apparent_temperature"`
	RelativeHumidity2M  *int     `json:"relative_humidity_2m"`
	Precipitation       *float32 `json:"precipitation"`
	IsDay               int      `json:"is_day"`
	WeatherCode         *int     `json:"weather_code"`
	WindSpeed10M        *float32 `json:"wind_speed_10m"`
	WindGusts10M        *float32 `json:"wind_gusts_10m"`
	WindDirection10M    *int     `json:"wind_direction_10m"`
}

type openmeteoDaily struct {
	Time                   []int64    `json:"time"`
	WeatherCode            []int      `json:"weather_code"`
	Temperature2MMax       []*float32 `json:"temperature_2m_max"`
	ApparentTemperatureMax []*float32 `json:"apparent_temperature_max"`
	Sunrise                []int64    `json:"sunrise"`
	Sunset                 []int64    `json:"sunset"`
}

type openmeteoHourly struct {
	Time                     []int64    `json:"time"`
	Temperature2M            []*float32 `json:"temperature_2m"`
	ApparentTemperature      []*float32 `json:"apparent_temperature"`
	RelativeHumidity2M       []*int     `json:"relative_humidity_2m"`
	Precipitation            []*float32 `json:"precipitation"`
	PrecipitationProbability []*int     `json:"precipitation_probability"`
	Visibility               []*float32 `json:"visibility"`
	WeatherCode              []*int     `json:"weather_code"`
	WindSpeed10M             []*float32 `json:"wind_speed_10m"`
	WindGusts10M             []*float32 `json:"wind_gusts_10m"`
	WindDirection10M         []*int     `json:"wind_direction_10m"`
}

type openmeteoResponse struct {
	Latitude             float64          `json:"latitude"`
	Longitude            float64          `json:"longitude"`
	UtcOffsetSeconds     int              `json:"utc_offset_seconds"`
	Timezone             string           `json:"timezone"`
	TimezoneAbbreviation string           `json:"timezone_abbreviation"`
	Current              openmeteoCurrent `json:"current"`
	Hourly               openmeteoHourly  `json:"hourly"`
	Daily                openmeteoDaily   `json:"daily"`
}

var (
	openmeteoCodes = map[int]iface.WeatherCode{
		0:  iface.CodeSunny,
		1:  iface.CodePartlyCloudy,
		2:  iface.CodePartlyCloudy,
		3:  iface.CodeVeryCloudy,
		45: iface.CodeFog,
		48: iface.CodeFog,
		51: iface.CodeLightRain,
		53: iface.CodeLightRain,
		55: iface.CodeLightRain,
		56: iface.CodeLightSleet,
		57: iface.CodeLightSleet,
		61: iface.CodeLightShowers,
		63: iface.CodeLightShowers,
		65: iface.CodeLightShowers,
		66: iface.CodeHeavyRain,
		67: iface.CodeHeavyRain,
		71: iface.CodeLightSnow,
		73: iface.CodeLightSnow,
		75: iface.CodeHeavySnow,
		77: iface.CodeLightSnow,
		80: iface.CodeLightShowers,
		81: iface.CodeLightShowers,
		82: iface.CodeHeavyShowers,
		85: iface.CodeLightSnowShowers,
		86: iface.CodeHeavySnowShowers,
		95: iface.CodeThunderyShowers,
		96: iface.CodeThunderyHeavyRain,
		99: iface.CodeThunderyHeavyRain,
	}

	openmeteoDescs = map[int]string{
		0:  "Clear sky",
		1:  "Mainly clear",
		2:  "Partly cloudy",
		3:  "Overcast",
		45: "Fog",
		48: "Depositing rime fog",
		51: "Light drizzle",
		53: "Moderate drizzle",
		55: "Dense drizzle",
		56: "Light freezing drizzle",
		57: "Dense freezing drizzle",
		61: "Slight rain",
		63: "Moderate rain",
		65: "Heavy rain",
		66: "Light freezing rain",
		67: "Heavy freezing rain",
		71: "Slight snow fall",
		73: "Moderate snow fall",
		75: "Heavy snow fall",
		77: "Snow grains",
		80: "Slight rain showers",
		81: "Moderate rain showers",
		82: "Violent rain showers",
		85: "Slight snow showers",
		86: "Heavy snow showers",
		95: "Thunderstorm",
		96: "Thunderstorm with slight hail",
		99: "Thunderstorm with heavy hail",
	}
)

func (c *openmeteoConfig) Setup() {
	flag.StringVar(&c.apiKey, "openmeteo-api-key", "", "openmeteo backend: the api `KEY` to use if commercial usage")
	flag.StringVar(&c.apiKeyFile, "openmeteo-api-key-file", "", "openmeteo backend: the path to a `FILE` containing the api key if commercial usage")
	flag.BoolVar(&c.debug, "openmeteo-debug", false, "openmeteo backend: print raw requests and responses")
}

func openmeteoLocation(resp *openmeteoResponse) *time.Location {
	if resp.Timezone != "" {
		if loc, err := time.LoadLocation(resp.Timezone); err == nil {
			return loc
		}
	}
	if resp.UtcOffsetSeconds != 0 {
		return time.FixedZone(resp.TimezoneAbbreviation, resp.UtcOffsetSeconds)
	}
	return time.UTC
}

func (c *openmeteoConfig) parseDaily(hourly openmeteoHourly, numdays int, loc *time.Location) []iface.Day {
	if numdays <= 0 {
		return nil
	}
	slots := make([]iface.Cond, 0, len(hourly.Time))
	for ind, ts := range hourly.Time {
		var cond iface.Cond
		cond.Time = time.Unix(ts, 0).In(loc)
		cond.Code = iface.CodeUnknown
		if ind < len(hourly.WeatherCode) && hourly.WeatherCode[ind] != nil {
			code := *hourly.WeatherCode[ind]
			if val, ok := openmeteoCodes[code]; ok {
				cond.Code = val
			}
			cond.Desc = openmeteoDescs[code]
		}
		if ind < len(hourly.Temperature2M) {
			cond.TempC = hourly.Temperature2M[ind]
		}
		if ind < len(hourly.ApparentTemperature) {
			cond.FeelsLikeC = hourly.ApparentTemperature[ind]
		}
		if ind < len(hourly.RelativeHumidity2M) {
			cond.Humidity = hourly.RelativeHumidity2M[ind]
		}
		if ind < len(hourly.Precipitation) && hourly.Precipitation[ind] != nil {
			cond.PrecipM = ptr(mmToM(float64(*hourly.Precipitation[ind])))
		}
		if ind < len(hourly.PrecipitationProbability) {
			cond.ChanceOfRainPercent = hourly.PrecipitationProbability[ind]
		}
		if ind < len(hourly.Visibility) {
			cond.VisibleDistM = hourly.Visibility[ind]
		}
		if ind < len(hourly.WindSpeed10M) {
			cond.WindspeedKmph = hourly.WindSpeed10M[ind]
		}
		if ind < len(hourly.WindGusts10M) {
			cond.WindGustKmph = hourly.WindGusts10M[ind]
		}
		if ind < len(hourly.WindDirection10M) {
			cond.WinddirDegree = hourly.WindDirection10M[ind]
		}
		slots = append(slots, cond)
	}
	return groupSlotsByDay(slots, numdays, loc)
}

func parseOpenMeteoCurrent(current openmeteoCurrent, loc *time.Location) iface.Cond {
	var ret iface.Cond
	ret.Time = time.Unix(current.Time, 0).In(loc)
	ret.Code = iface.CodeUnknown
	if current.WeatherCode != nil {
		if val, ok := openmeteoCodes[*current.WeatherCode]; ok {
			ret.Code = val
		}
		ret.Desc = openmeteoDescs[*current.WeatherCode]
	}
	ret.TempC = current.Temperature2M
	ret.FeelsLikeC = current.ApparentTemperature
	ret.Humidity = current.RelativeHumidity2M
	if current.Precipitation != nil {
		mm := float64(*current.Precipitation)
		if current.Interval > 0 {
			// The sum of the last interval (15 minutes), PrecipM is per hour.
			mm *= 3600 / float64(current.Interval)
		}
		ret.PrecipM = ptr(mmToM(mm))
	}
	ret.WindspeedKmph = current.WindSpeed10M
	ret.WindGustKmph = current.WindGusts10M
	ret.WinddirDegree = current.WindDirection10M
	return ret
}

func attachOpenMeteoAstro(forecast []iface.Day, daily openmeteoDaily, loc *time.Location) {
	type dayKey struct{ y, yd int }
	byDate := make(map[dayKey]iface.Astro, len(forecast))

	n := max(len(daily.Time), max(len(daily.Sunrise), len(daily.Sunset)))
	for j := 0; j < n; j++ {
		var astro iface.Astro
		var ref time.Time
		if j < len(daily.Sunrise) && daily.Sunrise[j] != 0 {
			astro.Sunrise = time.Unix(daily.Sunrise[j], 0).In(loc)
			ref = astro.Sunrise
		}
		if j < len(daily.Sunset) && daily.Sunset[j] != 0 {
			astro.Sunset = time.Unix(daily.Sunset[j], 0).In(loc)
			if ref.IsZero() {
				ref = astro.Sunset
			}
		}
		if j < len(daily.Time) && daily.Time[j] != 0 {
			ref = time.Unix(daily.Time[j], 0).In(loc)
		}
		if !ref.IsZero() {
			byDate[dayKey{ref.Year(), ref.YearDay()}] = astro
		}
	}

	for i := range forecast {
		d := forecast[i].Date.In(loc)
		if astro, ok := byDate[dayKey{d.Year(), d.YearDay()}]; ok {
			forecast[i].Astronomy = astro
		}
	}
}

func (c *openmeteoConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	apiKey, err := ResolveAPIKey(c.apiKey, c.apiKeyFile)
	if err != nil {
		return iface.Data{}, fmt.Errorf("openmeteo: failed to read API key file: %w", err)
	}

	coords, displayName, err := ResolveLatLon(ctx, location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("openmeteo: %w", err)
	}
	locQuery, err := latLonQuery(coords, "latitude", "longitude")
	if err != nil {
		return iface.Data{}, fmt.Errorf("openmeteo: %w", err)
	}

	reqDays := numdays
	if reqDays <= 0 {
		reqDays = 1
	}

	params := []string{locQuery}
	if apiKey != "" {
		params = append(params, "apikey="+url.QueryEscape(apiKey))
	}
	params = append(params,
		"current=temperature_2m,apparent_temperature,relative_humidity_2m,precipitation,is_day,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m",
		"hourly=temperature_2m,apparent_temperature,relative_humidity_2m,precipitation,precipitation_probability,visibility,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m",
		"daily=weather_code,temperature_2m_max,apparent_temperature_max,sunrise,sunset",
		"timezone=auto",
		fmt.Sprintf("timeformat=unixtime&forecast_days=%d", reqDays),
	)

	base := c.baseURL
	if base == "" {
		base = openmeteoDefaultURI
	}
	var resp openmeteoResponse
	if err := fetchJSON(ctx, base+strings.Join(params, "&"), apiKey, c.debug, &resp); err != nil {
		return iface.Data{}, fmt.Errorf("openmeteo: %w", err)
	}

	loc := openmeteoLocation(&resp)
	ret := iface.Data{
		Current:  parseOpenMeteoCurrent(resp.Current, loc),
		Location: displayName,
	}
	if resp.Latitude != 0 || resp.Longitude != 0 {
		ret.GeoLoc = &iface.LatLon{Latitude: float32(resp.Latitude), Longitude: float32(resp.Longitude)}
	}
	if numdays <= 0 {
		return ret, nil
	}

	forecast := c.parseDaily(resp.Hourly, numdays, loc)
	attachOpenMeteoAstro(forecast, resp.Daily, loc)
	if len(forecast) > 0 {
		ret.Forecast = forecast
	}
	return ret, nil
}

func init() {
	iface.AllBackends["openmeteo"] = &openmeteoConfig{}
}
