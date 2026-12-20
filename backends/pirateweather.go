package backends

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"time"

	"github.com/schachmat/wego/iface"
)

const pirateweatherDefaultURI = "https://api.pirateweather.net/forecast"

type pirateweatherConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
	baseURL    string
}

type pirateweatherIcon string

const (
	iconClearDay          pirateweatherIcon = "clear-day"
	iconClearNight        pirateweatherIcon = "clear-night"
	iconRain              pirateweatherIcon = "rain"
	iconSnow              pirateweatherIcon = "snow"
	iconSleet             pirateweatherIcon = "sleet"
	iconWind              pirateweatherIcon = "wind"
	iconFog               pirateweatherIcon = "fog"
	iconCloudy            pirateweatherIcon = "cloudy"
	iconPartlyCloudyDay   pirateweatherIcon = "partly-cloudy-day"
	iconPartlyCloudyNight pirateweatherIcon = "partly-cloudy-night"
	iconThunderstorm      pirateweatherIcon = "thunderstorm"
	iconHail              pirateweatherIcon = "hail"
	iconNone              pirateweatherIcon = "none"
)

var pirateweatherCodes = map[pirateweatherIcon]iface.WeatherCode{
	iconClearDay:          iface.CodeSunny,
	iconClearNight:        iface.CodeSunny,
	iconRain:              iface.CodeLightRain,
	iconSnow:              iface.CodeLightSnow,
	iconSleet:             iface.CodeLightSleet,
	iconWind:              iface.CodeCloudy,
	iconFog:               iface.CodeFog,
	iconCloudy:            iface.CodeCloudy,
	iconPartlyCloudyDay:   iface.CodePartlyCloudy,
	iconPartlyCloudyNight: iface.CodePartlyCloudy,
	iconThunderstorm:      iface.CodeThunderyShowers,
	iconHail:              iface.CodeLightSleetShowers,
	iconNone:              iface.CodeUnknown,
}

type pirateweatherCondData struct {
	Time                int64             `json:"time"`
	Summary             string            `json:"summary"`
	Icon                pirateweatherIcon `json:"icon"`
	Temperature         *float32          `json:"temperature"`
	ApparentTemperature *float32          `json:"apparentTemperature"`
	PrecipProbability   *float32          `json:"precipProbability"`
	PrecipIntensity     *float32          `json:"precipIntensity"`
	Visibility          *float32          `json:"visibility"`
	WindSpeed           *float32          `json:"windSpeed"`
	WindGust            *float32          `json:"windGust"`
	WindBearing         *float32          `json:"windBearing"`
	Humidity            *float32          `json:"humidity"`
}

type pirateweatherDailyData struct {
	Time        int64 `json:"time"`
	SunriseTime int64 `json:"sunriseTime"`
	SunsetTime  int64 `json:"sunsetTime"`
}

type pirateweatherAlert struct {
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	Description string `json:"description"`
	Expires     int64  `json:"expires"`
	URI         string `json:"uri"`
}

type pirateweatherResponse struct {
	Latitude  *float32              `json:"latitude"`
	Longitude *float32              `json:"longitude"`
	Timezone  string                `json:"timezone"`
	Offset    float32               `json:"offset"`
	Currently pirateweatherCondData `json:"currently"`
	Hourly    struct {
		Data []pirateweatherCondData `json:"data"`
	} `json:"hourly"`
	Daily struct {
		Data []pirateweatherDailyData `json:"data"`
	} `json:"daily"`
	Alerts []pirateweatherAlert `json:"alerts"`
}

