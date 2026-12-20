package backends

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

type openmeteoConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
}

type curCond struct {
	Time                int64    `json:"time"`
	Interval            int      `json:"interval"`
	Temperature2M       *float32 `json:"temperature_2m"`
	ApparentTemperature *float32 `json:"apparent_temperature"`
	RelativeHumidity2M  *int     `json:"relative_humidity_2m"`
	Precipitation       *float32 `json:"precipitation"`
	IsDay               int      `json:"is_day"`
	WeatherCode         int      `json:"weather_code"`
	WindSpeed10M        *float32 `json:"wind_speed_10m"`
	WindGusts10M        *float32 `json:"wind_gusts_10m"`
	WindDirection10M    *int     `json:"wind_direction_10m"`
}

type Daily struct {
	Time                   []int64    `json:"time"`
	WeatherCode            []int      `json:"weather_code"`
	Temperature2MMax       []*float32 `json:"temperature_2m_max"`
	ApparentTemperatureMax []*float32 `json:"apparent_temperature_max"`
	Sunrise                []int64    `json:"sunrise"`
	Sunset                 []int64    `json:"sunset"`
}
type HourlyUnits struct {
	Time                string `json:"time"`
	Temperature2M       string `json:"temperature_2m"`
	ApparentTemperature string `json:"apparent_temperature"`
	WeatherCode         string `json:"weather_code"`
}
type Hourly struct {
	Time                     []int64    `json:"time"`
	Temperature2M            []*float32 `json:"temperature_2m"`
	ApparentTemperature      []*float32 `json:"apparent_temperature"`
	RelativeHumidity2M       []*int     `json:"relative_humidity_2m"`
	Precipitation            []*float32 `json:"precipitation"`
	PrecipitationProbability []*int     `json:"precipitation_probability"`
	Visibility               []*float32 `json:"visibility"`
	WeatherCode              []int      `json:"weather_code"`
	WindSpeed10M             []*float32 `json:"wind_speed_10m"`
	WindGusts10M             []*float32 `json:"wind_gusts_10m"`
	WindDirection10M         []*int     `json:"wind_direction_10m"`
}

type openmeteoResponse struct {
	Latitude             float64 `json:"latitude"`
	Longitude            float64 `json:"longitude"`
	GenerationtimeMs     float64 `json:"generationtime_ms"`
	UtcOffsetSeconds     int     `json:"utc_offset_seconds"`
	Timezone             string  `json:"timezone"`
	TimezoneAbbreviation string  `json:"timezone_abbreviation"`
	Elevation            float64 `json:"elevation"`
	CurrentUnits         struct {
		Time                string `json:"time"`
		Interval            string `json:"interval"`
		Temperature2M       string `json:"temperature_2m"`
		ApparentTemperature string `json:"apparent_temperature"`
		IsDay               string `json:"is_day"`
		WeatherCode         string `json:"weather_code"`
	} `json:"current_units"`
	Current     curCond     `json:"current"`
	HourlyUnits HourlyUnits `json:"hourly_units"`
	Hourly      Hourly      `json:"hourly"`
	DailyUnits  struct {
		Time                   string `json:"time"`
		WeatherCode            string `json:"weather_code"`
		Temperature2MMax       string `json:"temperature_2m_max"`
		ApparentTemperatureMax string `json:"apparent_temperature_max"`
		Sunrise                string `json:"sunrise"`
		Sunset                 string `json:"sunset"`
	} `json:"daily_units"`
	Daily Daily
}

var (
	openmeteoURI = "https://api.open-meteo.com/v1/forecast?"
)

