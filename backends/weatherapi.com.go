package backends

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/url"
	"strconv"
	"time"

	"github.com/schachmat/wego/iface"
)

type weatherApiAlert struct {
	Headline string `json:"headline"`
	Severity string `json:"severity"`
	Event    string `json:"event"`
	Desc     string `json:"desc"`
	Expires  string `json:"expires"`
}

type weatherApiResponse struct {
	Location struct {
		Name    string `json:"name"`
		Country string `json:"country"`
	} `json:"location"`
	Current  currentCond `json:"current"`
	Forecast struct {
		List []forecastBlock `json:"forecastday"`
	} `json:"forecast"`
	Alerts struct {
		Alert []weatherApiAlert `json:"alert"`
	} `json:"alerts"`
}

type currentCond struct {
	TempC      float32 `json:"temp_c"`
	FeelsLikeC float32 `json:"feelslike_c"`
	Humidity   int     `json:"humidity"`
	Condition  struct {
		Code int    `json:"code"`
		Desc string `json:"text"`
	} `json:"condition"`
	WindspeedKmph       *float32 `json:"wind_kph"`
	WinddirDegree       int      `json:"wind_degree"`
	ChanceOfRainPercent int      `json:"chance_of_rain"`
}

type forecastBlock struct {
	DateEpoch int64           `json:"date_epoch"`
	Hour      []hourlyWeather `json:"hour"`
}

type hourlyWeather struct {
	TimeEpoch  int64   `json:"time_epoch"`
	TempC      float32 `json:"temp_c"`
	FeelsLikeC float32 `json:"feelslike_c"`
	Humidity   int     `json:"humidity"`
	Condition  struct {
		Code int    `json:"code"`
		Desc string `json:"text"`
	} `json:"condition"`
	WindspeedKmph       *float32 `json:"wind_kph"`
	WinddirDegree       int      `json:"wind_degree"`
	ChanceOfRainPercent int      `json:"chance_of_rain"`
}

type weatherApiConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
	lang       string
}

var (
	weatherApiURI = "https://api.weatherapi.com/v1/forecast.json?key=%s&q=%s&days=%s&aqi=no&alerts=yes&lang=%s"
)

var (
	weatherApiCodemapping = map[int]iface.WeatherCode{
		1000: iface.CodeSunny,
		1003: iface.CodePartlyCloudy,
		1006: iface.CodeCloudy,
		1009: iface.CodeVeryCloudy,
		1030: iface.CodeVeryCloudy,
		1063: iface.CodeLightRain,
		1066: iface.CodeLightSnow,
		1069: iface.CodeLightSleet,
		1071: iface.CodeLightShowers,
		1072: iface.CodeLightShowers,
		1087: iface.CodeThunderyShowers,
		1114: iface.CodeHeavySnow,
		1117: iface.CodeHeavySnowShowers,
		1135: iface.CodeFog,
		1147: iface.CodeFog,
		1150: iface.CodeLightRain,
		1153: iface.CodeLightRain,
		1168: iface.CodeLightRain,
		1171: iface.CodeLightRain,
		1180: iface.CodeLightRain,
		1183: iface.CodeLightRain,
		1186: iface.CodeHeavyRain,
		1189: iface.CodeHeavyRain,
		1192: iface.CodeHeavyShowers,
		1195: iface.CodeHeavyRain,
		1198: iface.CodeLightRain,
		1201: iface.CodeHeavyRain,
		1204: iface.CodeLightSleet,
		1207: iface.CodeLightSleetShowers,
		1210: iface.CodeLightSnow,
		1213: iface.CodeLightSnow,
		1216: iface.CodeHeavySnow,
		1219: iface.CodeHeavySnow,
		1222: iface.CodeHeavySnow,
		1225: iface.CodeHeavySnow,
		1237: iface.CodeHeavySnow,
		1240: iface.CodeLightShowers,
		1243: iface.CodeHeavyShowers,
		1246: iface.CodeThunderyShowers,
		1249: iface.CodeLightSleetShowers,
		1252: iface.CodeLightSleetShowers,
		1255: iface.CodeLightSnowShowers,
		1258: iface.CodeHeavySnowShowers,
		1261: iface.CodeLightSnowShowers,
		1264: iface.CodeHeavySnowShowers,
		1273: iface.CodeThunderyShowers,
		1276: iface.CodeThunderyHeavyRain,
		1279: iface.CodeThunderySnowShowers,
		1282: iface.CodeThunderySnowShowers,
	}
)

func (c *weatherApiConfig) Setup() {
	flag.StringVar(&c.apiKey, "weather-api-key", "", "weatherapi backend: the api `Key` to use")
	flag.StringVar(&c.apiKeyFile, "weather-api-key-file", "", "weatherapi backend: the path to a `FILE` containing the api key")
	flag.StringVar(&c.lang, "weather-api-lang", "en", "weatherapi backend: the `LANGUAGE` to request from weatherapi")
	flag.BoolVar(&c.debug, "weather-api-debug", false, "weatherapi backend: print raw requests and responses")
}