func (c *pirateweatherConfig) Setup() {
	flag.StringVar(&c.apiKey, "pirateweather-api-key", "", "pirateweather backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "pirateweather-api-key-file", "", "pirateweather backend: the path to a `FILE` containing the api key")
	flag.BoolVar(&c.debug, "pirateweather-debug", false, "pirateweather backend: print raw req and res")
}

func pirateweatherLocation(resp *pirateweatherResponse) *time.Location {
	if resp.Timezone != "" {
		if loc, err := time.LoadLocation(resp.Timezone); err == nil {
			return loc
		}
	}
	if resp.Offset != 0 {
		return time.FixedZone("", int(resp.Offset*3600))
	}
	return time.UTC
}

func (d pirateweatherCondData) toCond(loc *time.Location) iface.Cond {
	cond := iface.Cond{
		Code:       pirateweatherCodes[d.Icon],
		Time:       time.Unix(d.Time, 0).In(loc),
		Desc:       d.Summary,
		TempC:      d.Temperature,
		FeelsLikeC: d.ApparentTemperature,
	}
	if d.PrecipProbability != nil {
		cond.ChanceOfRainPercent = ptr(fracToPct(float64(*d.PrecipProbability)))
	}
	if d.PrecipIntensity != nil {
		cond.PrecipM = ptr(mmToM(float64(*d.PrecipIntensity)))
	}
	if d.Visibility != nil {
		cond.VisibleDistM = ptr(kmToM(float64(*d.Visibility)))
	}
	if d.WindSpeed != nil {
		cond.WindspeedKmph = ptr(msToKmh(float64(*d.WindSpeed)))
	}
	if d.WindGust != nil {
		cond.WindGustKmph = ptr(msToKmh(float64(*d.WindGust)))
	}
	if d.WindBearing != nil {
		cond.WinddirDegree = ptr(int(*d.WindBearing))
	}
	if d.Humidity != nil {
		cond.Humidity = ptr(fracToPct(float64(*d.Humidity)))
	}
	return cond
}

func parsePirateweatherAlerts(alerts []pirateweatherAlert) []iface.Alert {
	if len(alerts) == 0 {
		return nil
	}
	out := make([]iface.Alert, 0, len(alerts))
	for _, a := range alerts {
		var expires time.Time
		if a.Expires > 0 {
			expires = time.Unix(a.Expires, 0)
		}
		out = append(out, iface.Alert{
			Title:       a.Title,
			Severity:    a.Severity,
			Description: a.Description,
			Expires:     expires,
			URI:         a.URI,
		})
	}
	return out
}

func attachPirateweatherAstro(forecast []iface.Day, daily []pirateweatherDailyData, loc *time.Location) {
	type dayKey struct{ y, yd int }
	byDate := make(map[dayKey]iface.Astro, len(daily))
	for _, d := range daily {
		var astro iface.Astro
		var ref time.Time
		if d.SunriseTime != 0 {
			astro.Sunrise = time.Unix(d.SunriseTime, 0).In(loc)
			ref = astro.Sunrise
		}
		if d.SunsetTime != 0 {
			astro.Sunset = time.Unix(d.SunsetTime, 0).In(loc)
			if ref.IsZero() {
				ref = astro.Sunset
			}
		}
		if d.Time != 0 {
			ref = time.Unix(d.Time, 0).In(loc)
		}
		if !ref.IsZero() {
			byDate[dayKey{ref.Year(), ref.YearDay()}] = astro
		}
	}
	for i := range forecast {
		day := forecast[i].Date.In(loc)
		if astro, ok := byDate[dayKey{day.Year(), day.YearDay()}]; ok {
			forecast[i].Astronomy = astro
		}
	}
}

func (w *pirateweatherResponse) toForecast(numdays int, loc *time.Location) []iface.Day {
	if numdays <= 0 {
		return nil
	}
	slots := make([]iface.Cond, 0, len(w.Hourly.Data))
	for _, h := range w.Hourly.Data {
		slots = append(slots, h.toCond(loc))
	}
	forecast := groupSlotsByDay(slots, numdays, loc)
	attachPirateweatherAstro(forecast, w.Daily.Data, loc)
	return forecast
}

func (c *pirateweatherConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	apiKey, err := requireAPIKey(c.apiKey, c.apiKeyFile, "pirateweather", "https://pirateweather.net/")
	if err != nil {
		return iface.Data{}, err
	}

	coords, displayName, err := ResolveLatLon(ctx, location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("pirateweather: %w", err)
	}
	debugf(c.debug, "pirateweather location %v (%v)", displayName, coords)

	base := c.baseURL
	if base == "" {
		base = pirateweatherDefaultURI
	}
	reqURL := fmt.Sprintf("%s/%s/%s?extend=hourly&units=si", base, apiKey, url.PathEscape(coords))

	var resp pirateweatherResponse
	if err := fetchJSON(ctx, reqURL, apiKey, c.debug, &resp); err != nil {
		return iface.Data{}, fmt.Errorf("pirateweather: %w", err)
	}
	debugf(c.debug, "hourly datapoints: %d", len(resp.Hourly.Data))

	loc := pirateweatherLocation(&resp)
	res := iface.Data{
		Location: displayName,
		Current:  resp.Currently.toCond(loc),
		Forecast: resp.toForecast(numdays, loc),
		Alerts:   parsePirateweatherAlerts(resp.Alerts),
	}
	if resp.Latitude != nil && resp.Longitude != nil {
		res.GeoLoc = &iface.LatLon{Latitude: *resp.Latitude, Longitude: *resp.Longitude}
	}
	return res, nil
}

func init() {
	iface.AllBackends["pirateweather"] = &pirateweatherConfig{}
}
