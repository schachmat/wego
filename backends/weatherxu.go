package backends

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

type weatherXuConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
	baseURI    string
}

// weatherXuResponse represents the main response structure.
type weatherXuResponse struct {
	Success bool               `json:"success"`
	Error   weatherXuErrorData `json:"error,omitempty"`
	Data    struct {
		Dt                   int64            `json:"dt"`
		Latitude             float64          `json:"latitude"`
		Longitude            float64          `json:"longitude"`
		Timezone             string           `json:"timezone"`
		TimezoneAbbreviation string           `json:"timezone_abbreviation"`
		TimezoneOffset       int              `json:"timezone_offset"`
		Units                string           `json:"units"`
		Currently            weatherXuCurrent `json:"currently"`
		Hourly               weatherXuHourly  `json:"hourly"`
		Daily                weatherXuDaily   `json:"daily"`
	} `json:"data"`
}

// weatherXuErrorData represents an error response from the API.
type weatherXuErrorData struct {
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
}

// weatherXuCurrent represents current weather conditions.
type weatherXuCurrent struct {
	ApparentTemperature float64 `json:"apparentTemperature"`
	CloudCover          float64 `json:"cloudCover"`
	DewPoint            float64 `json:"dewPoint"`
	Humidity            float64 `json:"humidity"`
	Icon                string  `json:"icon"`
	PrecipIntensity     float64 `json:"precipIntensity"`
	Pressure            float64 `json:"pressure"`
	Temperature         float64 `json:"temperature"`
	UvIndex             int     `json:"uvIndex"`
	Visibility          float64 `json:"visibility"`
	WindDirection       float64 `json:"windDirection"`
	WindGust            float64 `json:"windGust"`
	WindSpeed           float64 `json:"windSpeed"`
}

// weatherXuHourly represents hourly forecast data.
type weatherXuHourly struct {
	Data []weatherXuHourlyData `json:"data"`
}

// weatherXuHourlyData represents weather data for a specific hour.
type weatherXuHourlyData struct {
	ApparentTemperature float64 `json:"apparentTemperature"`
	CloudCover          float64 `json:"cloudCover"`
	DewPoint            float64 `json:"dewPoint"`
	ForecastStart       int64   `json:"forecastStart"`
	Humidity            float64 `json:"humidity"`
	Icon                string  `json:"icon"`
	PrecipIntensity     float64 `json:"precipIntensity"`
	PrecipProbability   float64 `json:"precipProbability"`
	Pressure            float64 `json:"pressure"`
	Temperature         float64 `json:"temperature"`
	UvIndex             int     `json:"uvIndex"`
	Visibility          float64 `json:"visibility"`
	WindDirection       float64 `json:"windDirection"`
	WindGust            float64 `json:"windGust"`
	WindSpeed           float64 `json:"windSpeed"`
}

// weatherXuDaily represents daily forecast data.
type weatherXuDaily struct {
	Data []weatherXuDailyData `json:"data"`
}