func (c *weatherApiConfig) fetch(apiURL, safeURL string) (*weatherApiResponse, error) {
	if c.debug {
		fmt.Printf("Fetching %s\n", safeURL)
	}
	res, err := httpClient.Get(apiURL)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return nil, fmt.Errorf("unable to get (%s): %v", safeURL, urlErr.Err)
		}
		return nil, fmt.Errorf("unable to get (%s): %v", safeURL, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("unable to read response body (%s): %v", safeURL, err)
	}

	if c.debug {
		fmt.Printf("Response (%s):\n%s\n", safeURL, string(body))
	}

	var resp weatherApiResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("unable to unmarshal response (%s): %v\nThe json body is: %s", safeURL, err, string(body))
	}

	return &resp, nil
}

func (c *weatherApiConfig) parseDaily(dataBlock []forecastBlock, numdays int) []iface.Day {
	var ret []iface.Day

	for i, day := range dataBlock {
		if i == numdays {
			break
		}
		newDay := new(iface.Day)
		newDay.Date = time.Unix(day.DateEpoch, 0)
		for _, hour := range day.Hour {
			slot, err := c.parseCond(hour)
			if err != nil {
				log.Println("Error parsing hourly weather condition:", err)
				continue
			}
			newDay.Slots = append(newDay.Slots, slot)
		}
		ret = append(ret, *newDay)
	}

	return ret
}

func (c *weatherApiConfig) parseCond(forecastInfo hourlyWeather) (iface.Cond, error) {
	var ret iface.Cond

	ret.Code = iface.CodeUnknown
	ret.Desc = forecastInfo.Condition.Desc
	ret.Humidity = &forecastInfo.Humidity
	ret.TempC = &forecastInfo.TempC
	ret.FeelsLikeC = &forecastInfo.FeelsLikeC
	ret.WindspeedKmph = forecastInfo.WindspeedKmph
	ret.WinddirDegree = &forecastInfo.WinddirDegree
	ret.ChanceOfRainPercent = &forecastInfo.ChanceOfRainPercent

	if val, ok := weatherApiCodemapping[forecastInfo.Condition.Code]; ok {
		ret.Code = val
	}

	ret.Time = time.Unix(forecastInfo.TimeEpoch, 0)

	return ret, nil
}

func (c *weatherApiConfig) parseCurCond(forecastInfo currentCond) (iface.Cond, error) {
	var ret iface.Cond

	ret.Code = iface.CodeUnknown
	ret.Desc = forecastInfo.Condition.Desc
	ret.Humidity = &forecastInfo.Humidity
	ret.TempC = &forecastInfo.TempC
	ret.FeelsLikeC = &forecastInfo.FeelsLikeC
	ret.WindspeedKmph = forecastInfo.WindspeedKmph
	ret.WinddirDegree = &forecastInfo.WinddirDegree
	ret.ChanceOfRainPercent = &forecastInfo.ChanceOfRainPercent

	if val, ok := weatherApiCodemapping[forecastInfo.Condition.Code]; ok {
		ret.Code = val
	}

	return ret, nil
}

func parseWeatherAPIAlerts(alerts []weatherApiAlert) []iface.Alert {
	if len(alerts) == 0 {
		return nil
	}
	out := make([]iface.Alert, 0, len(alerts))
	for _, a := range alerts {
		title := a.Event
		if title == "" {
			title = a.Headline
		}
		desc := a.Desc
		if desc == "" {
			desc = a.Headline
		}
		var expires time.Time
		if a.Expires != "" {
			if t, err := time.Parse(time.RFC3339, a.Expires); err == nil {
				expires = t
			}
		}
		out = append(out, iface.Alert{
			Title:       title,
			Severity:    a.Severity,
			Description: desc,
			Expires:     expires,
		})
	}
	return out
}

func (c *weatherApiConfig) Fetch(location string, numdays int) (iface.Data, error) {
	var ret iface.Data

	apiKey, err := ResolveAPIKey(c.apiKey, c.apiKeyFile)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to read weatherapi.com API key file: %w", err)
	}
	if len(apiKey) == 0 {
		return iface.Data{}, fmt.Errorf("no weatherapi.com API key specified; register at https://weatherapi.com/signup.aspx")
	}
	c.apiKey = apiKey

	resp, err := c.fetch(
		fmt.Sprintf(weatherApiURI, c.apiKey, location, strconv.Itoa(numdays), c.lang),
		fmt.Sprintf(weatherApiURI, "REDACTED", location, strconv.Itoa(numdays), c.lang),
	)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to fetch weather data: %w", err)
	}
	ret.Current, err = c.parseCurCond(resp.Current)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to parse weather data: %w", err)
	}
	ret.Location = fmt.Sprintf("%s, %s", resp.Location.Name, resp.Location.Country)
	ret.Alerts = parseWeatherAPIAlerts(resp.Alerts.Alert)

	if numdays == 0 {
		return ret, nil
	}
	ret.Forecast = c.parseDaily(resp.Forecast.List, numdays)

	return ret, nil
}

func init() {
	iface.AllBackends["weatherapi"] = &weatherApiConfig{}
}
