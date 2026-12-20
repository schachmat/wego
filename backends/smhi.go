package backends

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

type smhiConfig struct {
}

type smhiData struct {
	AirTemperature          float64 `json:"air_temperature"`
	WindFromDirection       float64 `json:"wind_from_direction"`
	WindSpeed               float64 `json:"wind_speed"`
	WindSpeedOfGust         float64 `json:"wind_speed_of_gust"`
	RelativeHumidity        float64 `json:"relative_humidity"`
	VisibilityInAir         float64 `json:"visibility_in_air"`
	PrecipitationAmountMean float64 `json:"precipitation_amount_mean"`
	SymbolCode              float64 `json:"symbol_code"`
}

type smhiTimeSeries struct {
	Time                        string   `json:"time"`
	IntervalParametersStartTime string   `json:"intervalParametersStartTime"`
	Data                        smhiData `json:"data"`
}

type smhiGeometry struct {
	Coordinates []float32 `json:"coordinates"`
}

type smhiResponse struct {
	CreatedTime   string            `json:"createdTime"`
	ReferenceTime string            `json:"referenceTime"`
	Geometry      smhiGeometry      `json:"geometry"`
	TimeSeries    []*smhiTimeSeries `json:"timeSeries"`
}

type smhiCondition struct {
	WeatherCode iface.WeatherCode
	Description string
}

var (
	// API Spec: https://opendata.smhi.se/metfcst/snow1gv1/parameters
	smhiWuri = "https://opendata-download-metfcst.smhi.se/api/category/snow1g/version/1/geotype/point/lon/%s/lat/%s/data.json"
)

var (
	weatherConditions = map[int]smhiCondition{
		1:  {iface.CodeSunny, "Clear Sky"},
		2:  {iface.CodeSunny, "Nearly Clear Sky"},
		3:  {iface.CodePartlyCloudy, "Variable cloudiness"},
		4:  {iface.CodePartlyCloudy, "Halfclear sky"},
		5:  {iface.CodeCloudy, "Cloudy sky"},
		6:  {iface.CodeVeryCloudy, "Overcast"},
		7:  {iface.CodeFog, "Fog"},
		8:  {iface.CodeLightShowers, "Light rain showers"},
		9:  {iface.CodeLightShowers, "Moderate rain showers"},
		10: {iface.CodeHeavyShowers, "Heavy rain showers"},
		11: {iface.CodeThunderyShowers, "Thunderstorm"},
		12: {iface.CodeLightSleetShowers, "Light sleet showers"},
		13: {iface.CodeLightSleetShowers, "Moderate sleet showers"},
		14: {iface.CodeHeavySnowShowers, "Heavy sleet showers"},
		15: {iface.CodeLightSnowShowers, "Light snow showers"},
		16: {iface.CodeLightSnowShowers, "Moderate snow showers"},
		17: {iface.CodeHeavySnowShowers, "Heavy snow showers"},
		18: {iface.CodeLightRain, "Light rain"},
		19: {iface.CodeLightRain, "Moderate rain"},
		20: {iface.CodeHeavyRain, "Heavy rain"},
		21: {iface.CodeThunderyHeavyRain, "Thunder"},
		22: {iface.CodeLightSleet, "Light sleet"},
		23: {iface.CodeLightSleet, "Moderate sleet"},
		24: {iface.CodeHeavySnow, "Heavy sleet"},
		25: {iface.CodeLightSnow, "Light snowfall"},
		26: {iface.CodeLightSnow, "Moderate snowfall"},
		27: {iface.CodeHeavySnow, "Heavy snowfall"},
	}
)

func (c *smhiConfig) Setup() {
}

func (c *smhiConfig) fetch(url string) (*smhiResponse, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("unable to get (%s): %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		quip := ""
		if string(body) == "Requested point is out of bounds" {
			quip = "\nPlease note that SMHI only service the nordic countries."
		}
		return nil, fmt.Errorf("unable to get (%s): http status %d, %s%s", url, resp.StatusCode, body, quip)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("unable to read response body (%s): %w", url, err)
	}

	var response smhiResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("unable to parse response (%s): %w", url, err)
	}
	return &response, nil
}

