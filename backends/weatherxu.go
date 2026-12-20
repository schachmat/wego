package backends

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/schachmat/wego/iface"
)

type weatherxuConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
	baseURL    string
}

type weatherxuResponse struct {
	Success bool               `json:"success"`
	Error   weatherxuErrorData `json:"error,omitempty"`
	Data    struct {
		Dt                   int64            `json:"dt"`
		Latitude             float64          `json:"latitude"`
		Longitude            float64          `json:"longitude"`
		Timezone             string           `json:"timezone"`
		TimezoneAbbreviation string           `json:"timezone_abbreviation"`
		TimezoneOffset       int              `json:"timezone_offset"`
		Units                string           `json:"units"`
		Currently            weatherxuCurrent `json:"currently"`
		Hourly               weatherxuHourly  `json:"hourly"`
		Daily                weatherxuDaily   `json:"daily"`
	} `json:"data"`
}

type weatherxuErrorData struct {
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
}

type weatherxuCurrent struct {
	ApparentTemperature *float64 `json:"apparentTemperature"`
	CloudCover          float64  `json:"cloudCover"`
	DewPoint            float64  `json:"dewPoint"`
	Humidity            *float64 `json:"humidity"`
	Icon                string   `json:"icon"`
	PrecipIntensity     *float64 `json:"precipIntensity"`
	Pressure            float64  `json:"pressure"`
	Temperature         *float64 `json:"temperature"`
	UvIndex             int      `json:"uvIndex"`
	Visibility          *float64 `json:"visibility"`
	WindDirection       *float64 `json:"windDirection"`
	WindGust            *float64 `json:"windGust"`
	WindSpeed           *float64 `json:"windSpeed"`
}

type weatherxuHourly struct {
	Data []weatherxuHourlyData `json:"data"`
}

type weatherxuHourlyData struct {
	ApparentTemperature *float64 `json:"apparentTemperature"`
	CloudCover          float64  `json:"cloudCover"`
	DewPoint            float64  `json:"dewPoint"`
	ForecastStart       int64    `json:"forecastStart"`
	Humidity            *float64 `json:"humidity"`
	Icon                string   `json:"icon"`
	PrecipIntensity     *float64 `json:"precipIntensity"`
	PrecipProbability   *float64 `json:"precipProbability"`
	Pressure            float64  `json:"pressure"`
	Temperature         *float64 `json:"temperature"`
	UvIndex             int      `json:"uvIndex"`
	Visibility          *float64 `json:"visibility"`
	WindDirection       *float64 `json:"windDirection"`
	WindGust            *float64 `json:"windGust"`
	WindSpeed           *float64 `json:"windSpeed"`
}

type weatherxuDaily struct {
	Data []weatherxuDailyData `json:"data"`
}

type weatherxuDailyData struct {
	ApparentTemperatureAvg float64 `json:"apparentTemperatureAvg"`
	ApparentTemperatureMax float64 `json:"apparentTemperatureMax"`
	ApparentTemperatureMin float64 `json:"apparentTemperatureMin"`
	CloudCover             float64 `json:"cloudCover"`
	DewPointAvg            float64 `json:"dewPointAvg"`
	DewPointMax            float64 `json:"dewPointMax"`
	DewPointMin            float64 `json:"dewPointMin"`
	ForecastEnd            int64   `json:"forecastEnd"`
	ForecastStart          int64   `json:"forecastStart"`
	Humidity               float64 `json:"humidity"`
	Icon                   string  `json:"icon"`
	MoonPhase              float64 `json:"moonPhase"`
	PrecipIntensity        float64 `json:"precipIntensity"`
	PrecipProbability      float64 `json:"precipProbability"`
	Pressure               float64 `json:"pressure"`
	SunriseTime            int64   `json:"sunriseTime"`
	SunsetTime             int64   `json:"sunsetTime"`
	TemperatureAvg         float64 `json:"temperatureAvg"`
	TemperatureMax         float64 `json:"temperatureMax"`
	TemperatureMin         float64 `json:"temperatureMin"`
	UvIndexMax             int     `json:"uvIndexMax"`
	Visibility             float64 `json:"visibility"`
	WindDirectionAvg       float64 `json:"windDirectionAvg"`
	WindGustAvg            float64 `json:"windGustAvg"`
	WindGustMax            float64 `json:"windGustMax"`
	WindGustMin            float64 `json:"windGustMin"`
	WindSpeedAvg           float64 `json:"windSpeedAvg"`
	WindSpeedMax           float64 `json:"windSpeedMax"`
	WindSpeedMin           float64 `json:"windSpeedMin"`
}

type weatherxuCodeEntry struct {
	Code iface.WeatherCode
	Desc string
}

const weatherxuDefaultURI = "https://api.weatherxu.com/v1/weather?%s&units=metric"