// weatherXuDailyData represents weather data for a specific day.
type weatherXuDailyData struct {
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

type weatherXuCodeEntry struct {
	Code iface.WeatherCode
	Desc string
}

const (
	weatherXuURI = "https://api.weatherxu.com/v1/weather?%s&units=metric"
)

var (
	weatherXuLocationRegex = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?,-?[0-9]+(\.[0-9]+)?$`)

	weatherXuCodemap = map[string]weatherXuCodeEntry{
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
)

func (c *weatherXuConfig) Setup() {
	flag.StringVar(&c.apiKey, "weatherxu-api-key", "", "weatherxu backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "weatherxu-api-key-file", "", "weatherxu backend: the path to a `FILE` containing the api key")
	flag.BoolVar(&c.debug, "weatherxu-debug", false, "weatherxu backend: print raw requests and responses")
}

func parseWeatherXuLocation(location string) (string, error) {
	if !weatherXuLocationRegex.MatchString(location) {
		return "", fmt.Errorf("the weatherxu backend only supports latitude,longitude pairs as location (got %q)", location)
	}
	s := strings.SplitN(location, ",", 2)
	return fmt.Sprintf("lat=%s&lon=%s", s[0], s[1]), nil
}

func (c *weatherXuConfig) parseDaily(dailyInfo weatherXuDaily, hourlyInfo weatherXuHourly) []iface.Day {
	var forecast []iface.Day
	var result []iface.Day
	for _, day := range dailyInfo.Data {
		forecast = append(forecast, c.parseDay(day))
	}
	for _, hourlyData := range hourlyInfo.Data {
		dayIndex := findDailyPeriod(hourlyData.ForecastStart, dailyInfo.Data)
		if dayIndex == -1 {
			continue
		}

		forecast[dayIndex].Slots = append(forecast[dayIndex].Slots, c.parseCurCondHourly(hourlyData))
	}
	for _, day := range forecast {
		if len(day.Slots) > 0 {
			result = append(result, day)
		}
	}
	return result
}

func findDailyPeriod(hourlyTime int64, dailyData []weatherXuDailyData) int {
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

func (c *weatherXuConfig) parseCurCondHourly(hourlyData weatherXuHourlyData) (ret iface.Cond) {
	ret.Time = time.Unix(hourlyData.ForecastStart, 0)
	ret.Code = iface.CodeUnknown
	if val, ok := weatherXuCodemap[hourlyData.Icon]; ok {
		ret.Code = val.Code
		ret.Desc = val.Desc
	}
	// Temperature values (°C with units=metric)
	feelsLike := float32(hourlyData.ApparentTemperature)
	ret.FeelsLikeC = &feelsLike
	temp := float32(hourlyData.Temperature)
	ret.TempC = &temp

	// Atmospheric conditions
	humidity := int(hourlyData.Humidity * 100)
	ret.Humidity = &humidity
	visibility := float32(hourlyData.Visibility)
	ret.VisibleDistM = &visibility

	// Wind values (m/s -> km/h with units=metric)
	windSpeed := float32(hourlyData.WindSpeed * 3.6)
	ret.WindspeedKmph = &windSpeed
	windGust := float32(hourlyData.WindGust * 3.6)
	ret.WindGustKmph = &windGust
	windDir := int(hourlyData.WindDirection)
	ret.WinddirDegree = &windDir

	// Precipitation (mm/h -> m/h)
	precipM := float32(hourlyData.PrecipIntensity / 1000.0)
	ret.PrecipM = &precipM
	precipProb := int(hourlyData.PrecipProbability * 100)
	ret.ChanceOfRainPercent = &precipProb

	return ret
}

func (c *weatherXuConfig) parseCurCond(dt int64, current weatherXuCurrent) (ret iface.Cond) {
	ret.Time = time.Unix(dt, 0)
	ret.Code = iface.CodeUnknown
	if val, ok := weatherXuCodemap[current.Icon]; ok {
		ret.Code = val.Code
		ret.Desc = val.Desc
	}

	// Temperature values (°C with units=metric)
	feelsLike := float32(current.ApparentTemperature)
	ret.FeelsLikeC = &feelsLike
	temp := float32(current.Temperature)
	ret.TempC = &temp

	// Atmospheric conditions
	humidity := int(current.Humidity * 100)
	ret.Humidity = &humidity
	visibility := float32(current.Visibility)
	ret.VisibleDistM = &visibility

	// Wind values (m/s -> km/h with units=metric)
	windSpeed := float32(current.WindSpeed * 3.6)
	ret.WindspeedKmph = &windSpeed
	windGust := float32(current.WindGust * 3.6)
	ret.WindGustKmph = &windGust
	windDir := int(current.WindDirection)
	ret.WinddirDegree = &windDir

	// Precipitation (mm/h -> m/h)
	precipM := float32(current.PrecipIntensity / 1000.0)
	ret.PrecipM = &precipM

	return ret
}

func (c *weatherXuConfig) parseDay(dailyData weatherXuDailyData) (ret iface.Day) {
	ret.Date = time.Unix(dailyData.ForecastStart, 0)
	ret.Astronomy.Sunrise = time.Unix(dailyData.SunriseTime, 0)
	ret.Astronomy.Sunset = time.Unix(dailyData.SunsetTime, 0)
	return ret
}

func (c *weatherXuConfig) fetch(url string) (*weatherXuResponse, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request: %w", err)
	}

	req.Header.Add("X-API-KEY", c.apiKey)
	if c.debug {
		log.Printf("Fetching %s\n", url)
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to get (%s): %w", url, err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("unable to read response body (%s): %w", url, err)
	}

	if c.debug {
		log.Printf("Response (%s):\n%s\n", url, string(body))
	}

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		bodySnippet := strings.TrimSpace(string(body))
		if len(bodySnippet) > 512 {
			bodySnippet = bodySnippet[:512] + "..."
		}
		return nil, fmt.Errorf("unexpected response status for %s: %s; body: %s", url, res.Status, bodySnippet)
	}

	var resp weatherXuResponse
	if err = json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("unable to unmarshal response (%s): %w\nThe json body is: %s", url, err, string(body))
	}
	if !resp.Success {
		return nil, fmt.Errorf("error: %s", resp.Error.Message)
	}
	return &resp, nil
}

func (c *weatherXuConfig) Fetch(location string, numdays int) (iface.Data, error) {
	var ret iface.Data

	apiKey, err := ResolveAPIKey(c.apiKey, c.apiKeyFile)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to read weatherxu.com API key file: %w", err)
	}
	if len(apiKey) == 0 {
		return iface.Data{}, fmt.Errorf("no weatherxu.com API key specified; register at https://weatherxu.com/")
	}
	c.apiKey = apiKey

	coords, displayName, err := ResolveLatLon(location)
	if err != nil {
		return iface.Data{}, err
	}
	loc, err := parseWeatherXuLocation(coords)
	if err != nil {
		return iface.Data{}, err
	}

	uri := c.baseURI
	if uri == "" {
		uri = weatherXuURI
	}
	requestURL := fmt.Sprintf(uri, loc)
	resp, err := c.fetch(requestURL)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to fetch weather data: %w", err)
	}

	ret.Current = c.parseCurCond(resp.Data.Dt, resp.Data.Currently)
	if numdays > 0 {
		forecast := c.parseDaily(resp.Data.Daily, resp.Data.Hourly)
		if len(forecast) > numdays {
			forecast = forecast[:numdays]
		}
		ret.Forecast = forecast
	}
	ret.GeoLoc = &iface.LatLon{Latitude: float32(resp.Data.Latitude), Longitude: float32(resp.Data.Longitude)}
	ret.Location = displayName

	return ret, nil
}

func init() {
	iface.AllBackends["weatherxu"] = &weatherXuConfig{}
}