func (c *smhiConfig) Fetch(location string, numDays int) (iface.Data, error) {
	var ret iface.Data
	coords, displayName, err := ResolveLatLon(location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("smhi: %w", err)
	}

	s := strings.Split(coords, ",")
	requestUrl := fmt.Sprintf(smhiWuri, s[1], s[0])

	resp, err := c.fetch(requestUrl)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to fetch weather data: %w", err)
	}

	ret.Current, err = c.parseCurrent(resp)
	if err != nil {
		return iface.Data{}, err
	}
	ret.Forecast, err = c.parseForecast(resp, numDays)
	if err != nil {
		return iface.Data{}, err
	}
	if len(resp.Geometry.Coordinates) >= 2 {
		coordinates := resp.Geometry.Coordinates
		ret.GeoLoc = &iface.LatLon{Latitude: coordinates[1], Longitude: coordinates[0]}
	}
	ret.Location = displayName + " (Forecast provided by SMHI)"
	return ret, nil
}

func (c *smhiConfig) parseForecast(response *smhiResponse, numDays int) ([]iface.Day, error) {
	if numDays <= 0 {
		return nil, nil
	}
	if numDays > 10 {
		numDays = 10
	}

	var days []iface.Day
	var currentDay *iface.Day
	var currentYear, currentYearDay int

	for _, prediction := range response.TimeSeries {
		cond, err := c.parsePrediction(prediction)
		if err != nil {
			return nil, err
		}
		ts := cond.Time.UTC()
		year, yearDay := ts.Year(), ts.YearDay()
		if currentDay == nil {
			currentDay = &iface.Day{Date: ts}
			currentYear, currentYearDay = year, yearDay
		} else if year != currentYear || yearDay != currentYearDay {
			days = append(days, *currentDay)
			if len(days) >= numDays {
				return days, nil
			}
			currentDay = &iface.Day{Date: ts}
			currentYear, currentYearDay = year, yearDay
		}
		currentDay.Slots = append(currentDay.Slots, cond)
	}

	if currentDay != nil && len(currentDay.Slots) > 0 && len(days) < numDays {
		days = append(days, *currentDay)
	}

	return days, nil
}

func (c *smhiConfig) parseCurrent(forecast *smhiResponse) (iface.Cond, error) {
	if len(forecast.TimeSeries) == 0 {
		return iface.Cond{}, fmt.Errorf("no forecast in smhi response")
	}
	currentPrediction := forecast.TimeSeries[0]
	currentTime := time.Now().UTC()

	for _, prediction := range forecast.TimeSeries {
		ts, err := time.Parse(time.RFC3339, prediction.Time)
		if err != nil {
			return iface.Cond{}, fmt.Errorf("failed to parse timestamp: %w", err)
		}

		if ts.After(currentTime) {
			break
		}
		currentPrediction = prediction
	}
	return c.parsePrediction(currentPrediction)
}

func (c *smhiConfig) parsePrediction(prediction *smhiTimeSeries) (iface.Cond, error) {
	var cnd iface.Cond
	ts, err := time.Parse(time.RFC3339, prediction.Time)
	if err != nil {
		return iface.Cond{}, fmt.Errorf("failed to parse timestamp: %w", err)
	}
	cnd.Time = ts

	precip := float32(prediction.Data.PrecipitationAmountMean / 1000) // Convert mm/h to m/h
	cnd.PrecipM = &precip

	vis := float32(prediction.Data.VisibilityInAir * 1000) // Convert km to m
	cnd.VisibleDistM = &vis

	temp := float32(prediction.Data.AirTemperature)
	cnd.TempC = &temp

	symbolCode := int(prediction.Data.SymbolCode)
	if condition, ok := weatherConditions[symbolCode]; ok {
		cnd.Code = condition.WeatherCode
		cnd.Desc = condition.Description
	} else {
		cnd.Code = iface.CodeUnknown
		cnd.Desc = fmt.Sprintf("Unknown weather condition (symbol code %d)", symbolCode)
	}

	windSpeed := float32(prediction.Data.WindSpeed * 3.6) // convert m/s to km/h
	cnd.WindspeedKmph = &windSpeed

	gustSpeed := float32(prediction.Data.WindSpeedOfGust * 3.6) // convert m/s to km/h
	cnd.WindGustKmph = &gustSpeed

	wd := int(prediction.Data.WindFromDirection)
	cnd.WinddirDegree = &wd

	humidity := int(prediction.Data.RelativeHumidity)
	cnd.Humidity = &humidity

	return cnd, nil
}

func init() {
	iface.AllBackends["smhi"] = &smhiConfig{}
}