var weatherxuCodes = map[string]weatherxuCodeEntry{
	"clear":          {iface.CodeSunny, "Clear"},
	"partly_cloudy":  {iface.CodePartlyCloudy, "Partly Cloudy"},
	"mostly_cloudy":  {iface.CodeCloudy, "Cloudy"},
	"cloudy":         {iface.CodeVeryCloudy, "Cloudy"},
	"light_rain":     {iface.CodeLightShowers, "Light Rain"},
	"rain":           {iface.CodeHeavyRain, "Rain"},
	"heavy_rain":     {iface.CodeHeavyRain, "Heavy Rain"},
	"freezing_rain":  {iface.CodeLightSleet, "Freezing Rain"},
	"thunderstorm":   {iface.CodeThunderyHeavyRain, "Thunderstorm"},
	"sleet":          {iface.CodeLightSleet, "Sleet"},
	"light_snow":     {iface.CodeLightSnow, "Light Snow"},
	"snow":           {iface.CodeHeavySnow, "Snow"},
	"heavy_snow":     {iface.CodeHeavySnow, "Heavy Snow"},
	"hail":           {iface.CodeHeavyShowers, "Hail"},
	"windy":          {iface.CodeCloudy, "Windy"},
	"fog":            {iface.CodeFog, "Fog"},
	"mist":           {iface.CodeFog, "Mist"},
	"haze":           {iface.CodeFog, "Haze"},
	"smoke":          {iface.CodeFog, "Smoke"},
	"tornado":        {iface.CodeThunderyHeavyRain, "Tornado"},
	"tropical_storm": {iface.CodeThunderyHeavyRain, "Tropical Storm"},
	"hurricane":      {iface.CodeThunderyHeavyRain, "Hurricane"},
	"sandstorm":      {iface.CodeVeryCloudy, "Sandstorm"},
	"blizzard":       {iface.CodeHeavySnowShowers, "Blizzard"},
}

func (c *weatherxuConfig) Setup() {
	flag.StringVar(&c.apiKey, "weatherxu-api-key", "", "weatherxu backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "weatherxu-api-key-file", "", "weatherxu backend: the path to a `FILE` containing the api key")
	flag.BoolVar(&c.debug, "weatherxu-debug", false, "weatherxu backend: print raw requests and responses")
}

func weatherxuLocation(tz string, offset int) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	if offset != 0 {
		return time.FixedZone("", offset)
	}
	return time.UTC
}

func (c *weatherxuConfig) parseDaily(dailyInfo weatherxuDaily, hourlyInfo weatherxuHourly, loc *time.Location) []iface.Day {
	var forecast []iface.Day
	var result []iface.Day
	for _, day := range dailyInfo.Data {
		forecast = append(forecast, c.parseDay(day, loc))
	}
	for _, hourlyData := range hourlyInfo.Data {
		dayIndex := findDailyPeriod(hourlyData.ForecastStart, dailyInfo.Data)
		if dayIndex == -1 {
			continue
		}
		forecast[dayIndex].Slots = append(forecast[dayIndex].Slots, c.parseCurCondHourly(hourlyData, loc))
	}
	for _, day := range forecast {
		if len(day.Slots) > 0 {
			result = append(result, day)
		}
	}
	return result
}

func findDailyPeriod(hourlyTime int64, dailyData []weatherxuDailyData) int {
	left := 0
	right := len(dailyData) - 1
	for left <= right {
		mid := (left + right) / 2
		if dailyData[mid].ForecastStart <= hourlyTime && hourlyTime <= dailyData[mid].ForecastEnd {
			return mid
		}
		if dailyData[mid].ForecastStart > hourlyTime {
			right = mid - 1
		} else {
			left = mid + 1
		}
	}
	return -1
}

func (c *weatherxuConfig) parseCurCondHourly(hourlyData weatherxuHourlyData, loc *time.Location) (ret iface.Cond) {
	ret.Time = time.Unix(hourlyData.ForecastStart, 0).In(loc)
	ret.Code = iface.CodeUnknown
	if val, ok := weatherxuCodes[hourlyData.Icon]; ok {
		ret.Code = val.Code
		ret.Desc = val.Desc
	}
	if hourlyData.ApparentTemperature != nil {
		ret.FeelsLikeC = ptr(float32(*hourlyData.ApparentTemperature))
	}
	if hourlyData.Temperature != nil {
		ret.TempC = ptr(float32(*hourlyData.Temperature))
	}
	if hourlyData.Humidity != nil {
		ret.Humidity = ptr(fracToPct(*hourlyData.Humidity))
	}
	if hourlyData.Visibility != nil {
		ret.VisibleDistM = ptr(float32(*hourlyData.Visibility))
	}
	if hourlyData.WindSpeed != nil {
		ret.WindspeedKmph = ptr(msToKmh(*hourlyData.WindSpeed))
	}
	if hourlyData.WindGust != nil {
		ret.WindGustKmph = ptr(msToKmh(*hourlyData.WindGust))
	}
	if hourlyData.WindDirection != nil {
		ret.WinddirDegree = ptr(int(*hourlyData.WindDirection))
	}
	if hourlyData.PrecipIntensity != nil {
		ret.PrecipM = ptr(mmToM(*hourlyData.PrecipIntensity))
	}
	if hourlyData.PrecipProbability != nil {
		ret.ChanceOfRainPercent = ptr(fracToPct(*hourlyData.PrecipProbability))
	}
	return ret
}

