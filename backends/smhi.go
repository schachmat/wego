package backends

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/schachmat/wego/iface"
)

// API Spec: https://opendata.smhi.se/metfcst/snow1gv1/parameters
const smhiDefaultURI = "https://opendata-download-metfcst.smhi.se/api/category/snow1g/version/1/geotype/point/lon/%s/lat/%s/data.json"

type smhiConfig struct {
	baseURL string
}

type smhiData struct {
	AirTemperature          *float64 `json:"air_temperature"`
	WindFromDirection       *float64 `json:"wind_from_direction"`
	WindSpeed               *float64 `json:"wind_speed"`
	WindSpeedOfGust         *float64 `json:"wind_speed_of_gust"`
	RelativeHumidity        *float64 `json:"relative_humidity"`
	VisibilityInAir         *float64 `json:"visibility_in_air"`
	PrecipitationAmountMean *float64 `json:"precipitation_amount_mean"`
	SymbolCode              *float64 `json:"symbol_code"`
}

type smhiTimeSeries struct {
	Time string   `json:"time"`
	Data smhiData `json:"data"`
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

var smhiCodes = map[int]smhiCondition{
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

func (c *smhiConfig) Setup() {}

func (c *smhiConfig) fetch(ctx context.Context, rawURL string) (*smhiResponse, error) {
	var resp smhiResponse
	if err := fetchJSON(ctx, rawURL, "", false, &resp); err != nil {
		var statusErr *httpStatusError
		if errors.As(err, &statusErr) && string(statusErr.Body) == "Requested point is out of bounds" {
			return nil, fmt.Errorf("smhi: %w\nplease note that SMHI only serves the nordic countries", err)
		}
		return nil, fmt.Errorf("smhi: %w", err)
	}
	return &resp, nil
}

func (c *smhiConfig) Fetch(ctx context.Context, location string, numDays int) (iface.Data, error) {
	coords, displayName, err := ResolveLatLon(ctx, location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("smhi: %w", err)
	}
	lat, lon, ok := parseLatLon(coords)
	if !ok {
		return iface.Data{}, fmt.Errorf("smhi: invalid coordinates %q", coords)
	}

	base := c.baseURL
	if base == "" {
		base = smhiDefaultURI
	}
	reqURL := fmt.Sprintf(base,
		strconv.FormatFloat(lon, 'f', -1, 64),
		strconv.FormatFloat(lat, 'f', -1, 64),
	)
	resp, err := c.fetch(ctx, reqURL)
	if err != nil {
		return iface.Data{}, err
	}

	var ret iface.Data
	ret.Current, err = c.parseCurrent(resp)
	if err != nil {
		return iface.Data{}, err
	}
	loc := ResolveTimezone(ctx, coords)
	ret.Current.Time = ret.Current.Time.In(loc)
	ret.Forecast, err = c.parseForecast(resp, numDays, loc)
	if err != nil {
		return iface.Data{}, err
	}
	if len(resp.Geometry.Coordinates) >= 2 {
		ret.GeoLoc = &iface.LatLon{
			Latitude:  resp.Geometry.Coordinates[1],
			Longitude: resp.Geometry.Coordinates[0],
		}
	}
	ret.Location = displayName + " (Forecast provided by SMHI)"
	return ret, nil
}

func (c *smhiConfig) parseForecast(response *smhiResponse, numDays int, loc *time.Location) ([]iface.Day, error) {
	if numDays <= 0 {
		return nil, nil
	}
	if numDays > 10 {
		numDays = 10
	}
	slots := make([]iface.Cond, 0, len(response.TimeSeries))
	for _, prediction := range response.TimeSeries {
		cond, err := c.parsePrediction(prediction)
		if err != nil {
			return nil, err
		}
		slots = append(slots, cond)
	}
	return groupSlotsByDay(slots, numDays, loc), nil
}

func (c *smhiConfig) parseCurrent(forecast *smhiResponse) (iface.Cond, error) {
	if len(forecast.TimeSeries) == 0 {
		return iface.Cond{}, fmt.Errorf("smhi: no forecast in response")
	}
	currentPrediction := forecast.TimeSeries[0]
	currentTime := time.Now().UTC()

	for _, prediction := range forecast.TimeSeries {
		ts, err := time.Parse(time.RFC3339, prediction.Time)
		if err != nil {
			return iface.Cond{}, fmt.Errorf("smhi: failed to parse timestamp: %w", err)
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
		return iface.Cond{}, fmt.Errorf("smhi: failed to parse timestamp: %w", err)
	}
	cnd.Time = ts.UTC()
	cnd.Code = iface.CodeUnknown

	d := prediction.Data
	if d.PrecipitationAmountMean != nil {
		cnd.PrecipM = ptr(mmToM(*d.PrecipitationAmountMean))
	}
	if d.VisibilityInAir != nil {
		cnd.VisibleDistM = ptr(kmToM(*d.VisibilityInAir))
	}
	if d.AirTemperature != nil {
		cnd.TempC = ptr(float32(*d.AirTemperature))
	}
	if d.SymbolCode != nil {
		code := int(*d.SymbolCode)
		if cond, ok := smhiCodes[code]; ok {
			cnd.Code = cond.WeatherCode
			cnd.Desc = cond.Description
		} else {
			cnd.Desc = fmt.Sprintf("Unknown weather condition (symbol code %d)", code)
		}
	}
	if d.WindSpeed != nil {
		cnd.WindspeedKmph = ptr(msToKmh(*d.WindSpeed))
	}
	if d.WindSpeedOfGust != nil {
		cnd.WindGustKmph = ptr(msToKmh(*d.WindSpeedOfGust))
	}
	if d.WindFromDirection != nil {
		cnd.WinddirDegree = ptr(int(*d.WindFromDirection))
	}
	if d.RelativeHumidity != nil {
		cnd.Humidity = ptr(int(*d.RelativeHumidity))
	}
	return cnd, nil
}

func init() {
	iface.AllBackends["smhi"] = &smhiConfig{}
}