var (
	openmeteoLocationRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?,-?[0-9]+(\.[0-9]+)?$`)

	codemap = map[int]iface.WeatherCode{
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

	openmeteoDescMap = map[int]string{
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

func parseOpenMeteoLocation(location string) (string, error) {
	if !openmeteoLocationRe.MatchString(location) {
		return "", fmt.Errorf("openmeteo backend only supports latitude,longitude pairs (e.g. 48.8566,2.3522)")
	}
	s := strings.Split(location, ",")
	return fmt.Sprintf("latitude=%s&longitude=%s", s[0], s[1]), nil
}

func (opmeteo *openmeteoConfig) Setup() {
	flag.StringVar(&opmeteo.apiKey, "openmeteo-api-key", "", "openmeteo backend: the api `KEY` to use if commercial usage")
	flag.StringVar(&opmeteo.apiKeyFile, "openmeteo-api-key-file", "", "openmeteo backend: the path to a `FILE` containing the api key if commercial usage")
	flag.BoolVar(&opmeteo.debug, "openmeteo-debug", false, "openmeteo backend: print raw requests and responses")
}

func (opmeteo *openmeteoConfig) parseDaily(dailyInfo Hourly) []iface.Day {
	var forecast []iface.Day
	var day *iface.Day

	for ind, dayTime := range dailyInfo.Time {
		cond := new(iface.Cond)
		cond.Time = time.Unix(dayTime, 0)
		cond.Code = iface.CodeUnknown
		if ind < len(dailyInfo.WeatherCode) {
			code := dailyInfo.WeatherCode[ind]
			if val, ok := codemap[code]; ok {
				cond.Code = val
			}
			cond.Desc = openmeteoDescMap[code]
		}
		if ind < len(dailyInfo.Temperature2M) {
			cond.TempC = dailyInfo.Temperature2M[ind]
		}
		if ind < len(dailyInfo.ApparentTemperature) {
			cond.FeelsLikeC = dailyInfo.ApparentTemperature[ind]
		}
		if ind < len(dailyInfo.RelativeHumidity2M) {
			cond.Humidity = dailyInfo.RelativeHumidity2M[ind]
		}
		if ind < len(dailyInfo.Precipitation) && dailyInfo.Precipitation[ind] != nil {
			precipM := *dailyInfo.Precipitation[ind] / 1000
			cond.PrecipM = &precipM
		}
		if ind < len(dailyInfo.PrecipitationProbability) {
			cond.ChanceOfRainPercent = dailyInfo.PrecipitationProbability[ind]
		}
		if ind < len(dailyInfo.Visibility) {
			cond.VisibleDistM = dailyInfo.Visibility[ind]
		}
		if ind < len(dailyInfo.WindSpeed10M) {
			cond.WindspeedKmph = dailyInfo.WindSpeed10M[ind]
		}
		if ind < len(dailyInfo.WindGusts10M) {
			cond.WindGustKmph = dailyInfo.WindGusts10M[ind]
		}
		if ind < len(dailyInfo.WindDirection10M) {
			cond.WinddirDegree = dailyInfo.WindDirection10M[ind]
		}

		if day == nil {
			day = new(iface.Day)
			day.Date = cond.Time
		}
		if day.Date.Day() == cond.Time.Day() {
			day.Slots = append(day.Slots, *cond)
		}
		if day.Date.Day() != cond.Time.Day() {
			forecast = append(forecast, *day)

			day = new(iface.Day)
			day.Date = cond.Time
			day.Slots = append(day.Slots, *cond)
		}
	}
	if day != nil && len(day.Slots) > 0 {
		forecast = append(forecast, *day)
	}

	return forecast
}

func parseCurCond(current curCond) (ret iface.Cond) {
	ret.Time = time.Unix(current.Time, 0)

	ret.Code = iface.CodeUnknown
	if val, ok := codemap[current.WeatherCode]; ok {
		ret.Code = val
	}
	ret.Desc = openmeteoDescMap[current.WeatherCode]

	ret.TempC = current.Temperature2M
	ret.FeelsLikeC = current.ApparentTemperature
	ret.Humidity = current.RelativeHumidity2M
	if current.Precipitation != nil {
		precipM := *current.Precipitation / 1000
		ret.PrecipM = &precipM
	}
	ret.WindspeedKmph = current.WindSpeed10M
	ret.WindGustKmph = current.WindGusts10M
	ret.WinddirDegree = current.WindDirection10M
	return ret
}

func (opmeteo *openmeteoConfig) Fetch(location string, numdays int) (iface.Data, error) {
	var ret iface.Data
	var params []string

	apiKey, err := ResolveAPIKey(opmeteo.apiKey, opmeteo.apiKeyFile)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to read openmeteo API key file: %w", err)
	}
	opmeteo.apiKey = apiKey

	if numdays <= 0 {
		return iface.Data{}, fmt.Errorf("number of days must be at least 1")
	}

	coords, displayName, err := ResolveLatLon(location)
	if err != nil {
		return iface.Data{}, err
	}
	loc, err := parseOpenMeteoLocation(coords)
	if err != nil {
		return iface.Data{}, err
	}
	params = append(params, loc)
	if opmeteo.apiKey != "" {
		params = append(params, "apikey="+opmeteo.apiKey)
	}
	params = append(params, "current=temperature_2m,apparent_temperature,relative_humidity_2m,precipitation,is_day,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m")
	params = append(params, "hourly=temperature_2m,apparent_temperature,relative_humidity_2m,precipitation,precipitation_probability,visibility,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m")
	params = append(params, "daily=weather_code,temperature_2m_max,apparent_temperature_max,sunrise,sunset")
	params = append(params, fmt.Sprintf("timeformat=unixtime&forecast_days=%d", numdays))

	requri := openmeteoURI + strings.Join(params, "&")
	safeURI := RedactAPIKey(requri, opmeteo.apiKey)

	res, err := httpClient.Get(requri)
	if err != nil {
		return iface.Data{}, fmt.Errorf("unable to get weather data: %s", RedactAPIKey(err.Error(), opmeteo.apiKey))
	} else if res.StatusCode != 200 {
		_ = res.Body.Close()
		return iface.Data{}, fmt.Errorf("unable to get weather data: http status %d", res.StatusCode)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return iface.Data{}, fmt.Errorf("unable to read weather data: %w", err)
	}

	if opmeteo.debug {
		log.Println("Weather request:", safeURI)
		log.Println("Weather response:", string(body))
	}

	var resp openmeteoResponse
	if err = json.Unmarshal(body, &resp); err != nil {
		return iface.Data{}, fmt.Errorf("failed to parse openmeteo response (%s): %w", safeURI, err)
	}

	ret.Current = parseCurCond(resp.Current)
	ret.Location = displayName
	if resp.Latitude != 0 || resp.Longitude != 0 {
		ret.GeoLoc = &iface.LatLon{Latitude: float32(resp.Latitude), Longitude: float32(resp.Longitude)}
	}

	forecast := opmeteo.parseDaily(resp.Hourly)

	for i := range forecast {
		if i < len(resp.Daily.Sunset) {
			forecast[i].Astronomy.Sunset = time.Unix(resp.Daily.Sunset[i], 0)
		}
		if i < len(resp.Daily.Sunrise) {
			forecast[i].Astronomy.Sunrise = time.Unix(resp.Daily.Sunrise[i], 0)
		}
	}
	if len(forecast) > 0 {
		ret.Forecast = forecast
	}
	return ret, nil
}

func init() {
	iface.AllBackends["openmeteo"] = &openmeteoConfig{}
}