func (c *weatherxuConfig) parseCurCond(dt int64, current weatherxuCurrent, loc *time.Location) (ret iface.Cond) {
	ret.Time = time.Unix(dt, 0).In(loc)
	ret.Code = iface.CodeUnknown
	if val, ok := weatherxuCodes[current.Icon]; ok {
		ret.Code = val.Code
		ret.Desc = val.Desc
	}
	if current.ApparentTemperature != nil {
		ret.FeelsLikeC = ptr(float32(*current.ApparentTemperature))
	}
	if current.Temperature != nil {
		ret.TempC = ptr(float32(*current.Temperature))
	}
	if current.Humidity != nil {
		ret.Humidity = ptr(fracToPct(*current.Humidity))
	}
	if current.Visibility != nil {
		ret.VisibleDistM = ptr(float32(*current.Visibility))
	}
	if current.WindSpeed != nil {
		ret.WindspeedKmph = ptr(msToKmh(*current.WindSpeed))
	}
	if current.WindGust != nil {
		ret.WindGustKmph = ptr(msToKmh(*current.WindGust))
	}
	if current.WindDirection != nil {
		ret.WinddirDegree = ptr(int(*current.WindDirection))
	}
	if current.PrecipIntensity != nil {
		ret.PrecipM = ptr(mmToM(*current.PrecipIntensity))
	}
	return ret
}

func (c *weatherxuConfig) parseDay(dailyData weatherxuDailyData, loc *time.Location) (ret iface.Day) {
	ret.Date = time.Unix(dailyData.ForecastStart, 0).In(loc)
	if dailyData.SunriseTime != 0 {
		ret.Astronomy.Sunrise = time.Unix(dailyData.SunriseTime, 0).In(loc)
	}
	if dailyData.SunsetTime != 0 {
		ret.Astronomy.Sunset = time.Unix(dailyData.SunsetTime, 0).In(loc)
	}
	return ret
}

func (c *weatherxuConfig) fetch(ctx context.Context, rawURL, apiKey string) (*weatherxuResponse, error) {
	var resp weatherxuResponse
	headers := map[string]string{"X-API-KEY": apiKey}
	if err := fetchJSONWithHeaders(ctx, rawURL, apiKey, headers, c.debug, &resp); err != nil {
		return nil, fmt.Errorf("weatherxu: %w", err)
	}
	if !resp.Success {
		return nil, fmt.Errorf("weatherxu: api error: %s", resp.Error.Message)
	}
	return &resp, nil
}

func (c *weatherxuConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	apiKey, err := requireAPIKey(c.apiKey, c.apiKeyFile, "weatherxu", "https://weatherxu.com/")
	if err != nil {
		return iface.Data{}, err
	}

	coords, displayName, err := ResolveLatLon(ctx, location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("weatherxu: %w", err)
	}
	locParam, err := latLonQuery(coords, "lat", "lon")
	if err != nil {
		return iface.Data{}, fmt.Errorf("weatherxu: %w", err)
	}

	base := c.baseURL
	if base == "" {
		base = weatherxuDefaultURI
	}
	requestURL := fmt.Sprintf(base, locParam)
	resp, err := c.fetch(ctx, requestURL, apiKey)
	if err != nil {
		return iface.Data{}, err
	}

	loc := weatherxuLocation(resp.Data.Timezone, resp.Data.TimezoneOffset)
	ret := iface.Data{
		Location: displayName,
		Current:  c.parseCurCond(resp.Data.Dt, resp.Data.Currently, loc),
		GeoLoc:   &iface.LatLon{Latitude: float32(resp.Data.Latitude), Longitude: float32(resp.Data.Longitude)},
	}
	if numdays > 0 {
		forecast := c.parseDaily(resp.Data.Daily, resp.Data.Hourly, loc)
		if len(forecast) > numdays {
			forecast = forecast[:numdays]
		}
		ret.Forecast = forecast
	}

	return ret, nil
}

func init() {
	iface.AllBackends["weatherxu"] = &weatherxuConfig{}
}
